package handler

import (
	"net/http"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/service"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
)

// canSeeScheduledPosts reports whether the request may see posts not
// published yet: only an admin may ask for it.
func canSeeScheduledPosts(r *http.Request, asked bool) (bool, error) {
	if !asked {
		return false, nil
	}

	user := ds.UserFromContext(r.Context())
	if user == nil || !user.IsAdmin {
		return false, app.ErrUnauthorized()
	}

	return true, nil
}

// FilterPosts lists the posts players see, newest published first.
// An admin can list the entries scheduled ahead too.
//
//	@ID			FilterPosts
//	@Summary	List posts
//	@Tags		posts
//	@Produce	json
//	@Param		params	query		request.FilterPosts	false	"Query parameters"
//	@Success	200		{object}	response.FilterPosts
//	@Failure	401		{object}	Error	"Scheduled asked by not an admin"
//	@Failure	422		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/posts/ [get]
func (h *Handler) FilterPosts(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "FilterPosts")
	defer span.End()

	var req request.FilterPosts
	bindQuery(r, &req)

	if req.Kind != "" && !req.Kind.Valid() {
		Abort(w, r, app.InputError{"kind": "must be announcement or changelog"})
		return
	}

	scheduled, err := canSeeScheduledPosts(r, req.Scheduled)
	if err != nil {
		Abort(w, r, err)
		return
	}

	// A negative page size would list all of it.
	perPage := max(req.PerPage, 0)

	data, count, err := h.service.FilterPosts(ctx, ds.PostFilter{
		Page:          req.Page,
		PerPage:       perPage,
		Kind:          req.Kind,
		WithScheduled: scheduled,
		WithCount:     true,
	})
	if err != nil {
		Abort(w, r, err)
		return
	}

	if data == nil {
		data = []ds.Post{}
	}

	jsonOK(w, response.FilterPosts{
		Data:  data,
		Count: count,
	})
}

// GetPost returns a post players see. An admin can get one
// scheduled ahead too.
//
//	@ID			GetPost
//	@Summary	Get a post
//	@Tags		posts
//	@Produce	json
//	@Param		id		path		string					true	"Post ID"
//	@Param		params	query		request.GetPost	false	"Query parameters"
//	@Success	200		{object}	ds.Post
//	@Failure	401		{object}	Error	"Scheduled asked by not an admin"
//	@Failure	404		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/posts/{id}/ [get]
func (h *Handler) GetPost(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "GetPost")
	defer span.End()

	id, err := idFromPath(r)
	if err != nil {
		Abort(w, r, app.ErrNotFound("post not found"))
		return
	}

	var req request.GetPost
	bindQuery(r, &req)

	scheduled, err := canSeeScheduledPosts(r, req.Scheduled)
	if err != nil {
		Abort(w, r, err)
		return
	}

	e, err := h.service.GetPost(ctx, id, scheduled)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, e)
}

// CreatePost writes a post.
//
//	@ID			CreatePost
//	@Summary	Create a post
//	@Tags		posts
//	@Accept		json
//	@Produce	json
//	@Param		request	body		request.CreatePost	true	"Request body"
//	@Success	201		{object}	ds.Post
//	@Failure	400		{object}	Error	"Malformed JSON"
//	@Failure	401		{object}	Error	"Not an admin"
//	@Failure	422		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/posts/ [post]
//	@Security	ApiKeyAuth
func (h *Handler) CreatePost(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "CreatePost")
	defer span.End()

	var req request.CreatePost
	err := bindJSON(r, &req)
	if err != nil {
		Abort(w, r, app.ErrBadRequest("Invalid JSON: %v", err))
		return
	}

	e, err := h.service.CreatePost(ctx, service.PostInput{
		Kind:      &req.Kind,
		Title:     &req.Title,
		Body:      &req.Body,
		Version:   &req.Version,
		Highlight: &req.Highlight,
		Published: req.Published,
	})
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonCreated(w, e)
}

// PreviewPostBody renders a post's Markdown body into the HTML the
// game client draws, so an admin sees it before saving.
//
//	@ID			PreviewPostBody
//	@Summary	Render a post's body
//	@Tags		posts
//	@Accept		json
//	@Produce	json
//	@Param		request	body		request.PreviewPostBody	true	"Request body"
//	@Success	200		{object}	response.PreviewPostBody
//	@Failure	400		{object}	Error	"Malformed JSON"
//	@Failure	401		{object}	Error	"Not an admin"
//	@Failure	422		{object}	Error	"What the client cannot draw"
//	@Failure	500		{object}	Error
//	@Router		/posts/preview/ [post]
//	@Security	ApiKeyAuth
func (h *Handler) PreviewPostBody(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "PreviewPostBody")
	defer span.End()

	var req request.PreviewPostBody
	err := bindJSON(r, &req)
	if err != nil {
		Abort(w, r, app.ErrBadRequest("Invalid JSON: %v", err))
		return
	}

	html, err := h.service.RenderPostBody(ctx, req.Body)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, response.PreviewPostBody{HTML: html})
}

// UpdatePost changes the fields of a post that are sent.
//
//	@ID			UpdatePost
//	@Summary	Update a post
//	@Tags		posts
//	@Accept		json
//	@Produce	json
//	@Param		id		path		string					true	"Post ID"
//	@Param		request	body		request.UpdatePost	true	"Request body"
//	@Success	200		{object}	ds.Post
//	@Failure	400		{object}	Error	"Malformed JSON"
//	@Failure	401		{object}	Error	"Not an admin"
//	@Failure	404		{object}	Error
//	@Failure	422		{object}	Error
//	@Failure	500		{object}	Error
//	@Router		/posts/{id}/ [patch]
//	@Security	ApiKeyAuth
func (h *Handler) UpdatePost(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "UpdatePost")
	defer span.End()

	id, err := idFromPath(r)
	if err != nil {
		Abort(w, r, app.ErrNotFound("post not found"))
		return
	}

	var req request.UpdatePost
	err = bindJSON(r, &req)
	if err != nil {
		Abort(w, r, app.ErrBadRequest("Invalid JSON: %v", err))
		return
	}

	e, err := h.service.UpdatePost(ctx, id, service.PostInput{
		Kind:      req.Kind,
		Title:     req.Title,
		Body:      req.Body,
		Version:   req.Version,
		Highlight: req.Highlight,
		Published: req.Published,
	})
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonOK(w, e)
}

// DeletePost removes a post for good.
//
//	@ID			DeletePost
//	@Summary	Delete a post
//	@Tags		posts
//	@Produce	json
//	@Param		id	path		string	true	"Post ID"
//	@Success	200	{object}	response.Status
//	@Failure	401	{object}	Error	"Not an admin"
//	@Failure	404	{object}	Error
//	@Failure	500	{object}	Error
//	@Router		/posts/{id}/ [delete]
//	@Security	ApiKeyAuth
func (h *Handler) DeletePost(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "DeletePost")
	defer span.End()

	id, err := idFromPath(r)
	if err != nil {
		Abort(w, r, app.ErrNotFound("post not found"))
		return
	}

	err = h.service.DeletePost(ctx, id)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonSuccess(w)
}
