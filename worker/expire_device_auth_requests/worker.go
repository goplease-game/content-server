// Package expiredeviceauthrequests ...
package expiredeviceauthrequests

import (
	"context"
	"time"

	"github.com/go-co-op/gocron/v2"
	"github.com/goplease-game/content-server/app"
	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/service"
)

// Job implements the worker.Job interface for cleaning up expired device auth requests.
type Job struct{}

// NewJob ...
func NewJob() *Job {
	return &Job{}
}

// Name returns the unique name of the job.
func (w Job) Name() string {
	return "DEVICE_AUTH:EXPIRE_STALE_REQUESTS"
}

// Schedule defines when the job should run.
func (w Job) Schedule() gocron.JobDefinition {
	return gocron.DurationJob(time.Minute)
}

// Do executes the job's task.
func (w Job) Do(ctx context.Context, _ *service.Service, db *app.DB) (err error) {
	_, err = db.Exec(ctx,
		`UPDATE device_auth_requests SET status = $1 WHERE status = $2 AND expires_at < NOW()`,
		ds.DeviceAuthRequestStatusExpired, ds.DeviceAuthRequestStatusPending)
	return
}
