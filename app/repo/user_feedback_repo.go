package repo

import (
	"context"
	"fmt"
	"time"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
)

// CreateUserFeedback inserts a feedback row.
func (r *Repo) CreateUserFeedback(ctx context.Context, fb *ds.UserFeedback) error {
	_, span := r.tracer.Start(ctx, "CreateUserFeedback")
	defer span.End()

	// What was not sent is stored as NULL.
	var matchID any
	if fb.MatchID != "" {
		matchID = fb.MatchID
	}

	err := r.insert(ctx, "user_feedback", data{
		"id":             fb.ID,
		"user_id":        fb.UserID, // a nil ID is stored as NULL
		"text":           fb.Text,
		"source":         fb.Source,
		"match_id":       matchID,
		"client_version": fb.ClientVersion,
		"os":             fb.OS,
		"created_at":     fb.CreatedAt,
		"game_log_id":    fb.GameLogID,    // a nil ID is stored as NULL
		"screenshot_id":  fb.ScreenshotID, // a nil ID is stored as NULL
	})
	if err != nil {
		return fmt.Errorf("insert user feedback: %w", err)
	}

	return nil
}

// CountUserFeedbackSince counts the feedback the user sent after since. A
// nil userID counts what all guests sent.
func (r *Repo) CountUserFeedbackSince(ctx context.Context, userID ds.ID, since time.Time) (n int, err error) {
	_, span := r.tracer.Start(ctx, "CountUserFeedbackSince")
	defer span.End()

	err = r.getDB(ctx).QueryRow(ctx, `
		SELECT count(*) FROM user_feedback
		WHERE user_id IS NOT DISTINCT FROM $1 AND created_at > $2`,
		userID, since,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count user feedback: %w", err)
	}

	return n, nil
}

// SetUserFeedbackMailed records how mailing the feedback went: mailed now
// if mailErr is nil, or why it failed.
func (r *Repo) SetUserFeedbackMailed(ctx context.Context, id ds.ID, mailErr error) error {
	ctx, span := r.tracer.Start(ctx, "SetUserFeedbackMailed")
	defer span.End()

	var err error
	if mailErr == nil {
		err = r.exec(ctx, `UPDATE user_feedback SET mailed_at = now(), mail_error = NULL WHERE id = $1`, id)
	} else {
		err = r.exec(ctx, `UPDATE user_feedback SET mail_error = $2 WHERE id = $1`, id, mailErr.Error())
	}
	if err != nil {
		return fmt.Errorf("set user feedback mailed: %w", err)
	}

	return nil
}

// FilterUserFeedback returns a page of feedback matching f, newest first,
// with who sent it.
func (r *Repo) FilterUserFeedback(ctx context.Context, f ds.UserFeedbackFilter) (list []ds.UserFeedback, count int, err error) {
	_, span := r.tracer.Start(ctx, "FilterUserFeedback")
	defer span.End()

	b := r.filter("user_feedback f", "f").
		join("LEFT JOIN users u ON u.id = f.user_id").
		columns(`
			f.id,
			f.user_id,
			COALESCE(u.username, '') AS username,
			f.text,
			f.source,
			COALESCE(f.match_id, '') AS match_id,
			f.client_version,
			f.os,
			f.game_log_id,
			f.screenshot_id,
			f.mailed_at,
			COALESCE(f.mail_error, '') AS mail_error,
			f.resolved,
			f.created_at`).
		paginate(f.Page, f.PerPage).
		whereIf(f.Source != "", "f.source", f.Source).
		whereIf(f.Resolved != nil, "f.resolved", f.Resolved).
		withCount(f.WithCount).
		order("f.created_at", "desc").
		withoutSoftDelete()
	if f.Search != "" {
		b.filterString("f.text", &ds.FilterString{Contains: &f.Search})
	}

	count, err = b.scan(ctx, &list)
	if err != nil {
		return nil, 0, fmt.Errorf("filter user feedback: %w", err)
	}

	return list, count, nil
}

// ErrUserFeedbackNotFound is returned when there is no feedback with the ID.
var ErrUserFeedbackNotFound = app.ErrNotFound("feedback not found")

// SetUserFeedbackResolved marks the feedback resolved or not.
func (r *Repo) SetUserFeedbackResolved(ctx context.Context, id ds.ID, resolved bool) error {
	ctx, span := r.tracer.Start(ctx, "SetUserFeedbackResolved")
	defer span.End()

	tag, err := r.getDB(ctx).Exec(ctx, `UPDATE user_feedback SET resolved = $2 WHERE id = $1`, id, resolved)
	if err != nil {
		return fmt.Errorf("set user feedback resolved: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserFeedbackNotFound
	}

	return nil
}
