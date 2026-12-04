//nolint:mnd
package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/test/factory/random"
	"golang.org/x/sync/errgroup"
)

// seedBotNames are the names bots play under on the game server.
var seedBotNames = []string{"Richard", "Perfect Richard", "Richard Jr.", "Uncle Richard"}

type seedPlayer struct {
	ID       ds.ID  `db:"id"`
	Username string `db:"username"`
}

// Matches seeds the database with `count` finished matches between existing
// users, guests and bots.
//
// Matches are spread over the last year but weighted towards recent days, so
// every leaderboard period (today, week, month, year) has entries. Only
// matchmaking games between two users are ranked, as on the game server.
// Requires at least two active users: seed users first.
func (s *Seed) Matches(ctx context.Context, count int) error {
	if count < 1 {
		return fmt.Errorf("seed matches: %w", ErrInvalidCount)
	}

	var users []seedPlayer
	err := pgxscan.Select(ctx, s.db, &users,
		`SELECT id, username FROM users WHERE deleted_at IS NULL ORDER BY RANDOM() LIMIT 200`)
	if err != nil {
		return fmt.Errorf("seed matches: load users: %w", err)
	}
	if len(users) < 2 {
		return fmt.Errorf("seed matches: need at least 2 active users: %w", ErrNoRows)
	}

	var eg errgroup.Group
	eg.SetLimit(8)

	for range count {
		eg.Go(func() error {
			m := randomMatch(users)

			return s.repo.WithTx(ctx, func(ctx context.Context) error {
				_, err := s.repo.CreateGameMatch(ctx, m)
				return err
			})
		})
	}

	return eg.Wait()
}

// randomMatch builds one finished match with two distinct players.
func randomMatch(users []seedPlayer) *ds.GameMatch {
	endedAt := randomEndedAt(time.Now())
	rounds := random.Int(3, 20)
	startedAt := endedAt.Add(-time.Duration(rounds*random.Int(40, 120)) * time.Second)

	m := &ds.GameMatch{
		ID:                ds.NewID(),
		EndReason:         randomEndReason(),
		Rounds:            rounds,
		GameServerVersion: "seed",
		StartedAt:         startedAt,
		EndedAt:           endedAt,
		CreatedAt:         endedAt,
	}

	first := userResult(users[random.Int(0, len(users)-1)])
	var second ds.MatchResult

	switch roll := random.Int(1, 100); {
	case roll <= 65: // two users, mostly via matchmaking
		second = userResult(otherUser(users, first.UserID))
		m.Ranked = random.Int(1, 100) > 15 // the rest are friend room games
	case roll <= 90:
		second = ds.MatchResult{PlayerType: ds.PlayerTypeBot, Name: random.Element(seedBotNames)}
	default:
		second = ds.MatchResult{PlayerType: ds.PlayerTypeGuest, Name: fmt.Sprintf("Player %d", random.Int(1, 9999))}
	}

	results := []ds.MatchResult{first, second}
	if random.Bool() {
		results[0], results[1] = results[1], results[0]
	}

	winner := random.Int(0, 1)
	for i := range results {
		r := &results[i]
		r.MatchID = m.ID
		r.PlayerID = ds.NewID()
		r.Won = i == winner
		r.ClientVersion = "seed"
		r.Score = randomScore(r.Won, rounds)
		r.Party = randomPartySnapshot(r.Won)
	}
	m.Results = results

	return m
}

func userResult(u seedPlayer) ds.MatchResult {
	return ds.MatchResult{PlayerType: ds.PlayerTypeUser, UserID: u.ID, Name: u.Username}
}

// otherUser picks a random user other than id; users has at least two entries.
func otherUser(users []seedPlayer, id ds.ID) seedPlayer {
	for {
		u := users[random.Int(0, len(users)-1)]
		if u.ID != id {
			return u
		}
	}
}

// randomEndedAt returns a time within the last year, weighted towards now:
// about 15% today, 20% earlier this week, 25% this month, the rest this year.
func randomEndedAt(now time.Time) time.Time {
	var from time.Time

	switch roll := random.Int(1, 100); {
	case roll <= 15:
		from = now.Add(-12 * time.Hour)
	case roll <= 35:
		from = now.AddDate(0, 0, -7)
	case roll <= 60:
		from = now.AddDate(0, -1, 0)
	default:
		from = now.AddDate(-1, 0, 0)
	}

	span := now.Sub(from) - time.Minute
	return from.Add(time.Duration(random.Int(0, int(span.Seconds()))) * time.Second)
}

func randomEndReason() ds.MatchEndReason {
	switch roll := random.Int(1, 100); {
	case roll <= 75:
		return ds.MatchEndReasonNormal
	case roll <= 90:
		return ds.MatchEndReasonSurrender
	case roll <= 96:
		return ds.MatchEndReasonTimeout
	default:
		return ds.MatchEndReasonAbandon
	}
}

// randomScore roughly follows the game server: winners score more and
// longer matches add up.
func randomScore(won bool, rounds int) int {
	base := random.Int(300, 900)
	if won {
		base += random.Int(400, 1000)
	}

	return base + rounds*random.Int(20, 60)
}
