package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/handlers"
)

func TestHealthResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/health", handlers.Health)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}

	var body struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		TimeNS  string `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}

	if body.Status != "ok" {
		t.Errorf("expected status %q, got %q", "ok", body.Status)
	}
	if body.Message == "" {
		t.Error("expected a non-empty health message")
	}
	nanoseconds, err := strconv.ParseInt(body.TimeNS, 10, 64)
	if err != nil || nanoseconds < 0 {
		t.Errorf("expected non-negative numeric time_ns, got %q", body.TimeNS)
	}
}

type testDatabasePinger struct {
	err error
}

func (p testDatabasePinger) Ping(context.Context) error {
	return p.err
}

func TestReadinessRequiresDatabase(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/ready", handlers.Readiness(testDatabasePinger{err: errors.New("database unavailable")}))

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/ready", nil))

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d", http.StatusServiceUnavailable, response.Code)
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode readiness response: %v", err)
	}
	if body.Status != "not_ready" {
		t.Errorf("expected status %q, got %q", "not_ready", body.Status)
	}
}

func TestReadinessSucceedsWhenDatabaseIsAvailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/ready", handlers.Readiness(testDatabasePinger{}))

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/ready", nil))

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.Code)
	}
}
