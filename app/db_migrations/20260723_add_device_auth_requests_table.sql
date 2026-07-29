CREATE TABLE device_auth_requests
(
    id          UUID PRIMARY KEY,
    device_code TEXT        NOT NULL UNIQUE,
    user_code   TEXT        NOT NULL UNIQUE,
    -- see enum at ds/device_auth_request.go
    status      TEXT        NOT NULL DEFAULT 'pending',
    user_id     UUID REFERENCES users (id),
    client_info TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    approved_at TIMESTAMPTZ
);

CREATE INDEX idx_device_auth_requests_device_code ON device_auth_requests (device_code);
CREATE INDEX idx_device_auth_requests_user_code ON device_auth_requests (user_code);
CREATE INDEX idx_device_auth_requests_expires_at ON device_auth_requests (expires_at) WHERE status = 'pending';