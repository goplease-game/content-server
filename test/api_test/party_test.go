package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/server/handler"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
	"github.com/goplease-game/content-server/test"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/party"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loginAsNewUser signs in a fresh user for the test and restores the
// shared user afterwards.
func loginAsNewUser(t *testing.T) {
	t.Helper()

	prevUser, prevToken := authUser, authToken
	t.Cleanup(func() { authUser, authToken = prevUser, prevToken })

	u := create(t, ds.User{EmailConfirmed: true})
	loginAs(t, u)
}

func createParty(t *testing.T) ds.Party {
	t.Helper()

	var p ds.Party
	CREATE(t, "parties/", nil, &p)

	return p
}

// unitRequest turns a default party unit into a save request.
func unitRequest(u party.Unit) request.SaveUnit {
	return request.SaveUnit{
		Name:        u.Name,
		Description: u.Description,
		Portrait:    u.Portrait,
		AttackType:  u.AttackType,
		AttackStyle: u.AttackStyle,
		HP:          u.HP,
		ATK:         u.ATK,
		MP:          u.MP,
		Abilities:   u.Abilities,
	}
}

func saveUnit(t *testing.T, partyID ds.ID, slot int, req request.SaveUnit, status int, resp any) {
	t.Helper()

	Request(t, RequestArgs{
		method:       http.MethodPut,
		path:         pf("parties/%s/units/%d/", partyID, slot),
		body:         req,
		bindResponse: resp,
		assertStatus: status,
	})
}

// fillParty saves every unit of the default party into p.
func fillParty(t *testing.T, partyID ds.ID) ds.Party {
	t.Helper()

	var p ds.Party
	for _, u := range party.Default().Units {
		saveUnit(t, partyID, u.Slot, unitRequest(u), http.StatusOK, &p)
	}

	return p
}

func TestListAbilities(t *testing.T) {
	var res response.Abilities
	GET(t, "abilities/", &res)

	all := ability.All()
	require.Len(t, res.Abilities, len(all))
	for i, a := range all {
		got := res.Abilities[i]
		assert.Equal(t, a.ID, got.ID)
		assert.Equal(t, a.Kind(), got.Kind)
		assert.Equal(t, a.Requirement(), got.AttackReq)
	}
}

func TestSyncAbilities(t *testing.T) {
	ctx := context.Background()

	t.Run("disables abilities that left the game", func(t *testing.T) {
		_, err := tt.DB.Exec(ctx, `
			INSERT INTO abilities (id, name, description, kind, attack_req)
			VALUES ('retired_spell', 'Retired', '', 'active', 'any')
			ON CONFLICT (id) DO UPDATE SET enabled = TRUE`)
		require.NoError(t, err)

		require.NoError(t, tt.Service.SyncAbilities(ctx))
		test.AssertInDB(t, tt.DB, "abilities", test.Data{"id": "retired_spell", "enabled": false})

		var res response.Abilities
		GET(t, "abilities/", &res)
		for _, a := range res.Abilities {
			assert.NotEqual(t, ability.ID("retired_spell"), a.ID)
		}
	})

	t.Run("marks parties that use them invalid", func(t *testing.T) {
		loginAsNewUser(t)
		p := fillParty(t, createParty(t).ID)
		require.True(t, p.Valid)

		_, err := tt.DB.Exec(ctx, `
			UPDATE unit_abilities SET ability_id = 'retired_spell'
			WHERE ability_id = 'heal' AND unit_id IN (SELECT id FROM party_units WHERE party_id = $1)`, p.ID)
		require.NoError(t, err)

		require.NoError(t, tt.Service.SyncAbilities(ctx))
		test.AssertInDB(t, tt.DB, "parties", test.Data{"id": p.ID, "valid": false})

		var got ds.Party
		GET(t, pf("parties/%s/", p.ID), &got)
		assert.False(t, got.Valid)
		assert.NotEmpty(t, got.Problems)
	})

	t.Run("keeps a single default party", func(t *testing.T) {
		require.NoError(t, tt.Service.SyncDefaultParty(ctx))

		var count int
		require.NoError(t, tt.DB.QueryRow(ctx, `SELECT count(*) FROM parties WHERE is_default`).Scan(&count))
		assert.Equal(t, 1, count)
	})

	t.Run("restores the default party's name and description", func(t *testing.T) {
		_, err := tt.DB.Exec(ctx, `UPDATE parties SET name = 'Default', description = '' WHERE is_default`)
		require.NoError(t, err)

		require.NoError(t, tt.Service.SyncDefaultParty(ctx))

		var name, description string
		require.NoError(t, tt.DB.QueryRow(ctx,
			`SELECT name, description FROM parties WHERE is_default`).Scan(&name, &description))
		assert.Equal(t, party.DefaultName, name)
		assert.Equal(t, party.DefaultDescription, description)
	})
}

func TestDefaultParty(t *testing.T) {
	withoutCookieAuth(t)

	var p ds.Party
	GET(t, "parties/default/", &p)

	assert.True(t, p.IsDefault)
	assert.Equal(t, party.DefaultName, p.Name)
	assert.Equal(t, party.DefaultDescription, p.Description)
	assert.True(t, p.Valid)
	assert.Empty(t, p.Problems)
	require.Len(t, p.Units, party.Size)
	assert.Equal(t, "Bas", p.Units[0].Name)
	assert.Equal(t, ability.ShieldBash, p.Units[0].Abilities[party.Active3])
}

func TestParties(t *testing.T) {
	t.Run("requires authentication", func(t *testing.T) {
		withoutCookieAuth(t)

		Request(t, RequestArgs{method: http.MethodGet, path: "parties/", assertStatus: http.StatusUnauthorized})
		Request(t, RequestArgs{method: http.MethodPost, path: "parties/", assertStatus: http.StatusUnauthorized})
	})

	t.Run("creates empty parties up to the limit", func(t *testing.T) {
		loginAsNewUser(t)

		first := createParty(t)
		assert.Equal(t, "Party 1", first.Name)
		assert.False(t, first.Valid)
		assert.Empty(t, first.Units)
		assert.Len(t, first.Problems, party.Size)

		createParty(t)
		third := createParty(t)
		assert.Equal(t, "Party 3", third.Name)

		Request(t, RequestArgs{method: http.MethodPost, path: "parties/", assertStatus: http.StatusConflict})

		var list response.UserParties
		GET(t, "parties/", &list)
		assert.Equal(t, ds.MaxUserParties, list.Limit)
		require.Len(t, list.Parties, 3)
		assert.Equal(t, first.ID, list.Parties[0].ID)

		DELETE(t, pf("parties/%s/", first.ID), nil)
		test.AssertNotInDB(t, tt.DB, "parties", test.Data{"id": first.ID})

		again := createParty(t)
		assert.Equal(t, "Party 1", again.Name, "takes the lowest free number")
	})

	t.Run("renames and describes", func(t *testing.T) {
		loginAsNewUser(t)
		p := createParty(t)
		update := func(body request.UpdateParty, status int, resp any) {
			t.Helper()
			Request(t, RequestArgs{
				method:       http.MethodPatch,
				path:         pf("parties/%s/", p.ID),
				body:         body,
				bindResponse: resp,
				assertStatus: status,
			})
		}

		var got ds.Party
		update(request.UpdateParty{Name: new("  Night Shift  ")}, http.StatusOK, &got)
		assert.Equal(t, "Night Shift", got.Name)
		assert.Empty(t, got.Description)
		test.AssertInDB(t, tt.DB, "parties", test.Data{"id": p.ID, "name": "Night Shift"})

		update(request.UpdateParty{Description: new("  Up all night.  ")}, http.StatusOK, &got)
		assert.Equal(t, "Night Shift", got.Name, "a field left out keeps its value")
		assert.Equal(t, "Up all night.", got.Description)
		test.AssertInDB(t, tt.DB, "parties", test.Data{"id": p.ID, "description": "Up all night."})

		for _, name := range []string{"", "Seventeen chars!!"} {
			var errResp handler.Error
			update(request.UpdateParty{Name: &name}, http.StatusUnprocessableEntity, &errResp)
			assert.Contains(t, errResp.InputErrors, "name")
		}

		var errResp handler.Error
		update(request.UpdateParty{Description: new(strings.Repeat("a", party.MaxDescriptionLen+1))},
			http.StatusUnprocessableEntity, &errResp)
		assert.Contains(t, errResp.InputErrors, "description")
	})

	t.Run("hides other users' parties", func(t *testing.T) {
		loginAsNewUser(t)
		p := createParty(t)

		loginAsNewUser(t)
		Request(t, RequestArgs{method: http.MethodGet, path: pf("parties/%s/", p.ID), assertStatus: http.StatusNotFound})
		Request(t, RequestArgs{method: http.MethodDelete, path: pf("parties/%s/", p.ID), assertStatus: http.StatusNotFound})
		saveUnit(t, p.ID, 1, unitRequest(party.Default().Units[0]), http.StatusNotFound, nil)

		var def ds.Party
		GET(t, "parties/default/", &def)
		Request(t, RequestArgs{method: http.MethodDelete, path: pf("parties/%s/", def.ID), assertStatus: http.StatusNotFound})
	})
}

func TestPartyUnits(t *testing.T) {
	defaults := party.Default().Units

	t.Run("saves a unit and reports what is missing", func(t *testing.T) {
		loginAsNewUser(t)
		p := createParty(t)

		req := unitRequest(defaults[0])
		delete(req.Abilities, party.Passive)

		var got ds.Party
		saveUnit(t, p.ID, 1, req, http.StatusOK, &got)

		assert.False(t, got.Valid)
		require.Len(t, got.Units, 1)
		assert.Equal(t, "Bas", got.Units[0].Name)
		assert.Contains(t, got.Problems, party.Problem{Slot: 1, Field: "abilities.passive", Message: "is empty"})
		assert.Contains(t, got.Problems, party.Problem{Message: "slot 2 is empty"})
		test.AssertInDB(t, tt.DB, "party_units", test.Data{"party_id": p.ID, "slot": 1, "hp": 20})
	})

	t.Run("becomes valid when complete", func(t *testing.T) {
		loginAsNewUser(t)
		p := fillParty(t, createParty(t).ID)

		assert.True(t, p.Valid)
		assert.Empty(t, p.Problems)
		require.Len(t, p.Units, party.Size)
		test.AssertInDB(t, tt.DB, "parties", test.Data{"id": p.ID, "valid": true})

		var cleared ds.Party
		DELETE(t, pf("parties/%s/units/4/", p.ID), &cleared)
		assert.False(t, cleared.Valid)
		assert.Len(t, cleared.Units, party.Size-1)
		test.AssertInDB(t, tt.DB, "parties", test.Data{"id": p.ID, "valid": false})
	})

	t.Run("replaces the unit in a slot", func(t *testing.T) {
		loginAsNewUser(t)
		p := createParty(t)
		saveUnit(t, p.ID, 1, unitRequest(defaults[0]), http.StatusOK, nil)

		req := unitRequest(defaults[0])
		req.Name = "Bas II"
		req.Abilities = map[party.Slot]ability.ID{party.Active1: ability.Heal}

		var got ds.Party
		saveUnit(t, p.ID, 1, req, http.StatusOK, &got)
		require.Len(t, got.Units, 1)
		assert.Equal(t, "Bas II", got.Units[0].Name)
		assert.Equal(t, map[party.Slot]ability.ID{party.Active1: ability.Heal}, got.Units[0].Abilities)
	})

	t.Run("keeps a ranged unit's attack style", func(t *testing.T) {
		loginAsNewUser(t)
		p := createParty(t)

		var got ds.Party
		saveUnit(t, p.ID, 5, unitRequest(defaults[4]), http.StatusOK, &got)
		assert.Equal(t, party.Magic, got.Units[0].AttackStyle)
		assert.Equal(t, ability.BasicMagicAttack, got.Units[0].BasicAttack())
	})

	t.Run("refuses a unit that breaks the rules", func(t *testing.T) {
		loginAsNewUser(t)
		p := createParty(t)
		saveUnit(t, p.ID, 1, unitRequest(defaults[0]), http.StatusOK, nil)

		cases := []struct {
			name   string
			slot   int
			change func(r *request.SaveUnit)
			key    string
		}{
			{"unbalanced stats", 2, func(r *request.SaveUnit) { r.HP = 25 }, "unit"},
			{"hp off step", 2, func(r *request.SaveUnit) { r.HP = 18 }, "hp"},
			{"long name", 2, func(r *request.SaveUnit) { r.Name = "Seventeen chars!!" }, "name"},
			{"unknown portrait", 2, func(r *request.SaveUnit) { r.Portrait = "nobody" }, "portrait"},
			{"ranged ability on melee", 2, func(r *request.SaveUnit) {
				r.Abilities = map[party.Slot]ability.ID{party.Active1: ability.PiercingShot}
			}, "abilities.active_1"},
			{"active ability as passive", 2, func(r *request.SaveUnit) {
				r.Abilities = map[party.Slot]ability.ID{party.Passive: ability.Heal}
			}, "abilities.passive"},
			{"ability of another unit", 2, func(r *request.SaveUnit) {
				r.Abilities = map[party.Slot]ability.ID{party.Active2: ability.Fortify}
			}, "abilities.active_2"},
			{"unknown ability", 2, func(r *request.SaveUnit) {
				r.Abilities = map[party.Slot]ability.ID{party.Active1: "fireball"}
			}, "abilities.active_1"},
			{"slot out of range", 7, func(*request.SaveUnit) {}, "slot"},
		}

		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				req := unitRequest(defaults[1])
				c.change(&req)

				var errResp handler.Error
				saveUnit(t, p.ID, c.slot, req, http.StatusUnprocessableEntity, &errResp)
				assert.Contains(t, errResp.InputErrors, c.key)
				test.AssertNotInDB(t, tt.DB, "party_units", test.Data{"party_id": p.ID, "slot": c.slot})
			})
		}
	})

	t.Run("lets a unit keep its own abilities when saved again", func(t *testing.T) {
		loginAsNewUser(t)
		p := createParty(t)
		saveUnit(t, p.ID, 1, unitRequest(defaults[0]), http.StatusOK, nil)
		saveUnit(t, p.ID, 1, unitRequest(defaults[0]), http.StatusOK, nil)
	})
}
