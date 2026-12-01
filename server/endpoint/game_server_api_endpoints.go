package endpoint

// GameServerAPIEndpoints registers API routes for game server.
func (r *Router) GameServerAPIEndpoints() {
	r.Group("gs", r.mw.GameServerAuth).
		POST("/matches/", r.handler.CreateGameMatch)
}
