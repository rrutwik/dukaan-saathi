// Package geo looks up roughly where a visitor is (city, region, country,
// network) from their IP address, once per new demo shop, and logs it. The
// lookup runs in the background, so a page never waits for it.
//
// It sends the visitor's IP to an outside service (ipinfo.io by default).
// Set GEOIP_URL to "off" to turn it off.
package geo

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// DefaultURL is ipinfo.io's free lookup; %s is the IP. Without a token
	// it is rate-limited, which is plenty for a demo.
	DefaultURL = "https://ipinfo.io/%s/json"
	// Off turns lookups off when used as the URL.
	Off = "off"
	// lookupTimeout bounds one lookup; a slow service must not pile up goroutines.
	lookupTimeout = 4 * time.Second
	// maxInFlight caps concurrent lookups; extra ones are skipped, not queued.
	maxInFlight = 4
	// maxBodyBytes bounds the service's reply.
	maxBodyBytes = 16 << 10
)

// Locator logs where new visitors come from. A nil *Locator does nothing.
type Locator struct {
	url    string // with %s for the IP
	token  string // optional ipinfo.io token
	client *http.Client
	log    *slog.Logger
	slots  chan struct{}
}

// New returns a Locator, or nil when urlTemplate is empty or "off".
func New(urlTemplate, token string, log *slog.Logger) *Locator {
	if urlTemplate == "" || strings.EqualFold(urlTemplate, Off) {
		return nil
	}
	return &Locator{
		url:    urlTemplate,
		token:  token,
		client: &http.Client{Timeout: lookupTimeout},
		log:    log,
		slots:  make(chan struct{}, maxInFlight),
	}
}

// place is the part of ipinfo.io's reply that is logged.
type place struct {
	City     string `json:"city"`
	Region   string `json:"region"`
	Country  string `json:"country"`
	Loc      string `json:"loc"` // "lat,long"
	Org      string `json:"org"` // network, e.g. "AS9829 BSNL"
	Timezone string `json:"timezone"`
	Bogon    bool   `json:"bogon"` // a private or reserved address
}

// Visitor looks up ip in the background and logs "visitor location" with
// the shop id, so it can be matched to that shop's other log lines.
// Private and invalid addresses are skipped.
func (l *Locator) Visitor(shopID, ip string) {
	if l == nil || !public(ip) {
		return
	}
	select {
	case l.slots <- struct{}{}:
	default:
		l.log.Warn("geo lookup skipped: too many at once", "shop", shopID, "ip", ip)
		return
	}
	go func() {
		defer func() { <-l.slots }()
		p, err := l.lookup(ip)
		if err != nil {
			l.log.Warn("geo lookup failed", "shop", shopID, "ip", ip, "err", err)
			return
		}
		if p.Bogon {
			return
		}
		l.log.Info("visitor location",
			"shop", shopID,
			"ip", ip,
			"city", p.City,
			"region", p.Region,
			"country", p.Country,
			"loc", p.Loc,
			"org", p.Org,
			"timezone", p.Timezone,
		)
	}()
}

func (l *Locator) lookup(ip string) (place, error) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()
	u := fmt.Sprintf(l.url, url.PathEscape(ip))
	if l.token != "" {
		u += "?token=" + url.QueryEscape(l.token)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return place{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := l.client.Do(req)
	if err != nil {
		return place{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return place{}, fmt.Errorf("status %d", resp.StatusCode)
	}
	var p place
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, maxBodyBytes)).Decode(&p); err != nil {
		return place{}, err
	}
	return p, nil
}

// public reports whether ip is a real internet address worth looking up.
func public(ip string) bool {
	a := net.ParseIP(ip)
	return a != nil && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() &&
		!a.IsUnspecified() && !a.IsMulticast()
}
