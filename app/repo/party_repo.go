package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/party"
)

// ErrPartyNotFound is returned when the requested party does not exist.
var ErrPartyNotFound = errors.New("party not found")

// UpsertAbilities writes the catalog rows, enabling each of them, and
// disables every stored ability that is not among them.
func (r *Repo) UpsertAbilities(ctx context.Context, abilities []ds.Ability) error {
	_, span := r.tracer.Start(ctx, "UpsertAbilities")
	defer span.End()

	ids := make([]string, len(abilities))
	for i, a := range abilities {
		ids[i] = string(a.ID)

		_, err := r.getDB(ctx).Exec(ctx, `
			INSERT INTO abilities (id, name, description, kind, attack_req, enabled, sort_order, updated_at)
			VALUES ($1, $2, $3, $4, $5, TRUE, $6, now())
			ON CONFLICT (id) DO UPDATE SET
				name = EXCLUDED.name,
				description = EXCLUDED.description,
				kind = EXCLUDED.kind,
				attack_req = EXCLUDED.attack_req,
				enabled = TRUE,
				sort_order = EXCLUDED.sort_order,
				updated_at = now()
			WHERE (abilities.name, abilities.description, abilities.kind, abilities.attack_req,
			       abilities.enabled, abilities.sort_order)
			      IS DISTINCT FROM
			      (EXCLUDED.name, EXCLUDED.description, EXCLUDED.kind, EXCLUDED.attack_req,
			       TRUE, EXCLUDED.sort_order)`,
			a.ID, a.Name, a.Description, a.Kind, a.AttackReq, a.SortOrder,
		)
		if err != nil {
			return fmt.Errorf("upsert ability %s: %w", a.ID, err)
		}
	}

	_, err := r.getDB(ctx).Exec(ctx, `
		UPDATE abilities SET enabled = FALSE, updated_at = now()
		WHERE enabled AND NOT (id = ANY($1))`, ids)
	if err != nil {
		return fmt.Errorf("disable abilities: %w", err)
	}

	return nil
}

// ListAbilities returns the enabled abilities in catalog order.
func (r *Repo) ListAbilities(ctx context.Context) (abilities []ds.Ability, err error) {
	_, span := r.tracer.Start(ctx, "ListAbilities")
	defer span.End()

	err = pgxscan.Select(ctx, r.getDB(ctx), &abilities, `
		SELECT * FROM abilities WHERE enabled ORDER BY sort_order, id`)
	if err != nil {
		return nil, fmt.Errorf("list abilities: %w", err)
	}

	return abilities, nil
}

// CreateParty inserts a party without units.
func (r *Repo) CreateParty(ctx context.Context, p *ds.Party) error {
	_, span := r.tracer.Start(ctx, "CreateParty")
	defer span.End()

	var owner any
	if !p.OwnerID.IsNil() {
		owner = p.OwnerID
	}

	err := r.insert(ctx, "parties", data{
		"id":         p.ID,
		"owner_id":   owner,
		"name":        p.Name,
		"description": p.Description,
		"is_default":  p.IsDefault,
		"valid":      p.Valid,
		"created_at": p.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert party: %w", err)
	}

	return nil
}

// UpdateParty stores the party's name, description and validity.
func (r *Repo) UpdateParty(ctx context.Context, p *ds.Party) error {
	_, span := r.tracer.Start(ctx, "UpdateParty")
	defer span.End()

	now := time.Now()
	err := r.update(ctx, p.ID, "parties", data{
		"name":        p.Name,
		"description": p.Description,
		"valid":      p.Valid,
		"updated_at": now,
	})
	if err != nil {
		return fmt.Errorf("update party: %w", err)
	}
	p.UpdatedAt = &now

	return nil
}

// SetPartyValid stores the party's validity without touching updated_at.
func (r *Repo) SetPartyValid(ctx context.Context, id ds.ID, valid bool) error {
	_, span := r.tracer.Start(ctx, "SetPartyValid")
	defer span.End()

	_, err := r.getDB(ctx).Exec(ctx, `UPDATE parties SET valid = $2 WHERE id = $1`, id, valid)
	if err != nil {
		return fmt.Errorf("set party valid: %w", err)
	}

	return nil
}

// DeleteParty removes the party with its units and their abilities.
func (r *Repo) DeleteParty(ctx context.Context, id ds.ID) error {
	_, span := r.tracer.Start(ctx, "DeleteParty")
	defer span.End()

	return r.hardDelete(ctx, "parties", id)
}

// DeletePartiesByOwner removes every party of the user.
func (r *Repo) DeletePartiesByOwner(ctx context.Context, ownerID ds.ID) error {
	_, span := r.tracer.Start(ctx, "DeletePartiesByOwner")
	defer span.End()

	_, err := r.getDB(ctx).Exec(ctx, `DELETE FROM parties WHERE owner_id = $1`, ownerID)
	if err != nil {
		return fmt.Errorf("delete parties by owner: %w", err)
	}

	return nil
}

// CountUserParties returns how many parties the user owns.
func (r *Repo) CountUserParties(ctx context.Context, ownerID ds.ID) (count int, err error) {
	_, span := r.tracer.Start(ctx, "CountUserParties")
	defer span.End()

	err = r.getDB(ctx).QueryRow(ctx, `SELECT count(*) FROM parties WHERE owner_id = $1`, ownerID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count user parties: %w", err)
	}

	return count, nil
}

// LockUserParties locks the user's row so that concurrent changes to the
// user's set of parties run one after another. Call inside a transaction.
func (r *Repo) LockUserParties(ctx context.Context, ownerID ds.ID) error {
	_, span := r.tracer.Start(ctx, "LockUserParties")
	defer span.End()

	_, err := r.getDB(ctx).Exec(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, ownerID)
	if err != nil {
		return fmt.Errorf("lock user parties: %w", err)
	}

	return nil
}

// GetPartyByID returns the party with its units. With lock set, it also
// locks the party row until the end of the transaction.
func (r *Repo) GetPartyByID(ctx context.Context, id ds.ID, lock bool) (*ds.Party, error) {
	_, span := r.tracer.Start(ctx, "GetPartyByID")
	defer span.End()

	q := `SELECT * FROM parties WHERE id = $1`
	if lock {
		q += ` FOR UPDATE`
	}

	return r.getParty(ctx, q, id)
}

// GetDefaultParty returns the built-in party with its units.
func (r *Repo) GetDefaultParty(ctx context.Context) (*ds.Party, error) {
	_, span := r.tracer.Start(ctx, "GetDefaultParty")
	defer span.End()

	return r.getParty(ctx, `SELECT * FROM parties WHERE is_default`)
}

func (r *Repo) getParty(ctx context.Context, query string, args ...any) (*ds.Party, error) {
	var p ds.Party
	err := pgxscan.Get(ctx, r.getDB(ctx), &p, query, args...)
	if noRows(err) {
		return nil, ErrPartyNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get party: %w", err)
	}

	parties := []ds.Party{p}
	err = r.loadPartyUnits(ctx, parties)
	if err != nil {
		return nil, err
	}

	return &parties[0], nil
}

// ListUserParties returns the user's parties with their units, oldest first.
func (r *Repo) ListUserParties(ctx context.Context, ownerID ds.ID) (parties []ds.Party, err error) {
	_, span := r.tracer.Start(ctx, "ListUserParties")
	defer span.End()

	err = pgxscan.Select(ctx, r.getDB(ctx), &parties, `
		SELECT * FROM parties WHERE owner_id = $1 ORDER BY created_at, id`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list user parties: %w", err)
	}

	err = r.loadPartyUnits(ctx, parties)
	if err != nil {
		return nil, err
	}

	return parties, nil
}

// ListAllPartyIDs returns the IDs of every stored party.
func (r *Repo) ListAllPartyIDs(ctx context.Context) (ids []ds.ID, err error) {
	_, span := r.tracer.Start(ctx, "ListAllPartyIDs")
	defer span.End()

	err = pgxscan.Select(ctx, r.getDB(ctx), &ids, `SELECT id FROM parties ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list party ids: %w", err)
	}

	return ids, nil
}

// loadPartyUnits fills Units of each party, in slot order.
func (r *Repo) loadPartyUnits(ctx context.Context, parties []ds.Party) error {
	if len(parties) == 0 {
		return nil
	}

	partyIDs := make([]ds.ID, len(parties))
	byID := make(map[ds.ID]*ds.Party, len(parties))
	for i := range parties {
		p := &parties[i]
		p.Units = []ds.PartyUnit{}
		partyIDs[i] = p.ID
		byID[p.ID] = p
	}

	var units []ds.PartyUnit
	err := pgxscan.Select(ctx, r.getDB(ctx), &units, `
		SELECT id, party_id, slot, name, description, portrait, attack_type, attack_style, hp, atk, mp
		FROM party_units
		WHERE party_id = ANY($1)
		ORDER BY party_id, slot`, partyIDs)
	if err != nil {
		return fmt.Errorf("load party units: %w", err)
	}

	if len(units) == 0 {
		return nil
	}

	unitIDs := make([]ds.ID, len(units))
	for i, u := range units {
		unitIDs[i] = u.ID
	}

	var rows []ds.UnitAbility
	err = pgxscan.Select(ctx, r.getDB(ctx), &rows, `
		SELECT unit_id, slot, ability_id FROM unit_abilities WHERE unit_id = ANY($1)`, unitIDs)
	if err != nil {
		return fmt.Errorf("load unit abilities: %w", err)
	}

	abilities := make(map[ds.ID]map[party.Slot]ability.ID, len(units))
	for _, row := range rows {
		if abilities[row.UnitID] == nil {
			abilities[row.UnitID] = make(map[party.Slot]ability.ID)
		}
		abilities[row.UnitID][row.Slot] = row.AbilityID
	}

	for _, u := range units {
		u.Abilities = abilities[u.ID]
		if u.Abilities == nil {
			u.Abilities = map[party.Slot]ability.ID{}
		}
		p := byID[u.PartyID]
		p.Units = append(p.Units, u)
	}

	return nil
}

// SaveUnit writes the unit into its party slot, replacing the unit that
// was there along with its abilities.
func (r *Repo) SaveUnit(ctx context.Context, u *ds.PartyUnit) error {
	_, span := r.tracer.Start(ctx, "SaveUnit")
	defer span.End()

	err := r.DeleteUnit(ctx, u.PartyID, u.Slot)
	if err != nil {
		return err
	}

	err = r.insert(ctx, "party_units", data{
		"id":           u.ID,
		"party_id":     u.PartyID,
		"slot":         u.Slot,
		"name":         u.Name,
		"description":  u.Description,
		"portrait":     u.Portrait,
		"attack_type":  u.AttackType,
		"attack_style": u.AttackStyle,
		"hp":           u.HP,
		"atk":          u.ATK,
		"mp":           u.MP,
	})
	if err != nil {
		return fmt.Errorf("insert party unit: %w", err)
	}

	if len(u.Abilities) == 0 {
		return nil
	}

	rows := make([]data, 0, len(u.Abilities))
	for _, s := range party.Slots {
		id, ok := u.Abilities[s]
		if !ok {
			continue
		}
		rows = append(rows, data{"unit_id": u.ID, "slot": s, "ability_id": id})
	}

	err = r.insert(ctx, "unit_abilities", rows...)
	if err != nil {
		return fmt.Errorf("insert unit abilities: %w", err)
	}

	return nil
}

// DeleteUnit empties the party slot.
func (r *Repo) DeleteUnit(ctx context.Context, partyID ds.ID, slot int) error {
	_, span := r.tracer.Start(ctx, "DeleteUnit")
	defer span.End()

	_, err := r.getDB(ctx).Exec(ctx, `DELETE FROM party_units WHERE party_id = $1 AND slot = $2`, partyID, slot)
	if err != nil {
		return fmt.Errorf("delete party unit: %w", err)
	}

	return nil
}
