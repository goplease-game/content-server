package response

import "time"

// GameTicket is a signed ticket for connecting to the game server.
type GameTicket struct {
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expires_at"`
}
