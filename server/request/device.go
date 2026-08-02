package request

// ConsumeDeviceAuthRequest is the payload used by a client polling for the
// outcome of a device authorization request.
type ConsumeDeviceAuthRequest struct {
	// Code is the device_code returned by CreateDeviceAuthRequest. It is a
	// long-lived secret known only to the polling client and the server.
	Code string `json:"code"`
}
