package request

// CreateDeviceAuthRequest is the payload for creating a new device
// authorization request (RFC 8628 device authorization grant).
type CreateDeviceAuthRequest struct {
	// ClientInfo describes the requesting client (e.g. "go, please client on
	// Windows"), shown to the user on the approval page.
	ClientInfo string `json:"client_info"`
}

// ConsumeDeviceAuthRequest is the payload used by a client polling for the
// outcome of a device authorization request.
type ConsumeDeviceAuthRequest struct {
	// Code is the device_code returned by CreateDeviceAuthRequest. It is a
	// long-lived secret known only to the polling client and the server.
	Code string `json:"code"`
}
