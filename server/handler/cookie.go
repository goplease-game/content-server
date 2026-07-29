package handler

import (
	"net/http"
	"time"

	"github.com/goplease-game/content-server/app"
)

const (
	sessionCookieName    = "session"
	deviceAuthCookieName = "device_auth_code"
)

// setSessionCookie sets the user authentication token as an HTTP-only, secure, same-site cookie.
func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, NewSessionCookie(token))
}

// setDeviceAuthCookie sets the device auth request ID cookie.
func setDeviceAuthCookie(w http.ResponseWriter, code string) {
	ttl := time.Duration(app.Config().DeviceAuthTTLMinutes) * time.Minute

	http.SetCookie(w, &http.Cookie{
		Name:     deviceAuthCookieName,
		Value:    code,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

// deleteDeviceAuthCookie removes device auth cookie.
func deleteDeviceAuthCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     deviceAuthCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

// NewSessionCookie creates and returns a new session cookie.
func NewSessionCookie(token string) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   60 * 60 * app.Config().Session.DurationHours,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

// clearSessionCookie sets an expired cookie with the session name to effectively remove it from the client.
func clearSessionCookie(w http.ResponseWriter) {
	cookie := http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   0,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}

	http.SetCookie(w, &cookie)
}

// GetSessionFromCookie retrieves the authentication token string from the request cookies.
func GetSessionFromCookie(r *http.Request) string {
	cookie, _ := r.Cookie(sessionCookieName)
	if cookie != nil {
		return cookie.Value
	}

	return ""
}
