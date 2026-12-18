package endpoint

// PublicAPIEndpoints registers all publicly accessible API routes.
func (r *Router) PublicAPIEndpoints() {
	r.GameServerAPIEndpoints()

	r.GET("status/", r.handler.ServerStatus)

	r.GET("leaderboard/{type}/", r.handler.Leaderboard)
	r.GET("leaderboard/endless/{type}/", r.handler.EndlessLeaderboard)
	r.GET("matches/{id}/", r.handler.GetGameMatch)

	// parties
	r.GET("abilities/", r.handler.ListAbilities)
	r.GET("parties/default/", r.handler.GetDefaultParty)

	// feedback: guests can send it too
	r.POST("feedback/", r.handler.CreateUserFeedback)

	// posts: admins write them through the protected API
	r.Group("posts").
		GET("/", r.handler.FilterPosts).
		GET("/{id}/", r.handler.GetPost)

	// users
	r.Group("users").
		POST("sign-up/", r.handler.UserSignUp).
		POST("sign-in/", r.handler.UserSignIn).
		POST("confirm-email/", r.handler.ConfirmEmail).
		POST("password-reset-request/", r.handler.PasswordResetRequest).
		POST("password-reset/", r.handler.PasswordResetConfirm).
		GET("{id}/matches/", r.handler.FilterUserMatches)

	// files
	r.Group("files").
		GET("{id}/", r.handler.GetFileMetadata)

	// topics
	r.GET("/topics/", r.handler.FilterTopics)

	// event logs
	r.Group("event-logs").
		GET("/", r.handler.FilterEventLogs).
		GET("/{id}/changes/", r.handler.EventLogChanges)

	// change requests
	r.Group("/change-requests/").
		GET("/{id}/diff/", r.handler.GetChangeRequestDiff)

	// device auth
	r.POST("/device-auth/code/", r.handler.CreateDeviceAuthRequest)
	r.POST("/device-auth/consume/", r.handler.ConsumeDeviceAuthRequest)
}
