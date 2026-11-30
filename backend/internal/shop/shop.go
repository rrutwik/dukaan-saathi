// Package shop gives every browser its own demo shop, keyed by a cookie,
// and removes shops that are no longer used.
package shop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"

	"hackos/internal/geo"
	"hackos/internal/reqlog"
	"hackos/internal/store"
)

const (
	// cookieName holds the shop id.
	cookieName = "shop"
	// idBytes is the random length of a shop id before hex encoding.
	idBytes = 16
	// cookieMaxAge keeps the cookie for a year; the shop itself is removed
	// after IdleTTL without use and then silently recreated.
	cookieMaxAge = 365 * 24 * time.Hour
	// IdleTTL is how long an unused demo shop is kept.
	IdleTTL = 7 * 24 * time.Hour
	// cleanupEvery is how often idle shops and expired pending changes are removed.
	cleanupEvery = time.Hour
)

type ctxKey struct{}

// FromContext returns the shop id set by Middleware.
func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// Middleware loads the caller's shop from the cookie, or creates a new
// seeded shop and sets the cookie.
func Middleware(st *store.Store, log *slog.Logger, loc *geo.Locator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		now := time.Now()

		id := ""
		if c, err := r.Cookie(cookieName); err == nil && validID(c.Value) {
			ok, err := st.TouchShop(ctx, c.Value, now)
			if err != nil {
				log.Error("touch shop", "err", err)
				http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
				return
			}
			if ok {
				id = c.Value
			}
		}
		if id == "" {
			id = newID()
			if err := st.CreateShop(ctx, id, now); err != nil {
				log.Error("create shop", "err", err)
				http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
				return
			}
			// A new shop means a new visitor (or a cleared cookie): the
			// clearest sign that someone opened the demo.
			ip := reqlog.ClientIP(r)
			log.Info("new shop",
				"shop", id,
				"ip", ip,
				"user_agent", r.UserAgent(),
				"referer", r.Referer(),
			)
			loc.Visitor(id, ip) // logs "visitor location" in the background

			http.SetCookie(w, &http.Cookie{
				Name:     cookieName,
				Value:    id,
				Path:     "/",
				MaxAge:   int(cookieMaxAge.Seconds()),
				HttpOnly: true,
				Secure:   isHTTPS(r),
				SameSite: http.SameSiteLaxMode,
			})
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, ctxKey{}, id)))
	})
}

// Cleanup removes idle shops and expired pending changes until ctx ends.
// extra jobs (such as dropping old usage counts) run on the same schedule.
func Cleanup(ctx context.Context, st *store.Store, log *slog.Logger, extra ...func(context.Context, time.Time) error) {
	ticker := time.NewTicker(cleanupEvery)
	defer ticker.Stop()
	for {
		now := time.Now()
		if n, err := st.DeleteIdleShops(ctx, now.Add(-IdleTTL)); err != nil {
			log.Error("cleanup shops", "err", err)
		} else if n > 0 {
			log.Info("removed idle shops", "count", n)
		}
		if _, err := st.DeleteExpiredPending(ctx, now); err != nil {
			log.Error("cleanup pending", "err", err)
		}
		for _, job := range extra {
			if err := job(ctx, now); err != nil {
				log.Error("cleanup", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// isHTTPS reports whether the browser reached us over HTTPS, directly or
// through nginx and the Cloudflare tunnel.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func newID() string {
	b := make([]byte, idBytes)
	rand.Read(b) // never fails; see crypto/rand docs
	return hex.EncodeToString(b)
}

func validID(s string) bool {
	if len(s) != hex.EncodedLen(idBytes) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
