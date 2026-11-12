package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestFrameworkErrorsUseAPIResponseEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouter(logger, time.Second)
	router.GET("/known", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	router.GET("/panic", func(*gin.Context) {
		panic("test panic")
	})

	tests := []struct {
		name        string
		method      string
		path        string
		wantStatus  int
		wantMessage string
	}{
		{name: "not found", method: http.MethodGet, path: "/missing", wantStatus: http.StatusNotFound, wantMessage: "not found"},
		{name: "method not allowed", method: http.MethodPost, path: "/known", wantStatus: http.StatusMethodNotAllowed, wantMessage: "method not allowed"},
		{name: "recovery", method: http.MethodGet, path: "/panic", wantStatus: http.StatusInternalServerError, wantMessage: "internal server error"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(test.method, test.path, nil)
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
			var body struct {
				Message string `json:"message"`
				TimeNS  string `json:"time_ns"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Message != test.wantMessage {
				t.Errorf("message = %q, want %q", body.Message, test.wantMessage)
			}
			if elapsed, err := strconv.ParseInt(body.TimeNS, 10, 64); err != nil || elapsed < 0 {
				t.Errorf("time_ns = %q, want a non-negative integer", body.TimeNS)
			}
		})
	}
}

func TestRouterRejectsCrossOriginMutations(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouter(logger, time.Second)
	router.POST("/mutation", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodPost, "http://example.test/mutation", nil)
	request.Header.Set("Origin", "https://attacker.example")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin mutation status = %d, want %d", response.Code, http.StatusForbidden)
	}
	var body struct {
		TimeNS string `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode origin error: %v", err)
	}
	if body.TimeNS == "" {
		t.Fatal("origin error omitted time_ns")
	}
}

func TestRouterDisablesResponseCaching(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouter(logger, time.Second)
	router.GET("/private", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/private", nil))
	if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q, want private, no-store", got)
	}
}

func TestRequestTimeoutDoesNotApplyToWebSocketPath(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouter(logger, time.Second)
	registerDeadlineProbe := func(c *gin.Context) {
		_, hasDeadline := c.Request.Context().Deadline()
		c.JSON(http.StatusOK, gin.H{"has_deadline": hasDeadline})
	}
	router.GET("/bounded", registerDeadlineProbe)
	router.GET("/ws/alerts", registerDeadlineProbe)

	for _, test := range []struct {
		path         string
		wantDeadline bool
	}{
		{path: "/bounded", wantDeadline: true},
		{path: "/ws/alerts", wantDeadline: false},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))

		var body struct {
			HasDeadline bool `json:"has_deadline"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s response: %v", test.path, err)
		}
		if body.HasDeadline != test.wantDeadline {
			t.Errorf("%s deadline = %t, want %t", test.path, body.HasDeadline, test.wantDeadline)
		}
	}
}
