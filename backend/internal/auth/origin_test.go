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
	authenticator, _ := newTestAuthenticator(t, false)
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

func TestOriginCheckMiddlewareRequiresTrustedProxyForFrontendOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	policy := OriginPolicy{
		AllowedOrigins: []string{"https://mapup.vercel.app"},
		ExpectedHost:   "mapup-backend.onrender.com",
		ProxySecret:    "0123456789abcdef0123456789abcdef",
	}
	router := gin.New()
	router.Use(OriginCheckMiddleware(policy))
	router.POST("/mutation", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	router.GET("/business", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	router.GET("/health", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	t.Run("trusted proxy and exact origin", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "https://mapup-backend.onrender.com/mutation", nil)
		request.Header.Set("Origin", "https://mapup.vercel.app")
		request.Header.Set(trustedProxySecretHeader, policy.ProxySecret)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
		}
	})

	for _, test := range []struct {
		name      string
		host      string
		origin    string
		secret    string
		forwarded string
	}{
		{name: "missing proxy secret", host: policy.ExpectedHost, origin: "https://mapup.vercel.app"},
		{name: "wrong proxy secret", host: policy.ExpectedHost, origin: "https://mapup.vercel.app", secret: "wrong"},
		{name: "foreign origin", host: policy.ExpectedHost, origin: "https://attacker.example", secret: policy.ProxySecret},
		{name: "unexpected backend host", host: "other.onrender.com", origin: "https://mapup.vercel.app", secret: policy.ProxySecret},
		{name: "forwarded headers do not establish trust", host: policy.ExpectedHost, origin: "https://mapup.vercel.app", forwarded: "mapup.vercel.app"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "https://"+test.host+"/mutation", nil)
			request.Header.Set("Origin", test.origin)
			if test.secret != "" {
				request.Header.Set(trustedProxySecretHeader, test.secret)
			}
			if test.forwarded != "" {
				request.Header.Set("X-Forwarded-Host", test.forwarded)
				request.Header.Set("X-Forwarded-Proto", "https")
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
			}
		})
	}

	t.Run("proxy secret required for reads too", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "https://"+policy.ExpectedHost+"/business", nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
		}
	})

	t.Run("health probe remains public", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "https://"+policy.ExpectedHost+"/health", nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
		}
	})
}
