package intent

import (
	"context"
	"strings"
	"sync"

	"hackos/internal/model"
)

const (
	// cacheSize caps cached commands; the oldest is dropped first. Demo
	// testers repeat the same few lines, so a small cache covers most calls.
	cacheSize = 1000
	// cacheMinConfidence: unsure parses are never shared with other shops.
	cacheMinConfidence = 0.7
)

// CachedParser shares parses across shops, keyed by the normalised command
// and the date ("kal" means a different day tomorrow). It saves Groq tokens
// on the free tier's per-minute limit. A parse is the same for every shop
// because the product list is never in the prompt.
//
// Never cached: follow-ups (their meaning depends on the earlier exchange),
// errors, unsure parses and parses with an unknown step, so one bad answer
// isn't repeated to everyone.
type CachedParser struct {
	Next Parser

	mu    sync.Mutex
	items map[string]Intent
	order []string // insertion order, for eviction
}

// NewCachedParser wraps next.
func NewCachedParser(next Parser) *CachedParser {
	return &CachedParser{Next: next, items: map[string]Intent{}}
}

// Parse implements Parser.
func (p *CachedParser) Parse(ctx context.Context, text string, c Context) (Intent, error) {
	if c.Earlier != nil {
		return p.Next.Parse(ctx, text, c)
	}
	key := cacheKey(text, c.Today)
	if in, ok := p.get(key); ok {
		return in, nil
	}
	in, err := p.Next.Parse(ctx, text, c)
	if err == nil && cacheable(in) {
		p.put(key, in)
	}
	return in, err
}

func cacheKey(text string, today model.Date) string {
	return string(today) + "\x00" + strings.Join(strings.Fields(strings.ToLower(strings.Trim(text, " .?!।"))), " ")
}

func cacheable(in Intent) bool {
	if in.Confidence < cacheMinConfidence {
		return false
	}
	for _, s := range in.Steps {
		if s.Action == ActionUnknown {
			return false
		}
	}
	return len(in.Steps) > 0
}

func (p *CachedParser) get(key string) (Intent, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	in, ok := p.items[key]
	return in, ok
}

func (p *CachedParser) put(key string, in Intent) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.items[key]; ok {
		return
	}
	if len(p.order) >= cacheSize {
		delete(p.items, p.order[0])
		p.order = p.order[1:]
	}
	p.items[key] = in
	p.order = append(p.order, key)
}
