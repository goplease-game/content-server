package api_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/service"
	"github.com/goplease-game/content-server/email"
	"github.com/goplease-game/content-server/file"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type feedbackRow struct {
	UserID        *ds.ID
	Text          string
	Source        string
	MatchID       *string
	ClientVersion string
	OS            string
}

func feedbackRowByID(t *testing.T, id ds.ID) feedbackRow {
	t.Helper()

	var row feedbackRow
	err := tt.DB.QueryRow(context.Background(), `
		SELECT user_id, text, source, match_id, client_version, os
		FROM user_feedback WHERE id = $1`, id,
	).Scan(&row.UserID, &row.Text, &row.Source, &row.MatchID, &row.ClientVersion, &row.OS)
	require.NoError(t, err)

	return row
}

// feedbackReq is feedback to send as the client does: a multipart form.
type feedbackReq struct {
	Text          string
	Source        ds.FeedbackSource
	MatchID       string
	ClientVersion string
	OS            string
	// GameLog is sent gzipped, as the client does; GameLogRaw as it is.
	GameLog    []ds.GameLogEntry
	GameLogRaw []byte
	Screenshot []byte
}

// form encodes req as a multipart form, returning its content type.
func (req feedbackReq) form(t *testing.T) (*bytes.Buffer, string) {
	t.Helper()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for name, value := range map[string]string{
		"text": req.Text, "source": string(req.Source),
		"match_id": req.MatchID, "client_version": req.ClientVersion, "os": req.OS,
	} {
		require.NoError(t, mw.WriteField(name, value))
	}

	gameLog := req.GameLogRaw
	if req.GameLog != nil {
		data, err := json.Marshal(req.GameLog)
		require.NoError(t, err)
		var zipped bytes.Buffer
		zw := gzip.NewWriter(&zipped)
		_, err = zw.Write(data)
		require.NoError(t, err)
		require.NoError(t, zw.Close())
		gameLog = zipped.Bytes()
	}
	for name, data := range map[string][]byte{"game_log": gameLog, "screenshot": req.Screenshot} {
		if data == nil {
			continue
		}
		w, err := mw.CreateFormFile(name, name)
		require.NoError(t, err)
		_, err = w.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, mw.Close())

	return &body, mw.FormDataContentType()
}

func sendFeedback(t *testing.T, req feedbackReq, status int, resp any) {
	t.Helper()

	body, contentType := req.form(t)
	Request(t, RequestArgs{
		method:       http.MethodPost,
		path:         "feedback/",
		bodyReader:   body,
		headers:      Headers{"User-Agent": "goplease-client on test", "Content-Type": contentType},
		bindResponse: resp,
		assertStatus: status,
	})
}
func TestCreateUserFeedback(t *testing.T) {
	loginAsNewUser(t)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text:          "  the archer is too strong  ",
		Source:        ds.FeedbackFromMatch,
		MatchID:       "arena-42",
		ClientVersion: "abc123",
		OS:            "Microsoft Windows 11 Education",
	}, http.StatusCreated, &fb)

	assert.Equal(t, "the archer is too strong", fb.Text)
	assert.Equal(t, ds.FeedbackFromMatch, fb.Source)
	assert.Equal(t, "arena-42", fb.MatchID)

	row := feedbackRowByID(t, fb.ID)
	require.NotNil(t, row.UserID)
	assert.Equal(t, authUser.ID, *row.UserID)
	assert.Equal(t, "the archer is too strong", row.Text)
	assert.Equal(t, "match", row.Source)
	require.NotNil(t, row.MatchID)
	assert.Equal(t, "arena-42", *row.MatchID)
	assert.Equal(t, "abc123", row.ClientVersion)
	assert.Equal(t, "Microsoft Windows 11 Education", row.OS)
}

func TestCreateUserFeedbackFromMainMenuDropsMatchID(t *testing.T) {
	loginAsNewUser(t)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text:    "nice game",
		Source:  ds.FeedbackFromMainMenu,
		MatchID: "arena-1",
	}, http.StatusCreated, &fb)

	assert.Nil(t, feedbackRowByID(t, fb.ID).MatchID)
}

func TestCreateUserFeedbackAsGuest(t *testing.T) {
	withoutCookieAuth(t)

	// All guests share one limit, which earlier runs could have used up.
	_, err := tt.DB.Exec(context.Background(), "DELETE FROM user_feedback WHERE user_id IS NULL")
	require.NoError(t, err)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text:   "can't log in",
		Source: ds.FeedbackFromMainMenu,
	}, http.StatusCreated, &fb)

	assert.Nil(t, feedbackRowByID(t, fb.ID).UserID)
}

func TestCreateUserFeedbackValidation(t *testing.T) {
	loginAsNewUser(t)

	cases := map[string]feedbackReq{
		"empty text":     {Text: "   ", Source: ds.FeedbackFromMainMenu},
		"text too long":  {Text: strings.Repeat("я", ds.UserFeedbackMaxLen+1), Source: ds.FeedbackFromMainMenu},
		"unknown source": {Text: "hi", Source: "lobby"},
		"no source":      {Text: "hi"},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			sendFeedback(t, req, http.StatusUnprocessableEntity, nil)
		})
	}

	// The longest text allowed goes through.
	sendFeedback(t, feedbackReq{
		Text:   strings.Repeat("я", ds.UserFeedbackMaxLen),
		Source: ds.FeedbackFromMainMenu,
	}, http.StatusCreated, nil)
}

func TestCreateUserFeedbackLimit(t *testing.T) {
	loginAsNewUser(t)

	req := feedbackReq{Text: "again", Source: ds.FeedbackFromMainMenu}
	for range 5 {
		sendFeedback(t, req, http.StatusCreated, nil)
	}
	sendFeedback(t, req, http.StatusTooManyRequests, nil)

	// Another user is not limited by the first one's feedback.
	loginAsNewUser(t)
	sendFeedback(t, req, http.StatusCreated, nil)
}

// feedbackAttachments returns the content of the files stored with the
// feedback: its game log and screenshot, nil when not sent.
func feedbackAttachments(t *testing.T, id ds.ID) (gameLog, screenshot []byte) {
	t.Helper()

	var logID, shotID *ds.ID
	err := tt.DB.QueryRow(context.Background(),
		"SELECT game_log_id, screenshot_id FROM user_feedback WHERE id = $1", id,
	).Scan(&logID, &shotID)
	require.NoError(t, err)

	return loadFeedbackFile(t, logID, ds.FilePurposeFeedbackGameLog),
		loadFeedbackFile(t, shotID, ds.FilePurposeFeedbackScreenshot)
}

// loadFeedbackFile returns the content of the file with id, which must be
// kept for purpose; nil for a nil id.
func loadFeedbackFile(t *testing.T, id *ds.ID, purpose ds.FilePurpose) []byte {
	t.Helper()
	if id == nil {
		return nil
	}

	ctx := context.Background()
	f, err := tt.Service.GetFileByID(ctx, *id)
	require.NoError(t, err)
	assert.Equal(t, purpose, f.Purpose)
	data, err := file.Load(ctx, f.Path)
	require.NoError(t, err)

	return data
}

// testGameLog returns a game log of n lines, new each time, like
// testPNG's images.
func testGameLog(n int) []ds.GameLogEntry {
	at := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	run := ds.NewID().String()
	entries := make([]ds.GameLogEntry, n)
	for i := range entries {
		entries[i] = ds.GameLogEntry{
			Time: at.Add(time.Duration(i) * time.Second),
			Kind: "action",
			Text: fmt.Sprintf("line %d of %s", i, run),
		}
	}

	return entries
}

// decodeGameLog parses a stored game log.
func decodeGameLog(t *testing.T, data []byte) []ds.GameLogEntry {
	t.Helper()

	var entries []ds.GameLogEntry
	require.NoError(t, json.Unmarshal(data, &entries))

	return entries
}

// testPNG returns a small PNG image, a new one each time: stored files are
// shared by content, and other tests delete theirs.
func testPNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	copy(img.Pix, ds.NewID().String())
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	return buf.Bytes()
}

func TestCreateUserFeedbackWithAttachments(t *testing.T) {
	loginAsNewUser(t)
	shot := testPNG(t)
	entries := testGameLog(3)
	entries[0].Text = `<player id="p1">you</player> connected ` + entries[0].Text

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text:       "units overlap",
		Source:     ds.FeedbackFromMatch,
		GameLog:    entries,
		Screenshot: shot,
	}, http.StatusCreated, &fb)

	gameLog, screenshot := feedbackAttachments(t, fb.ID)
	assert.Equal(t, entries, decodeGameLog(t, gameLog))
	// An entry a line, tags not escaped, to read it as it is.
	assert.Equal(t, len(entries)+2, bytes.Count(gameLog, []byte("\n")))
	assert.Contains(t, string(gameLog), `<player id=\"p1\">you</player>`)
	assert.Equal(t, shot, screenshot)
}

func TestCreateUserFeedbackWithoutAttachments(t *testing.T) {
	loginAsNewUser(t)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{Text: "hi", Source: ds.FeedbackFromMatch}, http.StatusCreated, &fb)

	gameLog, screenshot := feedbackAttachments(t, fb.ID)
	assert.Nil(t, gameLog)
	assert.Nil(t, screenshot)
}

// Only a match has a game log or a game to take a screenshot of.
func TestCreateUserFeedbackFromMainMenuDropsAttachments(t *testing.T) {
	loginAsNewUser(t)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text:       "nice game",
		Source:     ds.FeedbackFromMainMenu,
		GameLog:    testGameLog(1),
		Screenshot: testPNG(t),
	}, http.StatusCreated, &fb)

	gameLog, screenshot := feedbackAttachments(t, fb.ID)
	assert.Nil(t, gameLog)
	assert.Nil(t, screenshot)
}

// A long game log keeps its end, where the match was when sent.
func TestCreateUserFeedbackKeepsGameLogEnd(t *testing.T) {
	loginAsNewUser(t)
	// Lines of about 1 KB, together over what is kept and within what is
	// accepted.
	entries := gameLogOfSize(t, service.FeedbackGameLogMaxLen+32<<10)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text: "hi", Source: ds.FeedbackFromMatch, GameLog: entries,
	}, http.StatusCreated, &fb)

	gameLog, _ := feedbackAttachments(t, fb.ID)
	assert.LessOrEqual(t, len(gameLog), service.FeedbackGameLogMaxLen)
	kept := decodeGameLog(t, gameLog)
	require.NotEmpty(t, kept)
	assert.Less(t, len(kept), len(entries))
	assert.Equal(t, entries[len(entries)-len(kept):], kept)
}

// gameLogOfSize returns a game log of lines of about 1 KB, about size
// bytes of JSON together.
func gameLogOfSize(t *testing.T, size int) []ds.GameLogEntry {
	t.Helper()

	one := testGameLog(1)[0]
	one.Text += strings.Repeat("я", 500)
	line, err := json.Marshal(one)
	require.NoError(t, err)

	entries := testGameLog(size / (len(line) + 1))
	for i := range entries {
		entries[i].Text += strings.Repeat("я", 500)
	}

	return entries
}

// The client may send the game log gzipped or not.
func TestCreateUserFeedbackPlainGameLog(t *testing.T) {
	loginAsNewUser(t)
	entries := testGameLog(2)
	data, err := json.Marshal(entries)
	require.NoError(t, err)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text: "hi", Source: ds.FeedbackFromMatch, GameLogRaw: data,
	}, http.StatusCreated, &fb)

	gameLog, _ := feedbackAttachments(t, fb.ID)
	assert.Equal(t, entries, decodeGameLog(t, gameLog))
}

func TestCreateUserFeedbackGameLogValidation(t *testing.T) {
	loginAsNewUser(t)

	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	_, err := zw.Write(bytes.Repeat([]byte(" "), service.FeedbackGameLogUploadMaxLen+1))
	require.NoError(t, err)
	require.NoError(t, zw.Close())

	cases := map[string]feedbackReq{
		"not json":        {GameLogRaw: []byte("line 1\nline 2")},
		"not an array":    {GameLogRaw: []byte(`{"text":"hi"}`)},
		"broken gzip":     {GameLogRaw: []byte{0x1f, 0x8b, 1, 2, 3}},
		"too long":        {GameLog: gameLogOfSize(t, service.FeedbackGameLogUploadMaxLen+32<<10)},
		"too long zipped": {GameLogRaw: zipped.Bytes()},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			req.Text, req.Source = "hi", ds.FeedbackFromMatch
			sendFeedback(t, req, http.StatusUnprocessableEntity, nil)
		})
	}
}

// A screenshot of a large screen is kept, whatever the limits of images
// uploaded otherwise.
func TestCreateUserFeedbackLargeScreenshot(t *testing.T) {
	loginAsNewUser(t)
	shot := testPNGOfSize(t, 2560, 1440)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text: "hi", Source: ds.FeedbackFromMatch, Screenshot: shot,
	}, http.StatusCreated, &fb)

	_, screenshot := feedbackAttachments(t, fb.ID)
	assert.Equal(t, shot, screenshot)
}

// testPNGOfSize returns a w×h PNG unique to the call.
func testPNGOfSize(t *testing.T, w, h int) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	copy(img.Pix, ds.NewID().String())
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	return buf.Bytes()
}

// A request that is not a form, or too large, is refused as malformed.
func TestCreateUserFeedbackMalformed(t *testing.T) {
	loginAsNewUser(t)

	Request(t, RequestArgs{
		method:       http.MethodPost,
		path:         "feedback/",
		body:         map[string]string{"text": "hi", "source": "main_menu"},
		assertStatus: http.StatusBadRequest,
	})

	tooLarge := feedbackReq{
		Text: "hi", Source: ds.FeedbackFromMatch,
		Screenshot: make([]byte, service.FeedbackScreenshotMaxLen+service.FeedbackGameLogUploadMaxLen+64<<10),
	}
	sendFeedback(t, tooLarge, http.StatusBadRequest, nil)
}

func TestCreateUserFeedbackScreenshotValidation(t *testing.T) {
	loginAsNewUser(t)

	tooLarge := append(testPNG(t), make([]byte, service.FeedbackScreenshotMaxLen)...)
	cases := map[string][]byte{
		"not a png": []byte("GIF89a not a png at all"),
		"too large": tooLarge,
	}
	for name, shot := range cases {
		t.Run(name, func(t *testing.T) {
			sendFeedback(t, feedbackReq{
				Text: "hi", Source: ds.FeedbackFromMatch, Screenshot: shot,
			}, http.StatusUnprocessableEntity, nil)
		})
	}
}

// mailFeedbackTo makes feedback mailed to the returned address while the
// test runs.
func mailFeedbackTo(t *testing.T) string {
	t.Helper()

	to := "feedback-" + ds.NewID().String() + "@test.local"
	prev := tt.Conf.Email.FeedbackTo
	tt.Conf.Email.FeedbackTo = to
	t.Cleanup(func() { tt.Conf.Email.FeedbackTo = prev })

	return to
}

// sentFeedbackMail returns the feedback mailed to to, once the mail that
// goes in the background went.
func sentFeedbackMail(t *testing.T, to string) email.Feedback {
	t.Helper()

	tt.Service.Wait()
	c, err := email.LoadTestEmail(to)
	require.NoError(t, err)
	msg, ok := c.(email.Feedback)
	require.True(t, ok, "mailed %T, want email.Feedback", c)

	return msg
}

// feedbackMailStatus returns when the feedback was mailed and why it was
// not, each nil when not so.
func feedbackMailStatus(t *testing.T, id ds.ID) (mailedAt *time.Time, mailErr *string) {
	t.Helper()

	err := tt.DB.QueryRow(context.Background(),
		"SELECT mailed_at, mail_error FROM user_feedback WHERE id = $1", id,
	).Scan(&mailedAt, &mailErr)
	require.NoError(t, err)

	return mailedAt, mailErr
}

func TestCreateUserFeedbackIsMailed(t *testing.T) {
	to := mailFeedbackTo(t)
	loginAsNewUser(t)
	user := authUser
	shot := testPNG(t)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text:          "units overlap",
		Source:        ds.FeedbackFromMatch,
		MatchID:       "arena-1",
		ClientVersion: "abc123",
		OS:            "Linux",
		GameLog:       testGameLog(2),
		Screenshot:    shot,
	}, http.StatusCreated, &fb)
	gameLog, _ := feedbackAttachments(t, fb.ID)

	msg := sentFeedbackMail(t, to)
	assert.Equal(t, "New Feedback", msg.Subject())
	assert.Equal(t, "units overlap", msg.Text)
	assert.Equal(t, "arena-1", msg.MatchID)
	assert.Equal(t, "abc123", msg.ClientVersion)
	assert.Equal(t, "Linux", msg.OS)
	assert.Equal(t, user.Username, msg.Username)
	assert.Equal(t, user.Email, msg.UserEmail)
	assert.Contains(t, msg.GameLogURL, "/files/")
	assert.Contains(t, msg.ScreenshotURL, "/files/")
	assert.Equal(t, []email.Attachment{
		{Name: "game-log.json", Data: gameLog},
		{Name: "screenshot.png", Data: shot},
	}, msg.Attachments())

	mailedAt, mailErr := feedbackMailStatus(t, fb.ID)
	assert.NotNil(t, mailedAt, "mailed_at")
	assert.Nil(t, mailErr, "mail_error")
}

func TestCreateUserFeedbackAsGuestIsMailed(t *testing.T) {
	to := mailFeedbackTo(t)
	withoutCookieAuth(t)
	_, err := tt.DB.Exec(context.Background(), "DELETE FROM user_feedback WHERE user_id IS NULL")
	require.NoError(t, err)

	sendFeedback(t, feedbackReq{
		Text: "from a guest", Source: ds.FeedbackFromMatch, Screenshot: testPNG(t),
	}, http.StatusCreated, nil)

	msg := sentFeedbackMail(t, to)
	assert.Equal(t, "from a guest", msg.Text)
	assert.Empty(t, msg.Username)
	assert.Len(t, msg.Attachments(), 1)
}

// With no address set, feedback is only stored.
func TestCreateUserFeedbackNotMailedWithoutAddress(t *testing.T) {
	to := mailFeedbackTo(t)
	tt.Conf.Email.FeedbackTo = ""
	loginAsNewUser(t)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{Text: "hi", Source: ds.FeedbackFromMainMenu}, http.StatusCreated, &fb)
	tt.Service.Wait()

	_, err := email.LoadTestEmail(to)
	require.ErrorIs(t, err, email.ErrEmailNotExists)
	mailedAt, mailErr := feedbackMailStatus(t, fb.ID)
	assert.Nil(t, mailedAt, "mailed_at")
	assert.Nil(t, mailErr, "mail_error")
}

// A mail that fails does not fail the feedback, which keeps why it was not
// mailed.
func TestCreateUserFeedbackKeepsMailFailure(t *testing.T) {
	to := mailFeedbackTo(t)
	require.NoError(t, email.FailTestSendsTo(to))
	loginAsNewUser(t)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{Text: "hi", Source: ds.FeedbackFromMainMenu}, http.StatusCreated, &fb)
	tt.Service.Wait()

	mailedAt, mailErr := feedbackMailStatus(t, fb.ID)
	assert.Nil(t, mailedAt, "mailed_at")
	require.NotNil(t, mailErr, "mail_error")
	assert.Contains(t, *mailErr, email.ErrTestSendFailed.Error())
}

// A screenshot the same as a file stored for another purpose shares its
// content, and is still a feedback screenshot.
func TestCreateUserFeedbackScreenshotSameAsOtherFile(t *testing.T) {
	loginAsNewUser(t)
	shot := testPNG(t)

	cover, err := tt.Service.UploadFile(context.Background(), service.UploadFileArgs{
		Name:    "cover.png",
		OwnerID: authUser.ID,
		Purpose: ds.FilePurposeBookCover,
		File:    memFile{bytes.NewReader(shot)},
	})
	require.NoError(t, err)

	var fb ds.UserFeedback
	sendFeedback(t, feedbackReq{
		Text: "hi", Source: ds.FeedbackFromMatch, Screenshot: shot,
	}, http.StatusCreated, &fb)

	// loadFeedbackFile checks it is a feedback screenshot.
	_, screenshot := feedbackAttachments(t, fb.ID)
	assert.Equal(t, shot, screenshot)

	stored, err := tt.Service.GetFileByID(context.Background(), cover.ID)
	require.NoError(t, err)
	assert.Equal(t, ds.FilePurposeBookCover, stored.Purpose, "the other file stays as it was")
}

// memFile is a file held in memory.
type memFile struct{ *bytes.Reader }

func (memFile) Close() error { return nil }
