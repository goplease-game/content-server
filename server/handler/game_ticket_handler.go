package handler

import (
	"net/http"

	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
)

// CreateGameTicket issues a short-lived ticket for the current user.
// The client passes it to the game server when connecting; the game server
// verifies it locally and takes the user ID, username and party from it.
// The body is optional: without party_id the user plays the default party.
//
//	@ID			CreateGameTicket
//	@Summary	Get a ticket for connecting to the game server
//	@Tags		game-server
//	@Accept		json
//	@Produce	json
//	@Param		request	body		request.CreateGameTicket	false	"Party to play"
//	@Success	200		{object}	response.GameTicket
//	@Failure	401		{object}	Error
//	@Failure	403		{object}	Error
//	@Failure	404		{object}	Error	"The party does not exist or is not the user's"
//	@Failure	422		{object}	Error	"The party is not ready for battle"
//	@Failure	500		{object}	Error
//	@Router		/game-ticket/ [post]
//	@Security	ApiKeyAuth
func (h *Handler) CreateGameTicket(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "CreateGameTicket")
	defer span.End()

	var req request.CreateGameTicket
	user, res := handleAuthorizedJSON(w, r, &req)
	if res.Aborted() {
		return
	}

	ticket, expiresAt, err := h.service.IssueGameTicket(ctx, user, req.PartyID)
	if err != nil {
		res.Abort(err)
		return
	}

	jsonOK(w, response.GameTicket{Ticket: ticket, ExpiresAt: expiresAt})
}
