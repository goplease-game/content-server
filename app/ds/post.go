package ds

import "time"

// Limits of a post's fields, in characters.
const (
	PostTitleMaxLen   = 200
	PostBodyMaxLen    = 20000
	PostVersionMaxLen = 32
)

// PostKind is what a post is.
type PostKind string

// Post kinds.
const (
	PostAnnouncement PostKind = "announcement"
	PostChangelog    PostKind = "changelog"
)

// Valid reports whether k is a known kind.
func (k PostKind) Valid() bool {
	return k == PostAnnouncement || k == PostChangelog
}

// Post is an announcement or a changelog the game client shows players.
type Post struct {
	ID    ID       `json:"id"`
	Kind  PostKind `json:"kind"`
	Title string   `json:"title"`
	// Body is Markdown, as an admin writes it.
	Body string `json:"body"`
	// BodyHTML is the HTML the body renders to, which the game client
	// draws: only the tags app/postdoc lets through.
	BodyHTML string `json:"body_html"`
	// Version is the game version a changelog is for, such as "0.6.0";
	// empty if none.
	Version string `json:"version,omitempty"`
	// Highlight asks the client to make the entry stand out.
	Highlight bool `json:"highlight"`
	// Published is when players get to see the entry; it may be ahead.
	Published time.Time `json:"published"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PostFilter is used to filter and paginate posts, newest published first.
type PostFilter struct {
	Page    int
	PerPage int
	// Kind keeps only entries of the kind; empty keeps all.
	Kind PostKind
	// WithScheduled keeps entries not published yet too.
	WithScheduled bool
	WithCount     bool
}
