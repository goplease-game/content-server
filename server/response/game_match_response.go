package response

import (
	"time"

	"github.com/goplease-game/content-server/app/ds"
)

// CreateGameMatch is returned after a match report is accepted.
type CreateGameMatch struct {
	// Created is false when a match with this ID was already stored.
	Created bool `json:"created"`
}

// FilterUserMatches is a page of a user's match history.
type FilterUserMatches struct {
	Data  []UserMatch `json:"data"`
	Count int         `json:"count"`
}

// UserMatch is one finished match in a user's history, with that user's result.
type UserMatch struct {
	MatchID         ds.ID             `json:"match_id"`
	Ranked          bool              `json:"ranked"`
	EndReason       ds.MatchEndReason `json:"end_reason"`
	Rounds          int               `json:"rounds"`
	DurationSeconds int               `json:"duration_seconds"`
	StartedAt       time.Time         `json:"started_at"`
	EndedAt         time.Time         `json:"ended_at"`
	Won             bool              `json:"won"`
	Score           int               `json:"score"`
}

// NewFilterUserMatches converts matches into a response model.
func NewFilterUserMatches(matches []ds.UserMatch, count int) FilterUserMatches {
	r := FilterUserMatches{
		Count: count,
		Data:  make([]UserMatch, len(matches)),
	}

	for i, m := range matches {
		r.Data[i] = UserMatch{
			MatchID:         m.MatchID,
			Ranked:          m.Ranked,
			EndReason:       m.EndReason,
			Rounds:          m.Rounds,
			DurationSeconds: int(m.Duration().Seconds()),
			StartedAt:       m.StartedAt,
			EndedAt:         m.EndedAt,
			Won:             m.Won,
			Score:           m.Score,
		}
	}

	return r
}
