package ds

import (
	"time"
)

// DeviceAuthRequestStatus represents the lifecycle state of a device
// authorization request.
type DeviceAuthRequestStatus string

const (
	// DeviceAuthRequestStatusPending means the request has been created and
	// is awaiting the user's decision on the approval page.
	DeviceAuthRequestStatusPending DeviceAuthRequestStatus = "pending"

	// DeviceAuthRequestStatusApproved means the user approved the request.
	// It transitions to Consumed once the client retrieves its token.
	DeviceAuthRequestStatusApproved DeviceAuthRequestStatus = "approved"

	// DeviceAuthRequestStatusDenied means the user explicitly rejected the
	// request.
	DeviceAuthRequestStatusDenied DeviceAuthRequestStatus = "denied"

	// DeviceAuthRequestStatusExpired means the request's TTL elapsed before
	// it was approved or denied.
	DeviceAuthRequestStatusExpired DeviceAuthRequestStatus = "expired"

	// DeviceAuthRequestStatusConsumed means an approved request's token has
	// already been issued to the polling client and cannot be reissued.
	DeviceAuthRequestStatusConsumed DeviceAuthRequestStatus = "consumed"
)

// DeviceAuthRequest represents a single device authorization flow: a client
// (e.g. a native game client) requests a code pair, the user approves or
// denies it on a web page, and the client polls for the outcome.
type DeviceAuthRequest struct {
	// ID is the internal primary key. Never exposed to clients or the web.
	ID ID `json:"-"`

	// UserID is the account that approved or denied the request. Nil until
	// resolved.
	UserID ID `json:"-"`

	// DeviceCode is the long, cryptographically random secret used only by
	// the polling client. Never shown to the user or exposed in the browser.
	DeviceCode string `json:"device_code"`

	// UserCode is the short, human-readable code shown to the user and used
	// on the approval page URL.
	UserCode string `json:"user_code"`

	// Status is the current lifecycle state of the request.
	Status DeviceAuthRequestStatus `json:"-"`

	// ClientInfo describes the requesting client, shown to the user on the
	// approval page (e.g. "go, please client on Windows").
	ClientInfo string `json:"-"`

	CreatedAt time.Time `json:"-"`
	ExpiresAt time.Time `json:"-"`

	// ApprovedAt is set when the request transitions to Approved, nil
	// otherwise.
	ApprovedAt *time.Time `json:"-"`
}
