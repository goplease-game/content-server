// Package layout defines base data structures and HTML code to render the layouts.
package layout

import (
	"github.com/a-h/templ"
	"github.com/goplease-game/content-server/frontend"
)

// Data represents the data model passed to the base layout template.
type Data struct {
	Title           string
	MetaAuthor      string
	MetaDescription string
	MetaKeywords    string
	Body            templ.Component
	User            *frontend.User
	// Wide lets Body fill the space between the header and the footer,
	// instead of sitting in the narrow centered column.
	Wide bool
}
