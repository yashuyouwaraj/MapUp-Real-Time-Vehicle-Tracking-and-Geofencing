package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
)

const testPayload = `{"event_id":"evt_999","event_type":"entry","timestamp":"2025-01-15T10:35:00Z","vehicle":{"vehicle_id":"veh_456","vehicle_number":"KA-01-AB-1234","driver_name":"John Doe"},"geofence":{"geofence_id":"geo_123","geofence_name":"Downtown Delivery Zone","category":"delivery_zone"},"location":{"latitude":37.7849,"longitude":-122.4194}}`

func testHub() *Hub {
	return NewHub(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func startWebsocketServer(t *testing.T, hub *Hub) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/ws/alerts", hub.Handler)
	server := httptest.NewServer(router)
	t.Cleanup(func() {
		server.Close()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = hub.Shutdown(ctx)
	})
	return server
}

func connectWebsocket(t *testing.T, server *httptest.Server) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/alerts"
	conn, response, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		if response != nil {
			t.Fatalf("dial websocket: %v (status %d)", err, response.StatusCode)
		}
		t.Fatalf("dial websocket: %v", err)
	}
	return conn
}

func TestWebsocketOriginMustMatchRequestHost(t *testing.T) {
	hub := testHub()
	server := startWebsocketServer(t, hub)
	websocketURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/alerts"

	headers := http.Header{}
	headers.Set("Origin", "https://attacker.example")
	connection, response, err := websocket.DefaultDialer.Dial(websocketURL, headers)
	if err == nil {
		_ = connection.Close()
		t.Fatal("WebSocket handshake with a foreign origin succeeded")
	}
	if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign-origin WebSocket status = %v, want %d", response, http.StatusForbidden)
	}

	headers.Set("Origin", "https"+strings.TrimPrefix(server.URL, "http"))
	connection, response, err = websocket.DefaultDialer.Dial(websocketURL, headers)
	if err == nil {
		_ = connection.Close()
		t.Fatal("WebSocket handshake with a mismatched origin scheme succeeded")
	}
	if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("mismatched-scheme WebSocket status = %v, want %d", response, http.StatusForbidden)
	}

	headers.Set("Origin", server.URL)
	connection, response, err = websocket.DefaultDialer.Dial(websocketURL, headers)
	if err != nil {
		if response != nil {
			t.Fatalf("same-origin WebSocket handshake failed (HTTP %d): %v", response.StatusCode, err)
		}
		t.Fatalf("same-origin WebSocket handshake failed: %v", err)
	}
	_ = connection.Close()
}

func waitForClientCount(t *testing.T, hub *Hub, expected int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.ClientCount() == expected {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("hub client count = %d, want %d", hub.ClientCount(), expected)
}

func TestWebsocketReceivesExactAlertPayload(t *testing.T) {
	hub := testHub()
	server := startWebsocketServer(t, hub)
	conn := connectWebsocket(t, server)
	defer conn.Close()
	waitForClientCount(t, hub, 1)

	if err := hub.Broadcast(context.Background(), []byte(testPayload)); err != nil {
		t.Fatalf("broadcast: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, message, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read alert: %v", err)
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(message, &payload); err != nil {
		t.Fatalf("decode alert: %v", err)
	}
	if err := equalJSONKeys(payload, "event_id", "event_type", "timestamp", "vehicle", "geofence", "location"); err != nil {
		t.Fatal(err)
	}
	var vehicle map[string]json.RawMessage
	if err := json.Unmarshal(payload["vehicle"], &vehicle); err != nil {
		t.Fatalf("decode vehicle: %v", err)
	}
	if err := equalJSONKeys(vehicle, "vehicle_id", "vehicle_number", "driver_name"); err != nil {
		t.Fatal(err)
	}
	var geofence map[string]json.RawMessage
	if err := json.Unmarshal(payload["geofence"], &geofence); err != nil {
		t.Fatalf("decode geofence: %v", err)
	}
	if err := equalJSONKeys(geofence, "geofence_id", "geofence_name", "category"); err != nil {
		t.Fatal(err)
	}
	var location map[string]json.RawMessage
	if err := json.Unmarshal(payload["location"], &location); err != nil {
		t.Fatalf("decode location: %v", err)
	}
	if err := equalJSONKeys(location, "latitude", "longitude"); err != nil {
		t.Fatal(err)
	}
	if string(message) != testPayload {
		t.Errorf("payload = %s, want exact README payload %s", message, testPayload)
	}
}

func TestWebsocketBroadcastsToMultipleClients(t *testing.T) {
	hub := testHub()
	server := startWebsocketServer(t, hub)
	first := connectWebsocket(t, server)
	defer first.Close()
	second := connectWebsocket(t, server)
	defer second.Close()
	waitForClientCount(t, hub, 2)

	if err := hub.Broadcast(context.Background(), []byte(testPayload)); err != nil {
		t.Fatalf("broadcast: %v", err)
	}
	for i, conn := range []*websocket.Conn{first, second} {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, payload, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("client %d read alert: %v", i, err)
		}
		if string(payload) != testPayload {
			t.Errorf("client %d payload = %s", i, payload)
		}
	}
}

func TestBroadcastDoesNotWaitForStoppedClientWritePump(t *testing.T) {
	hub := testHub()
	server := startWebsocketServer(t, hub)
	healthy := connectWebsocket(t, server)
	defer healthy.Close()
	waitForClientCount(t, hub, 1)

	hub.mu.Lock()
	for range 64 {
		stopped := &Client{
			hub:  hub,
			send: make(chan outboundMessage, 2),
			done: make(chan struct{}),
		}
		stopped.send <- outboundMessage{payload: []byte("queued")}
		stopped.stop()
		hub.clients[stopped] = struct{}{}
	}
	hub.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := hub.Broadcast(ctx, []byte(testPayload)); err != nil {
		t.Fatalf("broadcast with a stopped client and healthy recipient failed: %v", err)
	}

	_ = healthy.SetReadDeadline(time.Now().Add(time.Second))
	_, payload, err := healthy.ReadMessage()
	if err != nil {
		t.Fatalf("healthy client did not receive broadcast: %v", err)
	}
	if string(payload) != testPayload {
		t.Fatalf("healthy payload = %s", payload)
	}
	waitForClientCount(t, hub, 1)
}

func TestWebsocketDisconnectIsCleanedUp(t *testing.T) {
	hub := testHub()
	server := startWebsocketServer(t, hub)
	conn := connectWebsocket(t, server)
	waitForClientCount(t, hub, 1)
	if err := conn.Close(); err != nil {
		t.Fatalf("close client: %v", err)
	}
	waitForClientCount(t, hub, 0)
}

func TestAuthenticatedWebsocketClosesWhenSessionIsRevoked(t *testing.T) {
	session := auth.Session{
		Fingerprint: [32]byte{1},
		ExpiresAt:   time.Now().Add(time.Hour),
	}
	hub := testHub()
	server := startSessionWebsocketServer(t, hub, session)
	conn := connectWebsocket(t, server)
	waitForClientCount(t, hub, 1)

	hub.RevokeSession(session)
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("websocket remained open after session revocation")
	}
	waitForClientCount(t, hub, 0)

	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/alerts"
	connection, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err == nil {
		_ = connection.SetReadDeadline(time.Now().Add(time.Second))
		if _, _, err := connection.ReadMessage(); err == nil {
			_ = connection.Close()
			t.Fatal("revoked session kept a new websocket open")
		}
	}
}

func TestAuthenticatedWebsocketClosesWhenSessionExpires(t *testing.T) {
	session := auth.Session{
		Fingerprint: [32]byte{2},
		ExpiresAt:   time.Now().Add(100 * time.Millisecond),
	}
	hub := testHub()
	server := startSessionWebsocketServer(t, hub, session)
	conn := connectWebsocket(t, server)
	waitForClientCount(t, hub, 1)

	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("websocket remained open after session expiry")
	}
	waitForClientCount(t, hub, 0)
	_ = conn.Close()
}

func TestHubShutdownClosesActiveConnections(t *testing.T) {
	hub := testHub()
	server := startWebsocketServer(t, hub)
	conn := connectWebsocket(t, server)
	waitForClientCount(t, hub, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := hub.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown hub: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Fatal("expected websocket close after hub shutdown")
	}
	waitForClientCount(t, hub, 0)
}

func startSessionWebsocketServer(t *testing.T, hub *Hub, session auth.Session) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/ws/alerts", hub.AuthenticatedHandler(AccessControl{
		SessionInfo: func(*http.Request) (auth.Session, bool, error) {
			return session, true, nil
		},
	}))
	server := httptest.NewServer(router)
	t.Cleanup(func() {
		server.Close()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = hub.Shutdown(ctx)
	})
	return server
}

func TestSlowClientDoesNotBlockHealthyClientAndRemainsRetryable(t *testing.T) {
	hub := NewHubWithQueueSize(slog.New(slog.NewTextHandler(io.Discard, nil)), 1)
	server := startWebsocketServer(t, hub)
	healthy := connectWebsocket(t, server)
	defer healthy.Close()
	waitForClientCount(t, hub, 1)

	slow := &Client{
		hub:  hub,
		send: make(chan outboundMessage, 1),
		done: make(chan struct{}),
	}
	slow.send <- outboundMessage{payload: []byte("queued")}
	hub.mu.Lock()
	hub.clients[slow] = struct{}{}
	hub.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := hub.Broadcast(ctx, []byte(testPayload))
	if !errors.Is(err, ErrSlowClient) {
		t.Fatalf("Broadcast() error = %v, want ErrSlowClient", err)
	}
	_ = healthy.SetReadDeadline(time.Now().Add(time.Second))
	_, payload, err := healthy.ReadMessage()
	if err != nil {
		t.Fatalf("healthy client did not receive broadcast: %v", err)
	}
	if string(payload) != testPayload {
		t.Fatalf("healthy payload = %s", payload)
	}
	waitForClientCount(t, hub, 1)
}

func equalJSONKeys(fields map[string]json.RawMessage, expected ...string) error {
	if len(fields) != len(expected) {
		return errors.New("JSON object has unexpected number of fields")
	}
	for _, key := range expected {
		if _, ok := fields[key]; !ok {
			return errors.New("JSON object is missing field " + key)
		}
	}
	return nil
}
