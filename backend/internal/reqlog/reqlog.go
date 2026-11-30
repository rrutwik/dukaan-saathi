// Package reqlog writes one log line per API request: who (shop, role, IP,
// browser), what (method, path) and how it went (status, time taken). The
// lines go to stdout as JSON, so `docker compose logs api` shows who used the
// live demo and when.
package reqlog

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
)

// RoleHeader carries the Owner/Helper switch from the client.
const RoleHeader = "X-Role"

// ClientIP is the visitor's address. Behind nginx the connection comes from
// the proxy, so the first X-Forwarded-For entry (the address the outermost
// proxy saw) is used; without the header, the connection's own address.
// The header can be set by the client, so treat it as a hint, not proof.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Middleware logs every request that passes through it. shopOf reads the
// demo shop id the shop middleware put in the context.
func Middleware(log *slog.Logger, shopOf func(context.Context) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"ms", time.Since(start).Milliseconds(),
			"shop", shopOf(r.Context()),
			"role", r.Header.Get(RoleHeader),
			"ip", ClientIP(r),
			"forwarded_for", r.Header.Get("X-Forwarded-For"),
			"user_agent", r.UserAgent(),
		)
	})
}

// recorder remembers the status code a handler wrote.
type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the real writer.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
