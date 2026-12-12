package api_test

import (
	"testing"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/diff"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
	"github.com/goplease-game/content-server/test"
	"github.com/goplease-game/content-server/test/factory"
	"github.com/goplease-game/content-server/test/factory/random"
	"github.com/stretchr/testify/assert"
)

func TestGetChangeRequestDiff(t *testing.T) {
	_ = loginAsAdmin(t)

	_, err := factory.Ten(tt.Factory.CreateEntityChangeRequest, ds.EntityChangeRequest{
		Status: ds.EntityChangePending,
	})
	test.CheckErr(t, err)

	var resp response.FilterChangeRequests
	GET(t, "change-requests/?status=pending", &resp)

	assert.NotEmpty(t, resp.Data)
	assert.Equal(t, ds.EntityChangePending, resp.Data[0].Status)
}

func TestFilterChangeRequest(t *testing.T) {
	user := create[ds.User](t)
	page := create[ds.Page](t)

	summaryPatch := random.Patch(page.Summary)
	cr := create(t, ds.EntityChangeRequest{
		EntityID: page.ID,
		UserID:   user.ID,
		Status:   ds.EntityChangePending,
		Diff: map[string]any{
			"summary": summaryPatch,
		},
	})

	var resp response.ChangeRequestDiff
	GET(t, pf("change-requests/%s/diff/", cr.ID), &resp)

	diffedSummary, err := diff.ComputeFromPatch(page.Summary, summaryPatch)
	test.CheckErr(t, err)

	assert.Len(t, resp.Diff, 1)
	assert.Equal(t, "summary", resp.Diff[0].Key)
	assert.Equal(t, diffedSummary.HTML(), resp.Diff[0].Diff)
}

func TestRejectChangeRequest(t *testing.T) {
	admin := loginAsAdmin(t)

	user := create[ds.User](t)
	page := create[ds.Page](t)
	cr := create(t, ds.EntityChangeRequest{
		EntityID: page.ID,
		UserID:   user.ID,
		Status:   ds.EntityChangePending,
		Diff: map[string]any{
			"title": random.String(),
		},
	})

	req := request.RejectChangeRequest{
		Note: random.String(),
	}
	var resp response.Status
	UPDATE(t, pf("change-requests/%s/reject/", cr.ID), req, &resp)

	// change request status should be changed
	test.AssertInDB(t, tt.DB, "entity_change_requests", test.Data{
		"id":          cr.ID,
		"status":      ds.EntityChangeRejected,
		"reviewer_id": admin.ID,
		"reviewed_at": test.NotNull,
		"review_note": req.Note,
		"updated_at":  test.NotNull,
	})

	// email should be sent
	emailVars := test.LoadEmailVars(t, user.Email)
	assert.Len(t, emailVars, 4)
	assert.Equal(t, user.Username, emailVars["username"])
	assert.Equal(t, page.Title, emailVars["entity_title"])
	assert.Equal(t, app.ServerURL(page.ViewURL()), emailVars["view_url"])
	assert.Equal(t, req.Note, emailVars["note"])
}

func TestApplyChangeRequestToPage(t *testing.T) {
	admin := loginAsAdmin(t)

	user := create[ds.User](t)

	contentMD := random.String()
	contentHTML, err := app.MarkdownToHTML(contentMD)
	test.CheckErr(t, err)

	page := create(t, ds.Page{
		ContentRaw: contentMD,
		Content:    contentHTML,
	})

	// change request values
	titlePatch := random.Patch(page.Title)
	publicIDPatch := random.Patch(page.PublicID)
	contentPatch := random.Patch(page.ContentRaw)

	cr := create(t, ds.EntityChangeRequest{
		EntityID: page.ID,
		UserID:   user.ID,
		Status:   ds.EntityChangePending,
		Diff: map[string]any{
			"public_id": publicIDPatch,
			"title":     titlePatch,
			"content":   contentPatch,
		},
	})

	var resp response.Status
	UPDATE(t, pf("change-requests/%s/apply/", cr.ID), struct{}{}, &resp)

	patchedContent, err := app.ApplyPatch(page.ContentRaw, contentPatch)
	test.CheckErr(t, err)
	newContentHTML, err := app.MarkdownToHTML(patchedContent)
	test.CheckErr(t, err)

	patchedTitle, err := app.ApplyPatch(page.Title, titlePatch)
	test.CheckErr(t, err)
	patchedPublicID, err := app.ApplyPatch(page.PublicID, publicIDPatch)
	test.CheckErr(t, err)

	// entity should be updated
	test.AssertInDB(t, tt.DB, "entities", test.Data{
		"id":         page.ID,
		"title":      patchedTitle,
		"public_id":  patchedPublicID,
		"updated_at": test.NotNull,
	})

	// page should be updated
	test.AssertInDB(t, tt.DB, "pages", test.Data{
		"id":          page.ID,
		"content_raw": patchedContent,
		"content":     newContentHTML,
	})

	// change request status should be changed
	test.AssertInDB(t, tt.DB, "entity_change_requests", test.Data{
		"id":          cr.ID,
		"status":      ds.EntityChangeCommitted,
		"reviewer_id": admin.ID,
		"reviewed_at": test.NotNull,
		"updated_at":  test.NotNull,
	})

	// log should be added
	test.AssertInDB(t, tt.DB, "event_logs", test.Data{
		"user_id":   user.ID,
		"type":      ds.EventLogEntityUpdated,
		"entity_id": page.ID,
		"is_public": true,
	})

	// email should be sent
	emailVars := test.LoadEmailVars(t, user.Email)
	assert.Len(t, emailVars, 3)
	assert.Equal(t, user.Username, emailVars["username"])
	assert.Equal(t, page.Title, emailVars["entity_title"])
	assert.Equal(t, app.ServerURL(patchedPublicID), emailVars["view_url"])
}
