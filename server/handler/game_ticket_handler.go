package handler

import (
	"net/http"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/server/response"
)

// CreateGameTicket issues a short-lived ticket for the current user.
// The client passes it to the game server when connecting; the game server
// verifies it locally and takes the user ID and username from it.
//
//	@ID			CreateGameTicket
//	@Summary	Get a ticket for connecting to the game server
//	@Tags		game-server
//	@Produce	json
//	@Success	200	{object}	response.GameTicket
//	@Failure	401	{object}	Error
//	@Failure	403	{object}	Error
//	@Failure	500	{object}	Error
//	@Router		/game-ticket/ [post]
//	@Security	ApiKeyAuth
func (h *Handler) CreateGameTicket(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "CreateGameTicket")
	defer span.End()

	user := ds.UserFromContext(ctx)
	if user == nil {
		Abort(w, r, app.ErrUnauthorized())
		return
	}

	ticket, expiresAt, err := h.service.IssueGameTicket(ctx, user)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, response.GameTicket{Ticket: ticket, ExpiresAt: expiresAt})
}
