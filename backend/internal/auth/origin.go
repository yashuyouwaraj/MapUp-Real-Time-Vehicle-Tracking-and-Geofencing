package auth

import (
	"crypto/subtle"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const trustedProxySecretHeader = "X-Mapup-Proxy-Secret"

type OriginPolicy struct {
	AllowedOrigins []string
	ExpectedHost   string
	ProxySecret    string
}

func OriginCheckMiddleware(policies ...OriginPolicy) gin.HandlerFunc {
	var policy OriginPolicy
	if len(policies) > 0 {
		policy = policies[0]
	}
	return func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/auth/") {
			c.Header("Cache-Control", "no-store")
		}
		if policy.ProxySecret != "" && !isPublicProbe(c.Request) && c.Request.URL.Path != "/ws/alerts" {
			start := time.Now()
			if !trustedProxyRequest(c.Request, policy) {
				writeError(c, http.StatusForbidden, "request origin is not allowed", start)
				c.Abort()
				return
			}
			c.Next()
			return
		}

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

func trustedProxyRequest(request *http.Request, policy OriginPolicy) bool {
	if !HostMatches(request.Host, policy.ExpectedHost) {
		return false
	}
	providedSecret := request.Header.Get(trustedProxySecretHeader)
	if len(providedSecret) != len(policy.ProxySecret) ||
		subtle.ConstantTimeCompare([]byte(providedSecret), []byte(policy.ProxySecret)) != 1 {
		return false
	}
	if origin := request.Header.Get("Origin"); origin != "" && !OriginMatchesAllowed(origin, policy.AllowedOrigins) {
		return false
	}
	return true
}

func OriginMatchesAllowed(origin string, allowedOrigins []string) bool {
	normalized, ok := normalizeOrigin(origin)
	if !ok {
		return false
	}
	for _, allowed := range allowedOrigins {
		candidate, valid := normalizeOrigin(allowed)
		if valid && candidate == normalized {
			return true
		}
	}
	return false
}

func HostMatches(actual, expected string) bool {
	if actual == "" || expected == "" {
		return false
	}
	actualHost := hostWithoutPort(actual)
	expectedHost := hostWithoutPort(expected)
	return strings.EqualFold(actualHost, expectedHost)
}

func SameOrigin(origin string, request *http.Request) bool {
	return sameRequestHost(origin, request, true)
}

func normalizeOrigin(value string) (string, bool) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.User != nil || parsed.Opaque != "" || parsed.Host == "" ||
		parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", false
	}
	return strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host), true
}

func hostWithoutPort(value string) string {
	if host, _, err := net.SplitHostPort(value); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(value, "[]")
}

func isPublicProbe(request *http.Request) bool {
	return request.Method == http.MethodGet &&
		(request.URL.Path == "/health" || request.URL.Path == "/ready")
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
	if request.URL != nil && (request.URL.Scheme == "http" || request.URL.Scheme == "https") {
		return request.URL.Scheme
	}
	return "http"
}
