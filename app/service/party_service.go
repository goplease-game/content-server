package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/repo"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/party"
)

var (
	// ErrPartyNotFound is returned for a party that does not exist or
	// belongs to someone else.
	ErrPartyNotFound = app.ErrNotFound("party not found")

	// ErrPartyLimit is returned when the user already owns MaxUserParties parties.
	ErrPartyLimit = app.ErrConflict(fmt.Sprintf("you can have at most %d parties", ds.MaxUserParties))

	// ErrPartyNotReady is returned when an invalid party is taken into battle.
	ErrPartyNotReady = app.ErrUnprocessable("party is not ready for battle")
)

// SyncAbilities mirrors the game server's abilities into the database:
// new ones are added, changed ones updated, and the ones that left the game
// are disabled. Then every stored party is rechecked, since such a change
// can break a party that was valid. It runs on every server start, after
// migrations.
func (s *Service) SyncAbilities(ctx context.Context) error {
	ctx, span := s.tracer.Start(ctx, "SyncAbilities")
	defer span.End()

	all := ability.All()
	rows := make([]ds.Ability, len(all))
	for i, a := range all {
		rows[i] = ds.Ability{
			ID:          a.ID,
			Name:        a.Name,
			Description: a.Description,
			Kind:        a.Kind(),
			AttackReq:   a.Requirement(),
			SortOrder:   i,
		}
	}

	return s.db.WithTx(ctx, func(ctx context.Context) error {
		err := s.db.UpsertAbilities(ctx, rows)
		if err != nil {
			return err
		}

		return s.revalidateParties(ctx)
	})
}

// SyncDefaultParty writes the game server's default party into the
// database, replacing its units when they differ. Run it after
// SyncAbilities: the units reference stored abilities.
func (s *Service) SyncDefaultParty(ctx context.Context) error {
	ctx, span := s.tracer.Start(ctx, "SyncDefaultParty")
	defer span.End()

	return s.db.WithTx(ctx, s.syncDefaultParty)
}

func (s *Service) syncDefaultParty(ctx context.Context) error {
	p, err := s.db.GetDefaultParty(ctx)
	if errors.Is(err, repo.ErrPartyNotFound) {
		p = &ds.Party{
			ID:        ds.NewID(),
			Name:        party.DefaultName,
			Description: party.DefaultDescription,
			IsDefault:   true,
			CreatedAt:   time.Now(),
		}
		err = s.db.CreateParty(ctx, p)
	}
	if err != nil {
		return err
	}

	if p.Name != party.DefaultName || p.Description != party.DefaultDescription {
		p.Name, p.Description = party.DefaultName, party.DefaultDescription
		err = s.db.UpdateParty(ctx, p)
		if err != nil {
			return err
		}
	}

	want := party.Default()
	if !partiesEqual(p.Snapshot(), want) {
		err = s.replaceUnits(ctx, p.ID, want)
		if err != nil {
			return err
		}
	}

	if p.Valid == want.Valid() {
		return nil
	}

	return s.db.SetPartyValid(ctx, p.ID, want.Valid())
}

// replaceUnits clears every slot of the party and stores the given units.
func (s *Service) replaceUnits(ctx context.Context, partyID ds.ID, want party.Party) error {
	for slot := 1; slot <= party.Size; slot++ {
		err := s.db.DeleteUnit(ctx, partyID, slot)
		if err != nil {
			return err
		}
	}

	for _, u := range want.Units {
		err := s.db.SaveUnit(ctx, &ds.PartyUnit{ID: ds.NewID(), PartyID: partyID, Unit: u})
		if err != nil {
			return err
		}
	}

	return nil
}

func partiesEqual(a, b party.Party) bool {
	if len(a.Units) != len(b.Units) {
		return false
	}

	for i := range a.Units {
		ua, ub := a.Units[i], b.Units[i]
		if !maps.Equal(ua.Abilities, ub.Abilities) {
			return false
		}
		ua.Abilities, ub.Abilities = nil, nil
		if !reflect.DeepEqual(ua, ub) {
			return false
		}
	}

	return true
}

// revalidateParties recomputes the validity of every stored party, since
// a catalog change can break parties that were valid.
func (s *Service) revalidateParties(ctx context.Context) error {
	ids, err := s.db.ListAllPartyIDs(ctx)
	if err != nil {
		return err
	}

	for _, id := range ids {
		p, err := s.db.GetPartyByID(ctx, id, false)
		if err != nil {
			return err
		}

		stored := p.Valid
		p.Refresh()
		if p.Valid == stored {
			continue
		}

		err = s.db.SetPartyValid(ctx, p.ID, p.Valid)
		if err != nil {
			return err
		}
	}

	return nil
}

// ListAbilities returns the abilities a unit can take, in catalog order.
func (s *Service) ListAbilities(ctx context.Context) ([]ds.Ability, error) {
	ctx, span := s.tracer.Start(ctx, "ListAbilities")
	defer span.End()

	return s.db.ListAbilities(ctx)
}

// GetDefaultParty returns the built-in party.
func (s *Service) GetDefaultParty(ctx context.Context) (*ds.Party, error) {
	ctx, span := s.tracer.Start(ctx, "GetDefaultParty")
	defer span.End()

	p, err := s.db.GetDefaultParty(ctx)
	if errors.Is(err, repo.ErrPartyNotFound) {
		return nil, ErrPartyNotFound
	}
	if err != nil {
		return nil, err
	}

	p.Refresh()

	return p, nil
}

// ListUserParties returns the user's parties, oldest first.
func (s *Service) ListUserParties(ctx context.Context, userID ds.ID) ([]ds.Party, error) {
	ctx, span := s.tracer.Start(ctx, "ListUserParties")
	defer span.End()

	parties, err := s.db.ListUserParties(ctx, userID)
	if err != nil {
		return nil, err
	}

	for i := range parties {
		parties[i].Refresh()
	}

	return parties, nil
}

// CreateParty creates an empty party for the user, named "Party N" with
// the lowest free N.
func (s *Service) CreateParty(ctx context.Context, userID ds.ID) (p *ds.Party, err error) {
	ctx, span := s.tracer.Start(ctx, "CreateParty")
	defer span.End()

	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		err := s.db.LockUserParties(ctx, userID)
		if err != nil {
			return err
		}

		parties, err := s.db.ListUserParties(ctx, userID)
		if err != nil {
			return err
		}
		if len(parties) >= ds.MaxUserParties {
			return ErrPartyLimit
		}

		p = &ds.Party{
			ID:        ds.NewID(),
			OwnerID:   userID,
			Name:      freePartyName(parties),
			CreatedAt: time.Now(),
		}
		p.Refresh()

		return s.db.CreateParty(ctx, p)
	})
	if err != nil {
		return nil, err
	}

	return p, nil
}

func freePartyName(parties []ds.Party) string {
	for n := 1; ; n++ {
		name := fmt.Sprintf("Party %d", n)
		if !slices.ContainsFunc(parties, func(p ds.Party) bool { return p.Name == name }) {
			return name
		}
	}
}

// GetUserParty returns the user's party.
func (s *Service) GetUserParty(ctx context.Context, userID, partyID ds.ID) (*ds.Party, error) {
	ctx, span := s.tracer.Start(ctx, "GetUserParty")
	defer span.End()

	p, err := s.userParty(ctx, userID, partyID, false)
	if err != nil {
		return nil, err
	}

	p.Refresh()

	return p, nil
}

// userParty loads the party and checks that the user owns it.
func (s *Service) userParty(ctx context.Context, userID, partyID ds.ID, lock bool) (*ds.Party, error) {
	p, err := s.db.GetPartyByID(ctx, partyID, lock)
	if errors.Is(err, repo.ErrPartyNotFound) {
		return nil, ErrPartyNotFound
	}
	if err != nil {
		return nil, err
	}

	// Someone else's party, the default one included, looks like a missing one.
	if p.OwnerID != userID {
		return nil, ErrPartyNotFound
	}

	return p, nil
}

// PartyChanges are the fields of a party its owner can change. A nil
// field keeps its value.
type PartyChanges struct {
	Name        *string
	Description *string
}

// UpdateParty changes the name or description of the user's party.
func (s *Service) UpdateParty(ctx context.Context, userID, partyID ds.ID, ch PartyChanges) (p *ds.Party, err error) {
	ctx, span := s.tracer.Start(ctx, "UpdateParty")
	defer span.End()

	var name, description string
	if ch.Name != nil {
		name = strings.TrimSpace(*ch.Name)
		switch n := utf8.RuneCountInString(name); {
		case n == 0:
			return nil, app.NewInputError("name", "is required")
		case n > party.MaxNameLen:
			return nil, app.NewInputError("name", "must be at most %s characters", strconv.Itoa(party.MaxNameLen))
		}
	}
	if ch.Description != nil {
		description = strings.TrimSpace(*ch.Description)
		if utf8.RuneCountInString(description) > party.MaxDescriptionLen {
			return nil, app.NewInputError("description", "must be at most %s characters",
				strconv.Itoa(party.MaxDescriptionLen))
		}
	}

	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		p, err = s.userParty(ctx, userID, partyID, true)
		if err != nil {
			return err
		}

		if ch.Name != nil {
			p.Name = name
		}
		if ch.Description != nil {
			p.Description = description
		}
		p.Refresh()

		return s.db.UpdateParty(ctx, p)
	})
	if err != nil {
		return nil, err
	}

	return p, nil
}

// DeleteParty removes the user's party.
func (s *Service) DeleteParty(ctx context.Context, userID, partyID ds.ID) error {
	ctx, span := s.tracer.Start(ctx, "DeleteParty")
	defer span.End()

	return s.db.WithTx(ctx, func(ctx context.Context) error {
		p, err := s.userParty(ctx, userID, partyID, true)
		if err != nil {
			return err
		}

		return s.db.DeleteParty(ctx, p.ID)
	})
}

// SaveUnit puts the unit into its slot of the user's party, replacing the
// unit that was there. It refuses a unit whose own data breaks the party
// rules or that takes an ability another unit of the party holds; empty
// ability slots are allowed and only keep the party from battle.
func (s *Service) SaveUnit(ctx context.Context, userID, partyID ds.ID, u party.Unit) (p *ds.Party, err error) {
	ctx, span := s.tracer.Start(ctx, "SaveUnit")
	defer span.End()

	u.Sanitize()

	ie := app.NewInputError()
	for _, pr := range party.CheckUnit(&u) {
		addProblem(ie, pr)
	}
	if ie.Has() {
		return nil, ie
	}

	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		p, err = s.userParty(ctx, userID, partyID, true)
		if err != nil {
			return err
		}

		snapshot := p.Snapshot()
		for _, slot := range party.Slots {
			id, ok := u.Abilities[slot]
			if !ok {
				continue
			}
			if other := snapshot.AbilityTakenBy(id, u.Slot); other != 0 {
				ie.Add("abilities."+string(slot), "ability %q is already taken by unit %d", string(id), other)
			}
		}
		if ie.Has() {
			return ie
		}

		err = s.db.SaveUnit(ctx, &ds.PartyUnit{ID: ds.NewID(), PartyID: p.ID, Unit: u})
		if err != nil {
			return err
		}

		return s.refreshStoredParty(ctx, p)
	})
	if err != nil {
		return nil, err
	}

	return p, nil
}

// ClearUnit empties a slot of the user's party.
func (s *Service) ClearUnit(ctx context.Context, userID, partyID ds.ID, slot int) (p *ds.Party, err error) {
	ctx, span := s.tracer.Start(ctx, "ClearUnit")
	defer span.End()

	if slot < 1 || slot > party.Size {
		return nil, app.NewInputError("slot", "must be from 1 to %s", strconv.Itoa(party.Size))
	}

	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		p, err = s.userParty(ctx, userID, partyID, true)
		if err != nil {
			return err
		}

		err = s.db.DeleteUnit(ctx, p.ID, slot)
		if err != nil {
			return err
		}

		return s.refreshStoredParty(ctx, p)
	})
	if err != nil {
		return nil, err
	}

	return p, nil
}

// refreshStoredParty reloads the party's units, recomputes its validity
// and stores it, filling p with the result.
func (s *Service) refreshStoredParty(ctx context.Context, p *ds.Party) error {
	fresh, err := s.db.GetPartyByID(ctx, p.ID, false)
	if err != nil {
		return err
	}

	fresh.Refresh()
	err = s.db.UpdateParty(ctx, fresh)
	if err != nil {
		return err
	}

	*p = *fresh

	return nil
}

// PartyForBattle returns the snapshot of the party the user takes into
// battle: the user's own valid party, or the default one when partyID is nil.
func (s *Service) PartyForBattle(ctx context.Context, userID, partyID ds.ID) (*party.Party, error) {
	ctx, span := s.tracer.Start(ctx, "PartyForBattle")
	defer span.End()

	if partyID.IsNil() {
		d := party.Default()
		return &d, nil
	}

	p, err := s.userParty(ctx, userID, partyID, false)
	if err != nil {
		return nil, err
	}

	p.Refresh()
	if !p.Valid {
		return nil, ErrPartyNotReady
	}

	snapshot := p.Snapshot()

	return &snapshot, nil
}

func addProblem(ie app.InputError, p party.Problem) {
	key := p.Field
	if key == "" {
		key = "unit"
	}
	if _, taken := ie[key]; !taken {
		ie.Add(key, p.Message)
	}
}
