package factory

import (
	"context"
	"time"

	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/test/factory/random"
)

// NewDeviceAuthRequest ...
func (f *Factory) NewDeviceAuthRequest(overrideOpt ...ds.DeviceAuthRequest) (m *ds.DeviceAuthRequest) {
	m = &ds.DeviceAuthRequest{
		ID:         ds.NilID,
		UserID:     ds.NilID,
		DeviceCode: random.String(64),
		UserCode:   random.String(64),
		Status:     ds.DeviceAuthRequestStatusPending,
		ClientInfo: random.Title(),
		CreatedAt:  time.Now(),
		ExpiresAt:  time.Now().Add(time.Hour),
		ApprovedAt: nil,
	}

	if len(overrideOpt) == 1 {
		merge(m, overrideOpt[0])
	}

	return
}

// CreateDeviceAuthRequest ...
func (f *Factory) CreateDeviceAuthRequest(overrideOpt ...ds.DeviceAuthRequest) (
	m *ds.DeviceAuthRequest, err error) {
	m = f.NewDeviceAuthRequest(overrideOpt...)

	err = f.repo.CreateDeviceAuthRequest(context.Background(), m)
	return
}
