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
	UserID ID `json:"user_id,omitzero"`
	// Username is who sent it, when read with its sender; empty for a guest.
	Username string         `json:"username,omitempty"`
	Text     string         `json:"text"`
	Source   FeedbackSource `json:"source"`
	// MatchID is the game server's arena ID when sent from a match.
	MatchID       string    `json:"match_id,omitempty"`
	ClientVersion string    `json:"client_version,omitempty"`
	OS            string    `json:"os,omitempty"`
	CreatedAt     time.Time `json:"created_at"`

	// GameLogID is the file with the match's game log as JSON, when the
	// player sent it from a match; nil otherwise.
	GameLogID ID `json:"game_log_id,omitzero"`
	// ScreenshotID is the file with a PNG of the game, when the player sent
	// it from a match; nil otherwise.
	ScreenshotID ID `json:"screenshot_id,omitzero"`

	// MailedAt is when the feedback was mailed to the team; nil until it was.
	MailedAt *time.Time `json:"mailed_at,omitempty"`
	// MailError is why mailing it failed; empty unless it did.
	MailError string `json:"mail_error,omitempty"`
	// Resolved is true once the team has dealt with the feedback.
	Resolved bool `json:"resolved"`
}

// GameLogEntry is a line of a match's game log, as the game shows it.
type GameLogEntry struct {
	Time time.Time `json:"time"`
	// Kind is what the line is about, such as system or action.
	Kind string `json:"kind"`
	// Text is the server's text, with tags naming units and players by ID.
	Text string `json:"text"`
}

// UserFeedbackFilter is used to filter and paginate feedback, newest first.
type UserFeedbackFilter struct {
	Page    int
	PerPage int
	// Source keeps only feedback sent from there; empty keeps all.
	Source FeedbackSource
	// Search keeps only feedback whose text contains it, case ignored.
	Search string
	// Resolved keeps only resolved feedback if true, only unresolved if
	// false; nil keeps all.
	Resolved  *bool
	WithCount bool
}
