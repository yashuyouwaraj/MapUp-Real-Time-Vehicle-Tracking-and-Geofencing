package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	minWebSocketTicketTTL = 30 * time.Second
	maxWebSocketTicketTTL = 60 * time.Second
)

type ticketRecord struct {
	session      Session
	publicKey    *ecdsa.PublicKey
	challengeSum [sha256.Size]byte
	expiresAt    time.Time
}

type WebSocketTicketStore struct {
	mu             sync.Mutex
	ttl            time.Duration
	now            func() time.Time
	tickets        map[[sha256.Size]byte]ticketRecord
	sessionTickets map[[sha256.Size]byte]map[[sha256.Size]byte]struct{}
	revoked        map[[sha256.Size]byte]time.Time
}

func NewWebSocketTicketStore(ttl time.Duration) (*WebSocketTicketStore, error) {
	if ttl < minWebSocketTicketTTL || ttl > maxWebSocketTicketTTL {
		return nil, ErrInvalidWebSocketTicketTTL
	}
	return &WebSocketTicketStore{
		ttl:            ttl,
		now:            time.Now,
		tickets:        make(map[[sha256.Size]byte]ticketRecord),
		sessionTickets: make(map[[sha256.Size]byte]map[[sha256.Size]byte]struct{}),
		revoked:        make(map[[sha256.Size]byte]time.Time),
	}, nil
}

func (s *WebSocketTicketStore) Issue(session Session, publicKey *ecdsa.PublicKey) (string, string, error) {
	var ticketRaw [32]byte
	if _, err := rand.Read(ticketRaw[:]); err != nil {
		return "", "", err
	}
	var challengeRaw [32]byte
	if _, err := rand.Read(challengeRaw[:]); err != nil {
		return "", "", err
	}
	if publicKey == nil || publicKey.Curve != elliptic.P256() ||
		!publicKey.Curve.IsOnCurve(publicKey.X, publicKey.Y) {
		return "", "", ErrInvalidWebSocketPublicKey
	}
	ticket := base64.RawURLEncoding.EncodeToString(ticketRaw[:])
	challenge := base64.RawURLEncoding.EncodeToString(challengeRaw[:])
	digest := sha256.Sum256(ticketRaw[:])
	now := s.now()

	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeExpiredLocked(now)
	if !now.Before(session.ExpiresAt) {
		return "", "", ErrSessionRevoked
	}
	if _, revoked := s.revoked[session.Fingerprint]; revoked {
		return "", "", ErrSessionRevoked
	}
	s.tickets[digest] = ticketRecord{
		session:      session,
		publicKey:    publicKey,
		challengeSum: sha256.Sum256(challengeRaw[:]),
		expiresAt:    now.Add(s.ttl),
	}
	if s.sessionTickets[session.Fingerprint] == nil {
		s.sessionTickets[session.Fingerprint] = make(map[[sha256.Size]byte]struct{})
	}
	s.sessionTickets[session.Fingerprint][digest] = struct{}{}
	return ticket, challenge, nil
}

func (s *WebSocketTicketStore) Consume(ticket, challenge, signature string) (Session, bool) {
	ticketRaw, err := base64.RawURLEncoding.DecodeString(ticket)
	if err != nil || len(ticketRaw) != 32 {
		return Session{}, false
	}
	challengeRaw, err := base64.RawURLEncoding.DecodeString(challenge)
	if err != nil || len(challengeRaw) != 32 {
		return Session{}, false
	}
	signatureRaw, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || len(signatureRaw) != 64 {
		return Session{}, false
	}
	digest := sha256.Sum256(ticketRaw)
	challengeSum := sha256.Sum256(challengeRaw)
	now := s.now()

	s.mu.Lock()
	defer s.mu.Unlock()
	record, exists := s.tickets[digest]
	if !exists {
		return Session{}, false
	}
	if !now.Before(record.expiresAt) || !now.Before(record.session.ExpiresAt) {
		s.deleteLocked(digest, record)
		return Session{}, false
	}
	if _, revoked := s.revoked[record.session.Fingerprint]; revoked {
		s.deleteLocked(digest, record)
		return Session{}, false
	}
	if subtle.ConstantTimeCompare(challengeSum[:], record.challengeSum[:]) != 1 {
		return Session{}, false
	}
	r := new(big.Int).SetBytes(signatureRaw[:32])
	sigS := new(big.Int).SetBytes(signatureRaw[32:])
	if !ecdsa.Verify(record.publicKey, challengeSum[:], r, sigS) {
		return Session{}, false
	}
	s.deleteLocked(digest, record)
	return record.session, true
}

func (s *WebSocketTicketStore) RevokeSession(session Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeExpiredLocked(s.now())
	s.revoked[session.Fingerprint] = session.ExpiresAt
	for digest := range s.sessionTickets[session.Fingerprint] {
		if record, exists := s.tickets[digest]; exists {
			s.deleteLocked(digest, record)
		}
	}
}

func (s *WebSocketTicketStore) ExpirySeconds() int {
	return int(s.ttl.Seconds())
}

func (s *WebSocketTicketStore) removeExpiredLocked(now time.Time) {
	for digest, record := range s.tickets {
		if !now.Before(record.expiresAt) || !now.Before(record.session.ExpiresAt) {
			s.deleteLocked(digest, record)
		}
	}
	for sessionID, expiresAt := range s.revoked {
		if !now.Before(expiresAt) {
			delete(s.revoked, sessionID)
		}
	}
}

func (s *WebSocketTicketStore) deleteLocked(digest [sha256.Size]byte, record ticketRecord) {
	delete(s.tickets, digest)
	delete(s.sessionTickets[record.session.Fingerprint], digest)
	if len(s.sessionTickets[record.session.Fingerprint]) == 0 {
		delete(s.sessionTickets, record.session.Fingerprint)
	}
}

func (a *Authenticator) WebSocketTicketHandler(store *WebSocketTicketStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		start := time.Now()
		session, valid, err := a.SessionInfo(c.Request)
		if err != nil {
			writeError(c, http.StatusInternalServerError, "could not validate session", start)
			return
		}
		if !valid {
			writeError(c, http.StatusUnauthorized, "authentication required", start)
			return
		}

		var request struct {
			PublicKey string `json:"public_key"`
		}
		if err := c.ShouldBindJSON(&request); err != nil {
			writeError(c, http.StatusBadRequest, "a valid WebSocket public key is required", start)
			return
		}
		publicKey, err := decodeWebSocketPublicKey(request.PublicKey)
		if err != nil {
			writeError(c, http.StatusBadRequest, "a valid WebSocket public key is required", start)
			return
		}

		ticket, challenge, err := store.Issue(session, publicKey)
		if err != nil {
			if errors.Is(err, ErrSessionRevoked) {
				writeError(c, http.StatusUnauthorized, "authentication required", start)
				return
			}
			if errors.Is(err, ErrInvalidWebSocketPublicKey) {
				writeError(c, http.StatusBadRequest, "a valid WebSocket public key is required", start)
				return
			}
			writeError(c, http.StatusInternalServerError, "could not issue WebSocket ticket", start)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, webSocketTicketResponse{
			Ticket:    ticket,
			Challenge: challenge,
			ExpiresIn: store.ExpirySeconds(),
			TimeNS:    elapsedNanoseconds(start),
		})
	}
}

func decodeWebSocketPublicKey(encoded string) (*ecdsa.PublicKey, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) != 65 {
		return nil, ErrInvalidWebSocketPublicKey
	}
	x, y := elliptic.Unmarshal(elliptic.P256(), raw)
	if x == nil || y == nil {
		return nil, ErrInvalidWebSocketPublicKey
	}
	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, nil
}

type webSocketTicketResponse struct {
	Ticket    string `json:"ticket"`
	Challenge string `json:"challenge"`
	ExpiresIn int    `json:"expires_in"`
	TimeNS    string `json:"time_ns"`
}
