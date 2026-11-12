package websocket

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/auth"
)

const (
	AlertSubprotocol           = "mapup-alerts-v1"
	ticketSubprotocolPrefix    = "mapup-ticket."
	challengeSubprotocolPrefix = "mapup-challenge."
	proofSubprotocolPrefix     = "mapup-proof."
)

type TicketConsumer interface {
	Consume(ticket, challenge, signature string) (auth.Session, bool)
}

type AccessControl struct {
	Tickets            TicketConsumer
	SessionInfo        func(*http.Request) (auth.Session, bool, error)
	AllowedOrigins     []string
	ExpectedRenderHost string
	RequireTickets     bool
}

func (h *Hub) AuthenticatedHandler(access AccessControl) gin.HandlerFunc {
	return func(c *gin.Context) {
		request := c.Request
		if !access.originAllowed(request) {
			writeHandshakeError(c, http.StatusForbidden, "WebSocket origin is not allowed")
			return
		}

		var session auth.Session
		ticket, challenge, signature, hasProof, validTicketProtocol := offeredTicket(request)
		if access.RequireTickets {
			if !auth.HostMatches(request.Host, access.ExpectedRenderHost) ||
				!auth.OriginMatchesAllowed(request.Header.Get("Origin"), access.AllowedOrigins) {
				writeHandshakeError(c, http.StatusForbidden, "WebSocket origin is not allowed")
				return
			}
			if !hasProof || !validTicketProtocol || access.Tickets == nil {
				writeHandshakeError(c, http.StatusUnauthorized, "WebSocket ticket is invalid or expired")
				return
			}
			var valid bool
			session, valid = access.Tickets.Consume(ticket, challenge, signature)
			if !valid {
				writeHandshakeError(c, http.StatusUnauthorized, "WebSocket ticket is invalid or expired")
				return
			}
		} else if hasProof {
			if !validTicketProtocol || access.Tickets == nil {
				writeHandshakeError(c, http.StatusUnauthorized, "WebSocket ticket is invalid or expired")
				return
			}
			var valid bool
			session, valid = access.Tickets.Consume(ticket, challenge, signature)
			if !valid {
				writeHandshakeError(c, http.StatusUnauthorized, "WebSocket ticket is invalid or expired")
				return
			}
		} else {
			if access.SessionInfo == nil {
				writeHandshakeError(c, http.StatusUnauthorized, "authentication required")
				return
			}
			var valid bool
			var err error
			session, valid, err = access.SessionInfo(request)
			if err != nil {
				writeHandshakeError(c, http.StatusInternalServerError, "could not validate session")
				return
			}
			if !valid {
				writeHandshakeError(c, http.StatusUnauthorized, "authentication required")
				return
			}
		}

		h.serve(c, access.originAllowed, session)
	}
}

func (access AccessControl) originAllowed(request *http.Request) bool {
	if access.RequireTickets {
		return auth.HostMatches(request.Host, access.ExpectedRenderHost) &&
			auth.OriginMatchesAllowed(request.Header.Get("Origin"), access.AllowedOrigins)
	}
	if origin := request.Header.Get("Origin"); origin != "" {
		if auth.OriginMatchesAllowed(origin, access.AllowedOrigins) {
			return true
		}
		return auth.SameOrigin(origin, request)
	}
	return true
}

func offeredTicket(request *http.Request) (string, string, string, bool, bool) {
	var ticket, challenge, signature string
	foundTicket, foundChallenge, foundProof := false, false, false
	foundAlert := false
	invalid := false
	for _, protocol := range websocket.Subprotocols(request) {
		switch {
		case protocol == AlertSubprotocol:
			if foundAlert {
				invalid = true
			}
			foundAlert = true
		case strings.HasPrefix(protocol, ticketSubprotocolPrefix):
			if foundTicket {
				invalid = true
			}
			foundTicket = true
			ticket = strings.TrimPrefix(protocol, ticketSubprotocolPrefix)
		case strings.HasPrefix(protocol, challengeSubprotocolPrefix):
			if foundChallenge {
				invalid = true
			}
			foundChallenge = true
			challenge = strings.TrimPrefix(protocol, challengeSubprotocolPrefix)
		case strings.HasPrefix(protocol, proofSubprotocolPrefix):
			if foundProof {
				invalid = true
			}
			foundProof = true
			signature = strings.TrimPrefix(protocol, proofSubprotocolPrefix)
		default:
			invalid = true
		}
	}
	hasProof := foundTicket || foundChallenge || foundProof
	if !hasProof {
		return "", "", "", false, !invalid
	}
	valid := !invalid && foundTicket && foundChallenge && foundProof && foundAlert &&
		ticket != "" && challenge != "" && signature != ""
	return ticket, challenge, signature, true, valid
}

func writeHandshakeError(c *gin.Context, status int, message string) {
	c.Header("Cache-Control", "no-store")
	start := time.Now()
	c.AbortWithStatusJSON(status, gin.H{
		"message": message,
		"time_ns": strconv.FormatInt(time.Since(start).Nanoseconds(), 10),
	})
}
