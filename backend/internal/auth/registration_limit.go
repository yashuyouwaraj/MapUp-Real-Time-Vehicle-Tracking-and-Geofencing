package auth

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/ratelimit"
)

func RegistrationRateLimit(limiter *ratelimit.KeyedWindowLimiter, proxySecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		if limiter == nil || !limiter.Allow(registrationClientKey(c.Request, proxySecret)) {
			c.Header("Cache-Control", "no-store")
			writeError(c, http.StatusTooManyRequests, "too many registration attempts; try again later", start)
			c.Abort()
			return
		}
		c.Next()
	}
}

func registrationClientKey(request *http.Request, proxySecret string) string {
	address := request.RemoteAddr
	providedSecret := request.Header.Get(trustedProxySecretHeader)
	if proxySecret != "" && len(providedSecret) == len(proxySecret) &&
		subtle.ConstantTimeCompare([]byte(providedSecret), []byte(proxySecret)) == 1 {
		forwardedAddresses := strings.Split(request.Header.Get("X-Forwarded-For"), ",")
		if len(forwardedAddresses) > 0 {
			if forwarded := strings.TrimSpace(forwardedAddresses[len(forwardedAddresses)-1]); forwarded != "" {
				address = forwarded
			}
		}
	}

	if host, _, err := net.SplitHostPort(address); err == nil {
		address = host
	}
	if ip := net.ParseIP(strings.Trim(address, "[]")); ip != nil {
		return ip.String()
	}
	return "unknown"
}
