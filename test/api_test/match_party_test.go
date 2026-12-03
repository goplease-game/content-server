package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/test/factory/random"
	game "github.com/goplease-game/game-server"
	gsds "github.com/goplease-game/game-server/ds"
	"github.com/goplease-game/game-server/ability"
	"github.com/goplease-game/game-server/ability/status"
	"github.com/goplease-game/game-server/party"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// defaultSnapshot is the default party as a game server snapshots it.
func defaultSnapshot() *party.MatchSnapshot {
	return game.NewMatchSnapshot(game.StartingUnits(gsds.NewID(), party.Default()))
}

func getMatch(t *testing.T, id ds.ID, assertStatus int) ds.GameMatch {
	t.Helper()

	withoutCookieAuth(t)
	var m ds.GameMatch
	Request(t, RequestArgs{
		method:       http.MethodGet,
		path:         "matches/" + id.String() + "/",
		bindResponse: &m,
		assertStatus: assertStatus,
	})

	return m
}

func TestGameMatchKeepsPartySnapshots(t *testing.T) {
	app.Config().GameServerAuthToken = random.String(16)

	t.Run("returns both parties as reported", func(t *testing.T) {
		req := newMatchRequest(t)
		winner, loser := defaultSnapshot(), defaultSnapshot()
		loser.Units[0].Survived = false
		req.Players[0].Party, req.Players[1].Party = winner, loser
		postMatch(t, req, http.StatusOK, nil)

		m := getMatch(t, req.ID, http.StatusOK)

		require.Len(t, m.Results, 2)
		assert.True(t, m.Results[0].Won, "the winner comes first")
		for i, want := range []*party.MatchSnapshot{winner, loser} {
			got := m.Results[i].Party
			require.NotNil(t, got)
			assert.Equal(t, want.Units, got.Units)
			assert.Equal(t, want.Statuses, got.Statuses)
		}

		bas := m.Results[0].Party.Units[0]
		assert.Equal(t, ability.BasicMeleeAttack, bas.Abilities[0].ID)
		assert.NotEmpty(t, bas.Abilities[0].Description, "abilities are kept in full")
		assert.NotEmpty(t, m.Results[0].Party.Statuses[status.Provoked].Description, "statuses are kept in full")
		assert.False(t, m.Results[1].Party.Units[0].Survived)
	})

	t.Run("a match without snapshots has no parties", func(t *testing.T) {
		req := newMatchRequest(t)
		postMatch(t, req, http.StatusOK, nil)

		m := getMatch(t, req.ID, http.StatusOK)
		assert.Nil(t, m.Results[0].Party)
	})

	t.Run("unranked matches are not public", func(t *testing.T) {
		req := newMatchRequest(t)
		req.Ranked = false
		postMatch(t, req, http.StatusOK, nil)

		getMatch(t, req.ID, http.StatusNotFound)
	})

	t.Run("unknown match", func(t *testing.T) {
		getMatch(t, ds.NewID(), http.StatusNotFound)
	})

	t.Run("too many units", func(t *testing.T) {
		req := newMatchRequest(t)
		p := defaultSnapshot()
		p.Units = append(p.Units, p.Units[0])
		req.Players[0].Party = p

		postMatch(t, req, http.StatusUnprocessableEntity, nil)
	})

	t.Run("too large", func(t *testing.T) {
		req := newMatchRequest(t)
		p := defaultSnapshot()
		p.Units[0].Description = strings.Repeat("x", party.MaxSnapshotBytes)
		req.Players[0].Party = p

		postMatch(t, req, http.StatusUnprocessableEntity, nil)
	})
}
