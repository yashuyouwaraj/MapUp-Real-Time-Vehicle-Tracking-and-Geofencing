package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestOriginCheckMiddlewareAllowsSameOriginAndNonBrowserRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(OriginCheckMiddleware())
	router.POST("/mutation", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	for _, test := range []struct {
		name   string
		header string
		value  string
	}{
		{name: "same origin", header: "Origin", value: "http://example.test"},
		{name: "same origin referer", header: "Referer", value: "http://example.test/page"},
		{name: "same-origin fetch metadata", header: "Sec-Fetch-Site", value: "same-origin"},
		{name: "command-line client", header: "", value: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "http://example.test/mutation", nil)
			if test.header != "" {
				request.Header.Set(test.header, test.value)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
			}
		})
	}
}

func TestOriginCheckMiddlewareRejectsCrossOriginUnsafeRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(OriginCheckMiddleware())
	router.POST("/mutation", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	for _, test := range []struct {
		name   string
		header string
		value  string
	}{
		{name: "foreign origin", header: "Origin", value: "https://attacker.example"},
		{name: "same host but different scheme", header: "Origin", value: "https://example.test"},
		{name: "opaque origin", header: "Origin", value: "null"},
		{name: "origin with path", header: "Origin", value: "https://example.test/attacker"},
		{name: "foreign referer", header: "Referer", value: "https://attacker.example/form"},
		{name: "same-site sibling without origin", header: "Sec-Fetch-Site", value: "same-site"},
		{name: "cross-site without origin", header: "Sec-Fetch-Site", value: "cross-site"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "http://example.test/mutation", nil)
			request.Header.Set(test.header, test.value)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
			}
			var body struct {
				Message string `json:"message"`
				TimeNS  string `json:"time_ns"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Message != "request origin is not allowed" || body.TimeNS == "" {
				t.Fatalf("unexpected error response: %+v", body)
			}
		})
	}
}

func TestOriginCheckMiddlewareDoesNotBlockSafeMethods(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(OriginCheckMiddleware())
	router.GET("/read", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "http://example.test/read", nil)
	request.Header.Set("Origin", "https://attacker.example")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
	}
}

func TestProtectedRequestsRejectForeignOriginBeforeHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, err := New("operator", "unit-test-password", []byte("unit-test-signing-key-that-is-at-least-32-bytes"), false)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(OriginCheckMiddleware())
	router.POST("/auth/login", authenticator.Login)

	request := httptest.NewRequest(http.MethodPost, "http://example.test/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://attacker.example")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	assertStatusAndTimeNS(t, response, http.StatusForbidden)
}
