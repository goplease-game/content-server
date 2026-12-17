package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/server/response"
	"github.com/goplease-game/content-server/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The post tests share the database with what is there already, so they
// look for their own entries in the lists rather than count all of them.

// asPostsAdmin signs in as a new admin for the rest of the test.
func asPostsAdmin(t *testing.T) {
	t.Helper()

	loginAsNewUser(t)
	_ = loginAsAdmin(t)
	t.Cleanup(func() { app.Config().Admins = []string{} })
}

// createPost creates a post as the signed-in admin.
func createPost(t *testing.T, body map[string]any) ds.Post {
	t.Helper()

	var e ds.Post
	CREATE(t, "posts/", body, &e)
	return e
}

// postIDs lists the IDs of the posts in the order given.
func postIDs(list []ds.Post) []ds.ID {
	ids := make([]ds.ID, len(list))
	for i, e := range list {
		ids[i] = e.ID
	}

	return ids
}

// onlyPosts keeps the IDs among got that are in want, in got's order.
func onlyPosts(got []ds.Post, want ...ds.ID) []ds.ID {
	keep := map[ds.ID]bool{}
	for _, id := range want {
		keep[id] = true
	}

	var ids []ds.ID
	for _, id := range postIDs(got) {
		if keep[id] {
			ids = append(ids, id)
		}
	}

	return ids
}

func TestCreatePost(t *testing.T) {
	asPostsAdmin(t)

	published := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	e := createPost(t, map[string]any{
		"kind":      "changelog",
		"title":     "  Version 0.6.0 ",
		"body":      "**New** heroes",
		"version":   "0.6.0",
		"highlight": true,
		"published": published,
	})

	assert.False(t, e.ID.IsNil())
	assert.Equal(t, ds.PostChangelog, e.Kind)
	assert.Equal(t, "Version 0.6.0", e.Title)
	assert.Equal(t, "**New** heroes", e.Body)
	assert.Equal(t, "<p><strong>New</strong> heroes</p>", e.BodyHTML)
	assert.Equal(t, "0.6.0", e.Version)
	assert.True(t, e.Highlight)
	assert.True(t, published.Equal(e.Published))
	test.AssertInDB(t, tt.DB, "posts", test.Data{
		"id":        e.ID,
		"kind":      "changelog",
		"title":     "Version 0.6.0",
		"version":   "0.6.0",
		"highlight": true,
		"body":      "**New** heroes",
		"body_html": "<p><strong>New</strong> heroes</p>",
	})

	// Players see it.
	withoutCookieAuth(t)
	var got ds.Post
	GET(t, pf("posts/%s/", e.ID), &got)
	assert.Equal(t, e.ID, got.ID)
	assert.Equal(t, "0.6.0", got.Version)
	assert.Equal(t, e.BodyHTML, got.BodyHTML)
}

func TestCreatePostDefaults(t *testing.T) {
	asPostsAdmin(t)

	before := time.Now().Add(-time.Second)
	e := createPost(t, map[string]any{
		"kind":  "announcement",
		"title": "Hello",
		"body":  "Welcome",
	})

	assert.Empty(t, e.Version)
	assert.False(t, e.Highlight)
	assert.True(t, e.Published.After(before), "published defaults to now")
	test.AssertInDB(t, tt.DB, "posts", test.Data{"id": e.ID, "version": nil})
}

func TestCreatePostValidation(t *testing.T) {
	asPostsAdmin(t)

	valid := func() map[string]any {
		return map[string]any{"kind": "announcement", "title": "Hi", "body": "Text"}
	}
	long := func(n int) string {
		b := make([]rune, n)
		for i := range b {
			b[i] = 'я'
		}
		return string(b)
	}

	cases := map[string]struct {
		field string
		value any
	}{
		"no kind":       {"kind", ""},
		"unknown kind":  {"kind", "patch"},
		"no title":      {"title", "   "},
		"long title":    {"title", long(ds.PostTitleMaxLen + 1)},
		"no body":       {"body", ""},
		"long body":     {"body", long(ds.PostBodyMaxLen + 1)},
		"italic body":   {"body", "*italic*"},
		"html body":     {"body", "<img src=\"https://a.b/c.png\">"},
		"empty body":    {"body", "<!-- nothing -->"},
		"long version":  {"version", long(ds.PostVersionMaxLen + 1)},
		"missing kind":  {"kind", nil},
		"missing title": {"title", nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			body := valid()
			if c.value == nil {
				delete(body, c.field)
			} else {
				body[c.field] = c.value
			}

			var resp struct {
				InputErrors map[string]string `json:"input_errors"`
			}
			Request(t, RequestArgs{
				method:       http.MethodPost,
				path:         "posts/",
				body:         body,
				bindResponse: &resp,
				assertStatus: http.StatusUnprocessableEntity,
			})
			assert.Contains(t, resp.InputErrors, c.field)
		})
	}

	// The longest allowed fields pass, counted in characters.
	body := valid()
	body["title"] = long(ds.PostTitleMaxLen)
	body["version"] = long(ds.PostVersionMaxLen)
	createPost(t, body)

	Request(t, RequestArgs{
		method:       http.MethodPost,
		path:         "posts/",
		bodyReader:   strings.NewReader("{"),
		assertStatus: http.StatusBadRequest,
	})
}

func TestFilterPosts(t *testing.T) {
	asPostsAdmin(t)

	now := time.Now().UTC()
	older := createPost(t, map[string]any{
		"kind": "changelog", "title": "Older", "body": "b", "version": "0.5.0",
		"published": now.Add(-2 * time.Minute),
	})
	newer := createPost(t, map[string]any{
		"kind": "announcement", "title": "Newer", "body": "b",
		"published": now.Add(-time.Minute),
	})
	scheduled := createPost(t, map[string]any{
		"kind": "announcement", "title": "Later", "body": "b",
		"published": now.Add(time.Hour),
	})
	ours := []ds.ID{older.ID, newer.ID, scheduled.ID}

	// Players see what is published, newest first.
	withoutCookieAuth(t)
	var resp response.FilterPosts
	GET(t, "posts/?per_page=100", &resp)
	assert.Equal(t, []ds.ID{newer.ID, older.ID}, onlyPosts(resp.Data, ours...))
	assert.GreaterOrEqual(t, resp.Count, 2)
	for _, e := range resp.Data {
		assert.False(t, e.Published.After(time.Now()), "lists only published posts")
	}

	GET(t, "posts/?kind=changelog&per_page=100", &resp)
	assert.Equal(t, []ds.ID{older.ID}, onlyPosts(resp.Data, ours...))
	for _, e := range resp.Data {
		assert.Equal(t, ds.PostChangelog, e.Kind)
	}

	GET(t, "posts/?per_page=1", &resp)
	require.Len(t, resp.Data, 1)
	assert.GreaterOrEqual(t, resp.Count, 2)

	Request(t, RequestArgs{
		method:       http.MethodGet,
		path:         "posts/?kind=patch",
		assertStatus: http.StatusUnprocessableEntity,
	})

	// A scheduled entry is not found yet.
	Request(t, RequestArgs{
		method:       http.MethodGet,
		path:         pf("posts/%s/", scheduled.ID),
		assertStatus: http.StatusNotFound,
	})
}

func TestPostsScheduledAdminOnly(t *testing.T) {
	asPostsAdmin(t)
	scheduled := createPost(t, map[string]any{
		"kind": "announcement", "title": "Later", "body": "b",
		"published": time.Now().Add(time.Hour),
	})

	// The admin sees the scheduled entry when asking for it.
	var resp response.FilterPosts
	GET(t, "posts/?scheduled=true&per_page=100", &resp)
	assert.Equal(t, []ds.ID{scheduled.ID}, onlyPosts(resp.Data, scheduled.ID))
	var got ds.Post
	GET(t, pf("posts/%s/?scheduled=true", scheduled.ID), &got)
	assert.Equal(t, scheduled.ID, got.ID)

	// Not even the admin sees it without asking.
	GET(t, "posts/?per_page=100", &resp)
	assert.Empty(t, onlyPosts(resp.Data, scheduled.ID))

	for _, path := range []string{"posts/?scheduled=true", pf("posts/%s/?scheduled=true", scheduled.ID)} {
		app.Config().Admins = []string{}
		Request(t, RequestArgs{method: http.MethodGet, path: path, assertStatus: http.StatusUnauthorized})

		withoutCookieAuth(t)
		Request(t, RequestArgs{method: http.MethodGet, path: path, assertStatus: http.StatusUnauthorized})
	}
}

// updatePost patches the post, expecting status.
func updatePost(t *testing.T, id ds.ID, body any, status int, resp any) {
	t.Helper()

	Request(t, RequestArgs{
		method:       http.MethodPatch,
		path:         pf("posts/%s/", id),
		body:         body,
		bindResponse: resp,
		assertStatus: status,
	})
}

func TestUpdatePost(t *testing.T) {
	asPostsAdmin(t)
	e := createPost(t, map[string]any{
		"kind": "changelog", "title": "Title", "body": "Body", "version": "0.6.0",
	})

	// Only what is sent changes.
	var got ds.Post
	updatePost(t, e.ID, map[string]any{"title": " New title ", "highlight": true}, http.StatusOK, &got)
	assert.Equal(t, "New title", got.Title)
	assert.True(t, got.Highlight)
	assert.Equal(t, "Body", got.Body)
	assert.Equal(t, "<p>Body</p>", got.BodyHTML)
	assert.Equal(t, "0.6.0", got.Version)
	assert.Equal(t, ds.PostChangelog, got.Kind)
	assert.True(t, e.CreatedAt.Equal(got.CreatedAt))
	assert.False(t, got.UpdatedAt.Before(e.UpdatedAt))

	// An empty version clears it; moving it ahead schedules it.
	later := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	got = ds.Post{}
	updatePost(t, e.ID, map[string]any{"kind": "announcement", "version": "", "published": later}, http.StatusOK, &got)
	assert.Equal(t, ds.PostAnnouncement, got.Kind)
	assert.Empty(t, got.Version)
	assert.True(t, later.Equal(got.Published))
	test.AssertInDB(t, tt.DB, "posts", test.Data{
		"id":        e.ID,
		"kind":      "announcement",
		"title":     "New title",
		"version":   nil,
		"highlight": true,
	})

	// A new body renders again.
	updatePost(t, e.ID, map[string]any{"body": "# Big\n\n- one"}, http.StatusOK, &got)
	assert.Equal(t, "<h1>Big</h1>\n<ul><li>one</li></ul>", got.BodyHTML)
	test.AssertInDB(t, tt.DB, "posts", test.Data{"id": e.ID, "body_html": got.BodyHTML})

	updatePost(t, e.ID, map[string]any{"body": "`code`"}, http.StatusUnprocessableEntity, nil)
	updatePost(t, e.ID, map[string]any{"title": ""}, http.StatusUnprocessableEntity, nil)
	updatePost(t, e.ID, map[string]any{"kind": "patch"}, http.StatusUnprocessableEntity, nil)
	test.AssertInDB(t, tt.DB, "posts", test.Data{"id": e.ID, "title": "New title"})

	updatePost(t, ds.NewID(), map[string]any{"title": "x"}, http.StatusNotFound, nil)
	updatePost(t, e.ID, map[string]any{}, http.StatusOK, &got)
}

func TestPreviewPostBody(t *testing.T) {
	asPostsAdmin(t)

	var resp response.PreviewPostBody
	POST(t, "posts/preview/", map[string]any{
		"body": "## Hi\n\n<span style=\"color:#E5A50A\">gold</span> [site](https://gopl.dev)\n\n---",
	}, &resp)
	assert.Equal(t,
		"<h2>Hi</h2>\n<p><span style=\"color:#e5a50a\">gold</span> <a href=\"https://gopl.dev\">site</a></p>\n<hr/>",
		resp.HTML)

	var errResp struct {
		InputErrors map[string]string `json:"input_errors"`
	}
	POST(t, "posts/preview/", map[string]any{"body": "> quote"}, &errResp, http.StatusUnprocessableEntity)
	assert.Contains(t, errResp.InputErrors["body"], "quotes")

	app.Config().Admins = []string{}
	POST(t, "posts/preview/", map[string]any{"body": "a"}, nil, http.StatusUnauthorized)
}

func TestDeletePost(t *testing.T) {
	asPostsAdmin(t)
	e := createPost(t, map[string]any{"kind": "announcement", "title": "Bye", "body": "b"})

	DELETE(t, pf("posts/%s/", e.ID), nil)
	test.AssertNotInDB(t, tt.DB, "posts", test.Data{"id": e.ID})

	Request(t, RequestArgs{
		method:       http.MethodDelete,
		path:         pf("posts/%s/", e.ID),
		assertStatus: http.StatusNotFound,
	})
	Request(t, RequestArgs{
		method:       http.MethodGet,
		path:         pf("posts/%s/", e.ID),
		assertStatus: http.StatusNotFound,
	})
}

func TestPostWriteAdminOnly(t *testing.T) {
	asPostsAdmin(t)
	e := createPost(t, map[string]any{"kind": "announcement", "title": "Hi", "body": "b"})

	check := func(t *testing.T) {
		t.Helper()

		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         "posts/",
			body:         map[string]any{"kind": "announcement", "title": "Hi", "body": "b"},
			assertStatus: http.StatusUnauthorized,
		})
		updatePost(t, e.ID, map[string]any{"title": "Hacked"}, http.StatusUnauthorized, nil)
		Request(t, RequestArgs{
			method:       http.MethodDelete,
			path:         pf("posts/%s/", e.ID),
			assertStatus: http.StatusUnauthorized,
		})
	}

	app.Config().Admins = []string{}
	check(t)

	withoutCookieAuth(t)
	check(t)

	test.AssertInDB(t, tt.DB, "posts", test.Data{"id": e.ID, "title": "Hi"})
}

// updatesPage renders the public Updates page at path.
func updatesPage(t *testing.T, path string) string {
	t.Helper()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, http.StatusOK, rec.Code)

	return rec.Body.String()
}

func TestUpdatesView(t *testing.T) {
	asPostsAdmin(t)

	now := time.Now().UTC()
	post := createPost(t, map[string]any{
		"kind": "changelog", "title": "Updates page check", "body": "Has **bold** text", "version": "0.9.9",
		"highlight": true, "published": now.Add(-time.Second),
	})
	createPost(t, map[string]any{
		"kind": "announcement", "title": "Not out yet", "body": "b",
		"published": now.Add(time.Hour),
	})

	withoutCookieAuth(t)
	html := updatesPage(t, "/updates/")
	assert.Contains(t, html, `id="post-`+post.ID.String()+`"`)
	assert.Contains(t, html, "Updates page check")
	assert.Contains(t, html, "Changelog 0.9.9")
	assert.Contains(t, html, "<strong>bold</strong>", "the body is shown as HTML")
	assert.NotContains(t, html, "Not out yet", "a scheduled post waits")
	assert.Contains(t, html, `href: "/updates/"`, "the top menu links the page")

	// Past the last page there is nothing, and a way back.
	html = updatesPage(t, "/updates/?page=100000")
	assert.Contains(t, html, "Nothing here yet.")
	assert.Contains(t, html, "Back to the latest updates")
}
