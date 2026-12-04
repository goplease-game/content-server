package ds

import (
	"time"

	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/party"
)

// MaxUserParties is the number of parties a user can own.
// The built-in default party does not count.
const MaxUserParties = 3

// Ability is a row of the ability catalog, mirrored from the game server.
type Ability struct {
	ID          ability.ID        `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Kind        ability.Kind      `json:"kind"`
	AttackReq   ability.AttackReq `json:"attack_req"`
	Enabled     bool              `json:"-"`
	SortOrder   int               `json:"-"`
	UpdatedAt   time.Time         `json:"-"`
}

// Party is a stored party: a user's own or the built-in default one.
type Party struct {
	ID ID `json:"id"`
	// OwnerID is nil for the default party.
	OwnerID ID     `json:"-"`
	Name    string `json:"name"`
	// Description is a short text about the party, up to
	// party.MaxDescriptionLen characters; may be empty.
	Description string     `json:"description"`
	IsDefault   bool       `json:"is_default"`
	Valid       bool       `json:"valid"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`

	// Units is filled only by queries that load them.
	Units []PartyUnit `json:"units" db:"-"`
	// Problems lists why the party is not ready for battle.
	// Filled by the service, empty when Valid.
	Problems []party.Problem `json:"problems" db:"-"`
}

// PartyUnit is a stored unit of a party.
type PartyUnit struct {
	party.Unit

	ID      ID `json:"id"`
	PartyID ID `json:"-"`
}

// Snapshot returns the party in the form the game server and the party
// rules work with.
func (p *Party) Snapshot() party.Party {
	s := party.Party{Units: make([]party.Unit, len(p.Units))}
	for i, u := range p.Units {
		s.Units[i] = u.Unit
	}

	return s
}

// Refresh recomputes Valid and Problems from the units.
func (p *Party) Refresh() {
	s := p.Snapshot()
	p.Problems = s.Problems()
	p.Valid = len(p.Problems) == 0

	if p.Problems == nil {
		p.Problems = []party.Problem{}
	}
	if p.Units == nil {
		p.Units = []PartyUnit{}
	}
}

// UnitAbility is a row of unit_abilities.
type UnitAbility struct {
	UnitID    ID         `db:"unit_id"`
	Slot      party.Slot `db:"slot"`
	AbilityID ability.ID `db:"ability_id"`
}
