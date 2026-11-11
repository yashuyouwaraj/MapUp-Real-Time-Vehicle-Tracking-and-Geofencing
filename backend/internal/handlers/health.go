package handlers

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type databasePinger interface {
	Ping(context.Context) error
}

type healthResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	TimeNS  string `json:"time_ns"`
}

func Health(c *gin.Context) {
	start := time.Now()
	c.JSON(200, healthResponse{
		Status:  "ok",
		Message: "server is healthy",
		TimeNS:  strconv.FormatInt(time.Since(start).Nanoseconds(), 10),
	})
}

func Readiness(database databasePinger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		if err := database.Ping(ctx); err != nil {
			c.JSON(503, healthResponse{
				Status:  "not_ready",
				Message: "database is unavailable",
				TimeNS:  strconv.FormatInt(time.Since(start).Nanoseconds(), 10),
			})
			return
		}

		c.JSON(200, healthResponse{
			Status:  "ok",
			Message: "server is ready",
			TimeNS:  strconv.FormatInt(time.Since(start).Nanoseconds(), 10),
		})
	}
}
