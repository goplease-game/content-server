//nolint:mnd
package seed

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	fake "github.com/brianvoe/gofakeit/v7"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/service"
	"github.com/goplease-game/content-server/tracing"
)

// Shares of the seeded posts, in percent.
const (
	postChangelogPercent = 60
	postHighlightPercent = 20
	postScheduledPercent = 10
)

// postSpan is how far back the seeded posts are published.
const postSpan = 90 * 24 * time.Hour

// seedPostColors are the colours the posts' text is in.
var seedPostColors = []string{"#e5a50a", "#33d17a", "#e01b24", "#3584e4", "#c061cb"}

var (
	seedAnnouncementTitles = []string{
		"Winter tournament starts this weekend",
		"Server maintenance on Thursday",
		"New hero is coming",
		"Double rewards week",
		"Thanks for 10 000 matches!",
		"Community map contest",
		"We are hiring testers",
		"Ranked season is over",
	}
	seedChangelogItems = []string{
		"Archers no longer shoot through walls",
		"The match timer pauses while a player reconnects",
		"Healer's passive heals adjacent allies",
		"Faster matchmaking in the evening",
		"Tooltips stay inside the window on small screens",
		"The game log shows who ended the turn",
		"Knight's charge costs one more action point",
		"Fixed a crash when leaving the lobby",
		"Replays of the last match",
		"New sounds for abilities",
		"Rogue can hide behind allies",
		"Lower memory use on Android",
	}
)

// Posts seeds the database with `count` posts: announcements and
// changelogs published over the last three months, a few scheduled ahead
// and some highlighted. Their Markdown bodies use everything the client
// draws: headings, paragraphs, lists, rules, bold, links and colour. The
// changelogs' versions go up with their published time.
func (s *Seed) Posts(ctx context.Context, count int) error {
	if count < 1 {
		return fmt.Errorf("seed posts: %w", ErrInvalidCount)
	}

	svc := service.New(s.db, tracing.NewNoOpTracer())

	now := time.Now()
	published := make([]time.Time, count)
	for i := range published {
		if rand.IntN(100) < postScheduledPercent { //nolint:gosec
			published[i] = now.Add(time.Duration(rand.Int64N(int64(14 * 24 * time.Hour)))) //nolint:gosec
			continue
		}
		published[i] = now.Add(-time.Duration(rand.Int64N(int64(postSpan)))) //nolint:gosec
	}
	slices.SortFunc(published, func(a, b time.Time) int { return a.Compare(b) })

	minor, patch := 1, 0
	for _, at := range published {
		in := service.PostInput{
			Published: &at,
			Highlight: new(rand.IntN(100) < postHighlightPercent), //nolint:gosec
		}

		if rand.IntN(100) < postChangelogPercent { //nolint:gosec
			patch++
			if patch > 3 {
				minor, patch = minor+1, 0
			}
			version := fmt.Sprintf("0.%d.%d", minor, patch)
			in.Kind = new(ds.PostChangelog)
			in.Title = new("Version " + version)
			in.Version = &version
			in.Body = new(seedChangelogBody(version))
		} else {
			title := pick(seedAnnouncementTitles)
			in.Kind = new(ds.PostAnnouncement)
			in.Title = &title
			in.Body = new(seedAnnouncementBody(title))
		}

		_, err := svc.CreatePost(ctx, in)
		if err != nil {
			return fmt.Errorf("seed posts: %w", err)
		}
	}

	return nil
}

// seedChangelogBody is a changelog's Markdown: what is new, what is fixed,
// and where to read more.
func seedChangelogBody(version string) string {
	items := slices.Clone(seedChangelogItems)
	rand.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })

	var b strings.Builder
	fmt.Fprintf(&b, "## What's new in %s\n\n", version)
	fmt.Fprintf(&b, "%s\n\n", fake.Sentence(12))
	for _, item := range items[:2+rand.IntN(3)] { //nolint:gosec
		fmt.Fprintf(&b, "- %s\n", item)
	}
	fmt.Fprintf(&b, "- **%s**\n", items[5])
	fmt.Fprintf(&b, "  - %s\n  - %s\n", fake.Sentence(5), fake.Sentence(6))
	b.WriteString("\n### Fixes\n\n")
	for i, item := range items[6 : 8+rand.IntN(3)] { //nolint:gosec
		fmt.Fprintf(&b, "%d. %s\n", i+1, item)
	}
	b.WriteString("\n---\n\n")
	fmt.Fprintf(&b, "<span style=\"color:%s\">Thanks for playing!</span> Report bugs on [GitHub](https://github.com/goplease-game).\n",
		pick(seedPostColors))

	return b.String()
}

// seedAnnouncementBody is an announcement's Markdown: a few paragraphs,
// a coloured warning and a link.
func seedAnnouncementBody(title string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "%s **%s** %s\n\n", fake.Sentence(10), fake.Sentence(3), fake.Sentence(8))
	if rand.IntN(2) == 0 { //nolint:gosec
		fmt.Fprintf(&b, "<span style=\"color:%s\">**%s**</span>\n\n", pick(seedPostColors), fake.Sentence(7))
	}
	fmt.Fprintf(&b, "%s\n\n", fake.Paragraph(1, 3, 10, " "))
	b.WriteString("---\n\n")
	b.WriteString("Read more on [the site](https://gopl.dev/).\n")

	return b.String()
}

func pick[T any](list []T) T {
	return list[rand.IntN(len(list))] //nolint:gosec
}
