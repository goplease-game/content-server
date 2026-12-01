package response

// NewDeviceAuth is returned when a device starts the sign-in flow.
type NewDeviceAuth struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
}
