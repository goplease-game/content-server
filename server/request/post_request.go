package request

import (
	"time"

	"github.com/goplease-game/content-server/app/ds"
)

// FilterPosts is the query of the post list.
type FilterPosts struct {
	Page    int `json:"page" url:"page,omitempty"`
	PerPage int `json:"per_page" url:"per_page,omitempty"`
	// Kind keeps only entries of the kind; empty keeps all.
	Kind ds.PostKind `json:"kind" url:"kind,omitempty" enums:"announcement,changelog"`
	// Scheduled lists entries not published yet too; admins only.
	Scheduled bool `json:"scheduled" url:"scheduled,omitempty"`
}

// GetPost is the query of a post.
type GetPost struct {
	// Scheduled finds the entry even if it is not published yet; admins
	// only.
	Scheduled bool `json:"scheduled" url:"scheduled,omitempty"`
}

// PreviewPostBody is a post's body to render.
type PreviewPostBody struct {
	// Body is Markdown.
	Body string `json:"body"`
}

// CreatePost is a post an admin writes.
type CreatePost struct {
	Kind  ds.PostKind `json:"kind" enums:"announcement,changelog"`
	Title string      `json:"title"`
	// Body is Markdown: paragraphs, headings (#, ##, ###), lists, rules
	// (---), **bold**, [links](https://…) and colour as
	// <span style="color:#rrggbb">…</span>.
	Body string `json:"body"`
	// Version is the game version a changelog is for, such as "0.6.0".
	Version   string `json:"version,omitempty"`
	Highlight bool   `json:"highlight,omitempty"`
	// Published is when players get to see the entry; now if not set.
	Published *time.Time `json:"published,omitempty"`
}

// UpdatePost is what an admin changes in a post: only the fields
// sent change. An empty version clears it.
type UpdatePost struct {
	Kind      *ds.PostKind `json:"kind,omitempty" enums:"announcement,changelog"`
	Title     *string      `json:"title,omitempty"`
	Body      *string      `json:"body,omitempty"`
	Version   *string      `json:"version,omitempty"`
	Highlight *bool        `json:"highlight,omitempty"`
	Published *time.Time   `json:"published,omitempty"`
}

// UpdatesView is the query of the public Updates page.
type UpdatesView struct {
	Page int `url:"page,omitempty"`
}
