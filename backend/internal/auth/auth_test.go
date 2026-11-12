package auth

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func TestProtectedRequestsRequireValidCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, err := New("operator", "unit-test-password", []byte("unit-test-signing-key-that-is-at-least-32-bytes"), false)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	router.GET("/business", authenticator.Middleware(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	router.GET("/ws/alerts", authenticator.Middleware(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	t.Run("missing credentials", func(t *testing.T) {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/business", nil))
		assertStatusAndTimeNS(t, response, http.StatusUnauthorized)
	})

	t.Run("websocket missing credentials", func(t *testing.T) {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/ws/alerts", nil))
		assertStatusAndTimeNS(t, response, http.StatusUnauthorized)
	})

	t.Run("invalid credentials", func(t *testing.T) {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/auth/login",
			strings.NewReader(`{"username":"operator","password":"wrong"}`))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(response, request)
		assertStatusAndTimeNS(t, response, http.StatusUnauthorized)
	})

	t.Run("valid credentials", func(t *testing.T) {
		loginResponse := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/auth/login",
			strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(loginResponse, request)
		assertStatusAndTimeNS(t, loginResponse, http.StatusOK)
		cookies := loginResponse.Result().Cookies()
		if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
			t.Fatalf("login cookie does not have required browser protections: %+v", cookies)
		}

		businessResponse := httptest.NewRecorder()
		businessRequest := httptest.NewRequest(http.MethodGet, "/business", nil)
		businessRequest.AddCookie(cookies[0])
		router.ServeHTTP(businessResponse, businessRequest)
		if businessResponse.Code != http.StatusNoContent {
			t.Fatalf("authorized request status = %d, want %d", businessResponse.Code, http.StatusNoContent)
		}
	})
}

func TestLoginRejectsMissingCredentialsWithTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, err := New("operator", "unit-test-password", []byte("unit-test-signing-key-that-is-at-least-32-bytes"), false)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	assertStatusAndTimeNS(t, response, http.StatusUnauthorized)
}

func TestSessionExpiresAndRejectsTamperedTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, err := New("operator", "unit-test-password", []byte("unit-test-signing-key-that-is-at-least-32-bytes"), false)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	authenticator.now = func() time.Time { return now }
	token := authenticator.sessionToken(now.Add(time.Hour))

	for _, test := range []struct {
		name  string
		token string
		want  bool
	}{
		{name: "valid", token: token, want: true},
		{name: "tampered", token: token + "x", want: false},
		{name: "expired", token: authenticator.sessionToken(now), want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.AddCookie(&http.Cookie{Name: cookieName, Value: test.token})
			if got := authenticator.HasValidSession(request); got != test.want {
				t.Fatalf("HasValidSession() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestWebSocketRequiresAndAcceptsSessionCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, err := New("operator", "unit-test-password", []byte("unit-test-signing-key-that-is-at-least-32-bytes"), false)
	if err != nil {
		t.Fatal(err)
	}
	upgrader := websocket.Upgrader{}
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	router.GET("/ws/alerts", authenticator.Middleware(), func(c *gin.Context) {
		connection, upgradeErr := upgrader.Upgrade(c.Writer, c.Request, nil)
		if upgradeErr == nil {
			_ = connection.Close()
		}
	})
	server := httptest.NewServer(router)
	defer server.Close()
	websocketURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/alerts"

	unauthorized, response, err := websocket.DefaultDialer.Dial(websocketURL, nil)
	if err == nil {
		_ = unauthorized.Close()
		t.Fatal("unauthenticated WebSocket handshake succeeded")
	}
	if response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized WebSocket status = %v, want %d", response, http.StatusUnauthorized)
	}
	assertErrorTimeNS(t, response.Body)
	_ = response.Body.Close()

	loginResponse := httptest.NewRecorder()
	loginRequest := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	loginRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginResponse.Code, http.StatusOK)
	}

	headers := http.Header{}
	headers.Add("Cookie", loginResponse.Result().Cookies()[0].Name+"="+loginResponse.Result().Cookies()[0].Value)
	authorized, response, err := websocket.DefaultDialer.Dial(websocketURL, headers)
	if err != nil {
		if response != nil {
			t.Fatalf("authorized WebSocket handshake failed (HTTP %d): %v", response.StatusCode, err)
		}
		t.Fatalf("authorized WebSocket handshake failed: %v", err)
	}
	_ = authorized.Close()
}

func assertStatusAndTimeNS(t *testing.T, response *httptest.ResponseRecorder, wantStatus int) {
	t.Helper()
	if response.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", response.Code, wantStatus, response.Body.String())
	}
	var body struct {
		TimeNS string `json:"time_ns"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.TimeNS == "" {
		t.Fatal("response omitted time_ns")
	}
}

func assertErrorTimeNS(t *testing.T, body io.Reader) {
	t.Helper()
	var response struct {
		TimeNS string `json:"time_ns"`
	}
	if err := json.NewDecoder(body).Decode(&response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if response.TimeNS == "" {
		t.Fatal("error response omitted time_ns")
	}
}
