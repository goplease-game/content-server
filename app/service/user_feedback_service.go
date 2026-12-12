package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/email"
)

const (
	// feedbackWindow is the period the feedback limits count over.
	feedbackWindow = 10 * time.Minute
	// feedbackPerUser is how much feedback a signed-in user can send
	// within feedbackWindow.
	feedbackPerUser = 5
	// feedbackPerGuests is how much feedback all guests together can send
	// within feedbackWindow.
	feedbackPerGuests = 30

	// Longer values of these fields are cut, not refused: they come from
	// the client, not from what the player typed.
	feedbackMatchIDMaxLen   = 64
	feedbackVersionMaxLen   = 64
	feedbackOSMaxLen        = 256

	// FeedbackGameLogMaxLen is the most bytes of game log JSON kept: a
	// longer log loses its first lines, as the end of a match matters most.
	FeedbackGameLogMaxLen = 1 << 20
	// FeedbackGameLogUploadMaxLen is the largest game log accepted, in
	// bytes, gzipped or not, and once unzipped: a little over what is kept,
	// as the client cuts it to FeedbackGameLogMaxLen itself.
	FeedbackGameLogUploadMaxLen = FeedbackGameLogMaxLen + 64<<10
	// FeedbackScreenshotMaxLen is the largest screenshot allowed, in bytes.
	FeedbackScreenshotMaxLen = 4 << 20
	// feedbackScreenshotMaxSide is the most pixels a screenshot can have on
	// a side. The client sends it at most 1920x1080.
	feedbackScreenshotMaxSide = 4096

	// feedbackMailTimeout bounds the background work of mailing feedback.
	feedbackMailTimeout = time.Minute
)

// ErrTooMuchFeedback is returned when the sender reached the feedback limit.
var ErrTooMuchFeedback = app.ErrTooManyRequests("too much feedback, try again later")

// NewUserFeedback is feedback to store. UserID is nil for a guest.
type NewUserFeedback struct {
	UserID        ds.ID
	Text          string
	Source        ds.FeedbackSource
	MatchID       string
	ClientVersion string
	// OS is the operating system the client runs on.
	OS            string
	// GameLog and Screenshot are kept only for feedback from a match.
	// GameLog is a JSON array of ds.GameLogEntry, gzipped or not.
	GameLog    []byte
	Screenshot []byte
}

// CreateUserFeedback validates and stores feedback a player sent. The game
// log and screenshot sent with it are kept in files. The feedback is mailed
// to the team in the background, after it returns.
func (s *Service) CreateUserFeedback(ctx context.Context, in NewUserFeedback) (*ds.UserFeedback, error) {
	ctx, span := s.tracer.Start(ctx, "CreateUserFeedback")
	defer span.End()

	fb := &ds.UserFeedback{
		ID:            ds.NewID(),
		UserID:        in.UserID,
		Text:          strings.TrimSpace(in.Text),
		Source:        in.Source,
		ClientVersion: cut(strings.TrimSpace(in.ClientVersion), feedbackVersionMaxLen),
		OS:            cut(strings.TrimSpace(in.OS), feedbackOSMaxLen),
		CreatedAt:     time.Now(),
	}
	inputErr := app.NewInputError()
	var gameLog, screenshot []byte
	if fb.Source == ds.FeedbackFromMatch {
		fb.MatchID = cut(strings.TrimSpace(in.MatchID), feedbackMatchIDMaxLen)
		entries, err := decodeGameLog(in.GameLog)
		if err != nil {
			inputErr.Add("game_log", err.Error())
		}
		gameLog = encodeGameLog(entries, FeedbackGameLogMaxLen)
		screenshot = in.Screenshot
	}

	switch n := utf8.RuneCountInString(fb.Text); {
	case n == 0:
		inputErr.Add("text", "is required")
	case n > ds.UserFeedbackMaxLen:
		inputErr.Add("text", "must be at most "+strconv.Itoa(ds.UserFeedbackMaxLen)+" characters")
	}
	if !fb.Source.Valid() {
		inputErr.Add("source", "must be main_menu or match")
	}
	if len(screenshot) > 0 {
		err := checkFeedbackScreenshot(screenshot)
		if err != nil {
			inputErr.Add("screenshot", err.Error())
		}
	}
	if inputErr.Has() {
		return nil, inputErr
	}

	limit := feedbackPerUser
	if in.UserID.IsNil() {
		limit = feedbackPerGuests
	}
	sent, err := s.db.CountUserFeedbackSince(ctx, in.UserID, fb.CreatedAt.Add(-feedbackWindow))
	if err != nil {
		return nil, err
	}
	if sent >= limit {
		return nil, ErrTooMuchFeedback
	}

	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		if len(gameLog) > 0 {
			f, err := s.storeFeedbackFile(ctx, fb, "game-log.json", ds.FilePurposeFeedbackGameLog, gameLog)
			if err != nil {
				return err
			}
			fb.GameLogID = f.ID
		}
		if len(screenshot) > 0 {
			f, err := s.storeFeedbackFile(ctx, fb, "screenshot.png", ds.FilePurposeFeedbackScreenshot, screenshot)
			if err != nil {
				return err
			}
			fb.ScreenshotID = f.ID
		}

		return s.db.CreateUserFeedback(ctx, fb)
	})
	if err != nil {
		return nil, err
	}

	s.mailFeedbackLater(ctx, fb, gameLog, screenshot)

	return fb, nil
}

// mailFeedbackLater mails the stored fb in the background, so the player
// does not wait for it, if an address is set for feedback. How it went is
// kept with the feedback: when it was mailed, or why it was not.
func (s *Service) mailFeedbackLater(ctx context.Context, fb *ds.UserFeedback, gameLog, screenshot []byte) {
	to := app.Config().Email.FeedbackTo
	if to == "" {
		return
	}

	// The request ends before the mail goes.
	ctx = context.WithoutCancel(ctx)
	s.background.Go(func() {
		ctx, cancel := context.WithTimeout(ctx, feedbackMailTimeout)
		defer cancel()

		mailErr := s.mailFeedback(ctx, to, fb, gameLog, screenshot)
		if mailErr != nil {
			log.Printf("[ERROR] mail feedback %s: %v", fb.ID, mailErr)
		}

		err := s.db.SetUserFeedbackMailed(ctx, fb.ID, mailErr)
		if err != nil {
			log.Printf("[ERROR] mark feedback %s mailed: %v", fb.ID, err)
		}
	})
}

// storeFeedbackFile keeps data sent with fb in files, named name. Its owner
// is the player who sent it, or the feedback itself for a guest.
func (s *Service) storeFeedbackFile(
	ctx context.Context, fb *ds.UserFeedback, name string, purpose ds.FilePurpose, data []byte,
) (*ds.File, error) {
	owner := fb.UserID
	if owner.IsNil() {
		owner = fb.ID
	}

	f, err := s.UploadFile(ctx, UploadFileArgs{
		Name:    name,
		OwnerID: owner,
		Purpose: purpose,
		File:    bytesFile{bytes.NewReader(data)},
	})
	if err != nil {
		return nil, fmt.Errorf("store feedback %s: %w", name, err)
	}

	return f, nil
}

// mailFeedback sends fb to to, with its game log and screenshot attached,
// and returns once it went.
func (s *Service) mailFeedback(ctx context.Context, to string, fb *ds.UserFeedback, gameLog, screenshot []byte) error {
	msg := email.Feedback{
		Text:          fb.Text,
		Source:        string(fb.Source),
		MatchID:       fb.MatchID,
		ClientVersion: fb.ClientVersion,
		OS:            fb.OS,
		CreatedAt:     fb.CreatedAt,
		GameLog:       gameLog,
		Screenshot:    screenshot,
	}
	if !fb.GameLogID.IsNil() {
		msg.GameLogURL = fileURL(fb.GameLogID)
	}
	if !fb.ScreenshotID.IsNil() {
		msg.ScreenshotURL = fileURL(fb.ScreenshotID)
	}
	if !fb.UserID.IsNil() {
		user, err := s.db.GetUserByID(ctx, fb.UserID)
		if err != nil {
			return fmt.Errorf("get sender: %w", err)
		}
		msg.Username, msg.UserEmail = user.Username, user.Email
	}

	return email.SendNow(to, msg)
}

// fileURL is where the file with id can be seen.
func fileURL(id ds.ID) string {
	return app.ServerURL("files/" + id.String() + "/")
}

// encodeGameLog returns entries as a JSON array, an entry a line, of at
// most maxLen bytes: the first entries are left out of a longer one. It
// returns nil for no entries.
func encodeGameLog(entries []ds.GameLogEntry, maxLen int) []byte {
	const open, sep, closing = "[\n", ",\n", "\n]\n"

	size := len(open) + len(closing)
	lines := make([][]byte, 0, len(entries))
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// The text's tags stay as they are, not escaped, to read them.
	enc.SetEscapeHTML(false)
	for i := len(entries) - 1; i >= 0; i-- {
		buf.Reset()
		err := enc.Encode(entries[i])
		if err != nil {
			continue // only a time out of JSON's range fails
		}
		line := bytes.Clone(bytes.TrimSuffix(buf.Bytes(), []byte("\n")))
		size += len(line) + len(sep)
		if size > maxLen {
			break
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return nil
	}
	slices.Reverse(lines)

	var b bytes.Buffer
	b.WriteString(open)
	b.Write(bytes.Join(lines, []byte(sep)))
	b.WriteString(closing)

	return b.Bytes()
}

// bytesFile is a file held in memory.
type bytesFile struct{ *bytes.Reader }

// Close does nothing: there is nothing to release.
func (bytesFile) Close() error { return nil }

// cut shortens s to at most n characters.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}

	return string([]rune(s)[:n])
}

// feedbackInputError is a problem with what was sent as feedback, to tell the
// sender.
type feedbackInputError string

func (e feedbackInputError) Error() string { return string(e) }

// decodeGameLog reads a game log sent as a JSON array of entries, gzipped
// or not. It returns nil for none.
func decodeGameLog(data []byte) ([]ds.GameLogEntry, error) {
	if len(data) == 0 {
		return nil, nil
	}

	var r io.Reader = bytes.NewReader(data)
	if bytes.HasPrefix(data, gzipMagic) {
		zr, err := gzip.NewReader(r)
		if err != nil {
			return nil, feedbackInputError("must be gzipped JSON")
		}
		r = zr
	}

	// One byte more than allowed tells a log too long.
	data, err := io.ReadAll(io.LimitReader(r, FeedbackGameLogUploadMaxLen+1))
	if err != nil {
		return nil, feedbackInputError("must be gzipped JSON")
	}
	if len(data) > FeedbackGameLogUploadMaxLen {
		return nil, feedbackInputError("must be at most " + strconv.Itoa(FeedbackGameLogUploadMaxLen>>10) + " KB")
	}

	var entries []ds.GameLogEntry
	err = json.Unmarshal(data, &entries)
	if err != nil {
		return nil, feedbackInputError("must be a JSON array of game log entries")
	}

	return entries, nil
}

// gzipMagic starts gzipped data.
var gzipMagic = []byte{0x1f, 0x8b}

// checkFeedbackScreenshot tells what is wrong with a screenshot sent as
// feedback, if anything.
func checkFeedbackScreenshot(shot []byte) error {
	if len(shot) > FeedbackScreenshotMaxLen {
		return feedbackInputError("must be at most " + strconv.Itoa(FeedbackScreenshotMaxLen>>20) + " MB")
	}

	conf, err := png.DecodeConfig(bytes.NewReader(shot))
	if err != nil {
		return feedbackInputError("must be a PNG image")
	}
	if conf.Width > feedbackScreenshotMaxSide || conf.Height > feedbackScreenshotMaxSide {
		return feedbackInputError("must be at most " + strconv.Itoa(feedbackScreenshotMaxSide) + " pixels a side")
	}

	return nil
}

// FilterUserFeedback returns a page of the feedback players sent, newest
// first, for the admin dashboard.
func (s *Service) FilterUserFeedback(ctx context.Context, f ds.UserFeedbackFilter) ([]ds.UserFeedback, int, error) {
	ctx, span := s.tracer.Start(ctx, "FilterUserFeedback")
	defer span.End()

	return s.db.FilterUserFeedback(ctx, f)
}

// SetUserFeedbackResolved marks the feedback resolved, once the team has
// dealt with it, or not.
func (s *Service) SetUserFeedbackResolved(ctx context.Context, id ds.ID, resolved bool) error {
	ctx, span := s.tracer.Start(ctx, "SetUserFeedbackResolved")
	defer span.End()

	return s.db.SetUserFeedbackResolved(ctx, id, resolved)
}
