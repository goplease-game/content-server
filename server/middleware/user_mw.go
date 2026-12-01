package middleware

import (
	"net/http"
	"slices"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/frontend"
	"github.com/goplease-game/content-server/frontend/layout"
	"github.com/goplease-game/content-server/frontend/page"
	"github.com/goplease-game/content-server/server/handler"
)

// ResolveUser is a middleware that attempts to find a user's session token
// in an HTTP cookie or, failing that, in the "Authorization: Bearer" header,
// validate the token and the session, and if successful, adds the
// authenticated user and session objects to the request's context.
//
// The header is for native and browser game clients, which cannot rely on
// cookies. A bearer token that is not a session token (e.g. the game server
// token) is simply ignored here.
func (mw *Middleware) ResolveUser(next handler.Fn) handler.Fn {
	return func(w http.ResponseWriter, r *http.Request) {
		token := handler.GetSessionFromCookie(r)
		if token == "" {
			token = handler.GetAuthToken(r)
		}
		if token != "" {
			user, session, err := mw.service.GetUserAndSessionFromJWT(r.Context(), token)
			if err != nil {
				next(w, r)
				return
			}

			user.IsAdmin = slices.Contains(app.Config().Admins, user.ID.String())

			ctx := user.ToContext(r.Context())
			ctx = session.ToContext(ctx)

			err = mw.service.ProlongUserSession(ctx, session.ID)
			if err != nil {
				handler.Abort(w, r, err)
				return
			}

			r = r.WithContext(ctx)
		}

		next(w, r)
	}
}

// UserAuth is a middleware that enforces user authentication.
// For API (JSON) requests, it returns a JSON 401 Unauthorized error if the user is not authenticated.
// For all other requests (e.g., web pages), it renders login form.
func (mw *Middleware) UserAuth(next handler.Fn) handler.Fn {
	return func(w http.ResponseWriter, r *http.Request) {
		user := ds.UserFromContext(r.Context())

		if user == nil {
			if handler.ShouldServeJSON(r) {
				handler.Abort(w, r, app.ErrUnauthorized())
				return
			}

			redirectTo := r.URL.Path
			if redirectTo == "/users/logout/" {
				redirectTo = "/"
			}

			handler.RenderUserSignInPage(w, r, redirectTo)
			return
		}

		next(w, r)
	}
}

// EmailMustBeConfirmed blocks access for users with unconfirmed email addresses.
func (mw *Middleware) EmailMustBeConfirmed(next handler.Fn) handler.Fn {
	return func(w http.ResponseWriter, r *http.Request) {
		user := ds.UserFromContext(r.Context())

		if user == nil {
			handler.Abort(w, r, app.ErrUnauthorized())
			return
		}

		if user.EmailConfirmed {
			next(w, r)
			return
		}

		if handler.ShouldServeJSON(r) {
			handler.Abort(w, r, app.ErrForbidden("email not confirmed"))
			return
		}

		retryAfter, err := mw.service.GetConfirmationEmailRetryAfter(r.Context(), user.ID)
		if err != nil {
			handler.Abort(w, r, err)
			return
		}

		handler.RenderTempl(r.Context(), w, layout.Default(layout.Data{
			Title: "Email confirmation required",
			Body:  page.ConfirmEmailForm(int(retryAfter.Seconds())),
			User:  frontend.NewUser(user),
		}))
	}
}

// AdminOnly is a middleware that restricts access to admin users only.
func (mw *Middleware) AdminOnly(next handler.Fn) handler.Fn {
	return func(w http.ResponseWriter, r *http.Request) {
		user := ds.UserFromContext(r.Context())
		if user == nil || !user.IsAdmin {
			handler.Abort(w, r, app.ErrUnauthorized())
			return
		}

		next(w, r)
	}
}
