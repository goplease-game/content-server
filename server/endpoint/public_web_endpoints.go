package endpoint

// PublicWebEndpoints registers all public-facing web endpoints that do not require authentication.
func (r *Router) PublicWebEndpoints() {
	r.GET("/", r.handler.Home)
	r.GET("/updates/", r.handler.UpdatesView)

	// User authentication and registration
	r.GET("/users/sign-up/", r.handler.UserSignUpView)
	r.GET("/users/sign-in/", r.handler.UserSignInView)

	r.GET("/password-reset/", r.handler.PasswordResetRequestView)
	r.GET("/password-reset/{token}/", r.handler.PasswordResetConfirmView)

	// auth
	r.GET("/auth/{provider}/", r.handler.OAuthStart)
	r.GET("/auth/{provider}/callback/", r.handler.OAuthComplete)

	// device auth
	r.GET("/device-auth/{code}/", r.handler.AuthDeviceStart)

	// files
	r.Group("files/{id}").
		GET("/", r.handler.RenderFile)
	// GET("/dl/", r.handler.DownloadFile)

	// activity log
	r.GET("/activity-log/", r.handler.FilterEventLogsView)
}
