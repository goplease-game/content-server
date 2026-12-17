package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/postdoc"
)

// PostInput is what an admin writes in a post. On update, a nil
// field keeps what the entry has.
type PostInput struct {
	Kind      *ds.PostKind
	Title     *string
	Body      *string
	Version   *string
	Highlight *bool
	// Published is when players get to see the entry; now if nil on create.
	Published *time.Time
}

// apply writes the set fields of in into e, trimmed.
func (in PostInput) apply(e *ds.Post) {
	if in.Kind != nil {
		e.Kind = *in.Kind
	}
	if in.Title != nil {
		e.Title = strings.TrimSpace(*in.Title)
	}
	if in.Body != nil {
		e.Body = strings.TrimSpace(*in.Body)
	}
	if in.Version != nil {
		e.Version = strings.TrimSpace(*in.Version)
	}
	if in.Highlight != nil {
		e.Highlight = *in.Highlight
	}
	if in.Published != nil {
		e.Published = in.Published.UTC().Truncate(time.Microsecond)
	}
}

// renderPostBody renders the Markdown body into the HTML the game client
// draws. What the client cannot draw is an input error of the body.
func renderPostBody(body string) (string, error) {
	h, err := postdoc.ToHTML(body)
	if docErr, ok := errors.AsType[*postdoc.Error](err); ok {
		return "", app.InputError{"body": docErr.Error()}
	}
	if err != nil {
		return "", err
	}

	return h, nil
}

// RenderPostBody renders a post's Markdown body into the HTML the
// game client draws, for an admin to see it before saving.
func (s *Service) RenderPostBody(ctx context.Context, body string) (string, error) {
	_, span := s.tracer.Start(ctx, "RenderPostBody")
	defer span.End()

	if utf8.RuneCountInString(body) > ds.PostBodyMaxLen {
		return "", app.InputError{"body": "is too long"}
	}

	return renderPostBody(body)
}

// validatePost checks the entry's fields and renders its body.
func validatePost(e *ds.Post) error {
	ie := app.NewInputError()
	ie.AddIf(!e.Kind.Valid(), "kind", "must be announcement or changelog")
	ie.AddIf(e.Title == "", "title", "is required")
	ie.AddIf(utf8.RuneCountInString(e.Title) > ds.PostTitleMaxLen, "title", "is too long")
	switch {
	case e.Body == "":
		ie.Add("body", "is required")
	case utf8.RuneCountInString(e.Body) > ds.PostBodyMaxLen:
		ie.Add("body", "is too long")
	default:
		h, err := renderPostBody(e.Body)
		if inErr, ok := errors.AsType[app.InputError](err); ok {
			ie.Add("body", inErr["body"])
		} else if err != nil {
			return err
		}
		e.BodyHTML = h
		ie.AddIf(err == nil && h == "", "body", "has nothing to show")
	}
	ie.AddIf(utf8.RuneCountInString(e.Version) > ds.PostVersionMaxLen, "version", "is too long")
	ie.AddIf(e.Published.IsZero(), "published", "is required")
	if ie.Has() {
		return ie
	}

	return nil
}

// CreatePost stores a post an admin wrote.
func (s *Service) CreatePost(ctx context.Context, in PostInput) (*ds.Post, error) {
	ctx, span := s.tracer.Start(ctx, "CreatePost")
	defer span.End()

	// Kept as precise as Postgres keeps it, so the entry returned is the
	// entry stored.
	now := time.Now().UTC().Truncate(time.Microsecond)
	e := &ds.Post{
		ID:        ds.NewID(),
		Published: now,
		CreatedAt: now,
		UpdatedAt: now,
	}
	in.apply(e)

	err := validatePost(e)
	if err != nil {
		return nil, err
	}

	err = s.db.CreatePost(ctx, e)
	if err != nil {
		return nil, err
	}

	return e, nil
}

// GetPost returns the post with the ID. Unless withScheduled is
// true, an entry not published yet is not found.
func (s *Service) GetPost(ctx context.Context, id ds.ID, withScheduled bool) (*ds.Post, error) {
	ctx, span := s.tracer.Start(ctx, "GetPost")
	defer span.End()

	return s.db.GetPost(ctx, id, withScheduled)
}

// FilterPosts returns a page of posts, newest published first.
func (s *Service) FilterPosts(ctx context.Context, f ds.PostFilter) ([]ds.Post, int, error) {
	ctx, span := s.tracer.Start(ctx, "FilterPosts")
	defer span.End()

	return s.db.FilterPosts(ctx, f)
}

// UpdatePost changes the set fields of the post.
func (s *Service) UpdatePost(ctx context.Context, id ds.ID, in PostInput) (*ds.Post, error) {
	ctx, span := s.tracer.Start(ctx, "UpdatePost")
	defer span.End()

	var e *ds.Post
	err := s.db.WithTx(ctx, func(ctx context.Context) (err error) {
		e, err = s.db.GetPost(ctx, id, true)
		if err != nil {
			return err
		}

		in.apply(e)
		err = validatePost(e)
		if err != nil {
			return err
		}

		return s.db.UpdatePost(ctx, e)
	})
	if err != nil {
		return nil, err
	}

	return e, nil
}

// DeletePost removes the post for good.
func (s *Service) DeletePost(ctx context.Context, id ds.ID) error {
	ctx, span := s.tracer.Start(ctx, "DeletePost")
	defer span.End()

	return s.db.DeletePost(ctx, id)
}
