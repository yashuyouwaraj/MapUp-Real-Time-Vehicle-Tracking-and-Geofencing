package auth

import "errors"

var (
	ErrMissingCredentials        = errors.New("authentication username and password are required")
	ErrSigningKeyTooShort        = errors.New("authentication signing key must be at least 32 bytes")
	ErrInvalidWebSocketTicketTTL = errors.New("WebSocket ticket lifetime must be between 30s and 60s")
	ErrInvalidWebSocketPublicKey = errors.New("invalid WebSocket proof-of-possession public key")
	ErrSessionRevoked            = errors.New("authentication session has been revoked")
	ErrMissingSessionStore       = errors.New("persistent authentication session store is required")
	ErrAccountAlreadyExists      = errors.New("account could not be created")
)
