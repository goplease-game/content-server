package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/session"
	"github.com/goplease-game/content-server/server/handler"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
	"github.com/goplease-game/content-server/test"
	"github.com/goplease-game/content-server/test/factory/random"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newMatchRequest builds a valid ranked report between two users, the first one wins.
func newMatchRequest(t *testing.T) request.CreateGameMatch {
	t.Helper()

	p1 := create[ds.User](t)
	p2 := create[ds.User](t)
	now := time.Now()

	return request.CreateGameMatch{
		ID:                ds.NewID(),
		Ranked:            true,
		EndReason:         ds.MatchEndReasonNormal,
		Rounds:            7,
		GameServerVersion: "1.2.3",
		StartedAt:         now.Add(-15 * time.Minute),
		EndedAt:           now,
		Players: []request.MatchPlayer{
			{PlayerType: ds.PlayerTypeUser, PlayerID: ds.NewID(), UserID: p1.ID, Name: p1.Username, Won: true, Score: 1500, ClientVersion: "0.9.0"},
			{PlayerType: ds.PlayerTypeUser, PlayerID: ds.NewID(), UserID: p2.ID, Name: p2.Username, Won: false, Score: 700, ClientVersion: "0.9.0"},
		},
	}
}

func postMatch(t *testing.T, req request.CreateGameMatch, assertStatus int, resp any) {
	t.Helper()

	Request(t, RequestArgs{
		method:       http.MethodPost,
		path:         "/gs/matches/",
		body:         req,
		bearerToken:  app.Config().GameServerAuthToken,
		bindResponse: resp,
		assertStatus: assertStatus,
	})
}

func countRows(t *testing.T, query string, args ...any) int {
	t.Helper()

	var n int
	err := tt.DB.QueryRow(context.Background(), query, args...).Scan(&n)
	test.CheckErr(t, err)

	return n
}

func TestCreateGameMatch(t *testing.T) {
	app.Config().GameServerAuthToken = random.String(16)

	t.Run("stores match and results", func(t *testing.T) {
		req := newMatchRequest(t)

		var resp response.CreateGameMatch
		postMatch(t, req, http.StatusOK, &resp)
		assert.True(t, resp.Created)

		test.AssertInDB(t, tt.DB, "game_matches", test.Data{
			"id":                  req.ID,
			"ranked":              true,
			"end_reason":          string(ds.MatchEndReasonNormal),
			"rounds":              req.Rounds,
			"game_server_version": req.GameServerVersion,
		})
		for _, p := range req.Players {
			test.AssertInDB(t, tt.DB, "match_results", test.Data{
				"match_id":       req.ID,
				"player_type":    string(p.PlayerType),
				"player_id":      p.PlayerID,
				"user_id":        p.UserID,
				"name":           p.Name,
				"won":            p.Won,
				"score":          p.Score,
				"client_version": p.ClientVersion,
			})
		}
	})

	t.Run("repeated report is a no-op", func(t *testing.T) {
		req := newMatchRequest(t)

		var first, second response.CreateGameMatch
		postMatch(t, req, http.StatusOK, &first)

		// a retry with different data must not overwrite the stored match
		req.Players[0].Score = 1
		postMatch(t, req, http.StatusOK, &second)

		assert.True(t, first.Created)
		assert.False(t, second.Created)
		assert.Equal(t, 1, countRows(t, "SELECT COUNT(*) FROM game_matches WHERE id = $1", req.ID))
		assert.Equal(t, 2, countRows(t, "SELECT COUNT(*) FROM match_results WHERE match_id = $1", req.ID))
		test.AssertInDB(t, tt.DB, "match_results", test.Data{"match_id": req.ID, "player_id": req.Players[0].PlayerID, "score": 1500})
	})

	t.Run("stores guests and bots", func(t *testing.T) {
		req := newMatchRequest(t)
		req.Ranked = false
		req.Players[1] = request.MatchPlayer{PlayerType: ds.PlayerTypeGuest, PlayerID: ds.NewID(), Name: "guest-42", Score: 10}

		postMatch(t, req, http.StatusOK, nil)

		assert.Equal(t, 1, countRows(t,
			"SELECT COUNT(*) FROM match_results WHERE match_id = $1 AND player_type = 'guest' AND user_id IS NULL",
			req.ID))

		botReq := newMatchRequest(t)
		botReq.Ranked = false
		botReq.Players[0] = request.MatchPlayer{PlayerType: ds.PlayerTypeBot, PlayerID: ds.NewID(), Name: "bot", Won: true}
		botReq.Players[1].Won = false

		postMatch(t, botReq, http.StatusOK, nil)
	})

	t.Run("requires game server token", func(t *testing.T) {
		req := newMatchRequest(t)

		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         "/gs/matches/",
			body:         req,
			bearerToken:  "wrong",
			assertStatus: http.StatusUnauthorized,
		})
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         "/gs/matches/",
			body:         req,
			assertStatus: http.StatusUnauthorized,
		})

		test.AssertNotInDB(t, tt.DB, "game_matches", test.Data{"id": req.ID})
	})

	t.Run("validation", func(t *testing.T) {
		deleted := create(t, ds.User{DeletedAt: new(time.Now())})

		cases := []struct {
			name    string
			modify  func(r *request.CreateGameMatch)
			wantKey string
		}{
			{"missing id", func(r *request.CreateGameMatch) { r.ID = ds.NilID }, "id"},
			{"unknown end reason", func(r *request.CreateGameMatch) { r.EndReason = "rage-quit" }, "end_reason"},
			{"negative rounds", func(r *request.CreateGameMatch) { r.Rounds = -1 }, "rounds"},
			{"ended before started", func(r *request.CreateGameMatch) { r.EndedAt = r.StartedAt.Add(-time.Second) }, "ended_at"},
			{"ended in the future", func(r *request.CreateGameMatch) { r.EndedAt = time.Now().Add(time.Hour) }, "ended_at"},
			{"one player", func(r *request.CreateGameMatch) { r.Players = r.Players[:1] }, "results"},
			{"duplicate player id", func(r *request.CreateGameMatch) { r.Players[1].PlayerID = r.Players[0].PlayerID }, "results.1.player_id"},
			{"two winners", func(r *request.CreateGameMatch) { r.Players[1].Won = true }, "results"},
			{"negative score", func(r *request.CreateGameMatch) { r.Players[0].Score = -5 }, "results.0.score"},
			{"missing name", func(r *request.CreateGameMatch) { r.Players[0].Name = "  " }, "results.0.name"},
			{"missing player id", func(r *request.CreateGameMatch) { r.Players[0].PlayerID = ds.NilID }, "results.0.player_id"},
			{"unknown player type", func(r *request.CreateGameMatch) { r.Players[0].PlayerType = "alien" }, "results.0.player_type"},
			{"user without user id", func(r *request.CreateGameMatch) { r.Players[0].UserID = ds.NilID }, "results.0.user_id"},
			{"unknown user", func(r *request.CreateGameMatch) { r.Players[0].UserID = ds.NewID() }, "results.0.user_id"},
			{"deleted user", func(r *request.CreateGameMatch) { r.Players[0].UserID = deleted.ID }, "results.0.user_id"},
			{"same user twice", func(r *request.CreateGameMatch) { r.Players[1].UserID = r.Players[0].UserID }, "results.1.user_id"},
			{"guest with user id", func(r *request.CreateGameMatch) {
				r.Ranked = false
				r.Players[1].PlayerType = ds.PlayerTypeGuest
			}, "results.1.user_id"},
			{"ranked with a guest", func(r *request.CreateGameMatch) {
				r.Players[1] = request.MatchPlayer{PlayerType: ds.PlayerTypeGuest, PlayerID: ds.NewID(), Name: "guest"}
			}, "ranked"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				req := newMatchRequest(t)
				tc.modify(&req)

				var resp handler.Error
				postMatch(t, req, http.StatusUnprocessableEntity, &resp)

				assert.Contains(t, resp.InputErrors, tc.wantKey)
				test.AssertNotInDB(t, tt.DB, "game_matches", test.Data{"id": req.ID})
			})
		}
	})
}

// rankedWin stores a ranked match won by winner with the given score.
func rankedWin(t *testing.T, winner *ds.User, score int, endedAt time.Time) *ds.GameMatch {
	t.Helper()

	loser := create[ds.User](t)
	return create(t, ds.GameMatch{
		Ranked:    true,
		StartedAt: endedAt.Add(-12 * time.Minute),
		EndedAt:   endedAt,
		Results: []ds.MatchResult{
			tt.Factory.NewMatchResult(winner, true, score),
			tt.Factory.NewMatchResult(loser, false, score*10), // losers never count, however high
		},
	})
}

// getLeaderboard requests the period as the given user, or as a guest
// when as is nil.
func getLeaderboard(t *testing.T, period string, as *ds.User) ds.Leaderboard {
	t.Helper()

	withoutCookieAuth(t)
	args := RequestArgs{
		method:       http.MethodGet,
		path:         "leaderboard/" + period + "/",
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

// leaderboardMe returns the user's own entry for the period, nil if not ranked.
func leaderboardMe(t *testing.T, period string, u *ds.User) *ds.LeaderboardEntry {
	t.Helper()
	return getLeaderboard(t, period, u).Me
}

func truncateMatches(t *testing.T) {
	t.Helper()
	_, err := tt.DB.Exec(context.Background(), "TRUNCATE TABLE game_matches CASCADE")
	test.CheckErr(t, err)
}

func TestLeaderboard(t *testing.T) {
	truncateMatches(t)
	now := time.Now()

	t.Run("one entry per user with their best win", func(t *testing.T) {
		u := create[ds.User](t)
		rankedWin(t, u, 300, now.Add(-time.Minute))
		best := rankedWin(t, u, 900, now.Add(-2*time.Minute))
		rankedWin(t, u, 500, now.Add(-3*time.Minute))

		e := leaderboardMe(t, "today", u)
		require.NotNil(t, e)
		assert.Equal(t, u.ID, e.UserID)
		assert.Equal(t, 900, e.Score)
		assert.Equal(t, best.ID, e.MatchID)
		assert.Equal(t, u.Username, e.Username)
		assert.Equal(t, best.Rounds, e.Rounds)
		assert.Equal(t, 12*60, e.DurationSeconds)

		count := 0
		for _, row := range getLeaderboard(t, "today", nil).Top {
			if row.UserID == u.ID {
				count++
			}
		}
		assert.LessOrEqual(t, count, 1)
	})

	t.Run("excludes losses, unranked and deleted users", func(t *testing.T) {
		loserOnly := create[ds.User](t)
		winner := create[ds.User](t)
		create(t, ds.GameMatch{
			Ranked: true,
			Results: []ds.MatchResult{
				tt.Factory.NewMatchResult(winner, true, 10),
				tt.Factory.NewMatchResult(loserOnly, false, 99999),
			},
		})

		unrankedOnly := create[ds.User](t)
		create(t, ds.GameMatch{
			Ranked: false,
			Results: []ds.MatchResult{
				tt.Factory.NewMatchResult(unrankedOnly, true, 99999),
				tt.Factory.NewMatchResult(create[ds.User](t), false, 1),
			},
		})

		deleted := create(t, ds.User{DeletedAt: new(time.Now())})
		rankedWin(t, deleted, 99999, now)

		assert.Nil(t, leaderboardMe(t, "today", loserOnly), "losses must not count")
		assert.Nil(t, leaderboardMe(t, "today", unrankedOnly), "unranked wins must not count")
		assert.NotNil(t, leaderboardMe(t, "today", winner))

		for _, row := range getLeaderboard(t, "today", nil).Top {
			assert.NotEqual(t, deleted.ID, row.UserID, "deleted users must not be listed")
		}
	})

	t.Run("periods", func(t *testing.T) {
		periods := []struct {
			name  string
			start time.Time
		}{
			{"today", app.StartOfDay(now)},
			{"week", app.StartOfWeek(now)},
			{"month", app.StartOfMonth(now)},
			{"year", app.StartOfYear(now)},
		}

		for _, p := range periods {
			t.Run(p.name, func(t *testing.T) {
				in := create[ds.User](t)
				out := create[ds.User](t)
				rankedWin(t, in, 100, p.start)
				rankedWin(t, out, 100, p.start.Add(-time.Second))

				assert.NotNil(t, leaderboardMe(t, p.name, in), "win at the start of the period should count")
				assert.Nil(t, leaderboardMe(t, p.name, out), "win before the period should not count")
			})
		}
	})

	t.Run("ordered by score, ties by who got there first", func(t *testing.T) {
		truncateMatches(t)

		low := create[ds.User](t)
		high := create[ds.User](t)
		tieEarly := create[ds.User](t)
		tieLate := create[ds.User](t)

		rankedWin(t, low, 100, now.Add(-time.Minute))
		rankedWin(t, high, 900, now.Add(-time.Minute))
		rankedWin(t, tieLate, 500, now.Add(-time.Minute))
		rankedWin(t, tieEarly, 500, now.Add(-2*time.Minute))

		top := getLeaderboard(t, "today", nil).Top

		require.Len(t, top, 4)
		assert.Equal(t, []ds.ID{high.ID, tieEarly.ID, tieLate.ID, low.ID},
			[]ds.ID{top[0].UserID, top[1].UserID, top[2].UserID, top[3].UserID})
		for i, e := range top {
			assert.Equal(t, i+1, e.Rank)
		}
	})
}

func TestLeaderboardOwnPlace(t *testing.T) {
	now := time.Now()

	t.Run("top 10 and the user's own place", func(t *testing.T) {
		truncateMatches(t)

		// 12 users with scores 1200, 1100, ..., 100: places 1..12.
		users := make([]*ds.User, 12)
		for i := range users {
			users[i] = create[ds.User](t)
			rankedWin(t, users[i], (12-i)*100, now.Add(-time.Minute))
		}
		third, eleventh := users[2], users[10]
		noWins := create[ds.User](t)

		guest := getLeaderboard(t, "today", nil)
		require.Len(t, guest.Top, 10, "only the top 10 is listed")
		assert.Equal(t, 10, guest.Top[9].Rank)
		assert.Equal(t, users[9].ID, guest.Top[9].UserID)
		assert.Nil(t, guest.Me, "guests have no own place")

		outside := getLeaderboard(t, "today", eleventh)
		require.Len(t, outside.Top, 10, "the own place does not extend the top")
		require.NotNil(t, outside.Me)
		assert.Equal(t, 11, outside.Me.Rank)
		assert.Equal(t, eleventh.ID, outside.Me.UserID)
		assert.Equal(t, 200, outside.Me.Score)

		inside := getLeaderboard(t, "today", third)
		require.NotNil(t, inside.Me, "own place is returned even inside the top")
		assert.Equal(t, 3, inside.Me.Rank)
		assert.Equal(t, inside.Top[2], *inside.Me)

		assert.Nil(t, getLeaderboard(t, "today", noWins).Me, "no ranked win, no place")
	})

	t.Run("own place via bearer token", func(t *testing.T) {
		u := create[ds.User](t)
		rankedWin(t, u, 50, now.Add(-time.Minute))
		withoutCookieAuth(t)

		var res ds.Leaderboard
		Request(t, RequestArgs{
			method:       http.MethodGet,
			path:         "leaderboard/today/",
			bearerToken:  sessionToken(t, u),
			bindResponse: &res,
			assertStatus: http.StatusOK,
		})

		require.NotNil(t, res.Me)
		assert.Equal(t, u.ID, res.Me.UserID)
	})

	t.Run("empty leaderboard", func(t *testing.T) {
		truncateMatches(t)
		withoutCookieAuth(t)

		rec := Request(t, RequestArgs{
			method:       http.MethodGet,
			path:         "leaderboard/today/",
			assertStatus: http.StatusOK,
		})
		assert.JSONEq(t, `{"top": [], "me": null}`, rec.Body.String())
	})

	t.Run("unknown leaderboard type", func(t *testing.T) {
		Request(t, RequestArgs{
			method:       http.MethodGet,
			path:         "leaderboard/unknown-type/",
			assertStatus: http.StatusBadRequest,
		})
	})
}

// sessionToken creates a session for u and returns its token, without
// changing the shared login used by other tests.
func sessionToken(t *testing.T, u *ds.User) string {
	t.Helper()

	s, err := tt.Service.CreateUserSession(context.Background(), u.ID)
	test.CheckErr(t, err)

	token, err := session.NewSignedJWT(s.ID, u.ID)
	test.CheckErr(t, err)

	return token
}

func TestFilterUserMatches(t *testing.T) {
	u := create[ds.User](t)
	opponent := create[ds.User](t)
	now := time.Now()

	older := create(t, ds.GameMatch{
		Ranked:    true,
		StartedAt: now.Add(-2 * time.Hour),
		EndedAt:   now.Add(-time.Hour - 50*time.Minute),
		Results: []ds.MatchResult{
			tt.Factory.NewMatchResult(u, true, 1200),
			tt.Factory.NewMatchResult(opponent, false, 400),
		},
	})
	newer := create(t, ds.GameMatch{
		EndReason: ds.MatchEndReasonSurrender,
		StartedAt: now.Add(-30 * time.Minute),
		EndedAt:   now.Add(-20 * time.Minute),
		Results: []ds.MatchResult{
			{PlayerType: ds.PlayerTypeGuest, PlayerID: ds.NewID(), Name: "guest-7", Won: true, Score: 300},
			tt.Factory.NewMatchResult(u, false, 50),
		},
	})
	create[ds.GameMatch](t) // someone else's match

	t.Run("lists user's own results newest first", func(t *testing.T) {
		var res response.FilterUserMatches
		Request(t, RequestArgs{
			method:       http.MethodGet,
			path:         "users/" + u.ID.String() + "/matches/",
			bindResponse: &res,
			assertStatus: http.StatusOK,
		})

		require.Len(t, res.Data, 2)
		assert.Equal(t, 2, res.Count)

		first, second := res.Data[0], res.Data[1]
		assert.Equal(t, newer.ID, first.MatchID)
		assert.Equal(t, ds.MatchEndReasonSurrender, first.EndReason)
		assert.False(t, first.Ranked)
		assert.Equal(t, 10*60, first.DurationSeconds)
		assert.False(t, first.Won)
		assert.Equal(t, 50, first.Score)

		assert.Equal(t, older.ID, second.MatchID)
		assert.True(t, second.Ranked)
		assert.True(t, second.Won)
		assert.Equal(t, 1200, second.Score)
	})

	t.Run("paginates", func(t *testing.T) {
		var res response.FilterUserMatches
		Request(t, RequestArgs{
			method:       http.MethodGet,
			path:         "users/" + u.ID.String() + "/matches/?page=2&per_page=1",
			bindResponse: &res,
			assertStatus: http.StatusOK,
		})

		require.Len(t, res.Data, 1)
		assert.Equal(t, 2, res.Count)
		assert.Equal(t, older.ID, res.Data[0].MatchID)
	})

	t.Run("unknown user", func(t *testing.T) {
		Request(t, RequestArgs{
			method:       http.MethodGet,
			path:         "users/" + ds.NewID().String() + "/matches/",
			assertStatus: http.StatusNotFound,
		})
	})

	t.Run("invalid user id", func(t *testing.T) {
		Request(t, RequestArgs{
			method:       http.MethodGet,
			path:         "users/not-a-uuid/matches/",
			assertStatus: http.StatusBadRequest,
		})
	})
}
