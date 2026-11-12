package auth

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func OriginCheckMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}

		start := time.Now()
		if !requestOriginAllowed(c.Request) {
			writeError(c, http.StatusForbidden, "request origin is not allowed", start)
			c.Abort()
			return
		}
		c.Next()
	}
}

func requestOriginAllowed(request *http.Request) bool {
	if origin := request.Header.Get("Origin"); origin != "" {
		return sameRequestHost(origin, request, true)
	}
	if referer := request.Header.Get("Referer"); referer != "" {
		return sameRequestHost(referer, request, false)
	}

	switch strings.ToLower(strings.TrimSpace(request.Header.Get("Sec-Fetch-Site"))) {
	case "same-origin":
		return true
	case "":
		return true
	default:
		return false
	}
}

func sameRequestHost(value string, request *http.Request, originOnly bool) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.User != nil || parsed.Host == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	if originOnly && (parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "") {
		return false
	}
	return strings.EqualFold(parsed.Host, request.Host) && parsed.Scheme == requestScheme(request)
}

func requestScheme(request *http.Request) string {
	if request.TLS != nil {
		return "https"
	}
	if forwarded := strings.ToLower(strings.TrimSpace(request.Header.Get("X-Forwarded-Proto"))); forwarded == "http" || forwarded == "https" {
		return forwarded
	}
	if request.URL != nil && (request.URL.Scheme == "http" || request.URL.Scheme == "https") {
		return request.URL.Scheme
	}
	return "http"
}
