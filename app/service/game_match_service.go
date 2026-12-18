package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/repo"
	"github.com/goplease-game/game-server/party"
)

const (
	// leaderboardSize is the number of top places returned by Leaderboard.
	leaderboardSize = 10

	// maxPlayerNameLength caps the stored display name of a match participant.
	maxPlayerNameLength = 64

	// maxVersionLength caps the stored game server and client version strings.
	maxVersionLength = 64

	// matchClockSkew is how far in the future a match may claim to have ended,
	// to tolerate clock drift between the game server and this server.
	matchClockSkew = 5 * time.Minute
)

var (
	// ErrUnknownLeaderboardType is returned for an unsupported leaderboard period.
	ErrUnknownLeaderboardType = app.ErrBadRequest("unknown leaderboard type")

	// ErrUserNotFound is returned when the requested user does not exist or was deleted.
	ErrUserNotFound = app.ErrNotFound("user not found")

	// ErrGameMatchNotFound is returned for a match that does not exist or
	// is not public: only ranked matches and endless runs are.
	ErrGameMatchNotFound = app.ErrNotFound("match not found")
)

// CreateGameMatch validates and stores a finished match reported by the game server.
// Reporting the same match ID again is a no-op and returns created=false,
// so the game server can retry a report after a network error.
func (s *Service) CreateGameMatch(ctx context.Context, m *ds.GameMatch) (created bool, err error) {
	ctx, span := s.tracer.Start(ctx, "CreateGameMatch")
	defer span.End()

	sanitizeGameMatch(m)

	err = s.validateGameMatch(ctx, m)
	if err != nil {
		return false, err
	}

	m.CreatedAt = time.Now()

	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		created, err = s.db.CreateGameMatch(ctx, m)
		return err
	})

	return created, err
}

func sanitizeGameMatch(m *ds.GameMatch) {
	m.GameServerVersion = truncate(strings.TrimSpace(m.GameServerVersion), maxVersionLength)

	for i := range m.Results {
		res := &m.Results[i]
		res.Name = truncate(strings.TrimSpace(res.Name), maxPlayerNameLength)
		res.ClientVersion = truncate(strings.TrimSpace(res.ClientVersion), maxVersionLength)
	}
}

func (s *Service) validateGameMatch(ctx context.Context, m *ds.GameMatch) error {
	ie := app.NewInputError()

	ie.AddIf(m.ID.IsNil(), "id", "is required")
	ie.AddIf(!m.Mode.Valid(), "mode", "is invalid")
	ie.AddIf(m.Mode == ds.GameModeEndless && m.Ranked, "ranked", "endless runs are never ranked")
	ie.AddIf(!m.EndReason.Valid(), "end_reason", "is invalid")
	ie.AddIf(m.Rounds < 0, "rounds", "must not be negative")
	ie.AddIf(m.StartedAt.IsZero(), "started_at", "is required")
	ie.AddIf(m.EndedAt.IsZero(), "ended_at", "is required")
	ie.AddIf(m.EndedAt.Before(m.StartedAt), "ended_at", "must not be before started_at")
	ie.AddIf(m.EndedAt.After(time.Now().Add(matchClockSkew)), "ended_at", "must not be in the future")

	if len(m.Results) != ds.MatchPlayers {
		ie.Add("results", "must contain exactly %d players", ds.MatchPlayers)
		return ie
	}

	var (
		seenPlayers = make(map[ds.ID]bool, ds.MatchPlayers)
		seenUsers   = make(map[ds.ID]bool, ds.MatchPlayers)
		winners     = 0
	)

	for i, res := range m.Results {
		key := func(field string) string { return fmt.Sprintf("results.%d.%s", i, field) }

		ie.AddIf(!res.PlayerType.Valid(), key("player_type"), "is invalid")
		switch {
		case res.PlayerID.IsNil():
			ie.Add(key("player_id"), "is required")
		case seenPlayers[res.PlayerID]:
			ie.Add(key("player_id"), "is duplicated")
		}
		seenPlayers[res.PlayerID] = true
		ie.AddIf(res.Name == "", key("name"), "is required")
		ie.AddIf(res.Score < 0, key("score"), "must not be negative")
		validateMatchParty(ie, key("party"), res.Party)

		if res.Won {
			winners++
		}

		if res.PlayerType != ds.PlayerTypeUser {
			ie.AddIf(!res.UserID.IsNil(), key("user_id"), "must be empty for guests and bots")
			continue
		}

		if res.UserID.IsNil() {
			ie.Add(key("user_id"), "is required for users")
			continue
		}
		if seenUsers[res.UserID] {
			ie.Add(key("user_id"), "is duplicated")
			continue
		}
		seenUsers[res.UserID] = true

		user, err := s.db.GetUserByID(ctx, res.UserID)
		if errors.Is(err, repo.ErrUserNotFound) {
			ie.Add(key("user_id"), "user not found")
			continue
		}
		if err != nil {
			return err
		}
		ie.AddIf(user.Deleted(), key("user_id"), "user is deleted")
	}

	ie.AddIf(winners > 1, "results", "must have at most one winner")
	ie.AddIf(m.Mode == ds.GameModeEndless && m.Results[1].PlayerType != ds.PlayerTypeBot,
		"results", "an endless run's second player must be the bot")
	ie.AddIf(m.Ranked && len(seenUsers) != ds.MatchPlayers, "ranked", "ranked matches must be played by two users")

	if ie.Has() {
		return ie
	}

	return nil
}

// Leaderboard returns the top places of the given period, ranked by each
// user's best ranked win, and the place of user me (nil for a guest).
func (s *Service) Leaderboard(ctx context.Context, t ds.LeaderboardType, me ds.ID) (*ds.Leaderboard, error) {
	ctx, span := s.tracer.Start(ctx, "Leaderboard")
	defer span.End()

	return s.leaderboard(ctx, ds.GameModeVersus, t, me)
}

// EndlessLeaderboard returns the top places of the given period, ranked by
// each user's best endless run, and the place of user me (nil for a guest).
func (s *Service) EndlessLeaderboard(ctx context.Context, t ds.LeaderboardType, me ds.ID) (*ds.Leaderboard, error) {
	ctx, span := s.tracer.Start(ctx, "EndlessLeaderboard")
	defer span.End()

	return s.leaderboard(ctx, ds.GameModeEndless, t, me)
}

// leaderboard ranks the given mode's matches of the period.
func (s *Service) leaderboard(ctx context.Context, mode ds.GameMode, t ds.LeaderboardType, me ds.ID) (*ds.Leaderboard, error) {
	now := time.Now()

	var from time.Time
	switch t {
	case ds.LeaderboardTypeToday:
		from = app.StartOfDay(now)
	case ds.LeaderboardTypeWeek:
		from = app.StartOfWeek(now)
	case ds.LeaderboardTypeMonth:
		from = app.StartOfMonth(now)
	case ds.LeaderboardTypeYear:
		from = app.StartOfYear(now)
	default:
		return nil, ErrUnknownLeaderboardType
	}

	// Leave headroom for matches whose end time is slightly ahead of this
	// server's clock (see matchClockSkew), so they show up right away.
	entries, err := s.db.Leaderboard(ctx, mode, from, now.Add(matchClockSkew), leaderboardSize, me)
	if err != nil {
		return nil, err
	}

	lb := &ds.Leaderboard{Top: make([]ds.LeaderboardEntry, 0, leaderboardSize)}
	for i, e := range entries {
		if e.Rank <= leaderboardSize {
			lb.Top = append(lb.Top, e)
		}
		if !me.IsNil() && e.UserID == me {
			lb.Me = &entries[i]
		}
	}

	return lb, nil
}

// FilterUserMatches returns a page of the user's match history, newest first.
func (s *Service) FilterUserMatches(ctx context.Context, f ds.MatchesFilter) (data []ds.UserMatch, count int, err error) {
	ctx, span := s.tracer.Start(ctx, "FilterUserMatches")
	defer span.End()

	user, err := s.db.GetUserByID(ctx, f.UserID)
	if errors.Is(err, repo.ErrUserNotFound) || (err == nil && user.Deleted()) {
		return nil, 0, ErrUserNotFound
	}
	if err != nil {
		return nil, 0, err
	}

	return s.db.FilterUserMatches(ctx, f)
}

// truncate cuts s to at most n runes.
func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}

	return string([]rune(s)[:n])
}

// GetGameMatch returns a ranked match or an endless run, with both sides'
// results and parties. Other matches are not public: it returns
// ErrGameMatchNotFound for them.
func (s *Service) GetGameMatch(ctx context.Context, id ds.ID) (*ds.GameMatch, error) {
	ctx, span := s.tracer.Start(ctx, "GetGameMatch")
	defer span.End()

	m, err := s.db.GetGameMatchByID(ctx, id)
	if errors.Is(err, repo.ErrGameMatchNotFound) {
		return nil, ErrGameMatchNotFound
	}
	if err != nil {
		return nil, err
	}
	if !m.Ranked && m.Mode != ds.GameModeEndless {
		return nil, ErrGameMatchNotFound
	}

	return m, nil
}

// validateMatchParty checks a reported party snapshot. It may be missing:
// game servers older than snapshots do not send one.
func validateMatchParty(ie app.InputError, key string, p *party.MatchSnapshot) {
	if p == nil {
		return
	}

	ie.AddIf(len(p.Units) == 0 || len(p.Units) > party.Size, key, fmt.Sprintf("must have 1 to %d units", party.Size))

	b, err := json.Marshal(p)
	ie.AddIf(err != nil || len(b) > party.MaxSnapshotBytes, key, fmt.Sprintf("must not be larger than %d bytes", party.MaxSnapshotBytes))
}
