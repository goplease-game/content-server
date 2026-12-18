package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/goplease-game/content-server/app/ds"
)

// ErrGameMatchNotFound is returned when a match does not exist.
var ErrGameMatchNotFound = errors.New("game match not found")

// CreateGameMatch inserts a match together with its results.
// It returns created=false without touching the DB if a match with the same
// ID already exists, so the game server can safely retry the same report.
// Must be called inside a transaction (see WithTx) so that the match and
// its results are stored atomically.
func (r *Repo) CreateGameMatch(ctx context.Context, m *ds.GameMatch) (created bool, err error) {
	_, span := r.tracer.Start(ctx, "CreateGameMatch")
	defer span.End()

	tag, err := r.getDB(ctx).Exec(ctx, `
		INSERT INTO game_matches (id, mode, ranked, end_reason, rounds, game_server_version, started_at, ended_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO NOTHING`,
		m.ID, m.Mode, m.Ranked, m.EndReason, m.Rounds, m.GameServerVersion, m.StartedAt, m.EndedAt, m.CreatedAt,
	)
	if err != nil {
		return false, fmt.Errorf("insert game match: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}

	rows := make([]data, len(m.Results))
	for i, res := range m.Results {
		rows[i] = data{
			"match_id":       m.ID,
			"player_type":    res.PlayerType,
			"player_id":      res.PlayerID,
			"user_id":        res.UserID,
			"name":           res.Name,
			"won":            res.Won,
			"score":          res.Score,
			"client_version": res.ClientVersion,
			"party":          res.Party,
		}
	}

	err = r.insert(ctx, "match_results", rows...)
	if err != nil {
		return false, fmt.Errorf("insert match results: %w", err)
	}

	return true, nil
}

// FilterUserMatches returns a page of the user's own results, newest first.
func (r *Repo) FilterUserMatches(ctx context.Context, f ds.MatchesFilter) (matches []ds.UserMatch, count int, err error) {
	_, span := r.tracer.Start(ctx, "FilterUserMatches")
	defer span.End()

	count, err = r.filter("game_matches m", "m").
		columns("m.id AS match_id", "m.mode", "m.ranked", "m.end_reason", "m.rounds", "m.started_at", "m.ended_at",
			"own.won", "own.score").
		join("JOIN match_results own ON own.match_id = m.id AND own.user_id = ?", f.UserID).
		order("ended_at", "desc").
		paginate(f.Page, f.PerPage).
		withCount(f.WithCount).
		withoutSoftDelete().
		scan(ctx, &matches)
	if err != nil {
		return nil, 0, fmt.Errorf("filter user matches: %w", err)
	}

	return matches, count, nil
}

// Leaderboard ranks each user's best ranked win that ended within
// [from, to) by score; ties go to whoever reached the score first.
//
// It returns the first limit places plus the place of user me, if me has a
// ranked win in the period (me may be nil). Ranking everyone costs no more
// than the top alone: the best win of every user is needed either way.
//
// For the endless mode it ranks each user's best endless run instead, won
// or not: a run always ends in a loss.
func (r *Repo) Leaderboard(
	ctx context.Context, mode ds.GameMode, from, to time.Time, limit int, me ds.ID,
) (entries []ds.LeaderboardEntry, err error) {
	_, span := r.tracer.Start(ctx, "Leaderboard")
	defer span.End()

	// Each mode's matches, written out so the planner sees the condition of
	// the mode's partial index.
	matches := "m.ranked AND r.won"
	if mode == ds.GameModeEndless {
		matches = "m.mode = 'endless'"
	}

	err = pgxscan.Select(ctx, r.getDB(ctx), &entries, `
		WITH best AS (
			SELECT DISTINCT ON (r.user_id)
			       r.user_id, u.username, m.id AS match_id, r.score, m.rounds, m.started_at, m.ended_at
			FROM match_results r
			JOIN game_matches m ON m.id = r.match_id
			JOIN users u ON u.id = r.user_id
			WHERE `+matches+`
			  AND r.user_id IS NOT NULL
			  AND u.deleted_at IS NULL
			  AND m.ended_at >= $1
			  AND m.ended_at < $2
			ORDER BY r.user_id, r.score DESC, m.ended_at
		),
		ranked AS (
			SELECT *, row_number() OVER (ORDER BY score DESC, ended_at, user_id) AS rank
			FROM best
		)
		SELECT *
		FROM ranked
		WHERE rank <= $3 OR user_id = $4
		ORDER BY rank`,
		from, to, limit, me,
	)
	if err != nil {
		return nil, fmt.Errorf("leaderboard: %w", err)
	}

	for i := range entries {
		e := &entries[i]
		e.DurationSeconds = int(e.EndedAt.Sub(e.StartedAt).Seconds())
	}

	return entries, nil
}

// GetGameMatchByID returns the match with its results, the winner first.
// It returns ErrGameMatchNotFound if there is no such match.
func (r *Repo) GetGameMatchByID(ctx context.Context, id ds.ID) (*ds.GameMatch, error) {
	_, span := r.tracer.Start(ctx, "GetGameMatchByID")
	defer span.End()

	var m ds.GameMatch
	err := pgxscan.Get(ctx, r.getDB(ctx), &m, `SELECT * FROM game_matches WHERE id = $1`, id)
	if noRows(err) {
		return nil, ErrGameMatchNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get game match: %w", err)
	}

	err = pgxscan.Select(ctx, r.getDB(ctx), &m.Results, `
		SELECT * FROM match_results WHERE match_id = $1 ORDER BY won DESC, player_id`, id)
	if err != nil {
		return nil, fmt.Errorf("get match results: %w", err)
	}

	return &m, nil
}
