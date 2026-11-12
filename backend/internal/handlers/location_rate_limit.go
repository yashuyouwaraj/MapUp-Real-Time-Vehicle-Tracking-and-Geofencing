package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yashuyouwaraj/geofencing-real-time-alert-system/backend/internal/ratelimit"
)

func LocationRateLimit(limiter *ratelimit.WindowLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		if !limiter.Allow() {
			WriteAPIError(c, http.StatusTooManyRequests, "location update rate limit exceeded", start)
			c.Abort()
			return
		}
		c.Next()
	}
}
