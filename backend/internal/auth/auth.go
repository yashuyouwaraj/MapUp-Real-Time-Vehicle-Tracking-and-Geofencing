package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const (
	cookieName    = "mapup_session"
	sessionTTL    = 8 * time.Hour
	signatureSize = sha256.Size
)

var dummyPasswordHash = []byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy")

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
	accounts AccountStore
}

type Session struct {
	Fingerprint [sha256.Size]byte
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

type AccountCredential struct {
	Username     string
	PasswordHash string
}

type AccountStore interface {
	CreateAccount(context.Context, string, string, string) error
	FindAccountByUsername(context.Context, string) (AccountCredential, bool, error)
}

func New(
	username, password string,
	signingKey []byte,
	secureCookie bool,
	sessions SessionStore,
	accounts ...AccountStore,
) (*Authenticator, error) {
	if username == "" || password == "" {
		return nil, ErrMissingCredentials
	}
	if len(signingKey) < 32 {
		return nil, ErrSigningKeyTooShort
	}
	if sessions == nil {
		return nil, ErrMissingSessionStore
	}
	authenticator := &Authenticator{
		username: username,
		password: sha256.Sum256([]byte(password)),
		key:      append([]byte(nil), signingKey...),
		secure:   secureCookie,
		now:      time.Now,
		sessions: sessions,
	}
	if len(accounts) > 0 {
		authenticator.accounts = accounts[0]
	}
	return authenticator, nil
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

	if a.validCredentials(request.Username, request.Password) {
		a.createSession(c, start)
		return
	}

	if a.accounts == nil {
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash, []byte(request.Password))
		writeError(c, http.StatusUnauthorized, "invalid username or password", start)
		return
	}
	account, found, err := a.accounts.FindAccountByUsername(c.Request.Context(), normalizeUsername(request.Username))
	if err != nil {
		writeError(c, http.StatusInternalServerError, "could not authenticate", start)
		return
	}
	passwordHash := dummyPasswordHash
	if found {
		passwordHash = []byte(account.PasswordHash)
	}
	passwordErr := bcrypt.CompareHashAndPassword(passwordHash, []byte(request.Password))
	if !found || passwordErr != nil {
		writeError(c, http.StatusUnauthorized, "invalid username or password", start)
		return
	}
	a.createSession(c, start)
}

func (a *Authenticator) createSession(c *gin.Context, start time.Time) {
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

func (a *Authenticator) Register(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	start := time.Now()
	if a.accounts == nil {
		writeError(c, http.StatusInternalServerError, "registration is unavailable", start)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var request struct {
		Username        string `json:"username"`
		Email           string `json:"email"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, "valid username, email, password, and confirmation are required", start)
		return
	}

	username := normalizeUsername(request.Username)
	email := normalizeEmail(request.Email)
	if !validUsername(username) {
		writeError(c, http.StatusBadRequest, "username must be 3-32 letters, numbers, dots, underscores, or hyphens", start)
		return
	}
	if !validEmail(email) {
		writeError(c, http.StatusBadRequest, "enter a valid email address", start)
		return
	}
	if len(request.Password) < 12 || len(request.Password) > 72 {
		writeError(c, http.StatusBadRequest, "password must be between 12 and 72 bytes", start)
		return
	}
	if request.Password != request.ConfirmPassword {
		writeError(c, http.StatusBadRequest, "passwords do not match", start)
		return
	}
	if username == normalizeUsername(a.username) {
		writeError(c, http.StatusConflict, "account could not be created", start)
		return
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(request.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "could not create account", start)
		return
	}
	err = a.accounts.CreateAccount(c.Request.Context(), username, email, string(passwordHash))
	if errors.Is(err, ErrAccountAlreadyExists) {
		writeError(c, http.StatusConflict, "account could not be created", start)
		return
	}
	if err != nil {
		writeError(c, http.StatusInternalServerError, "could not create account", start)
		return
	}
	c.JSON(http.StatusCreated, timedResponse{
		Status: "registered",
		TimeNS: elapsedNanoseconds(start),
	})
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validUsername(username string) bool {
	if len(username) < 3 || len(username) > 32 {
		return false
	}
	for i, character := range username {
		isLetter := character >= 'a' && character <= 'z'
		isDigit := character >= '0' && character <= '9'
		isPunctuation := character == '.' || character == '_' || character == '-'
		if !isLetter && !isDigit && (i == 0 || !isPunctuation) {
			return false
		}
	}
	return true
}

func validEmail(email string) bool {
	if len(email) > 254 || strings.ContainsAny(email, "\r\n\t ") {
		return false
	}
	for _, character := range email {
		if character > 127 {
			return false
		}
	}
	parsed, err := mail.ParseAddress(email)
	return err == nil && parsed.Address == email && strings.Contains(email, "@")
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
