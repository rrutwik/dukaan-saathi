// Package quota caps paid provider calls per shop and per day. The live
// link is public, so one visitor (or a script) must not use up the free
// credits that evaluation depends on.
package quota

import (
	"context"
	"time"

	"hackos/internal/model"
	"hackos/internal/store"
)

// Per-shop daily caps. A real demo session uses a few dozen of each.
const (
	shopLLMPerDay = 100
	shopSTTPerDay = 60
	shopTTSPerDay = 40
)

// usageKeepDays: counts older than this are deleted.
const usageKeepDays = 2

// Daily holds the shop-wide caps per day, from config.
type Daily struct {
	LLM, STT, TTS int
}

// Guard counts calls against the caps.
type Guard struct {
	store *store.Store
	daily Daily
}

// New builds a Guard.
func New(st *store.Store, daily Daily) *Guard {
	return &Guard{store: st, daily: daily}
}

// Take counts one call of kind for the shop and reports whether it may go ahead.
func (g *Guard) Take(ctx context.Context, shopID string, kind model.UsageKind, now time.Time) (bool, error) {
	perShop, global := g.limits(kind)
	return g.store.TakeUsage(ctx, shopID, kind, model.Today(now), perShop, global)
}

func (g *Guard) limits(kind model.UsageKind) (perShop, global int) {
	switch kind {
	case model.UsageLLM:
		return shopLLMPerDay, g.daily.LLM
	case model.UsageSTT:
		return shopSTTPerDay, g.daily.STT
	default:
		return shopTTSPerDay, g.daily.TTS
	}
}

// Cleanup drops old counts.
func (g *Guard) Cleanup(ctx context.Context, now time.Time) error {
	return g.store.DeleteUsageBefore(ctx, model.Today(now).AddDays(-usageKeepDays))
}
