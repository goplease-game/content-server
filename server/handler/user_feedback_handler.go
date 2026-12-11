package handler

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/service"
	"github.com/goplease-game/content-server/server/request"
)

// feedbackBodyMaxLen is the largest feedback request accepted: the largest
// screenshot and game log, and room for the form's text and framing.
const feedbackBodyMaxLen = service.FeedbackScreenshotMaxLen + service.FeedbackGameLogUploadMaxLen + 64<<10

// CreateUserFeedback stores feedback a player sent from the game. Guests
// can send it too; a signed-in player's feedback is tied to their account.
//
//	@ID			CreateUserFeedback
//	@Summary	Send feedback
//	@Tags		feedback
//	@Accept		multipart/form-data
//	@Produce	json
//	@Param		text			formData	string	true	"Feedback text"
//	@Param		source			formData	string	true	"Where it is sent from"	Enums(main_menu, match)
//	@Param		match_id		formData	string	false	"Game server's arena ID, for source match"
//	@Param		client_version	formData	string	false	"Client's build"
//	@Param		os				formData	string	false	"Operating system the client runs on"
//	@Param		game_log		formData	file	false	"Game log, a JSON array, gzipped or not, for source match"
//	@Param		screenshot		formData	file	false	"PNG of the game, for source match"
//	@Success	201				{object}	ds.UserFeedback
//	@Failure	400				{object}	Error	"Malformed or too large request"
//	@Failure	422				{object}	Error
//	@Failure	429				{object}	Error	"Too much feedback sent recently"
//	@Failure	500				{object}	Error
//	@Router		/feedback/ [post]
func (h *Handler) CreateUserFeedback(w http.ResponseWriter, r *http.Request) {
	ctx, span := h.tracer.Start(r.Context(), "CreateUserFeedback")
	defer span.End()

	r.Body = http.MaxBytesReader(w, r.Body, feedbackBodyMaxLen)
	req, err := readFeedbackForm(r)
	if err != nil {
		Abort(w, r, err)
		return
	}

	in := service.NewUserFeedback{
		Text:          req.Text,
		Source:        req.Source,
		MatchID:       req.MatchID,
		ClientVersion: req.ClientVersion,
		OS:            req.OS,
		GameLog:       req.GameLog,
		Screenshot:    req.Screenshot,
	}
	if user := ds.UserFromContext(ctx); user != nil {
		in.UserID = user.ID
	}

	fb, err := h.service.CreateUserFeedback(ctx, in)
	if err != nil {
		Abort(w, r, err)
		return
	}

	jsonCreated(w, fb)
}

// readFeedbackForm reads the feedback form, all of it in memory: the body
// is limited to feedbackBodyMaxLen.
func readFeedbackForm(r *http.Request) (*request.CreateUserFeedback, error) {
	err := r.ParseMultipartForm(feedbackBodyMaxLen)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) || errors.Is(err, multipart.ErrMessageTooLarge) {
			return nil, app.ErrBadRequest("Feedback too large. Max is %dMB", feedbackBodyMaxLen>>20)
		}

		return nil, app.ErrBadRequest("Invalid multipart form: %v", err)
	}

	req := &request.CreateUserFeedback{
		Text:          r.FormValue("text"),
		Source:        ds.FeedbackSource(r.FormValue("source")),
		MatchID:       r.FormValue("match_id"),
		ClientVersion: r.FormValue("client_version"),
		OS:            r.FormValue("os"),
	}
	req.GameLog, err = formFileBytes(r, "game_log")
	if err != nil {
		return nil, err
	}
	req.Screenshot, err = formFileBytes(r, "screenshot")
	if err != nil {
		return nil, err
	}

	return req, nil
}

// formFileBytes returns the content of the form's file named name; nil if
// it was not sent.
func formFileBytes(r *http.Request, name string) ([]byte, error) {
	f, _, err := r.FormFile(name)
	if errors.Is(err, http.ErrMissingFile) {
		return nil, nil
	}
	if err != nil {
		return nil, app.ErrBadRequest("Invalid %s file: %v", name, err)
	}
	defer func() { _ = f.Close() }()

	b, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}

	return b, nil
}
