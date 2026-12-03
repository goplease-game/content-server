package handler

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/frontend/layout"
	"github.com/goplease-game/content-server/frontend/page"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
	"github.com/mileusna/useragent"
)

const goPleaseClientUAPrefix = "goplease-client"

// CreateDeviceAuthRequest creates a new device authorization request and
// returns its device_code/user_code pair for the polling client to use.
func (h *Handler) CreateDeviceAuthRequest(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "CreateDeviceAuthRequest")
	defer span.End()

	clientInfo := clientInfoFromRequest(r)
	req, err := h.service.CreateDeviceAuthRequest(ctx, clientInfo)
	if err != nil {
		Abort(w, r, err)
		return
	}

	resp := response.NewDeviceAuth{
		DeviceCode:      req.DeviceCode,
		UserCode:        req.UserCode,
		VerificationURI: fmt.Sprintf("%s/device-auth/%s/", app.Config().Server.Addr, req.UserCode),
	}

	jsonOK(w, resp)
}

// ConsumeDeviceAuthRequest is polled by the client using its device_code to
// check whether the request has been approved, and to receive a session
// token once it has.
func (h *Handler) ConsumeDeviceAuthRequest(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "ConsumeDeviceAuthRequest")
	defer span.End()

	var req request.ConsumeDeviceAuthRequest

	res := handleJSON(w, r, &req)
	if res.Aborted() {
		return
	}

	authReq, err := h.service.ConsumeDeviceAuthRequest(ctx, req.Code)
	if err != nil {
		res.Abort(err)
		return
	}

	res.jsonOK(authReq)
}

// ApproveDeviceAuthRequest grants the device request identified by the
// user_code in the URL to the currently authenticated user. Requires an
// active session.
func (h *Handler) ApproveDeviceAuthRequest(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "ApproveDeviceAuthRequest")
	defer span.End()

	user := ds.UserFromContext(ctx)
	if user == nil {
		Abort(w, r, app.ErrUnauthorized())
		return
	}

	code := r.PathValue("code")
	err := h.service.ApproveDeviceAuthRequest(ctx, code, user.ID)
	if err != nil {
		Abort(w, r, err)
		return
	}

	deleteDeviceAuthCookie(w)

	jsonSuccess(w)
}

// DenyDeviceAuthRequest rejects the device request identified by the
// user_code in the URL on behalf of the currently authenticated user.
// Requires an active session.
func (h *Handler) DenyDeviceAuthRequest(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "DenyDeviceAuthRequest")
	defer span.End()

	user := ds.UserFromContext(ctx)
	if user == nil {
		Abort(w, r, app.ErrUnauthorized())
		return
	}

	code := r.PathValue("code")
	err := h.service.DenyDeviceAuthRequest(ctx, code, user.ID)
	if err != nil {
		Abort(w, r, err)
		return
	}

	deleteDeviceAuthCookie(w)

	jsonSuccess(w)
}

// AuthDeviceStart renders the device authorization landing page for the
// given user_code. If the visitor has no active session, it stashes the
// code in a cookie and shows the sign-in form; once authenticated, it shows
// the approve/deny confirmation page.
func (h *Handler) AuthDeviceStart(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "AuthDeviceStart")
	defer span.End()

	code := r.PathValue("code")
	req, err := h.service.FindDeviceAuthRequestByUserCode(ctx, code)
	if err != nil {
		Abort(w, r, err)
		return
	}

	user := ds.UserFromContext(ctx)
	if user == nil {
		setDeviceAuthCookie(w, code)
		RenderUserSignInPage(w, r, r.RequestURI)
		return
	}

	RenderTempl(r.Context(), w, layout.Default(layout.Data{
		Title: "Sign in to the game",
		Body:  page.DeviceAuthConfirm(req),
	}))
}

func clientInfoFromRequest(r *http.Request) string {
	const maxLen = 200
	truncate := func(s string) string {
		if len(s) <= maxLen {
			return s
		}
		return s[:maxLen] + "…"
	}

	ua := r.UserAgent()

	if strings.HasPrefix(ua, goPleaseClientUAPrefix) {
		return truncate(ua)
	}

	parsed := useragent.Parse(ua)
	return fmt.Sprintf("%s %s at %s", parsed.Name, parsed.Version, r.Host)
}
