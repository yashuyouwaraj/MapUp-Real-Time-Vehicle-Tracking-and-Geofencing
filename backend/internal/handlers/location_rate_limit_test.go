package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/ratelimit"
)

func TestLocationRateLimitReturns429WithTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/vehicles/location", LocationRateLimit(ratelimit.NewWindowLimiter(1, time.Hour)), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	first := httptest.NewRecorder()
	router.ServeHTTP(first, httptest.NewRequest(http.MethodPost, "/vehicles/location", nil))
	if first.Code != http.StatusNoContent {
		t.Fatalf("first request status = %d, want %d", first.Code, http.StatusNoContent)
	}

	second := httptest.NewRecorder()
	router.ServeHTTP(second, httptest.NewRequest(http.MethodPost, "/vehicles/location", nil))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second request status = %d, want %d", second.Code, http.StatusTooManyRequests)
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(second.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode rate-limit response: %v", err)
	}
	if len(result["time_ns"]) == 0 || string(result["message"]) != `"location update rate limit exceeded"` {
		t.Fatalf("unexpected rate-limit response: %s", second.Body.String())
	}
}
