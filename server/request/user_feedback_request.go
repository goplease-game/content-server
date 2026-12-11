package request

import "github.com/goplease-game/content-server/app/ds"

// CreateUserFeedback is feedback a player sends from the game, as a
// multipart form: the fields are form values, the game log and the
// screenshot are files sent as they are.
type CreateUserFeedback struct {
	Text   string            `form:"text"`
	Source ds.FeedbackSource `form:"source" enums:"main_menu,match"`
	// MatchID is the game server's arena ID; only for source "match".
	MatchID string `form:"match_id"`
	// ClientVersion is the client's build (commit).
	ClientVersion string `form:"client_version"`
	// OS is the operating system the client runs on.
	OS string `form:"os"`
	// GameLog is the "game_log" file: the match's game log as a JSON array,
	// oldest line first, gzipped or not; only for source "match". A log
	// too long loses its first lines.
	GameLog []byte `form:"game_log"`
	// Screenshot is the "screenshot" file: a PNG image of the game; only
	// for source "match".
	Screenshot []byte `form:"screenshot"`
}
