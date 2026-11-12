package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	cookieName    = "mapup_session"
	sessionTTL    = 8 * time.Hour
	signatureSize = sha256.Size
)

type SessionStore interface {
	Create(context.Context, Session) error
	FindActive(context.Context, [sha256.Size]byte, time.Time) (Session, bool, error)
	Revoke(context.Context, [sha256.Size]byte) error
	CleanupExpired(context.Context) error
}

type Authenticator struct {
	username string
	password [sha256.Size]byte
	key      []byte
	secure   bool
	now      func() time.Time
	sessions SessionStore
}

type Session struct {
	Fingerprint [sha256.Size]byte
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

func New(username, password string, signingKey []byte, secureCookie bool, sessions SessionStore) (*Authenticator, error) {
	if username == "" || password == "" {
		return nil, ErrMissingCredentials
	}
	if len(signingKey) < 32 {
		return nil, ErrSigningKeyTooShort
	}
	if sessions == nil {
		return nil, ErrMissingSessionStore
	}
	return &Authenticator{
		username: username,
		password: sha256.Sum256([]byte(password)),
		key:      append([]byte(nil), signingKey...),
		secure:   secureCookie,
		now:      time.Now,
		sessions: sessions,
	}, nil
}

func (a *Authenticator) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		start := time.Now()
		_, valid, err := a.SessionInfo(c.Request)
		if err != nil {
			writeError(c, http.StatusInternalServerError, "could not validate session", start)
			c.Abort()
			return
		}
		if !valid {
			writeError(c, http.StatusUnauthorized, "authentication required", start)
			c.Abort()
			return
		}
		c.Next()
	}
}

func (a *Authenticator) Login(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	start := time.Now()
	var request struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, "username and password are required", start)
		return
	}

	if !a.validCredentials(request.Username, request.Password) {
		writeError(c, http.StatusUnauthorized, "invalid username or password", start)
		return
	}

	createdAt := time.Unix(a.now().Unix(), 0).UTC()
	expiresAt := createdAt.Add(sessionTTL)
	token, err := a.sessionToken(createdAt, expiresAt)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "could not create session", start)
		return
	}
	session := Session{
		Fingerprint: sha256.Sum256([]byte(token)),
		CreatedAt:   createdAt,
		ExpiresAt:   expiresAt,
	}
	if err := a.sessions.Create(c.Request.Context(), session); err != nil {
		writeError(c, http.StatusInternalServerError, "could not create session", start)
		return
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(cookieName, token, int(sessionTTL.Seconds()), "/", "", a.secure, true)
	c.JSON(http.StatusOK, timedResponse{
		Status: "authenticated",
		TimeNS: elapsedNanoseconds(start),
	})
}

func (a *Authenticator) Session(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	start := time.Now()
	_, valid, err := a.SessionInfo(c.Request)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "could not validate session", start)
		return
	}
	c.JSON(http.StatusOK, sessionResponse{
		Authenticated: valid,
		TimeNS:        elapsedNanoseconds(start),
	})
}

func (a *Authenticator) Logout(c *gin.Context) {
	a.logout(c, nil)
}

func (a *Authenticator) LogoutHandler(onRevoke func(Session)) gin.HandlerFunc {
	return func(c *gin.Context) {
		a.logout(c, onRevoke)
	}
}

func (a *Authenticator) logout(c *gin.Context, onRevoke func(Session)) {
	c.Header("Cache-Control", "no-store")
	start := time.Now()
	session, valid, err := a.RevokeSession(c.Request)
	if valid && onRevoke != nil {
		onRevoke(session)
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(cookieName, "", -1, "/", "", a.secure, true)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "could not revoke session", start)
		return
	}
	c.JSON(http.StatusOK, timedResponse{
		Status: "logged_out",
		TimeNS: elapsedNanoseconds(start),
	})
}

func (a *Authenticator) SessionInfo(request *http.Request) (Session, bool, error) {
	cookie, err := request.Cookie(cookieName)
	if err != nil {
		return Session{}, false, nil
	}
	createdAt, expiresAt, valid := a.sessionTokenClaims(cookie.Value)
	if !valid {
		return Session{}, false, nil
	}
	fingerprint := sha256.Sum256([]byte(cookie.Value))
	session, active, err := a.sessions.FindActive(request.Context(), fingerprint, a.now())
	if err != nil {
		return Session{}, false, fmt.Errorf("check active session: %w", err)
	}
	if !active || !session.CreatedAt.Equal(createdAt) || !session.ExpiresAt.Equal(expiresAt) {
		return Session{}, false, nil
	}
	return session, true, nil
}

func (a *Authenticator) sessionTokenClaims(token string) (time.Time, time.Time, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 4 {
		return time.Time{}, time.Time{}, false
	}
	createdUnix, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	expiresUnix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || createdUnix >= expiresUnix || a.now().Unix() >= expiresUnix {
		return time.Time{}, time.Time{}, false
	}
	nonce, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(nonce) != 32 {
		return time.Time{}, time.Time{}, false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || len(signature) != signatureSize {
		return time.Time{}, time.Time{}, false
	}
	payload := strings.Join(parts[:3], ".")
	expected := a.sign(payload)
	if !hmac.Equal(signature, expected) {
		return time.Time{}, time.Time{}, false
	}
	return time.Unix(createdUnix, 0), time.Unix(expiresUnix, 0), true
}

func (a *Authenticator) RevokeSession(request *http.Request) (Session, bool, error) {
	cookie, err := request.Cookie(cookieName)
	if err != nil {
		return Session{}, false, nil
	}
	createdAt, expiresAt, valid := a.sessionTokenClaims(cookie.Value)
	if !valid {
		return Session{}, false, nil
	}
	session := Session{
		Fingerprint: sha256.Sum256([]byte(cookie.Value)),
		CreatedAt:   createdAt,
		ExpiresAt:   expiresAt,
	}
	if err := a.sessions.Revoke(request.Context(), session.Fingerprint); err != nil {
		return session, true, fmt.Errorf("revoke session: %w", err)
	}
	return session, true, nil
}

func (a *Authenticator) validCredentials(username, password string) bool {
	usernameHash := sha256.Sum256([]byte(username))
	passwordHash := sha256.Sum256([]byte(password))
	expectedUsernameHash := sha256.Sum256([]byte(a.username))
	usernameMatches := subtle.ConstantTimeCompare(usernameHash[:], expectedUsernameHash[:])
	passwordMatches := subtle.ConstantTimeCompare(passwordHash[:], a.password[:])
	return usernameMatches&passwordMatches == 1
}

func (a *Authenticator) sessionToken(createdAt, expiresAt time.Time) (string, error) {
	var nonce [32]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	payload := strconv.FormatInt(createdAt.Unix(), 10) + "." +
		strconv.FormatInt(expiresAt.Unix(), 10) + "." +
		base64.RawURLEncoding.EncodeToString(nonce[:])
	signature := base64.RawURLEncoding.EncodeToString(a.sign(payload))
	return payload + "." + signature, nil
}

func (a *Authenticator) sign(payload string) []byte {
	mac := hmac.New(sha256.New, a.key)
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}

type timedResponse struct {
	Status string `json:"status"`
	TimeNS string `json:"time_ns"`
}

type sessionResponse struct {
	Authenticated bool   `json:"authenticated"`
	TimeNS        string `json:"time_ns"`
}

type errorResponse struct {
	Message string `json:"message"`
	TimeNS  string `json:"time_ns"`
}

func writeError(c *gin.Context, status int, message string, start time.Time) {
	c.JSON(status, errorResponse{
		Message: message,
		TimeNS:  elapsedNanoseconds(start),
	})
}

func elapsedNanoseconds(start time.Time) string {
	return strconv.FormatInt(time.Since(start).Nanoseconds(), 10)
}
