package websocket

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
)

const (
	defaultQueueSize = 32
	writeWait        = 10 * time.Second
	pongWait         = 60 * time.Second
	pingPeriod       = 25 * time.Second
	maxMessageSize   = 512
)

var (
	ErrNoConnectedClients = errors.New("no connected websocket clients")
	ErrSlowClient         = errors.New("slow websocket client disconnected")
)

type outboundMessage struct {
	payload []byte
	written chan error
}

type pendingDelivery struct {
	client  *Client
	written <-chan error
}

type Hub struct {
	logger       *slog.Logger
	queueSize    int
	mu           sync.RWMutex
	clients      map[*Client]struct{}
	sessions     map[[32]byte]map[*Client]struct{}
	revoked      map[[32]byte]time.Time
	closed       bool
	connected    chan struct{}
	pumps        sync.WaitGroup
	shutdownOnce sync.Once
	shutdownDone chan struct{}
}

type Client struct {
	hub      *Hub
	conn     *websocket.Conn
	send     chan outboundMessage
	done     chan struct{}
	stopOnce sync.Once
	session  auth.Session
}

func NewHub(logger *slog.Logger) *Hub {
	return NewHubWithQueueSize(logger, defaultQueueSize)
}

func NewHubWithQueueSize(logger *slog.Logger, queueSize int) *Hub {
	if queueSize < 1 {
		queueSize = 1
	}
	return &Hub{
		logger:       logger,
		queueSize:    queueSize,
		clients:      make(map[*Client]struct{}),
		sessions:     make(map[[32]byte]map[*Client]struct{}),
		revoked:      make(map[[32]byte]time.Time),
		connected:    make(chan struct{}, 1),
		shutdownDone: make(chan struct{}),
	}
}

func (h *Hub) Handler(c *gin.Context) {
	h.serve(c, sameRequestHostOrigin, auth.Session{})
}

func (h *Hub) serve(c *gin.Context, checkOrigin func(*http.Request) bool, session auth.Session) {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		Subprotocols:    []string{AlertSubprotocol},
		CheckOrigin:     checkOrigin,
	}
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.logger.Warn("websocket upgrade failed", "error", err)
		return
	}
	client := &Client{
		hub:     h,
		conn:    conn,
		send:    make(chan outboundMessage, h.queueSize),
		done:    make(chan struct{}),
		session: session,
	}

	h.mu.Lock()
	now := time.Now()
	h.removeExpiredRevocationsLocked(now)
	revokedUntil, revoked := h.revoked[session.Fingerprint]
	sessionExpired := !session.ExpiresAt.IsZero() && !now.Before(session.ExpiresAt)
	if h.closed || sessionExpired || (revoked && now.Before(revokedUntil)) {
		h.mu.Unlock()
		_ = conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseGoingAway, "server shutting down"),
			time.Now().Add(writeWait),
		)
		_ = conn.Close()
		return
	}
	h.clients[client] = struct{}{}
	if session.Fingerprint != ([32]byte{}) {
		if h.sessions[session.Fingerprint] == nil {
			h.sessions[session.Fingerprint] = make(map[*Client]struct{})
		}
		h.sessions[session.Fingerprint][client] = struct{}{}
	}
	h.pumps.Add(2)
	h.mu.Unlock()

	select {
	case h.connected <- struct{}{}:
	default:
	}
	go client.writePump()
	go client.readPump()
}

func sameRequestHostOrigin(request *http.Request) bool {
	origin := request.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || parsed.Host != request.Host ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	scheme := "http"
	if request.TLS != nil {
		scheme = "https"
	} else if request.URL != nil && request.URL.Scheme != "" {
		scheme = request.URL.Scheme
	}
	return parsed.Scheme == scheme
}

func (h *Hub) Connected() <-chan struct{} {
	return h.connected
}

func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *Hub) Broadcast(ctx context.Context, payload []byte) error {
	h.mu.RLock()
	clients := make([]*Client, 0, len(h.clients))
	for client := range h.clients {
		clients = append(clients, client)
	}
	h.mu.RUnlock()

	if len(clients) == 0 {
		return ErrNoConnectedClients
	}

	deliveries := make([]pendingDelivery, 0, len(clients))
	var deliveryErrors []error
	for _, client := range clients {
		delivery := outboundMessage{
			payload: append([]byte(nil), payload...),
			written: make(chan error, 1),
		}
		select {
		case <-client.done:
			h.remove(client)
		case client.send <- delivery:
			deliveries = append(deliveries, pendingDelivery{
				client:  client,
				written: delivery.written,
			})
		default:
			client.stop()
			h.remove(client)
			deliveryErrors = append(deliveryErrors, ErrSlowClient)
		}
	}

	successfulDeliveries := 0
	for _, delivery := range deliveries {
		select {
		case err := <-delivery.written:
			if err != nil {
				h.remove(delivery.client)
			} else {
				successfulDeliveries++
			}
		case <-delivery.client.done:
			h.remove(delivery.client)
		case <-ctx.Done():
			return fmt.Errorf("wait for websocket delivery: %w", ctx.Err())
		}
	}
	if successfulDeliveries == 0 && len(deliveryErrors) == 0 {
		return ErrNoConnectedClients
	}
	return errors.Join(deliveryErrors...)
}

func (h *Hub) remove(client *Client) {
	h.mu.Lock()
	delete(h.clients, client)
	fingerprint := client.session.Fingerprint
	delete(h.sessions[fingerprint], client)
	if len(h.sessions[fingerprint]) == 0 {
		delete(h.sessions, fingerprint)
	}
	h.mu.Unlock()
}

func (h *Hub) RevokeSession(session auth.Session) {
	h.mu.Lock()
	if time.Now().Before(session.ExpiresAt) {
		h.revoked[session.Fingerprint] = session.ExpiresAt
	}
	for client := range h.sessions[session.Fingerprint] {
		client.stop()
	}
	h.mu.Unlock()
}

func (h *Hub) removeExpiredRevocationsLocked(now time.Time) {
	for fingerprint, expiresAt := range h.revoked {
		if !now.Before(expiresAt) {
			delete(h.revoked, fingerprint)
		}
	}
}

func (h *Hub) Shutdown(ctx context.Context) error {
	h.shutdownOnce.Do(func() {
		h.mu.Lock()
		h.closed = true
		for client := range h.clients {
			client.stop()
		}
		h.mu.Unlock()

		go func() {
			h.pumps.Wait()
			close(h.shutdownDone)
		}()
	})

	select {
	case <-h.shutdownDone:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("shut down websocket hub: %w", ctx.Err())
	}
}

func (c *Client) stop() {
	c.stopOnce.Do(func() {
		close(c.done)
	})
}

func (c *Client) readPump() {
	defer c.hub.pumps.Done()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			c.stop()
			return
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	defer c.hub.pumps.Done()
	defer func() {
		c.stop()
		_ = c.conn.Close()
		c.hub.remove(c)
	}()

	var sessionExpiry <-chan time.Time
	if !c.session.ExpiresAt.IsZero() {
		timer := time.NewTimer(time.Until(c.session.ExpiresAt))
		defer timer.Stop()
		sessionExpiry = timer.C
	}
	for {
		select {
		case <-c.done:
			_ = c.conn.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
				time.Now().Add(writeWait),
			)
			return
		case <-sessionExpiry:
			return
		case delivery := <-c.send:
			c.hub.mu.RLock()
			if (!c.session.ExpiresAt.IsZero() && !time.Now().Before(c.session.ExpiresAt)) ||
				channelClosed(c.done) {
				c.hub.mu.RUnlock()
				return
			}
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			err := c.conn.WriteMessage(websocket.TextMessage, delivery.payload)
			c.hub.mu.RUnlock()
			delivery.written <- err
			if err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func channelClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}
