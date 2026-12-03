package handler

import (
	"net/http"
	"strconv"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/service"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
)

// ListAbilities returns the abilities a unit can take, in catalog order.
//
//	@ID			ListAbilities
//	@Summary	Get the ability catalog
//	@Tags		parties
//	@Produce	json
//	@Success	200	{object}	response.Abilities
//	@Failure	500	{object}	Error
//	@Router		/abilities/ [get]
func (h *Handler) ListAbilities(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "ListAbilities")
	defer span.End()

	abilities, err := h.service.ListAbilities(ctx)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, response.Abilities{Abilities: abilities})
}

// GetDefaultParty returns the built-in party.
//
//	@ID			GetDefaultParty
//	@Summary	Get the default party
//	@Tags		parties
//	@Produce	json
//	@Success	200	{object}	ds.Party
//	@Failure	404	{object}	Error
//	@Failure	500	{object}	Error
//	@Router		/parties/default/ [get]
func (h *Handler) GetDefaultParty(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "GetDefaultParty")
	defer span.End()

	p, err := h.service.GetDefaultParty(ctx)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, p)
}

// ListUserParties returns the current user's parties, oldest first.
//
//	@ID			ListUserParties
//	@Summary	Get my parties
//	@Tags		parties
//	@Produce	json
//	@Success	200	{object}	response.UserParties
//	@Failure	401	{object}	Error
//	@Failure	500	{object}	Error
//	@Router		/parties/ [get]
//	@Security	ApiKeyAuth
func (h *Handler) ListUserParties(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "ListUserParties")
	defer span.End()

	user := ds.UserFromContext(ctx)
	if user == nil {
		Abort(w, r, app.ErrUnauthorized())
		return
	}

	parties, err := h.service.ListUserParties(ctx, user.ID)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, response.UserParties{Parties: parties, Limit: ds.MaxUserParties})
}

// CreateParty creates an empty party for the current user.
//
//	@ID			CreateParty
//	@Summary	Create a party
//	@Tags		parties
//	@Produce	json
//	@Success	201	{object}	ds.Party
//	@Failure	401	{object}	Error
//	@Failure	409	{object}	Error	"The user already has the maximum number of parties"
//	@Failure	500	{object}	Error
//	@Router		/parties/ [post]
//	@Security	ApiKeyAuth
func (h *Handler) CreateParty(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "CreateParty")
	defer span.End()

	user := ds.UserFromContext(ctx)
	if user == nil {
		Abort(w, r, app.ErrUnauthorized())
		return
	}

	p, err := h.service.CreateParty(ctx, user.ID)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonCreated(w, p)
}

// GetUserParty returns one of the current user's parties.
//
//	@ID			GetUserParty
//	@Summary	Get my party
//	@Tags		parties
//	@Produce	json
//	@Param		id	path		string	true	"Party ID"
//	@Success	200	{object}	ds.Party
//	@Failure	400	{object}	Error
//	@Failure	401	{object}	Error
//	@Failure	404	{object}	Error
//	@Failure	500	{object}	Error
//	@Router		/parties/{id}/ [get]
//	@Security	ApiKeyAuth
func (h *Handler) GetUserParty(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "GetUserParty")
	defer span.End()

	user, partyID, ok := partyRequest(w, r)
	if !ok {
		return
	}

	p, err := h.service.GetUserParty(ctx, user.ID, partyID)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, p)
}

// UpdateParty changes the name or description of one of the current
// user's parties.
//
//	@ID			UpdateParty
//	@Summary	Update my party
//	@Tags		parties
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string				true	"Party ID"
//	@Param		request	body		request.UpdateParty	true	"Fields to change"
//	@Success	200		{object}	ds.Party
//	@Failure	400		{object}	Error
//	@Failure	401		{object}	Error
//	@Failure	404		{object}	Error
//	@Failure	422		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/parties/{id}/ [patch]
//	@Security	ApiKeyAuth
func (h *Handler) UpdateParty(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "UpdateParty")
	defer span.End()

	user, partyID, ok := partyRequest(w, r)
	if !ok {
		return
	}

	var req request.UpdateParty
	res := handleJSON(w, r, &req)
	if res.Aborted() {
		return
	}

	p, err := h.service.UpdateParty(ctx, user.ID, partyID, service.PartyChanges{
		Name:        req.Name,
		Description: req.Description,
	})
	if err != nil {
		res.Abort(err)
		return
	}

	res.jsonOK(p)
}

// DeleteParty removes one of the current user's parties.
//
//	@ID			DeleteParty
//	@Summary	Delete my party
//	@Tags		parties
//	@Produce	json
//	@Param		id	path		string	true	"Party ID"
//	@Success	200	{object}	response.Status
//	@Failure	400	{object}	Error
//	@Failure	401	{object}	Error
//	@Failure	404	{object}	Error
//	@Failure	500	{object}	Error
//	@Router		/parties/{id}/ [delete]
//	@Security	ApiKeyAuth
func (h *Handler) DeleteParty(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "DeleteParty")
	defer span.End()

	user, partyID, ok := partyRequest(w, r)
	if !ok {
		return
	}

	err := h.service.DeleteParty(ctx, user.ID, partyID)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonSuccess(w)
}

// SaveUnit puts a unit into a slot of one of the current user's parties,
// replacing the unit that was there. Empty ability slots are allowed: they
// only keep the party from battle and show up in its problems.
//
//	@ID			SaveUnit
//	@Summary	Save a unit of my party
//	@Tags		parties
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string				true	"Party ID"
//	@Param		slot	path		int					true	"Unit slot, 1 to 6"
//	@Param		request	body		request.SaveUnit	true	"Unit"
//	@Success	200		{object}	ds.Party
//	@Failure	400		{object}	Error
//	@Failure	401		{object}	Error
//	@Failure	404		{object}	Error
//	@Failure	422		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/parties/{id}/units/{slot}/ [put]
//	@Security	ApiKeyAuth
func (h *Handler) SaveUnit(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "SaveUnit")
	defer span.End()

	user, partyID, ok := partyRequest(w, r)
	if !ok {
		return
	}

	slot, err := strconv.Atoi(r.PathValue("slot"))
	if err != nil {
		Abort(w, r, app.ErrBadRequest("invalid slot"))
		return
	}

	var req request.SaveUnit
	res := handleJSON(w, r, &req)
	if res.Aborted() {
		return
	}

	p, err := h.service.SaveUnit(ctx, user.ID, partyID, req.ToUnit(slot))
	if err != nil {
		res.Abort(err)
		return
	}

	res.jsonOK(p)
}

// ClearUnit empties a slot of one of the current user's parties.
//
//	@ID			ClearUnit
//	@Summary	Clear a unit slot of my party
//	@Tags		parties
//	@Produce	json
//	@Param		id		path		string	true	"Party ID"
//	@Param		slot	path		int		true	"Unit slot, 1 to 6"
//	@Success	200		{object}	ds.Party
//	@Failure	400		{object}	Error
//	@Failure	401		{object}	Error
//	@Failure	404		{object}	Error
//	@Failure	422		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/parties/{id}/units/{slot}/ [delete]
//	@Security	ApiKeyAuth
func (h *Handler) ClearUnit(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "ClearUnit")
	defer span.End()

	user, partyID, ok := partyRequest(w, r)
	if !ok {
		return
	}

	slot, err := strconv.Atoi(r.PathValue("slot"))
	if err != nil {
		Abort(w, r, app.ErrBadRequest("invalid slot"))
		return
	}

	p, err := h.service.ClearUnit(ctx, user.ID, partyID, slot)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, p)
}

// partyRequest takes the current user and the party ID from the request,
// aborting it when either is missing.
func partyRequest(w http.ResponseWriter, r *http.Request) (user *ds.User, partyID ds.ID, ok bool) {
	user = ds.UserFromContext(r.Context())
	if user == nil {
		Abort(w, r, app.ErrUnauthorized())
		return nil, ds.NilID, false
	}

	partyID, err := idFromPath(r)
	if err != nil {
		Abort(w, r, app.ErrBadRequest("invalid party id"))
		return nil, ds.NilID, false
	}

	return user, partyID, true
}
