package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/ratelimit"
)

func TestRegistrationRateLimitUsesVerifiedForwardedAddressOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RegistrationRateLimit(
		ratelimit.NewKeyedWindowLimiter(1, time.Hour, 10),
		"trusted-proxy-secret",
	))
	router.POST("/auth/register", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	first := registrationLimitRequest(router, "203.0.113.8, 192.0.2.10", true)
	secondClient := registrationLimitRequest(router, "203.0.113.8, 192.0.2.11", true)
	repeated := registrationLimitRequest(router, "198.51.100.9, 192.0.2.10", true)
	untrustedFirst := registrationLimitRequest(router, "198.51.100.1", false)
	untrustedRepeated := registrationLimitRequest(router, "198.51.100.2", false)
	if first.Code != http.StatusNoContent || secondClient.Code != http.StatusNoContent {
		t.Fatalf("separate trusted clients were rejected: %d, %d", first.Code, secondClient.Code)
	}
	if repeated.Code != http.StatusTooManyRequests {
		t.Fatalf("repeated client status = %d, want %d", repeated.Code, http.StatusTooManyRequests)
	}
	if untrustedFirst.Code != http.StatusNoContent || untrustedRepeated.Code != http.StatusTooManyRequests {
		t.Fatalf("untrusted forwarded addresses bypassed the remote-peer limit: %d, %d", untrustedFirst.Code, untrustedRepeated.Code)
	}
}

func registrationLimitRequest(router http.Handler, forwardedAddress string, trusted bool) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/register", nil)
	request.RemoteAddr = "127.0.0.1:54321"
	request.Header.Set("X-Forwarded-For", forwardedAddress)
	if trusted {
		request.Header.Set(trustedProxySecretHeader, "trusted-proxy-secret")
	}
	router.ServeHTTP(response, request)
	return response
}
