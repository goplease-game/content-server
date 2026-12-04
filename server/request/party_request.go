package request

import (
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/party"
)

// UpdateParty is the body of a party update. A field left out keeps its
// value.
type UpdateParty struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}

// SaveUnit is the unit put into a party slot. The slot comes from the path.
type SaveUnit struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Portrait    string            `json:"portrait"`
	AttackType  party.AttackType  `json:"attack_type" enums:"melee,ranged"`
	AttackStyle party.AttackStyle `json:"attack_style" enums:"physical,magic"`
	HP          int               `json:"hp"`
	ATK         int               `json:"atk"`
	MP          int               `json:"mp"`
	// Abilities maps a slot (active_1, active_2, active_3, passive) to an
	// ability ID. Leave a slot out to keep it empty.
	Abilities map[party.Slot]ability.ID `json:"abilities"`
}

// ToUnit converts the request into a unit for the given slot.
func (r *SaveUnit) ToUnit(slot int) party.Unit {
	return party.Unit{
		Slot:        slot,
		Name:        r.Name,
		Description: r.Description,
		Portrait:    r.Portrait,
		AttackType:  r.AttackType,
		AttackStyle: r.AttackStyle,
		HP:          r.HP,
		ATK:         r.ATK,
		MP:          r.MP,
		Abilities:   r.Abilities,
	}
}

// CreateGameTicket is the optional body of a game ticket request.
type CreateGameTicket struct {
	// PartyID is the user's party to play. Empty means the default party.
	PartyID ds.ID `json:"party_id,omitzero"`
}
