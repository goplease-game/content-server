package response

import "github.com/goplease-game/content-server/app/ds"

// PreviewPostBody is the HTML a post's body renders to.
type PreviewPostBody struct {
	HTML string `json:"html"`
}

// FilterPosts is a page of posts and how many entries match in all.
type FilterPosts struct {
	Data  []ds.Post `json:"data"`
	Count int       `json:"count"`
}
