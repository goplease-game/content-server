package response

import "github.com/goplease-game/content-server/app/ds"

// FilterUserFeedback is a page of feedback and how much matches in all.
type FilterUserFeedback struct {
	Data  []ds.UserFeedback `json:"data"`
	Count int                    `json:"count"`
}
