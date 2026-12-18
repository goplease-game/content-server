package api_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
	"github.com/goplease-game/content-server/test"
	"github.com/goplease-game/content-server/test/factory/random"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newEndlessRequest builds a valid report of a user's endless run.
func newEndlessRequest(t *testing.T) request.CreateGameMatch {
	t.Helper()

	req := newMatchRequest(t)
	req.Mode = ds.GameModeEndless
	req.Ranked = false
	req.Players[0].Won = false
	req.Players[1] = request.MatchPlayer{PlayerType: ds.PlayerTypeBot, PlayerID: ds.NewID(), Name: "Richard", Won: true}

	return req
}

// endlessRun stores a user's endless run with the score, lost as runs are.
func endlessRun(t *testing.T, runner *ds.User, score int, endedAt time.Time) *ds.GameMatch {
	t.Helper()

	return create(t, ds.GameMatch{
		Mode:      ds.GameModeEndless,
		StartedAt: endedAt.Add(-20 * time.Minute),
		EndedAt:   endedAt,
		Results: []ds.MatchResult{
			tt.Factory.NewMatchResult(runner, false, score),
			{PlayerType: ds.PlayerTypeBot, PlayerID: ds.NewID(), Name: "Richard", Won: true},
		},
	})
}

// getEndlessLeaderboard requests the endless period as the given user, or
// as a guest when as is nil.
func getEndlessLeaderboard(t *testing.T, period string, as *ds.User) ds.Leaderboard {
	t.Helper()

	withoutCookieAuth(t)
	args := RequestArgs{
		method:       http.MethodGet,
		path:         "leaderboard/endless/" + period + "/",
		assertStatus: http.StatusOK,
	}
	if as != nil {
		args.authToken = sessionToken(t, as)
	}

	var res ds.Leaderboard
	args.bindResponse = &res
	Request(t, args)

	return res
}

func TestCreateEndlessRun(t *testing.T) {
	app.Config().GameServerAuthToken = random.String(16)

	t.Run("stores the mode", func(t *testing.T) {
		req := newEndlessRequest(t)

		var resp response.CreateGameMatch
		postMatch(t, req, http.StatusOK, &resp)
		assert.True(t, resp.Created)

		test.AssertInDB(t, tt.DB, "game_matches", test.Data{"id": req.ID, "mode": string(ds.GameModeEndless)})
	})

	t.Run("a run is public", func(t *testing.T) {
		req := newEndlessRequest(t)
		req.Players[0].Party = defaultSnapshot()
		postMatch(t, req, http.StatusOK, nil)

		m := getMatch(t, req.ID, http.StatusOK)
		assert.Equal(t, ds.GameModeEndless, m.Mode)
		require.Len(t, m.Results, 2)
		assert.True(t, m.Results[0].Won, "the bot that won comes first")
		assert.NotNil(t, m.Results[1].Party, "the runner's party")
	})

	t.Run("no mode is versus", func(t *testing.T) {
		req := newMatchRequest(t)
		req.Mode = ""
		postMatch(t, req, http.StatusOK, nil)

		test.AssertInDB(t, tt.DB, "game_matches", test.Data{"id": req.ID, "mode": string(ds.GameModeVersus)})
	})

	t.Run("invalid", func(t *testing.T) {
		cases := map[string]func(*request.CreateGameMatch){
			"unknown mode": func(r *request.CreateGameMatch) { r.Mode = "tournament" },
			"ranked":       func(r *request.CreateGameMatch) { r.Ranked = true },
			"second player is not the bot": func(r *request.CreateGameMatch) {
				r.Players[0], r.Players[1] = r.Players[1], r.Players[0]
			},
		}

		for name, spoil := range cases {
			t.Run(name, func(t *testing.T) {
				req := newEndlessRequest(t)
				spoil(&req)
				postMatch(t, req, http.StatusUnprocessableEntity, nil)
			})
		}
	})
}

func TestEndlessLeaderboard(t *testing.T) {
	truncateMatches(t)
	now := time.Now()

	t.Run("each user's best run", func(t *testing.T) {
		u := create[ds.User](t)
		endlessRun(t, u, 1200, now.Add(-time.Minute))
		best := endlessRun(t, u, 4500, now.Add(-2*time.Minute))

		e := getEndlessLeaderboard(t, "today", u).Me
		require.NotNil(t, e)
		assert.Equal(t, 4500, e.Score)
		assert.Equal(t, best.ID, e.MatchID)
		assert.Equal(t, best.Rounds, e.Rounds)
		assert.Equal(t, 20*60, e.DurationSeconds)
	})

	t.Run("modes do not mix", func(t *testing.T) {
		versusOnly := create[ds.User](t)
		rankedWin(t, versusOnly, 99999, now.Add(-time.Minute))
		endlessOnly := create[ds.User](t)
		endlessRun(t, endlessOnly, 99999, now.Add(-time.Minute))

		assert.Nil(t, getEndlessLeaderboard(t, "today", versusOnly).Me, "versus wins are not runs")
		assert.Nil(t, leaderboardMe(t, "today", endlessOnly), "runs are not versus wins")
	})

	t.Run("ordered by score, ties by who got there first", func(t *testing.T) {
		truncateMatches(t)

		low := create[ds.User](t)
		high := create[ds.User](t)
		tieEarly := create[ds.User](t)
		tieLate := create[ds.User](t)
		endlessRun(t, low, 100, now.Add(-time.Minute))
		endlessRun(t, high, 900, now.Add(-time.Minute))
		endlessRun(t, tieLate, 500, now.Add(-time.Minute))
		endlessRun(t, tieEarly, 500, now.Add(-2*time.Minute))

		top := getEndlessLeaderboard(t, "today", nil).Top
		require.Len(t, top, 4)
		assert.Equal(t, []ds.ID{high.ID, tieEarly.ID, tieLate.ID, low.ID},
			[]ds.ID{top[0].UserID, top[1].UserID, top[2].UserID, top[3].UserID})
	})

	t.Run("period", func(t *testing.T) {
		out := create[ds.User](t)
		endlessRun(t, out, 100, app.StartOfWeek(now).Add(-time.Second))

		assert.Nil(t, getEndlessLeaderboard(t, "week", out).Me, "a run before the period does not count")
	})

	t.Run("unknown leaderboard type", func(t *testing.T) {
		Request(t, RequestArgs{
			method:       http.MethodGet,
			path:         "leaderboard/endless/unknown-type/",
			assertStatus: http.StatusBadRequest,
		})
	})
}
