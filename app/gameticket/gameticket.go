// Package gameticket issues short-lived tickets that let the game server
// trust a player's identity without calling the content server.
//
// A ticket is a JWT signed with Ed25519 (alg EdDSA). The content server
// holds the private key; the game server verifies tickets with the public
// key. Claims:
//
//	iss       "content-server"
//	aud       "game-server"
//	sub       user ID
//	username  name of the user at the time of issue
//	party     the party the user plays (see game-server/party)
//	iat, exp  issue and expiry time (seconds)
//	jti       unique ticket ID, so the game server can reject reuse
package gameticket

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/game-server/party"
)

const (
	// Issuer is the iss claim of every ticket.
	Issuer = "content-server"
	// Audience is the aud claim of every ticket.
	Audience = "game-server"
	// DefaultTTL is used when no TTL is configured.
	DefaultTTL = time.Minute
)

// ErrInvalidKey is returned when the configured key cannot be used.
var ErrInvalidKey = errors.New("invalid game ticket key")

// Claims are the claims of a game ticket.
type Claims struct {
	jwt.RegisteredClaims

	Username string `json:"username"`
	// Party is the party the user takes into battle.
	Party *party.Party `json:"party,omitempty"`
}

// ParsePrivateKey decodes a base64-encoded Ed25519 seed.
func ParsePrivateKey(s string) (ed25519.PrivateKey, error) {
	seed, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidKey, err)
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%w: seed must be %d bytes, got %d", ErrInvalidKey, ed25519.SeedSize, len(seed))
	}

	return ed25519.NewKeyFromSeed(seed), nil
}

// EncodeKeyPair returns the base64 encoding of key's seed and public key,
// in the format ParsePrivateKey and the game server expect.
func EncodeKeyPair(key ed25519.PrivateKey) (private, public string) {
	pub, _ := key.Public().(ed25519.PublicKey)
	return base64.StdEncoding.EncodeToString(key.Seed()), base64.StdEncoding.EncodeToString(pub)
}

// Issue signs a ticket for the user and the party they play, valid from
// now for ttl.
func Issue(key ed25519.PrivateKey, user *ds.User, p *party.Party, now time.Time, ttl time.Duration) (ticket string, expiresAt time.Time, err error) {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	expiresAt = now.Add(ttl)

	claims := Claims{
		Username: user.Username,
		Party:    p,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    Issuer,
			Audience:  jwt.ClaimStrings{Audience},
			Subject:   user.ID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			ID:        ds.NewID().String(),
		},
	}

	ticket, err = jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(key)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign game ticket: %w", err)
	}

	return ticket, expiresAt, nil
}
