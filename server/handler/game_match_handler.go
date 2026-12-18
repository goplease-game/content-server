package handler

import (
	"net/http"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
)

// CreateGameMatch stores a finished match reported by the game server.
//
//	@ID			CreateGameMatch
//	@Summary	Report a finished match (game server only)
//	@Tags		game-server
//	@Accept		json
//	@Produce	json
//	@Param		report	body		request.CreateGameMatch	true	"Match report"
//	@Success	200		{object}	response.CreateGameMatch
//	@Failure	400		{object}	Error
//	@Failure	401		{object}	Error
//	@Failure	422		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/gs/matches/ [post]
//	@Security	GameServerAuth
func (h *Handler) CreateGameMatch(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "CreateGameMatch")
	defer span.End()

	var req request.CreateGameMatch
	res := handleJSON(w, r, &req)
	if res.Aborted() {
		return
	}

	created, err := h.service.CreateGameMatch(ctx, req.ToGameMatch())
	if err != nil {
		res.Abort(err)
		return
	}

	res.jsonOK(response.CreateGameMatch{Created: created})
}

// Leaderboard returns the top 10 of the given period, ranked by each user's
// best ranked win. For a signed-in user (session cookie or bearer token) it
// also returns their own place in "me", even when it is outside the top.
//
//	@ID			Leaderboard
//	@Summary	Get leaderboard
//	@Tags		matches
//	@Produce	json
//	@Param		type	path		string	true	"Period"	Enums(today, week, month, year)
//	@Success	200		{object}	ds.Leaderboard
//	@Failure	400		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/leaderboard/{type}/ [get]
func (h *Handler) Leaderboard(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "Leaderboard")
	defer span.End()

	me := ds.NilID
	if u := ds.UserFromContext(ctx); u != nil {
		me = u.ID
	}

	data, err := h.service.Leaderboard(ctx, ds.LeaderboardType(r.PathValue("type")), me)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, data)
}

// EndlessLeaderboard returns the top 10 of the given period, ranked by each
// user's best endless run. For a signed-in user (session cookie or bearer
// token) it also returns their own place in "me", even when it is outside
// the top.
//
//	@ID			EndlessLeaderboard
//	@Summary	Get endless leaderboard
//	@Tags		matches
//	@Produce	json
//	@Param		type	path		string	true	"Period"	Enums(today, week, month, year)
//	@Success	200		{object}	ds.Leaderboard
//	@Failure	400		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/leaderboard/endless/{type}/ [get]
func (h *Handler) EndlessLeaderboard(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "EndlessLeaderboard")
	defer span.End()

	me := ds.NilID
	if u := ds.UserFromContext(ctx); u != nil {
		me = u.ID
	}

	data, err := h.service.EndlessLeaderboard(ctx, ds.LeaderboardType(r.PathValue("type")), me)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, data)
}

// FilterUserMatches returns a page of a user's match history, newest first.
//
//	@ID			FilterUserMatches
//	@Summary	Get user's match history
//	@Tags		matches
//	@Produce	json
//	@Param		id		path		string						true	"User ID"
//	@Param		params	query		request.FilterUserMatches	false	"Query parameters"
//	@Success	200		{object}	response.FilterUserMatches
//	@Failure	400		{object}	Error
//	@Failure	404		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/users/{id}/matches/ [get]
func (h *Handler) FilterUserMatches(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "FilterUserMatches")
	defer span.End()

	userID, err := idFromPath(r)
	if err != nil {
		Abort(w, r, app.ErrBadRequest("invalid user id"))
		return
	}

	var req request.FilterUserMatches
	bindQuery(r, &req)

	matches, count, err := h.service.FilterUserMatches(ctx, ds.MatchesFilter{
		UserID:    userID,
		Page:      req.Page,
		PerPage:   req.PerPage,
		WithCount: true,
	})
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, response.NewFilterUserMatches(matches, count))
}

// GetGameMatch returns a ranked match or an endless run with both sides'
// results and the parties they fielded, as they were at the match start.
//
//	@ID			GetGameMatch
//	@Summary	Get a ranked match or an endless run
//	@Tags		matches
//	@Produce	json
//	@Param		id	path		string	true	"Match ID"
//	@Success	200	{object}	ds.GameMatch
//	@Failure	400	{object}	Error
//	@Failure	404	{object}	Error
//	@Failure	500	{object}	Error
//	@Router		/matches/{id}/ [get]
func (h *Handler) GetGameMatch(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "GetGameMatch")
	defer span.End()

	id, err := idFromPath(r)
	if err != nil {
		Abort(w, r, app.ErrBadRequest("invalid match id"))
		return
	}

	m, err := h.service.GetGameMatch(ctx, id)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, m)
}
