package auth

import "errors"

var (
	ErrMissingCredentials = errors.New("authentication username and password are required")
	ErrSigningKeyTooShort = errors.New("authentication signing key must be at least 32 bytes")
)
