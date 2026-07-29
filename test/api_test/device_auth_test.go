package api_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/goplease-game/content-server/app/ds"
	"github.com/goplease-game/content-server/app/service"
	"github.com/goplease-game/content-server/server/handler"
	"github.com/goplease-game/content-server/server/request"
	"github.com/goplease-game/content-server/server/response"
	"github.com/goplease-game/content-server/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	deviceAuthCodePath    = "/device-auth/code/"
	deviceAuthConsumePath = "/device-auth/consume/"
	deviceAuthApprovePath = "/device-auth/%s/approve/"
	deviceAuthDenyPath    = "/device-auth/%s/deny/"
)

func TestDeviceAuthCreate(t *testing.T) {
	req := request.CreateDeviceAuthRequest{
		ClientInfo: "go, please client on Windows",
	}

	var resp ds.DeviceAuthRequest
	Request(t, RequestArgs{
		method:       http.MethodPost,
		path:         deviceAuthCodePath,
		body:         req,
		bindResponse: &resp,
		assertStatus: http.StatusOK,
	})

	assert.NotEmpty(t, resp.DeviceCode)
	assert.NotEmpty(t, resp.UserCode)
	assert.NotEqual(t, resp.DeviceCode, resp.UserCode)

	test.AssertInDB(t, tt.DB, "device_auth_requests", test.Data{
		"user_code":   resp.UserCode,
		"device_code": resp.DeviceCode,
		"status":      ds.DeviceAuthRequestStatusPending,
		"client_info": req.ClientInfo,
	})

	t.Run("codes are unique across requests", func(t *testing.T) {
		var resp2 ds.DeviceAuthRequest
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         deviceAuthCodePath,
			body:         req,
			bindResponse: &resp2,
			assertStatus: http.StatusOK,
		})

		assert.NotEqual(t, resp.DeviceCode, resp2.DeviceCode)
		assert.NotEqual(t, resp.UserCode, resp2.UserCode)
	})
}

func TestDeviceAuthApprove(t *testing.T) {
	user := create[ds.User](t, ds.User{EmailConfirmed: true})
	loginAs(t, user)

	authReq := create[ds.DeviceAuthRequest](t)

	var resp response.Status
	Request(t, RequestArgs{
		method:       http.MethodPost,
		path:         pf(deviceAuthApprovePath, authReq.UserCode),
		bindResponse: &resp,
		assertStatus: http.StatusOK,
	})

	test.AssertInDB(t, tt.DB, "device_auth_requests", test.Data{
		"user_code": authReq.UserCode,
		"status":    ds.DeviceAuthRequestStatusApproved,
		"user_id":   user.ID,
	})

	t.Run("unknown user_code", func(t *testing.T) {
		var errResp handler.Error
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         pf(deviceAuthApprovePath, "ZZZZ-ZZZZ"),
			bindResponse: &errResp,
			assertStatus: http.StatusNotFound,
		})
	})

	t.Run("already approved code cannot be approved again", func(t *testing.T) {
		authReq := create(t, ds.DeviceAuthRequest{
			Status:     ds.DeviceAuthRequestStatusApproved,
			ApprovedAt: new(time.Now()),
		})

		var errResp handler.Error
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         pf(deviceAuthApprovePath, authReq.UserCode),
			bindResponse: &errResp,
			assertStatus: http.StatusUnprocessableEntity,
		})
	})

	t.Run("expired request cannot be approved", func(t *testing.T) {
		authReq := create(t, ds.DeviceAuthRequest{
			ExpiresAt: time.Now().Add(-time.Minute),
		})

		var errResp handler.Error
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         pf(deviceAuthApprovePath, authReq.UserCode),
			bindResponse: &errResp,
			assertStatus: http.StatusUnprocessableEntity,
		})
	})
}

func TestDeviceAuthDeny(t *testing.T) {
	user := create[ds.User](t, ds.User{EmailConfirmed: true})
	loginAs(t, user)

	authReq := create[ds.DeviceAuthRequest](t)

	var resp response.Status
	Request(t, RequestArgs{
		method:       http.MethodPost,
		path:         pf(deviceAuthDenyPath, authReq.UserCode),
		bindResponse: &resp,
		assertStatus: http.StatusOK,
	})

	test.AssertInDB(t, tt.DB, "device_auth_requests", test.Data{
		"user_code": authReq.UserCode,
		"status":    ds.DeviceAuthRequestStatusDenied,
	})
}

func TestDeviceAuthConsume(t *testing.T) {
	user := create[ds.User](t, ds.User{EmailConfirmed: true})
	loginAs(t, user)

	t.Run("pending request returns pending status, no token", func(t *testing.T) {
		authReq := create[ds.DeviceAuthRequest](t)

		var resp service.ConsumeDeviceAuthRequestResult
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         deviceAuthConsumePath,
			body:         request.ConsumeDeviceAuthRequest{Code: authReq.DeviceCode},
			bindResponse: &resp,
			assertStatus: http.StatusOK,
		})

		assert.Equal(t, ds.DeviceAuthRequestStatusPending, resp.Status)
		assert.Nil(t, resp.AuthToken, nil)
	})

	t.Run("approved request returns token exactly once", func(t *testing.T) {
		authReq := create(t, ds.DeviceAuthRequest{
			Status: ds.DeviceAuthRequestStatusApproved,
		})

		var resp service.ConsumeDeviceAuthRequestResult
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         deviceAuthConsumePath,
			body:         request.ConsumeDeviceAuthRequest{Code: authReq.DeviceCode},
			bindResponse: &resp,
			assertStatus: http.StatusOK,
		})

		require.NotNil(t, resp.AuthToken)
		assert.NotEmpty(t, *resp.AuthToken)
		assert.Equal(t, ds.DeviceAuthRequestStatusApproved, resp.Status)

		test.AssertInDB(t, tt.DB, "device_auth_requests", test.Data{
			"device_code": authReq.DeviceCode,
			"status":      ds.DeviceAuthRequestStatusConsumed,
			"user_id":     user.ID,
		})

		t.Run("second consume does not return a token again", func(t *testing.T) {
			var resp service.ConsumeDeviceAuthRequestResult
			Request(t, RequestArgs{
				method:       http.MethodPost,
				path:         deviceAuthConsumePath,
				body:         request.ConsumeDeviceAuthRequest{Code: authReq.DeviceCode},
				bindResponse: &resp,
				assertStatus: http.StatusOK,
			})

			assert.Nil(t, resp.AuthToken)
			assert.Equal(t, ds.DeviceAuthRequestStatusConsumed, resp.Status)
		})
	})

	t.Run("denied request returns denied status, no token", func(t *testing.T) {
		authReq := create(t, ds.DeviceAuthRequest{
			Status: ds.DeviceAuthRequestStatusDenied,
		})

		var resp service.ConsumeDeviceAuthRequestResult
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         deviceAuthConsumePath,
			body:         request.ConsumeDeviceAuthRequest{Code: authReq.DeviceCode},
			bindResponse: &resp,
			assertStatus: http.StatusOK,
		})

		assert.Nil(t, resp.AuthToken)
		assert.Equal(t, ds.DeviceAuthRequestStatusDenied, resp.Status)
	})

	t.Run("unknown device_code", func(t *testing.T) {
		var errResp handler.Error
		Request(t, RequestArgs{
			method:       http.MethodPost,
			path:         deviceAuthConsumePath,
			body:         request.ConsumeDeviceAuthRequest{Code: "unknown-code"},
			bindResponse: &errResp,
			assertStatus: http.StatusNotFound,
		})
	})
}
