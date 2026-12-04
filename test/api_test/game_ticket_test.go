package api_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/gameticket"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
	"github.com/goplease-game/game-server/party"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withGameTicketKey configures a fresh signing key and returns its public part.
func withGameTicketKey(t *testing.T) ed25519.PublicKey {
	t.Helper()

	pub, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	conf := &app.Config().GameTicket
	prev := *conf
	conf.PrivateKey, _ = gameticket.EncodeKeyPair(key)
	conf.TTLSeconds = 60
	t.Cleanup(func() { *conf = prev })

	return pub
}

// withoutCookieAuth runs the request without the shared session cookie.
func withoutCookieAuth(t *testing.T) {
	t.Helper()

	prev := authToken
	authToken = ""
	t.Cleanup(func() { authToken = prev })
}

func parseTicket(t *testing.T, ticket string, pub ed25519.PublicKey) *gameticket.Claims {
	t.Helper()

	var claims gameticket.Claims
	_, err := jwt.ParseWithClaims(ticket, &claims, func(*jwt.Token) (any, error) { return pub, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithAudience(gameticket.Audience),
		jwt.WithIssuer(gameticket.Issuer),
		jwt.WithExpirationRequired(),
	)
	require.NoError(t, err)

	return &claims
}

func TestCreateGameTicket(t *testing.T) {
	pub := withGameTicketKey(t)
	user := login(t)

	t.Run("issues a signed ticket for the current user", func(t *testing.T) {
		var res response.GameTicket
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         "game-ticket/",
			bindResponse: &res,
			assertStatus: http.StatusOK,
		})

		claims := parseTicket(t, res.Ticket, pub)
		assert.Equal(t, user.ID.String(), claims.Subject)
		assert.Equal(t, user.Username, claims.Username)
		assert.NotEmpty(t, claims.ID)
		assert.WithinDuration(t, time.Now().Add(time.Minute), claims.ExpiresAt.Time, 5*time.Second)
		assert.WithinDuration(t, claims.ExpiresAt.Time, res.ExpiresAt, time.Second)
	})

	t.Run("each ticket has its own ID", func(t *testing.T) {
		var a, b response.GameTicket
		Request(t, RequestArgs{method: http.MethodPost, path: "game-ticket/", bindResponse: &a, assertStatus: http.StatusOK})
		Request(t, RequestArgs{method: http.MethodPost, path: "game-ticket/", bindResponse: &b, assertStatus: http.StatusOK})

		assert.NotEqual(t, parseTicket(t, a.Ticket, pub).ID, parseTicket(t, b.Ticket, pub).ID)
	})

	t.Run("accepts the session token as a bearer token", func(t *testing.T) {
		token := authToken
		withoutCookieAuth(t)

		var res response.GameTicket
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         "game-ticket/",
			bearerToken:  token,
			bindResponse: &res,
			assertStatus: http.StatusOK,
		})

		assert.Equal(t, user.ID.String(), parseTicket(t, res.Ticket, pub).Subject)
	})

	t.Run("requires authentication", func(t *testing.T) {
		withoutCookieAuth(t)

		Request(t, RequestArgs{method: http.MethodPost, path: "game-ticket/", assertStatus: http.StatusUnauthorized})
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         "game-ticket/",
			bearerToken:  "not-a-session-token",
			assertStatus: http.StatusUnauthorized,
		})
	})

	t.Run("requires a confirmed email", func(t *testing.T) {
		u := create(t, ds.User{EmailConfirmed: false})
		token := loginAs(t, u)
		t.Cleanup(func() { loginAs(t, user) })

		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         "game-ticket/",
			authToken:    token,
			assertStatus: http.StatusForbidden,
		})
	})

	t.Run("fails when no key is configured", func(t *testing.T) {
		app.Config().GameTicket.PrivateKey = ""

		Request(t, RequestArgs{method: http.MethodPost, path: "game-ticket/", assertStatus: http.StatusInternalServerError})
	})
}

func TestGameTicketParty(t *testing.T) {
	pub := withGameTicketKey(t)
	loginAsNewUser(t)

	issue := func(t *testing.T, body any, status int) *gameticket.Claims {
		t.Helper()

		var res response.GameTicket
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         "game-ticket/",
			body:         body,
			bindResponse: &res,
			assertStatus: status,
		})
		if status != http.StatusOK {
			return nil
		}

		return parseTicket(t, res.Ticket, pub)
	}

	t.Run("carries the default party without party_id", func(t *testing.T) {
		claims := issue(t, nil, http.StatusOK)

		require.NotNil(t, claims.Party)
		assert.Equal(t, party.Default(), *claims.Party)
	})

	t.Run("carries the chosen party", func(t *testing.T) {
		p := fillParty(t, createParty(t).ID)

		var renamed ds.Party
		saveUnit(t, p.ID, 1, func() request.SaveUnit {
			r := unitRequest(party.Default().Units[0])
			r.Name = "Basil"
			return r
		}(), http.StatusOK, &renamed)

		claims := issue(t, request.CreateGameTicket{PartyID: p.ID}, http.StatusOK)

		require.NotNil(t, claims.Party)
		assert.Equal(t, renamed.Snapshot(), *claims.Party)
		assert.Equal(t, "Basil", claims.Party.Units[0].Name)
	})

	t.Run("refuses a party that is not ready", func(t *testing.T) {
		p := createParty(t)
		issue(t, request.CreateGameTicket{PartyID: p.ID}, http.StatusUnprocessableEntity)
	})

	t.Run("refuses someone else's party", func(t *testing.T) {
		p := createParty(t)
		loginAsNewUser(t)

		issue(t, request.CreateGameTicket{PartyID: p.ID}, http.StatusNotFound)
		issue(t, request.CreateGameTicket{PartyID: ds.NewID()}, http.StatusNotFound)
	})
}
