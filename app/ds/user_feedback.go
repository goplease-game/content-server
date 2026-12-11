package ds

import "time"

// UserFeedbackMaxLen is the most characters a feedback text can have.
const UserFeedbackMaxLen = 2000

// FeedbackSource tells where in the game feedback was sent from.
type FeedbackSource string

// Feedback sources.
const (
	FeedbackFromMainMenu FeedbackSource = "main_menu"
	FeedbackFromMatch    FeedbackSource = "match"
)

// Valid reports whether s is a known source.
func (s FeedbackSource) Valid() bool {
	return s == FeedbackFromMainMenu || s == FeedbackFromMatch
}

// UserFeedback is a free text a player sent from the game.
type UserFeedback struct {
	ID ID `json:"id"`
	// UserID is nil for a guest.
	UserID ID             `json:"-"`
	Text   string         `json:"text"`
	Source FeedbackSource `json:"source"`
	// MatchID is the game server's arena ID when sent from a match.
	MatchID       string    `json:"match_id,omitempty"`
	ClientVersion string    `json:"-"`
	OS            string    `json:"-"`
	CreatedAt     time.Time `json:"created_at"`

	// GameLogID is the file with the match's game log as JSON, when the
	// player sent it from a match; nil otherwise.
	GameLogID ID `json:"-"`
	// ScreenshotID is the file with a PNG of the game, when the player sent
	// it from a match; nil otherwise.
	ScreenshotID ID `json:"-"`
}

// GameLogEntry is a line of a match's game log, as the game shows it.
type GameLogEntry struct {
	Time time.Time `json:"time"`
	// Kind is what the line is about, such as system or action.
	Kind string `json:"kind"`
	// Text is the server's text, with tags naming units and players by ID.
	Text string `json:"text"`
}
