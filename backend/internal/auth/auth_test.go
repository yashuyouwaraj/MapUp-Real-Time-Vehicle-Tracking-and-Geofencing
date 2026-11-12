package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func TestProtectedRequestsRequireValidCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, _ := newTestAuthenticator(t, false)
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
		if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].Secure ||
			cookies[0].SameSite != http.SameSiteStrictMode ||
			cookies[0].Path != "/" || cookies[0].MaxAge != int(sessionTTL.Seconds()) {
			t.Fatal("login cookie does not have required browser protections")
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

func TestLoginSecureCookieAttributes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, _ := newTestAuthenticator(t, true)
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)

	request := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	cookies := response.Result().Cookies()
	if response.Code != http.StatusOK || len(cookies) != 1 {
		t.Fatalf("login status/cookies = %d/%d, want 200/1", response.Code, len(cookies))
	}
	cookie := cookies[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode ||
		cookie.Path != "/" || cookie.MaxAge != int(sessionTTL.Seconds()) {
		t.Fatal("secure login cookie has unexpected attributes")
	}
}

func TestLogoutClearsCookieAndRevokesCopiedToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, _ := newTestAuthenticator(t, false)
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	router.POST("/auth/logout", func(c *gin.Context) {
		authenticator.RevokeSession(c.Request)
		authenticator.Logout(c)
	})
	router.GET("/business", authenticator.Middleware(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	loginRequest := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	loginRequest.Header.Set("Content-Type", "application/json")
	loginResponse := httptest.NewRecorder()
	router.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginResponse.Code, http.StatusOK)
	}
	issuedCookie := loginResponse.Result().Cookies()[0]

	logoutRequest := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	logoutRequest.AddCookie(issuedCookie)
	logoutResponse := httptest.NewRecorder()
	router.ServeHTTP(logoutResponse, logoutRequest)
	assertStatusAndTimeNS(t, logoutResponse, http.StatusOK)

	clearedCookies := logoutResponse.Result().Cookies()
	if len(clearedCookies) != 1 || clearedCookies[0].Value != "" || clearedCookies[0].MaxAge >= 0 {
		t.Fatal("logout did not clear the browser cookie")
	}

	replay := httptest.NewRequest(http.MethodGet, "/", nil)
	replay.AddCookie(issuedCookie)
	if _, active, err := authenticator.SessionInfo(replay); err != nil || active {
		t.Fatal("copied signed token remained valid after logout")
	}
	replayResponse := httptest.NewRecorder()
	replayRequest := httptest.NewRequest(http.MethodGet, "/business", nil)
	replayRequest.AddCookie(issuedCookie)
	router.ServeHTTP(replayResponse, replayRequest)
	if replayResponse.Code != http.StatusUnauthorized {
		t.Fatalf("copied token request status = %d, want %d", replayResponse.Code, http.StatusUnauthorized)
	}
}

func TestSessionRevocationSurvivesAuthenticatorRestart(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := newMemorySessionStore()
	signingKey := []byte("unit-test-signing-key-that-is-at-least-32-bytes")
	first, err := New("operator", "unit-test-password", signingKey, false, store)
	if err != nil {
		t.Fatal(err)
	}
	loginRequest := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	loginRequest.Header.Set("Content-Type", "application/json")
	loginResponse := httptest.NewRecorder()
	loginRouter := gin.New()
	loginRouter.POST("/auth/login", first.Login)
	loginRouter.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginResponse.Code, http.StatusOK)
	}
	cookie := loginResponse.Result().Cookies()[0]

	logoutRequest := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	logoutRequest.AddCookie(cookie)
	session, valid, err := first.RevokeSession(logoutRequest)
	if err != nil || !valid {
		t.Fatalf("RevokeSession() = (%t, %v), want a successful revocation", valid, err)
	}
	if _, exists := store.sessions[session.Fingerprint]; !exists {
		t.Fatal("revoked session record was deleted instead of retained")
	}

	restarted, err := New("operator", "unit-test-password", signingKey, false, store)
	if err != nil {
		t.Fatal(err)
	}
	replay := httptest.NewRequest(http.MethodGet, "/", nil)
	replay.AddCookie(cookie)
	if _, active, err := restarted.SessionInfo(replay); err != nil || active {
		t.Fatalf("session after restart = (active %t, error %v), want revoked", active, err)
	}
}

func TestSessionStoreErrorsFailClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, sessions := newTestAuthenticator(t, false)
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	router.GET("/business", authenticator.Middleware(), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	loginRequest := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	loginRequest.Header.Set("Content-Type", "application/json")
	loginResponse := httptest.NewRecorder()
	router.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginResponse.Code, http.StatusOK)
	}
	sessions.findErr = errors.New("database unavailable")
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/business", nil)
	request.AddCookie(loginResponse.Result().Cookies()[0])
	router.ServeHTTP(response, request)
	assertStatusAndTimeNS(t, response, http.StatusInternalServerError)
}

func TestLoginDoesNotIssueCookieWhenSessionPersistenceFails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, sessions := newTestAuthenticator(t, false)
	sessions.createErr = errors.New("database unavailable")
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	request := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	assertStatusAndTimeNS(t, response, http.StatusInternalServerError)
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("session creation error response is cacheable")
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == cookieName && cookie.Value != "" {
			t.Fatal("login issued a cookie although session persistence failed")
		}
	}
}

func TestLoginRejectsMissingCredentialsWithTimeNS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, _ := newTestAuthenticator(t, false)
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	assertStatusAndTimeNS(t, response, http.StatusUnauthorized)
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("authentication error response is cacheable")
	}
}

func TestSessionExpiresAndRejectsTamperedTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, sessions := newTestAuthenticator(t, false)
	now := time.Now().Truncate(time.Second)
	authenticator.now = func() time.Time { return now }
	token, err := authenticator.sessionToken(now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := sessions.Create(context.Background(), Session{
		Fingerprint: sha256.Sum256([]byte(token)),
		CreatedAt:   now,
		ExpiresAt:   now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	expiredToken, err := authenticator.sessionToken(now.Add(-time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name  string
		token string
		want  bool
	}{
		{name: "valid", token: token, want: true},
		{name: "tampered", token: token + "x", want: false},
		{name: "expired", token: expiredToken, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			request.AddCookie(&http.Cookie{Name: cookieName, Value: test.token})
			_, got, err := authenticator.SessionInfo(request)
			if (err == nil && got) != test.want {
				t.Fatalf("SessionInfo() active = %t, error = %v, want valid = %t", got, err, test.want)
			}
		})
	}
}

func TestWebSocketTicketIssuanceRequiresAuthenticationAndTicketIsSingleUse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, _ := newTestAuthenticator(t, false)
	store, err := NewWebSocketTicketStore(45 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	router.POST("/auth/ws-ticket", authenticator.Middleware(), authenticator.WebSocketTicketHandler(store))

	anonymousResponse := httptest.NewRecorder()
	router.ServeHTTP(anonymousResponse, httptest.NewRequest(http.MethodPost, "/auth/ws-ticket", nil))
	assertStatusAndTimeNS(t, anonymousResponse, http.StatusUnauthorized)
	if anonymousResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("unauthenticated ticket response is cacheable")
	}

	loginRequest := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	loginRequest.Header.Set("Content-Type", "application/json")
	loginResponse := httptest.NewRecorder()
	router.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginResponse.Code, http.StatusOK)
	}

	privateKey, publicKey := newTestWebSocketKey(t)
	requestBody, err := json.Marshal(map[string]string{"public_key": publicKey})
	if err != nil {
		t.Fatal(err)
	}
	ticketRequest := httptest.NewRequest(http.MethodPost, "/auth/ws-ticket", strings.NewReader(string(requestBody)))
	ticketRequest.Header.Set("Content-Type", "application/json")
	ticketRequest.AddCookie(loginResponse.Result().Cookies()[0])
	ticketResponse := httptest.NewRecorder()
	router.ServeHTTP(ticketResponse, ticketRequest)
	if ticketResponse.Code != http.StatusOK {
		t.Fatalf("ticket status = %d, want %d: %s", ticketResponse.Code, http.StatusOK, ticketResponse.Body.String())
	}
	if ticketResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("ticket Cache-Control = %q, want no-store", ticketResponse.Header().Get("Cache-Control"))
	}
	var body webSocketTicketResponse
	if err := json.Unmarshal(ticketResponse.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode ticket response: %v", err)
	}
	if len(body.Ticket) != 43 || body.ExpiresIn != 45 || body.TimeNS == "" {
		t.Fatalf("unexpected ticket response fields: ticket length %d, expiry %d, time present %t",
			len(body.Ticket), body.ExpiresIn, body.TimeNS != "")
	}
	signature := signTestChallenge(t, privateKey, body.Challenge)
	consumedSession, consumed := store.Consume(body.Ticket, body.Challenge, signature)
	if !consumed {
		t.Fatal("issued ticket was rejected")
	}
	if consumedSession.Fingerprint == ([signatureSize]byte{}) {
		t.Fatal("ticket did not return its bound session fingerprint")
	}
	if _, consumed := store.Consume(body.Ticket, body.Challenge, signature); consumed {
		t.Fatal("ticket was accepted more than once")
	}
	if _, consumed := store.Consume("invalid-ticket", body.Challenge, signature); consumed {
		t.Fatal("invalid ticket was accepted")
	}
}

func TestWebSocketTicketExpiresAndCanBeRevokedWithSession(t *testing.T) {
	store, err := NewWebSocketTicketStore(30 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	store.now = func() time.Time { return now }
	session := Session{Fingerprint: [signatureSize]byte{1}, ExpiresAt: now.Add(time.Hour)}
	privateKey, _ := newTestWebSocketKey(t)
	expired, challenge, err := store.Issue(session, &privateKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(30 * time.Second)
	signature := signTestChallenge(t, privateKey, challenge)
	if _, consumed := store.Consume(expired, challenge, signature); consumed {
		t.Fatal("expired ticket was accepted")
	}
	if _, consumed := store.Consume(expired, challenge, signature); consumed {
		t.Fatal("expired ticket was accepted more than once")
	}

	now = time.Now()
	session.ExpiresAt = now.Add(time.Hour)
	revoked, challenge, err := store.Issue(session, &privateKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	store.RevokeSession(session)
	signature = signTestChallenge(t, privateKey, challenge)
	if _, consumed := store.Consume(revoked, challenge, signature); consumed {
		t.Fatal("ticket for a logged-out session was accepted")
	}
	if _, _, err := store.Issue(session, &privateKey.PublicKey); err == nil {
		t.Fatal("ticket was issued for a revoked session")
	}
}

func TestWebSocketTicketIsConsumedOnlyOnceConcurrently(t *testing.T) {
	store, err := NewWebSocketTicketStore(45 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	privateKey, _ := newTestWebSocketKey(t)
	ticket, challenge, err := store.Issue(Session{
		Fingerprint: [signatureSize]byte{1},
		ExpiresAt:   time.Now().Add(time.Hour),
	}, &privateKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	signature := signTestChallenge(t, privateKey, challenge)

	const attempts = 32
	start := make(chan struct{})
	var wait sync.WaitGroup
	var consumed atomic.Int32
	wait.Add(attempts)
	for range attempts {
		go func() {
			defer wait.Done()
			<-start
			if _, ok := store.Consume(ticket, challenge, signature); ok {
				consumed.Add(1)
			}
		}()
	}
	close(start)
	wait.Wait()
	if got := consumed.Load(); got != 1 {
		t.Fatalf("successful concurrent consumes = %d, want 1", got)
	}
}

func TestWebSocketTicketStoreRejectsOutOfRangeLifetime(t *testing.T) {
	for _, ttl := range []time.Duration{29 * time.Second, 61 * time.Second} {
		if _, err := NewWebSocketTicketStore(ttl); err == nil {
			t.Fatalf("NewWebSocketTicketStore(%s) accepted invalid lifetime", ttl)
		}
	}
}

func TestWebSocketTicketRequiresBoundPrivateKeyProof(t *testing.T) {
	store, err := NewWebSocketTicketStore(45 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	privateKey, _ := newTestWebSocketKey(t)
	otherKey, _ := newTestWebSocketKey(t)
	ticket, challenge, err := store.Issue(Session{
		Fingerprint: [signatureSize]byte{9},
		ExpiresAt:   time.Now().Add(time.Hour),
	}, &privateKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}

	if _, consumed := store.Consume(ticket, challenge, ""); consumed {
		t.Fatal("ticket was accepted without a proof")
	}
	if _, consumed := store.Consume(ticket, challenge, signTestChallenge(t, otherKey, challenge)); consumed {
		t.Fatal("ticket was accepted with a different private key")
	}
	if _, consumed := store.Consume(ticket, challenge+"x", signTestChallenge(t, privateKey, challenge)); consumed {
		t.Fatal("ticket was accepted with a different challenge")
	}
	if _, consumed := store.Consume(ticket, challenge, signTestChallenge(t, privateKey, challenge)); !consumed {
		t.Fatal("ticket with a valid proof was rejected after invalid attempts")
	}
}

func TestWebSocketRequiresAndAcceptsSessionCookie(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, _ := newTestAuthenticator(t, false)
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

func newTestAuthenticator(t *testing.T, secureCookie bool) (*Authenticator, *memorySessionStore) {
	t.Helper()
	store := newMemorySessionStore()
	authenticator, err := New(
		"operator",
		"unit-test-password",
		[]byte("unit-test-signing-key-that-is-at-least-32-bytes"),
		secureCookie,
		store,
	)
	if err != nil {
		t.Fatal(err)
	}
	return authenticator, store
}

func newTestWebSocketKey(t *testing.T) (*ecdsa.PrivateKey, string) {
	t.Helper()
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey := elliptic.Marshal(elliptic.P256(), privateKey.X, privateKey.Y)
	return privateKey, base64.RawURLEncoding.EncodeToString(publicKey)
}

func signTestChallenge(t *testing.T, privateKey *ecdsa.PrivateKey, challenge string) string {
	t.Helper()
	challengeBytes, err := base64.RawURLEncoding.DecodeString(challenge)
	if err != nil {
		t.Fatalf("decode challenge: %v", err)
	}
	digest := sha256.Sum256(challengeBytes)
	r, s, err := ecdsa.Sign(rand.Reader, privateKey, digest[:])
	if err != nil {
		t.Fatalf("sign challenge: %v", err)
	}
	raw := make([]byte, 64)
	r.FillBytes(raw[:32])
	s.FillBytes(raw[32:])
	return base64.RawURLEncoding.EncodeToString(raw)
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
