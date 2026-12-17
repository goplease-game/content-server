package endpoint

// ProtectedAPIEndpoints registers API routes that require authentication.
func (r *Router) ProtectedAPIEndpoints() {
	r.POST("/users/email-confirmation-code/", r.handler.SendEmailConfirmationCode)

	r.Use(r.mw.EmailMustBeConfirmed)

	// users
	r.PUT("/users/password/", r.handler.ChangePassword)
	r.POST("/users/email/", r.handler.RequestEmailChange)
	r.PUT("/users/email/", r.handler.ConfirmEmailChange)
	r.PUT("/users/username/", r.handler.ChangeUsername)
	r.DELETE("/users/", r.handler.DeleteUser)

	// pages
	r.POST("/pages/", r.handler.CreatePage)
	r.Group("/pages/{id}/", r.mw.RequestPage).
		PUT("/", r.handler.UpdatePage).
		GET("/edit/", r.handler.GetPageEditState)

	// files
	r.POST("/files/", r.handler.UploadFile)
	r.DELETE("/files/{id}/", r.handler.DeleteFile)

	// change requests
	r.Group("/change-requests/", r.mw.AdminOnly).
		GET("/", r.handler.FilterChangeRequests).
		PUT("/{id}/apply/", r.handler.ApplyChangeRequest).
		PUT("/{id}/reject/", r.handler.RejectChangeRequest)

	// feedback players sent; they send it through the public API
	r.Group("/feedback/", r.mw.AdminOnly).
		GET("/", r.handler.FilterUserFeedback).
		PATCH("/{id}/", r.handler.UpdateUserFeedback)

	// posts; players read them through the public API
	r.Group("/posts/", r.mw.AdminOnly).
		POST("/", r.handler.CreatePost).
		POST("/preview/", r.handler.PreviewPostBody).
		PATCH("/{id}/", r.handler.UpdatePost).
		DELETE("/{id}/", r.handler.DeletePost)

	r.POST("/device-auth/{code}/approve/", r.handler.ApproveDeviceAuthRequest)
	r.POST("/device-auth/{code}/deny/", r.handler.DenyDeviceAuthRequest)

	// parties
	r.GET("/parties/", r.handler.ListUserParties)
	r.POST("/parties/", r.handler.CreateParty)
	r.Group("/parties/{id}/").
		GET("/", r.handler.GetUserParty).
		PATCH("/", r.handler.UpdateParty).
		DELETE("/", r.handler.DeleteParty).
		PUT("/units/{slot}/", r.handler.SaveUnit).
		DELETE("/units/{slot}/", r.handler.ClearUnit)

	// game server
	r.POST("/game-ticket/", r.handler.CreateGameTicket)
}
