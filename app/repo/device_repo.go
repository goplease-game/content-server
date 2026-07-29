package repo

import (
	"context"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
)

var (
	// ErrDeviceAuthRequestNotFound is a sentinel error returned when an auth request not found.
	ErrDeviceAuthRequestNotFound = app.ErrNotFound("device auth request not found")
)

// CreateDeviceAuthRequest inserts a new device auth request. If req.ID or
// req.CreatedAt are zero values, they are populated before insertion.
func (r *Repo) CreateDeviceAuthRequest(ctx context.Context, req *ds.DeviceAuthRequest) error {
	_, span := r.tracer.Start(ctx, "CreateDeviceAuthRequest")
	defer span.End()

	if req.ID.IsNil() {
		req.ID = ds.NewID()
	}

	if req.CreatedAt.IsZero() {
		req.CreatedAt = time.Now()
	}

	return r.insert(ctx, "device_auth_requests", data{
		"id":          req.ID,
		"user_id":     req.UserID,
		"device_code": req.DeviceCode,
		"user_code":   req.UserCode,
		"status":      req.Status,
		"client_info": req.ClientInfo,
		"created_at":  req.CreatedAt,
		"expires_at":  req.ExpiresAt,
		"approved_at": req.ApprovedAt,
	})
}

// FindDeviceAuthRequestByUserCode looks up a device auth request by its
// short, human-facing user_code.
func (r *Repo) FindDeviceAuthRequestByUserCode(ctx context.Context, code string) (req *ds.DeviceAuthRequest, err error) {
	_, span := r.tracer.Start(ctx, "FindDeviceAuthRequestByUserCode")
	defer span.End()

	req = new(ds.DeviceAuthRequest)
	err = pgxscan.Get(ctx, r.getDB(ctx), req, `SELECT * FROM device_auth_requests WHERE user_code = $1`, code)
	if noRows(err) {
		return nil, ErrDeviceAuthRequestNotFound
	}

	return req, err
}

// FindDeviceAuthRequestByDeviceCode looks up a device auth request by its
// long, secret device_code.
func (r *Repo) FindDeviceAuthRequestByDeviceCode(ctx context.Context, code string) (req *ds.DeviceAuthRequest, err error) {
	_, span := r.tracer.Start(ctx, "FindDeviceAuthRequestByDeviceCode")
	defer span.End()

	req = new(ds.DeviceAuthRequest)
	err = pgxscan.Get(ctx, r.getDB(ctx), req, `SELECT * FROM device_auth_requests WHERE device_code = $1`, code)
	if noRows(err) {
		return nil, ErrDeviceAuthRequestNotFound
	}

	return req, err
}

// FindDeviceAuthRequestByID looks up a device auth request by its internal
// primary key.
func (r *Repo) FindDeviceAuthRequestByID(ctx context.Context, id ds.ID) (req *ds.DeviceAuthRequest, err error) {
	_, span := r.tracer.Start(ctx, "FindDeviceAuthRequestByID")
	defer span.End()

	req = new(ds.DeviceAuthRequest)
	err = pgxscan.Get(ctx, r.getDB(ctx), req, `SELECT * FROM device_auth_requests WHERE id = $1`, id)
	if noRows(err) {
		return nil, ErrDeviceAuthRequestNotFound
	}

	return req, err
}

// ApproveDeviceAuthRequest marks the request identified by id as approved,
// associates it with userID, and stamps approved_at with the current time.
func (r *Repo) ApproveDeviceAuthRequest(ctx context.Context, id ds.ID, userID ds.ID) (err error) {
	_, span := r.tracer.Start(ctx, "ApproveDeviceAuthRequest")
	defer span.End()

	return r.update(ctx, id, "device_auth_requests", data{
		"user_id":     userID,
		"status":      ds.DeviceAuthRequestStatusApproved,
		"approved_at": time.Now(),
	})
}

// UpdateDeviceAuthRequestStatus sets the request's status and associated
// user without touching approved_at. Used for denying, consuming, or
// expiring a request.
func (r *Repo) UpdateDeviceAuthRequestStatus(ctx context.Context, id ds.ID, status ds.DeviceAuthRequestStatus, userID ds.ID) (err error) {
	_, span := r.tracer.Start(ctx, "UpdateDeviceAuthRequestStatus")
	defer span.End()

	return r.update(ctx, id, "device_auth_requests", data{
		"user_id": userID,
		"status":  status,
	})
}
