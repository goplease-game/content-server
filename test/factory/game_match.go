package factory

import (
	"context"
	"time"

	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/test/factory/random"
)

// NewGameMatch builds a finished match. Results are left as given;
// CreateGameMatch fills them in when empty.
func (f *Factory) NewGameMatch(overrideOpt ...ds.GameMatch) (m *ds.GameMatch) {
	endedAt := time.Now()

	m = &ds.GameMatch{
		ID:                ds.NewID(),
		Mode:              ds.GameModeVersus,
		Ranked:            false,
		EndReason:         ds.MatchEndReasonNormal,
		Rounds:            random.Int(3, 10),
		GameServerVersion: "test",
		StartedAt:         endedAt.Add(-10 * time.Minute),
		EndedAt:           endedAt,
		CreatedAt:         time.Now(),
	}

	if len(overrideOpt) == 1 {
		merge(m, overrideOpt[0])
	}

	return
}

// NewMatchResult builds a result for a registered user.
func (f *Factory) NewMatchResult(user *ds.User, won bool, score int) ds.MatchResult {
	return ds.MatchResult{
		PlayerType: ds.PlayerTypeUser,
		PlayerID:   ds.NewID(),
		UserID:     user.ID,
		Name:       user.Username,
		Won:        won,
		Score:      score,
	}
}

// CreateGameMatch persists a match. Without results, it creates two users
// and makes the first one the winner.
func (f *Factory) CreateGameMatch(overrideOpt ...ds.GameMatch) (m *ds.GameMatch, err error) {
	m = f.NewGameMatch(overrideOpt...)

	if len(m.Results) == 0 {
		winner, err := f.CreateUser()
		if err != nil {
			return nil, err
		}
		loser, err := f.CreateUser()
		if err != nil {
			return nil, err
		}

		m.Results = []ds.MatchResult{
			f.NewMatchResult(winner, true, random.Int(1000, 2000)),
			f.NewMatchResult(loser, false, random.Int(100, 900)),
		}
	}

	for i := range m.Results {
		m.Results[i].MatchID = m.ID
	}

	_, err = f.repo.CreateGameMatch(context.Background(), m)
	return
}
