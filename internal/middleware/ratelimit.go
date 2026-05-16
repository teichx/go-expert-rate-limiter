package middleware

import (
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/teichx/go-expert-rate-limiter/internal/limiter"
)

const BlockMessage = "you have reached the maximum number of requests or actions allowed within a certain time frame"

func RateLimit(rl *limiter.RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r)
			token := r.Header.Get("API_KEY")

			allowed, err := rl.Allow(r.Context(), ip, token)
			if err != nil {
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}

			if !allowed {
				// Copied implementation from http.Error, but skip `\n` added on http.Error
				// overriding function fmt.Fprintln by fmt.Fprint.
				h := w.Header()
				h.Del("Content-Length")
				h.Set("Content-Type", "text/plain; charset=utf-8")
				h.Set("X-Content-Type-Options", "nosniff")
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprint(w, BlockMessage)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		return strings.TrimSpace(strings.SplitN(fwd, ",", 2)[0])
	}
	if real := r.Header.Get("X-Real-IP"); real != "" {
		return real
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}
