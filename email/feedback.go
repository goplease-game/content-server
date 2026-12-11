package email

import "time"

// Feedback is feedback a player sent from the game, mailed to the team.
type Feedback struct {
	Text          string
	Source        string
	MatchID       string
	ClientVersion string
	OS            string
	CreatedAt     time.Time
	// Username and UserEmail are the sender's; empty for a guest.
	Username  string
	UserEmail string

	// GameLog is the game log as JSON and Screenshot a PNG, attached when
	// sent. Their URLs are where they are kept.
	GameLog       []byte
	GameLogURL    string
	Screenshot    []byte
	ScreenshotURL string
}

// Subject returns the email subject for new feedback.
func (Feedback) Subject() string {
	return "New Feedback"
}

// TemplateName returns the name of the email template used for this message.
func (Feedback) TemplateName() string {
	return "feedback"
}

// Variables returns the template variables used to render the email body.
func (f Feedback) Variables() map[string]any {
	return map[string]any{
		"text":           f.Text,
		"source":         f.Source,
		"match_id":       f.MatchID,
		"client":         f.client(),
		"created_at":     f.CreatedAt.UTC().Format(time.RFC3339),
		"username":       f.Username,
		"user_email":     f.UserEmail,
		"game_log_url":   f.GameLogURL,
		"screenshot_url": f.ScreenshotURL,
	}
}

// Attachments returns the game log and the screenshot, those that were sent.
func (f Feedback) Attachments() []Attachment {
	var files []Attachment
	if len(f.GameLog) > 0 {
		files = append(files, Attachment{Name: "game-log.json", Data: f.GameLog})
	}
	if len(f.Screenshot) > 0 {
		files = append(files, Attachment{Name: "screenshot.png", Data: f.Screenshot})
	}

	return files
}

// client is the client's build and the system it runs on, as
// "{build} @ {OS}"; "unknown" for what the client did not tell.
func (f Feedback) client() string {
	build, os := f.ClientVersion, f.OS
	if build == "" {
		build = "unknown"
	}
	if os == "" {
		os = "unknown"
	}

	return build + " @ " + os
}
