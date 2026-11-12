package websocket

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
)

func TestAuthenticatedWebSocketRequiresOneTimeTicketAndExactOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, err := auth.NewWebSocketTicketStore(45 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	hub := testHub()
	router := gin.New()
	router.GET("/ws/alerts", hub.AuthenticatedHandler(AccessControl{
		Tickets:            store,
		AllowedOrigins:     []string{"https://mapup.vercel.app"},
		ExpectedRenderHost: "127.0.0.1",
		RequireTickets:     true,
	}))
	server := httptest.NewServer(router)
	defer server.Close()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = hub.Shutdown(ctx)
	})
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/alerts"

	privateKey := newAccessTestKey(t)
	ticket, challenge, err := store.Issue(auth.Session{
		Fingerprint: [32]byte{1},
		ExpiresAt:   time.Now().Add(time.Hour),
	}, &privateKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	signature := signAccessChallenge(t, privateKey, challenge)
	if _, response, err := dialWithTicket(url, "https://attacker.example", ticket, challenge, signature); err == nil {
		t.Fatal("foreign-origin WebSocket connection succeeded")
	} else if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign-origin status = %v, want %d", response, http.StatusForbidden)
	}

	connection, response, err := dialWithTicket(url, "https://mapup.vercel.app", ticket, challenge, signature)
	if err != nil {
		if response != nil {
			t.Fatalf("valid ticket handshake failed (HTTP %d): %v", response.StatusCode, err)
		}
		t.Fatalf("valid ticket handshake failed: %v", err)
	}
	if connection.Subprotocol() != AlertSubprotocol {
		t.Fatalf("negotiated subprotocol = %q, want %q", connection.Subprotocol(), AlertSubprotocol)
	}
	_ = connection.Close()

	if _, response, err := dialWithTicket(url, "https://mapup.vercel.app", ticket, challenge, signature); err == nil {
		t.Fatal("reused WebSocket ticket succeeded")
	} else if response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reused ticket status = %v, want %d", response, http.StatusUnauthorized)
	}
}

func TestAuthenticatedWebSocketRejectsUnknownTicket(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, err := auth.NewWebSocketTicketStore(45 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	hub := testHub()
	router := gin.New()
	router.GET("/ws/alerts", hub.AuthenticatedHandler(AccessControl{
		Tickets:            store,
		AllowedOrigins:     []string{"https://mapup.vercel.app"},
		ExpectedRenderHost: "127.0.0.1",
		RequireTickets:     true,
	}))
	server := httptest.NewServer(router)
	defer server.Close()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = hub.Shutdown(ctx)
	})
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/alerts"

	if _, response, err := dialWithTicket(url, "https://mapup.vercel.app", "not-a-valid-ticket", "bad", "bad"); err == nil {
		t.Fatal("unknown WebSocket ticket succeeded")
	} else if response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unknown ticket status = %v, want %d", response, http.StatusUnauthorized)
	}
}

func TestAuthenticatedWebSocketKeepsLocalSessionAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, err := auth.New(
		"operator",
		"unit-test-password",
		[]byte("unit-test-signing-key-that-is-at-least-32-bytes"),
		false,
		&accessTestSessionStore{sessions: make(map[[32]byte]auth.Session)},
	)
	if err != nil {
		t.Fatal(err)
	}
	hub := testHub()
	router := gin.New()
	router.POST("/auth/login", authenticator.Login)
	router.GET("/ws/alerts", hub.AuthenticatedHandler(AccessControl{
		SessionInfo: authenticator.SessionInfo,
	}))
	server := httptest.NewServer(router)
	defer server.Close()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = hub.Shutdown(ctx)
	})
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/alerts"

	unauthorized, response, err := websocket.DefaultDialer.Dial(url, nil)
	if err == nil {
		_ = unauthorized.Close()
		t.Fatal("unauthenticated local WebSocket connection succeeded")
	}
	if response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %v, want %d", response, http.StatusUnauthorized)
	}

	loginRequest := httptest.NewRequest(http.MethodPost, "/auth/login",
		strings.NewReader(`{"username":"operator","password":"unit-test-password"}`))
	loginRequest.Header.Set("Content-Type", "application/json")
	loginResponse := httptest.NewRecorder()
	router.ServeHTTP(loginResponse, loginRequest)
	if loginResponse.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d", loginResponse.Code, http.StatusOK)
	}

	headers := http.Header{}
	headers.Set("Origin", server.URL)
	headers.Set("Cookie", loginResponse.Result().Cookies()[0].Name+"="+loginResponse.Result().Cookies()[0].Value)
	connection, response, err := websocket.DefaultDialer.Dial(url, headers)
	if err != nil {
		if response != nil {
			t.Fatalf("local session handshake failed (HTTP %d): %v", response.StatusCode, err)
		}
		t.Fatalf("local session handshake failed: %v", err)
	}
	_ = connection.Close()
}

func dialWithTicket(url, origin, ticket, challenge, signature string) (*websocket.Conn, *http.Response, error) {
	dialer := websocket.Dialer{
		Subprotocols: []string{
			AlertSubprotocol,
			ticketSubprotocolPrefix + ticket,
			challengeSubprotocolPrefix + challenge,
			proofSubprotocolPrefix + signature,
		},
	}
	headers := http.Header{"Origin": []string{origin}}
	return dialer.Dial(url, headers)
}

func newAccessTestKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func signAccessChallenge(t *testing.T, key *ecdsa.PrivateKey, challenge string) string {
	t.Helper()
	rawChallenge, err := base64.RawURLEncoding.DecodeString(challenge)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(rawChallenge)
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	rawSignature := make([]byte, 64)
	r.FillBytes(rawSignature[:32])
	s.FillBytes(rawSignature[32:])
	return base64.RawURLEncoding.EncodeToString(rawSignature)
}

type accessTestSessionStore struct {
	sessions map[[32]byte]auth.Session
}

func (store *accessTestSessionStore) Create(_ context.Context, session auth.Session) error {
	store.sessions[session.Fingerprint] = session
	return nil
}

func (store *accessTestSessionStore) FindActive(
	_ context.Context,
	fingerprint [32]byte,
	now time.Time,
) (auth.Session, bool, error) {
	session, exists := store.sessions[fingerprint]
	return session, exists && now.Before(session.ExpiresAt), nil
}

func (store *accessTestSessionStore) Revoke(_ context.Context, fingerprint [32]byte) error {
	delete(store.sessions, fingerprint)
	return nil
}

func (store *accessTestSessionStore) CleanupExpired(context.Context) error {
	return nil
}
