package service

import (
	"context"
	"fmt"
	"time"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/gameticket"
)

// IssueGameTicket signs a short-lived ticket the user presents to the game
// server when connecting. The ticket carries a snapshot of the party the
// user plays: their own valid party, or the default one when partyID is nil.
func (s *Service) IssueGameTicket(ctx context.Context, user *ds.User, partyID ds.ID) (ticket string, expiresAt time.Time, err error) {
	ctx, span := s.tracer.Start(ctx, "IssueGameTicket")
	defer span.End()

	conf := app.Config().GameTicket
	if conf.PrivateKey == "" {
		return "", time.Time{}, fmt.Errorf("game_ticket.private_key is not configured: %w", gameticket.ErrInvalidKey)
	}

	key, err := gameticket.ParsePrivateKey(conf.PrivateKey)
	if err != nil {
		return "", time.Time{}, err
	}

	p, err := s.PartyForBattle(ctx, user.ID, partyID)
	if err != nil {
		return "", time.Time{}, err
	}

	return gameticket.Issue(key, user, p, time.Now(), time.Duration(conf.TTLSeconds)*time.Second)
}
