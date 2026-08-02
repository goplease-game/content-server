package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	"time"

	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
)

const (
	deviceCodeBytes  = 32
	userCodeLength   = 8
	userCodeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
)

var (
	// ErrInvalidDeviceAuthRequest is returned when a device auth request
	// cannot be found by its user_code, or is found but is no longer pending
	// (already approved/denied/consumed) or has expired.
	ErrInvalidDeviceAuthRequest = app.ErrUnprocessable("invalid device auth request")

	// ErrGeneratingUserCode is returned when a unique user_code could not be
	// generated after the maximum number of retry attempts.
	ErrGeneratingUserCode = app.ErrInternal("unable to generate user code")
)

// CreateDeviceAuthRequest starts a new device authorization flow:
// it generates a device_code (long, secret, used only by the polling
// client) and a user_code (short, human-readable, shown on the approval
// page), and persists a pending request. Collisions on user_code are
// retried; a device_code collision is treated as an RNG failure and
// returned as an error rather than retried.
func (s *Service) CreateDeviceAuthRequest(ctx context.Context, clientInfo string) (req *ds.DeviceAuthRequest, err error) {
	ctx, span := s.tracer.Start(ctx, "CreateDeviceAuthRequest")
	defer span.End()

	deviceCode, err := generateDeviceCode()
	if err != nil {
		return nil, fmt.Errorf("generate device code: %w", err)
	}

	now := time.Now()

	attempts := 10
	for range attempts {
		userCode, codeErr := generateUserCode()
		if codeErr != nil {
			return nil, fmt.Errorf("generate user code: %w", codeErr)
		}

		req = &ds.DeviceAuthRequest{
			ID:         ds.NewID(),
			UserID:     ds.NilID,
			DeviceCode: deviceCode,
			UserCode:   userCode,
			Status:     ds.DeviceAuthRequestStatusPending,
			ClientInfo: clientInfo,
			CreatedAt:  now,
			ExpiresAt:  now.Add(time.Minute * time.Duration(app.Config().DeviceAuthTTLMinutes)),
			ApprovedAt: nil,
		}

		err = s.db.CreateDeviceAuthRequest(ctx, req)
		if err == nil {
			return req, nil
		}

		column, isUnique := app.IsUniqueViolation(err)
		if !isUnique {
			return nil, err
		}

		switch column {
		case "user_code": // retry
			continue
		case "device_code":
			// Astronomically unlikely with 256 bits of entropy — if this ever
			// fires, something is wrong with the RNG itself, not just bad luck.
			return nil, fmt.Errorf("device_code collision: %w", err)
		default:
			return nil, err
		}
	}

	return nil, ErrGeneratingUserCode
}

// ConsumeDeviceAuthRequestResult is the outcome of a poll against a device
// auth request. AuthToken and User are only populated the first time the
// request is polled after being approved; subsequent polls return the same
// Status ("consumed") without reissuing a token.
type ConsumeDeviceAuthRequestResult struct {
	Status    ds.DeviceAuthRequestStatus `json:"status"`
	User      *ds.User                   `json:"user,omitempty"`
	AuthToken *string                    `json:"auth_token,omitempty"` //nolint:gosec
}

// ConsumeDeviceAuthRequest is called by the polling client with its
// device_code. It reports the current status of the request and, the first
// time it observes an approved request, issues a session token and marks
// the request as consumed so the token cannot be reissued on a later poll.
func (s *Service) ConsumeDeviceAuthRequest(ctx context.Context, code string) (res ConsumeDeviceAuthRequestResult, err error) {
	ctx, span := s.tracer.Start(ctx, "ConsumeDeviceAuthRequest")
	defer span.End()

	req, err := s.db.FindDeviceAuthRequestByDeviceCode(ctx, code)
	if err != nil {
		return
	}

	if req.Status == ds.DeviceAuthRequestStatusPending && req.ExpiresAt.Before(time.Now()) {
		res.Status = ds.DeviceAuthRequestStatusExpired
		return
	}

	res.Status = req.Status
	if req.Status != ds.DeviceAuthRequestStatusApproved {
		return
	}

	user, err := s.GetUserByID(ctx, req.UserID)
	if err != nil {
		return
	}

	token, err := s.newSignedSessionToken(ctx, user.ID)
	if err != nil {
		return
	}

	err = s.db.UpdateDeviceAuthRequestStatus(ctx, req.ID, ds.DeviceAuthRequestStatusConsumed, user.ID)
	if err != nil {
		return
	}

	res.User = user
	res.AuthToken = &token

	return
}

// FindDeviceAuthRequestByUserCode looks up a device auth request by its
// user_code and returns ErrInvalidDeviceAuthRequest unless it is still
// pending and not yet expired.
func (s *Service) FindDeviceAuthRequestByUserCode(ctx context.Context, code string) (req *ds.DeviceAuthRequest, err error) {
	ctx, span := s.tracer.Start(ctx, "FindDeviceAuthRequestByUserCode")
	defer span.End()

	req, err = s.db.FindDeviceAuthRequestByUserCode(ctx, code)
	if err != nil {
		return
	}

	if req.Status != ds.DeviceAuthRequestStatusPending {
		err = ErrInvalidDeviceAuthRequest
		return
	}

	if req.ExpiresAt.Before(time.Now()) {
		err = ErrInvalidDeviceAuthRequest
		return
	}

	return
}

// ApproveDeviceAuthRequest grants the pending device auth request
// identified by user_code to userID. Returns ErrInvalidDeviceAuthRequest if
// the request is missing, already resolved, or expired.
func (s *Service) ApproveDeviceAuthRequest(ctx context.Context, code string, userID ds.ID) (err error) {
	ctx, span := s.tracer.Start(ctx, "ApproveDeviceAuthRequest")
	defer span.End()

	req, err := s.FindDeviceAuthRequestByUserCode(ctx, code)
	if err != nil {
		return
	}

	return s.db.ApproveDeviceAuthRequest(ctx, req.ID, userID)
}

// DenyDeviceAuthRequest rejects the pending device auth request identified
// by user_code on behalf of userID. Returns ErrInvalidDeviceAuthRequest if
// the request is missing, already resolved, or expired.
func (s *Service) DenyDeviceAuthRequest(ctx context.Context, code string, userID ds.ID) (err error) {
	ctx, span := s.tracer.Start(ctx, "DenyDeviceAuthRequest")
	defer span.End()

	req, err := s.FindDeviceAuthRequestByUserCode(ctx, code)
	if err != nil {
		return
	}

	return s.db.UpdateDeviceAuthRequestStatus(ctx, req.ID, ds.DeviceAuthRequestStatusDenied, userID)
}

// generateDeviceCode returns a long, cryptographically random, URL-safe
// secret. It is never shown to the user and is only ever sent in request
// bodies, so length and character set favor entropy over readability.
func generateDeviceCode() (string, error) {
	b := make([]byte, deviceCodeBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// generateUserCode returns a short, human-readable code meant to be typed,
// read aloud, or displayed on a screen. The alphabet excludes visually
// ambiguous characters (0/O, 1/I/L).
func generateUserCode() (string, error) {
	b := make([]byte, userCodeLength)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(userCodeAlphabet))))
		if err != nil {
			return "", err
		}
		b[i] = userCodeAlphabet[n.Int64()]
	}

	return fmt.Sprintf("%s-%s", b[:4], b[4:]), nil // XXXX-XXXX
}
