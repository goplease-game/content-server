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
// server when connecting.
func (s *Service) IssueGameTicket(ctx context.Context, user *ds.User) (ticket string, expiresAt time.Time, err error) {
	_, span := s.tracer.Start(ctx, "IssueGameTicket")
	defer span.End()

	conf := app.Config().GameTicket
	if conf.PrivateKey == "" {
		return "", time.Time{}, fmt.Errorf("game_ticket.private_key is not configured: %w", gameticket.ErrInvalidKey)
	}

	key, err := gameticket.ParsePrivateKey(conf.PrivateKey)
	if err != nil {
		return "", time.Time{}, err
	}

	return gameticket.Issue(key, user, time.Now(), time.Duration(conf.TTLSeconds)*time.Second)
}
