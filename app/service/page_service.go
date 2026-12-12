package service

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/ds/prop"
	"github.com/goplease-game/content-server/app/repo"
	"github.com/goplease-game/content-server/email"
)

// GetPageByPublicID retrieves a page by its public ID.
func (s *Service) GetPageByPublicID(ctx context.Context, id string) (*ds.Page, error) {
	ctx, span := s.tracer.Start(ctx, "GetPageByPublicID")
	defer span.End()

	return s.db.GetPageByPublicID(ctx, id)
}

// GetPagesByPublicID retrieves pages by given public IDs.
func (s *Service) GetPagesByPublicID(ctx context.Context, id ...string) ([]ds.Page, error) {
	ctx, span := s.tracer.Start(ctx, "GetPagesByPublicID")
	defer span.End()

	return s.db.GetPagesByPublicID(ctx, id...)
}

// GetPageByID retrieves a page by its ID from the database.
func (s *Service) GetPageByID(ctx context.Context, id ds.ID) (*ds.Page, error) {
	ctx, span := s.tracer.Start(ctx, "GetPageByID")
	defer span.End()

	return s.db.GetPageByID(ctx, id)
}

// CreatePage handles creation of a page.
func (s *Service) CreatePage(ctx context.Context, page *ds.Page) (err error) {
	ctx, span := s.tracer.Start(ctx, "CreatePage")
	defer span.End()

	page.Content, err = app.MarkdownToHTML(page.ContentRaw)
	if err != nil {
		return
	}

	err = ValidateCreate(page)
	if err != nil {
		return err
	}

	existing, err := s.GetPageByPublicID(ctx, page.PublicID)
	if errors.Is(err, repo.ErrPageNotFound) {
		err = nil
	}
	if err != nil {
		return err
	}
	if existing != nil {
		return app.NewInputError(
			"public_id",
			"Page with this Public ID '%s' already exists.",
			page.PublicID,
		)
	}

	return s.db.WithTx(ctx, func(ctx context.Context) (err error) {
		err = s.CreateEntity(ctx, page.Entity)
		if err != nil {
			return
		}

		err = s.db.CreatePage(ctx, page)
		if err != nil {
			return
		}
		return nil
	})
}

// UpdatePage updates an existing page identified by its public ID.
//
// If the caller is an admin, changes are applied immediately and recorded
// in the entity change log.
func (s *Service) UpdatePage(ctx context.Context, id string, newPage *ds.Page) (req *ds.EntityChangeRequest, err error) {
	ctx, span := s.tracer.Start(ctx, "UpdatePage")
	defer span.End()

	user := ds.UserFromContext(ctx)
	if user == nil {
		err = app.ErrUnauthorized()
		return
	}

	newPage.Content, err = app.MarkdownToHTML(newPage.ContentRaw)
	if err != nil {
		return
	}

	err = ValidateCreate(newPage)
	if err != nil {
		return
	}

	page, err := s.GetPageByPublicID(ctx, id)
	if err != nil {
		return
	}

	newPage.ID = page.ID
	newPage.OwnerID = page.OwnerID

	diff, ok := makeDiff(page, newPage)
	if !ok {
		return
	}

	req = &ds.EntityChangeRequest{
		ID:         ds.NewID(),
		EntityID:   page.ID,
		UserID:     user.ID,
		Status:     ds.EntityChangePending,
		Diff:       diff,
		Message:    "",
		Revision:   0,
		ReviewerID: nil,
		ReviewedAt: nil,
		ReviewNote: "",
		CreatedAt:  time.Now(),
		UpdatedAt:  nil,
	}

	err = s.UpdateEntityChangeRequest(ctx, req)
	if err != nil {
		return
	}

	if user.IsAdmin {
		changes, err := makeChangesDiff(page, diff)
		if err != nil {
			return nil, err
		}
		err = s.ApplyChangesToPage(ctx, changes, req, false)
		if err != nil {
			return nil, err
		}
	}

	return req, nil
}

// ApplyChangesToPage applies approved changes from a change request to a page entity.
func (s *Service) ApplyChangesToPage(ctx context.Context, changes []ChangeDiff, req *ds.EntityChangeRequest, sendNotification bool) (err error) {
	ctx, span := s.tracer.Start(ctx, "ApplyChangesToPage")
	defer span.End()

	user := ds.UserFromContext(ctx)
	if user == nil {
		return app.ErrUnauthorized()
	}

	page, err := s.GetPageByID(ctx, req.EntityID)
	if err != nil {
		return
	}

	author, err := s.GetUserByID(ctx, req.UserID)
	if err != nil {
		return
	}

	entityData, data, err := normalizeDataFromChangeRequest(page, req.Diff)
	if err != nil {
		return
	}

	err = s.db.WithTx(ctx, func(ctx context.Context) (err error) {
		err = s.ApplyChangesToEntity(ctx, page.Entity, entityData)
		if err != nil {
			return
		}

		if len(data) > 0 {
			err = s.db.ApplyChangesToPage(ctx, req.EntityID, data)
			if err != nil {
				return
			}
		}

		err = s.CommitChangeRequest(ctx, req)
		if err != nil {
			return err
		}

		if isRenameOnly(req.Diff) {
			return s.LogEntityRenamed(ctx, req.UserID, req.EntityID, page.Title, entityData["title"])
		}

		err = s.LogEntityUpdated(ctx, req.UserID, req.EntityID, page.Title, changes)
		if err != nil {
			return
		}

		return nil
	})
	if err != nil {
		return
	}

	if publicID, ok := entityData["public_id"]; ok {
		page.PublicID = app.String(publicID)
	}

	if sendNotification {
		err = email.Send(author.Email, email.ChangesApproved{
			Username:    author.Username,
			EntityTitle: page.Title,
			ViewURL:     page.PublicID,
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// isRenameOnly reports whether the update data represents a title-only change.
func isRenameOnly(data map[string]any) bool {
	_, ok := data["title"]
	return ok && len(data) == 1
}

// makeDiff compares two DataProvider states and returns a diff map that contains
// only fields whose values changed in newData compared to oldData.
//
// The comparison is performed only for keys present in oldData (acts as the allowed
// field set). The diff values contain the new values from newData. If no changes
// are found, diff is nil and hasDiff is false.
// TODO find a home for this awesome function.
func makeDiff(oldData, newData ds.DataProvider) (diff map[string]any, hasDiff bool) {
	oldMap := oldData.Data()
	newMap := newData.Data()

	for key, oldVal := range oldMap {
		newVal, ok := newMap[key]
		if !ok {
			continue // no key - no changes
		}

		if oldVal == nil || newVal == nil {
			if oldVal == newVal {
				continue
			}
		} else if reflect.DeepEqual(oldVal, newVal) {
			continue
		}

		if diff == nil {
			diff = make(map[string]any)
		}

		if oldData.PropertyType(key).Patchable() {
			newVal = app.MakePatch(app.String(oldVal), app.String(newVal))
		}

		diff[key] = newVal
	}

	return diff, diff != nil
}

// normalizeDataFromChangeRequest processes diff data from a change request and prepares it for applying.
// It performs the following transformations:
// - Applies patches to patchable properties (text-based types)
// - Converts Markdown properties to HTML and stores raw versions with "_raw" suffix
// - Separates base Entity fields from child-specific fields
//
// Returns:
//   - baseData: fields that belong to the base Entity
//   - childData: fields specific to the child entity type
//   - err: any error during patching or markdown conversion
func normalizeDataFromChangeRequest(dp ds.DataProvider, diff map[string]any) (baseData map[string]any, childData map[string]any, err error) {
	data := dp.Data()
	newData := make(map[string]any)
	for k, currentV := range data {
		newV, ok := diff[k]
		if ok {
			if dp.PropertyType(k).Patchable() {
				newV, err = app.ApplyPatch(app.String(currentV), app.String(newV))
				if err != nil {
					return
				}
			}

			if dp.PropertyType(k).Is(prop.Markdown) {
				newData[k+"_raw"] = newV

				newV, err = app.MarkdownToHTML(app.String(newV))
				if err != nil {
					return
				}
			}

			newData[k] = newV
		}
	}

	// separate Entity data from child data as they'll have different methods to handle it
	baseData = make(map[string]any)
	childData = make(map[string]any)
	baseDataKeys := new(ds.Entity).Data()
	for k := range baseDataKeys {
		if dp.PropertyType(k).Is(prop.Markdown) {
			baseDataKeys[k+"_raw"] = nil
		}
	}

	for k, v := range newData {
		if _, ok := baseDataKeys[k]; ok {
			baseData[k] = v
			continue
		}

		childData[k] = v
	}

	return
}
