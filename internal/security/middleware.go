// Package security implements atp's defensive middleware: security response
// headers, CORS restrictions, panic recovery and rate limiting.
package security

import (
	"log"
	"net"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/azzurrotech/atp/internal/config"
	"github.com/azzurrotech/atp/internal/ratelimit"
)

// Middleware wraps next with, in order: panic recovery, security headers,
// CORS handling and per-client rate limiting.
func Middleware(cfg *config.Config, limiter *ratelimit.Limiter, next http.Handler) http.Handler {
	return recoverPanic(headersAndCORS(cfg, limiter, next))
}

func recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("atp: panic serving %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func headersAndCORS(cfg *config.Config, limiter *ratelimit.Limiter, next http.Handler) http.Handler {
	corsOK := make(map[string]bool, len(cfg.Security.CORS.AllowedOrigins))
	for _, o := range cfg.Security.CORS.AllowedOrigins {
		corsOK[o] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()

		// --- Security headers (every response) ---
		csp := cfg.Security.Headers.ContentSecurityPolicy
		if fa := cfg.Security.Headers.FrameAncestors; fa != "" && !strings.Contains(csp, "frame-ancestors") {
			csp += "; frame-ancestors " + fa
		}
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		if rp := cfg.Security.Headers.ReferrerPolicy; rp != "" {
			h.Set("Referrer-Policy", rp)
		}
		if hsts := cfg.Security.Headers.StrictTransportSecurity; hsts != "" {
			h.Set("Strict-Transport-Security", hsts)
		}

		// --- CORS ---
		origin := r.Header.Get("Origin")
		corsAllowed := origin != "" && corsOK[origin]
		if corsAllowed {
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			if !corsAllowed {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			h.Set("Access-Control-Allow-Methods", "GET, HEAD")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
			h.Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}

		// --- Rate limiting (per client IP) ---
		if limiter != nil {
			if !limiter.Allow(clientKey(r.RemoteAddr)) {
				h.Set("Retry-After", "1")
				h.Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":"rate limit exceeded"}`))
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// clientKey extracts the IP portion of RemoteAddr for limiter keying.
func clientKey(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
