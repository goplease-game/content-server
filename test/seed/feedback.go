//nolint:mnd
package seed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	fake "github.com/brianvoe/gofakeit/v7"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/service"
	"github.com/goplease-game/content-server/test/factory/random"
	"github.com/goplease-game/content-server/tracing"
	"golang.org/x/sync/errgroup"
)

// seedFeedbackTexts are what players write, and fake sentences fill in
// the rest.
var seedFeedbackTexts = []string{
	"Units overlap when two archers stand on the same tile, I can't select the one below.",
	"The game froze after the third round, had to restart the client.",
	"Knight is way too strong, nothing can stop him in the early game.",
	"can't log in",
	"nice game!",
	"Please add a way to skip the opponent's turn animation.",
	"The timer ran out while I was still choosing an ability.",
	"Healer's passive doesn't seem to work at all.",
	"Matchmaking takes forever in the evening.",
	"Text in the tooltip goes outside the window on a small screen.",
	"I lost but the match result says I won.",
	"Would be great to have a replay of the last match.",
}

// seedClientVersions and seedOSes are what clients report.
var (
	seedClientVersions = []string{"0f3a9c1", "7be21d4", "a41c0e9", "d93f7b2"}
	seedOSes           = []string{
		"Microsoft Windows 11 Education", "Microsoft Windows 10 Pro",
		"macOS 15.2", "Ubuntu 24.04.1 LTS", "Android 15",
	}
	seedUnitNames = []string{"Archer", "Knight", "Healer", "Mage", "Rogue"}
	seedColumns   = []string{"A", "B", "C", "D", "E", "F", "G", "H"}
)

// feedbackResolvedPercent is how much of the seeded feedback is resolved.
const feedbackResolvedPercent = 40

// errSeedMail is why mailing some seeded feedback failed.
var errSeedMail = errors.New("dial tcp 127.0.0.1:587: connect: connection refused")

// Feedback seeds the database with `count` feedback players sent, from
// existing users and guests, spread over the last month. Feedback from a
// match mostly comes with a game log and a screenshot, stored as files, as
// the game sends it. Some of it was mailed to the team, some failed to.
// Some of it the team has resolved already.
//
// Requires at least one user: seed users first.
func (s *Seed) Feedback(ctx context.Context, count int) error {
	if count < 1 {
		return fmt.Errorf("seed feedback: %w", ErrInvalidCount)
	}

	svc := service.New(s.db, tracing.NewNoOpTracer())

	var eg errgroup.Group
	eg.SetLimit(8)

	for range count {
		eg.Go(func() error {
			fb, err := s.randomFeedback(ctx)
			if err != nil {
				return err
			}

			err = s.repo.WithTx(ctx, func(ctx context.Context) error {
				return s.createFeedback(ctx, svc, fb)
			})
			if err != nil {
				return err
			}

			err = s.markFeedbackMailed(ctx, fb)
			if err != nil {
				return err
			}

			if random.Int(1, 100) <= feedbackResolvedPercent {
				return s.repo.SetUserFeedbackResolved(ctx, fb.ID, true)
			}

			return nil
		})
	}

	err := eg.Wait()
	if err != nil {
		return fmt.Errorf("seed feedback: %w", err)
	}

	return nil
}

// randomFeedback builds feedback from a random user, or a guest.
func (s *Seed) randomFeedback(ctx context.Context) (*ds.UserFeedback, error) {
	fb := &ds.UserFeedback{
		ID:            ds.NewID(),
		Source:        ds.FeedbackFromMainMenu,
		ClientVersion: random.Element(seedClientVersions),
		OS:            random.Element(seedOSes),
		CreatedAt:     fake.DateRange(time.Now().AddDate(0, -1, 0), time.Now()),
	}

	if random.Int(1, 100) <= 70 {
		userID, err := s.RandomUserID(ctx)
		if err != nil {
			return nil, err
		}
		fb.UserID = userID
	}

	fb.Text = random.Element(seedFeedbackTexts)
	if random.Bool() {
		fb.Text = fake.Paragraph(1, random.Int(1, 4), random.Int(5, 15), " ")
	}

	if random.Bool() {
		fb.Source = ds.FeedbackFromMatch
		fb.MatchID = "arena-" + random.String(8)
	}

	return fb, nil
}

// createFeedback stores fb, with a game log and a screenshot for most of
// the feedback from a match.
func (s *Seed) createFeedback(ctx context.Context, svc *service.Service, fb *ds.UserFeedback) error {
	if fb.Source == ds.FeedbackFromMatch && random.Int(1, 100) <= 80 {
		gameLog, err := randomGameLog(fb.CreatedAt)
		if err != nil {
			return err
		}
		f, err := uploadFeedbackFile(ctx, svc, fb, "game-log.json", ds.FilePurposeFeedbackGameLog, gameLog)
		if err != nil {
			return err
		}
		fb.GameLogID = f.ID

		shot, err := random.ImageAbstractPNG(960, 540)
		if err != nil {
			return err
		}
		f, err = uploadFeedbackFile(ctx, svc, fb, "screenshot.png", ds.FilePurposeFeedbackScreenshot, shot)
		if err != nil {
			return err
		}
		fb.ScreenshotID = f.ID
	}

	return s.repo.CreateUserFeedback(ctx, fb)
}

// markFeedbackMailed marks the stored fb as mailed to the team a few
// seconds after it was sent, as failed to, or as not mailed at all, when no
// address was set for feedback.
func (s *Seed) markFeedbackMailed(ctx context.Context, fb *ds.UserFeedback) (err error) {
	switch n := random.Int(1, 100); {
	case n <= 70:
		mailedAt := fb.CreatedAt.Add(time.Duration(random.Int(1, 30)) * time.Second)
		_, err = s.db.Exec(ctx, `UPDATE user_feedback SET mailed_at = $2 WHERE id = $1`, fb.ID, mailedAt)
	case n <= 85:
		err = s.repo.SetUserFeedbackMailed(ctx, fb.ID, errSeedMail)
	}
	if err != nil {
		return fmt.Errorf("mark feedback mailed: %w", err)
	}

	return nil
}

// uploadFeedbackFile stores data sent with fb as the game's feedback does:
// owned by the player, or by the feedback itself for a guest.
func uploadFeedbackFile(
	ctx context.Context, svc *service.Service, fb *ds.UserFeedback, name string, purpose ds.FilePurpose, data []byte,
) (*ds.File, error) {
	owner := fb.UserID
	if owner.IsNil() {
		owner = fb.ID
	}

	f, err := svc.UploadFile(ctx, service.UploadFileArgs{
		Name:    name,
		OwnerID: owner,
		Purpose: purpose,
		File:    bytesFile{bytes.NewReader(data)},
	})
	if err != nil {
		return nil, fmt.Errorf("upload %s: %w", name, err)
	}

	return f, nil
}

// randomGameLog returns a match's game log as JSON, an entry a line, the
// last line just before sentAt. The text tags players and units by ID, as
// the game server writes it.
func randomGameLog(sentAt time.Time) ([]byte, error) {
	n := random.Int(5, 60)
	at := sentAt.Add(-time.Duration(n*random.Int(2, 6)) * time.Second)
	player := func() string {
		if random.Bool() {
			return `<player id="p1">you</player>`
		}
		return `<player id="p2">` + random.Element(seedBotNames) + `</player>`
	}
	unit := func() string {
		return fmt.Sprintf(`<unit id="u%d">%s</unit>`, random.Int(1, 10), random.Element(seedUnitNames))
	}

	entries := make([]ds.GameLogEntry, 0, n)
	entries = append(entries, ds.GameLogEntry{Time: at, Kind: "system", Text: "Match started"})
	for i := 1; i < n; i++ {
		at = at.Add(time.Duration(random.Int(1, 8)) * time.Second)
		e := ds.GameLogEntry{Time: at, Kind: "action"}
		switch random.Int(1, 5) {
		case 1:
			e.Kind = "system"
			e.Text = fmt.Sprintf("Round %d", i/5+1)
		case 2:
			e.Text = fmt.Sprintf("%s moved %s to %s%d", player(), unit(), random.Element(seedColumns), random.Int(1, 8))
		case 3:
			e.Text = fmt.Sprintf("%s hits %s for %d", unit(), unit(), random.Int(3, 25))
		case 4:
			e.Text = fmt.Sprintf("%s used %s", unit(), fake.Verb())
		default:
			e.Text = player() + " ended the turn"
		}
		entries = append(entries, e)
	}

	var buf bytes.Buffer
	buf.WriteString("[\n")
	enc := json.NewEncoder(&buf)
	// The tags stay as they are, not escaped, as the game sends them.
	enc.SetEscapeHTML(false)
	for i, e := range entries {
		if i > 0 {
			buf.WriteString(",\n")
		}
		err := enc.Encode(e)
		if err != nil {
			return nil, fmt.Errorf("encode game log: %w", err)
		}
		buf.Truncate(buf.Len() - 1) // the encoder's newline
	}
	buf.WriteString("\n]\n")

	return buf.Bytes(), nil
}

// bytesFile is a file held in memory.
type bytesFile struct{ *bytes.Reader }

// Close does nothing: there is nothing to release.
func (bytesFile) Close() error { return nil }
