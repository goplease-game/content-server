package response

import "github.com/goplease-game/content-server/app/ds"

// UserParties is the list of the user's parties.
type UserParties struct {
	Parties []ds.Party `json:"parties"`
	// Limit is how many parties the user can have.
	Limit int `json:"limit"`
}

// Abilities is the catalog of abilities a unit can take.
type Abilities struct {
	Abilities []ds.Ability `json:"abilities"`
}
