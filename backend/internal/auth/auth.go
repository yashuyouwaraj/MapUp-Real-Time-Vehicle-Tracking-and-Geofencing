package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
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

type Authenticator struct {
	username string
	password [sha256.Size]byte
	key      []byte
	secure   bool
	now      func() time.Time
}

func New(username, password string, signingKey []byte, secureCookie bool) (*Authenticator, error) {
	if username == "" || password == "" {
		return nil, ErrMissingCredentials
	}
	if len(signingKey) < 32 {
		return nil, ErrSigningKeyTooShort
	}
	return &Authenticator{
		username: username,
		password: sha256.Sum256([]byte(password)),
		key:      append([]byte(nil), signingKey...),
		secure:   secureCookie,
		now:      time.Now,
	}, nil
}

func (a *Authenticator) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		if !a.HasValidSession(c.Request) {
			writeError(c, http.StatusUnauthorized, "authentication required", start)
			c.Abort()
			return
		}
		c.Next()
	}
}

func (a *Authenticator) Login(c *gin.Context) {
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

	expiresAt := a.now().Add(sessionTTL)
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(cookieName, a.sessionToken(expiresAt), int(sessionTTL.Seconds()), "/", "", a.secure, true)
	c.JSON(http.StatusOK, timedResponse{
		Status: "authenticated",
		TimeNS: elapsedNanoseconds(start),
	})
}

func (a *Authenticator) Session(c *gin.Context) {
	start := time.Now()
	c.JSON(http.StatusOK, sessionResponse{
		Authenticated: a.HasValidSession(c.Request),
		TimeNS:        elapsedNanoseconds(start),
	})
}

func (a *Authenticator) Logout(c *gin.Context) {
	start := time.Now()
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(cookieName, "", -1, "/", "", a.secure, true)
	c.JSON(http.StatusOK, timedResponse{
		Status: "logged_out",
		TimeNS: elapsedNanoseconds(start),
	})
}

func (a *Authenticator) HasValidSession(request *http.Request) bool {
	cookie, err := request.Cookie(cookieName)
	if err != nil {
		return false
	}
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 2 {
		return false
	}
	expiresAt, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || a.now().Unix() >= expiresAt {
		return false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(signature) != signatureSize {
		return false
	}
	expected := a.sign(parts[0])
	return hmac.Equal(signature, expected)
}

func (a *Authenticator) validCredentials(username, password string) bool {
	usernameHash := sha256.Sum256([]byte(username))
	passwordHash := sha256.Sum256([]byte(password))
	expectedUsernameHash := sha256.Sum256([]byte(a.username))
	usernameMatches := subtle.ConstantTimeCompare(usernameHash[:], expectedUsernameHash[:])
	passwordMatches := subtle.ConstantTimeCompare(passwordHash[:], a.password[:])
	return usernameMatches&passwordMatches == 1
}

func (a *Authenticator) sessionToken(expiresAt time.Time) string {
	payload := strconv.FormatInt(expiresAt.Unix(), 10)
	signature := base64.RawURLEncoding.EncodeToString(a.sign(payload))
	return payload + "." + signature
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
