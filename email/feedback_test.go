package email_test

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/goplease-game/content-server/email"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Feedback goes out with its game log and screenshot attached, and links
// to where they are kept.
func TestFeedbackAttachments(t *testing.T) {
	gameLog := []byte(`[{"time":"2026-12-10T12:00:01Z","kind":"system","text":"Game started."}]`)
	raw, err := email.ComposeRaw("mail@gopl.test", "team@gopl.test", email.Feedback{
		Text:          "units overlap",
		Source:        "match",
		CreatedAt:     time.Now(),
		GameLog:       gameLog,
		GameLogURL:    "https://gopl.test/files/1/",
		Screenshot:    []byte("\x89PNG fake"),
		ScreenshotURL: "https://gopl.test/files/2/",
	})
	require.NoError(t, err)

	assert.Contains(t, raw, "Subject: gopl: New Feedback")
	assert.Contains(t, raw, `filename="game-log.json"`)
	assert.Contains(t, raw, `filename="screenshot.png"`)
	// Base64 is wrapped into lines.
	flat := strings.ReplaceAll(raw, "\r\n", "")
	assert.Contains(t, flat, base64.StdEncoding.EncodeToString(gameLog))
	assert.Contains(t, flat, base64.StdEncoding.EncodeToString([]byte("\x89PNG fake")))
	assert.Contains(t, raw, "https://gopl.test/files/1/")
	assert.Contains(t, raw, "https://gopl.test/files/2/")
}

// What the player chose not to send is said so.
func TestFeedbackWithoutAttachments(t *testing.T) {
	raw, err := email.ComposeRaw("mail@gopl.test", "team@gopl.test", email.Feedback{
		Text: "hi", Source: "match", CreatedAt: time.Now(),
	})
	require.NoError(t, err)

	assert.Equal(t, 2, strings.Count(raw, "not sent"))
	assert.NotContains(t, raw, "Content-Disposition: attachment")
}

// The client is told as its build and system, what it did not tell as
// unknown.
func TestFeedbackClient(t *testing.T) {
	cases := []struct {
		build, os, want string
	}{
		{"abc123", "Microsoft Windows 11 Education", "abc123 @ Microsoft Windows 11 Education"},
		{"", "Linux", "unknown @ Linux"},
		{"abc123", "", "abc123 @ unknown"},
	}
	for _, c := range cases {
		vars := email.Feedback{ClientVersion: c.build, OS: c.os}.Variables()
		assert.Equal(t, c.want, vars["client"])
	}
}
