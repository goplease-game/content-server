package repo

import (
	"context"
	"fmt"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
)

// ErrPostNotFound is returned when there is no post with the ID,
// or none players can see yet.
var ErrPostNotFound = app.ErrNotFound("post not found")

const postColumns = `
	id,
	kind,
	title,
	body,
	body_html,
	COALESCE(version, '') AS version,
	highlight,
	published,
	created_at,
	updated_at`

// nullIfEmpty stores an empty string as NULL.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}

	return s
}

// CreatePost inserts a post.
func (r *Repo) CreatePost(ctx context.Context, e *ds.Post) error {
	_, span := r.tracer.Start(ctx, "CreatePost")
	defer span.End()

	err := r.insert(ctx, "posts", data{
		"id":         e.ID,
		"kind":       e.Kind,
		"title":      e.Title,
		"body":       e.Body,
		"body_html":  e.BodyHTML,
		"version":    nullIfEmpty(e.Version),
		"highlight":  e.Highlight,
		"published":  e.Published,
		"created_at": e.CreatedAt,
		"updated_at": e.UpdatedAt,
	})
	if err != nil {
		return fmt.Errorf("insert post: %w", err)
	}

	return nil
}

// GetPost returns the post with the ID. Unless withScheduled is
// true, an entry not published yet is not found.
func (r *Repo) GetPost(ctx context.Context, id ds.ID, withScheduled bool) (*ds.Post, error) {
	ctx, span := r.tracer.Start(ctx, "GetPost")
	defer span.End()

	var e ds.Post
	err := pgxscan.Get(ctx, r.getDB(ctx), &e, `
		SELECT `+postColumns+` FROM posts
		WHERE id = $1 AND ($2 OR published <= now())`,
		id, withScheduled,
	)
	if noRows(err) {
		return nil, ErrPostNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get post: %w", err)
	}

	return &e, nil
}

// FilterPosts returns a page of posts matching f, newest published
// first.
func (r *Repo) FilterPosts(ctx context.Context, f ds.PostFilter) (list []ds.Post, count int, err error) {
	_, span := r.tracer.Start(ctx, "FilterPosts")
	defer span.End()

	b := r.filter("posts").
		columns(postColumns).
		paginate(f.Page, f.PerPage).
		whereIf(f.Kind != "", "kind", f.Kind).
		withCount(f.WithCount).
		withoutSoftDelete()
	if !f.WithScheduled {
		b.whereRaw("published <= now()")
	}
	// The ID breaks ties, so entries published at once keep their order
	// across pages: this orders by "published DESC, id DESC". It goes
	// through order(), which keeps it out of the count query.
	b.order("published DESC, id", "desc")

	count, err = b.scan(ctx, &list)
	if err != nil {
		return nil, 0, fmt.Errorf("filter posts: %w", err)
	}

	return list, count, nil
}

// UpdatePost writes the entry's fields, all but its creation time, and
// sets its update time to now.
func (r *Repo) UpdatePost(ctx context.Context, e *ds.Post) error {
	ctx, span := r.tracer.Start(ctx, "UpdatePost")
	defer span.End()

	err := r.getDB(ctx).QueryRow(ctx, `
		UPDATE posts
		SET kind = $2, title = $3, body = $4, body_html = $5, version = $6,
		    highlight = $7, published = $8, updated_at = now()
		WHERE id = $1
		RETURNING updated_at`,
		e.ID, e.Kind, e.Title, e.Body, e.BodyHTML, nullIfEmpty(e.Version), e.Highlight, e.Published,
	).Scan(&e.UpdatedAt)
	if noRows(err) {
		return ErrPostNotFound
	}
	if err != nil {
		return fmt.Errorf("update post: %w", err)
	}

	return nil
}

// DeletePost removes the post for good.
func (r *Repo) DeletePost(ctx context.Context, id ds.ID) error {
	ctx, span := r.tracer.Start(ctx, "DeletePost")
	defer span.End()

	tag, err := r.getDB(ctx).Exec(ctx, `DELETE FROM posts WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete post: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrPostNotFound
	}

	return nil
}
