package handlers

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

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
