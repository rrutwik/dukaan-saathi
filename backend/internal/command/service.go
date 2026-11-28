// Package command turns a parsed intent into an answer or a proposed stock
// change. It applies the safety rules: stock never changes without a
// confirmed pending change, and an unsure command never proposes one.
package command

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"hackos/internal/intent"
	"hackos/internal/match"
	"hackos/internal/model"
	"hackos/internal/store"
)

const (
	// confidenceThreshold: below this, a stock change is never proposed.
	confidenceThreshold = 0.7
	// pendingTTL is how long a proposed change waits for Yes.
	pendingTTL = 2 * time.Minute
	// minCommandRunes: shorter input is noise and is never sent to the LLM.
	minCommandRunes = 2
)

// Service runs commands for one backend.
type Service struct {
	store  *store.Store
	parser intent.Parser
	log    *slog.Logger
}

// New builds a Service.
func New(st *store.Store, parser intent.Parser, log *slog.Logger) *Service {
	return &Service{store: st, parser: parser, log: log}
}

// Run handles one typed or transcribed command.
func (s *Service) Run(ctx context.Context, shopID string, role model.Role, text string) (Reply, error) {
	sh, err := s.store.GetShop(ctx, shopID)
	if err != nil {
		return Reply{}, err
	}
	w := writer{lang: chooseLang(sh.ReplyLanguage, "")}

	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) < minCommandRunes {
		return w.reply(ReplyClarify, tNotUnderstood()), nil
	}

	in, err := s.parser.Parse(ctx, text)
	if err != nil {
		return s.parseFailed(err, w), nil
	}
	w = writer{lang: chooseLang(sh.ReplyLanguage, in.Spoken)}

	r, err := s.handle(ctx, shopID, role, text, in, w)
	if err != nil {
		return Reply{}, err
	}
	r.Heard = in.HeardRoman
	return r, nil
}

// Confirm applies a pending change after the user taps Yes.
func (s *Service) Confirm(ctx context.Context, shopID string, id int64) (Reply, error) {
	p, applied, err := s.store.ConfirmPending(ctx, shopID, id, time.Now())
	w, werr := s.writerFor(ctx, shopID, p.Lang)
	if werr != nil {
		return Reply{}, werr
	}
	var short *store.InsufficientError
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrExpired):
		return w.reply(ReplyClarify, tExpired()), nil
	case errors.As(err, &short):
		return w.reply(ReplyClarify, tNotEnoughToSell(short.Product)), nil
	case err != nil:
		return Reply{}, err
	}
	r := w.reply(ReplyAnswer, tDone(p.Kind, applied))
	for _, a := range applied {
		r.Items = append(r.Items, Item{
			Name:   a.Product.Name,
			Before: amount(a.Before, a.Product.Unit, w.displayForm()),
			After:  amount(a.Product.Stock, a.Product.Unit, w.displayForm()),
			Low:    a.Product.IsLow(),
		})
	}
	return r, nil
}

// Cancel drops a pending change after the user taps No.
func (s *Service) Cancel(ctx context.Context, shopID string, id int64) (Reply, error) {
	p, err := s.store.CancelPending(ctx, shopID, id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return Reply{}, err
	}
	w, err := s.writerFor(ctx, shopID, p.Lang)
	if err != nil {
		return Reply{}, err
	}
	return w.reply(ReplyAnswer, tCancelled()), nil
}

// writerFor uses the pending change's language, or the shop setting when unknown.
func (s *Service) writerFor(ctx context.Context, shopID string, lang model.Lang) (writer, error) {
	if lang != "" {
		return writer{lang: lang}, nil
	}
	sh, err := s.store.GetShop(ctx, shopID)
	if err != nil {
		return writer{}, err
	}
	return writer{lang: chooseLang(sh.ReplyLanguage, "")}, nil
}

// chooseLang applies the reply-language setting. "Same as I speak" follows
// the language most of the words were in, and defaults to Hindi.
func chooseLang(setting model.ReplyLanguage, spoken intent.Spoken) model.Lang {
	switch setting {
	case model.ReplyHindi:
		return model.LangHindi
	case model.ReplyEnglish:
		return model.LangEnglish
	}
	if spoken == "" {
		return model.LangHindi
	}
	return spoken.ReplyLang()
}

func (s *Service) parseFailed(err error, w writer) Reply {
	switch {
	case errors.Is(err, intent.ErrKeyNotSet):
		return w.reply(ReplyKeyMissing, tKeyMissing())
	case errors.Is(err, intent.ErrBadKey):
		return w.reply(ReplyError, tBadKey())
	default:
		s.log.Warn("llm parse failed", "err", err)
		r := w.reply(ReplyError, tBusy())
		r.Retry = true
		var busy *intent.BusyError
		if errors.As(err, &busy) {
			r.RetryAfterSec = int(busy.RetryAfter.Seconds())
		}
		return r
	}
}

func (s *Service) handle(ctx context.Context, shopID string, role model.Role, text string,
	in intent.Intent, w writer) (Reply, error) {
	products, err := s.store.ListProducts(ctx, shopID)
	if err != nil {
		return Reply{}, err
	}

	if in.Action == intent.ActionLowStock {
		return lowStockReply(products, w), nil
	}
	if in.Action == intent.ActionUnknown || len(in.Items) == 0 {
		return w.reply(ReplyClarify, tNotUnderstood()), nil
	}
	if in.Action.ChangesStock() && in.Confidence < confidenceThreshold {
		return w.reply(ReplyClarify, tUnsure()), nil
	}

	resolved, clarify := resolveItems(products, in, w)
	if clarify != nil {
		return *clarify, nil
	}

	switch in.Action {
	case intent.ActionCheckStock:
		return stockReply(resolved, w), nil
	case intent.ActionCheckPrice:
		return priceReply(resolved, w), nil
	default:
		return s.propose(ctx, shopID, role, text, in.Action, resolved, w)
	}
}

// resolved is one matched product and the quantity said, in base units.
type resolved struct {
	product store.Product
	qty     int64
}

// qtyProblem is why a spoken quantity can't be used.
type qtyProblem int

const (
	qtyOK qtyProblem = iota
	qtyMissing
	qtyUnitMismatch
	qtyWholeOnly
)

// resolveItems matches every item to exactly one product. For stock
// changes every item also needs a usable quantity. It returns a clarify
// reply for the first item that fails.
func resolveItems(products []store.Product, in intent.Intent, w writer) ([]resolved, *Reply) {
	entries := make([]match.Entry, len(products))
	byID := make(map[int64]store.Product, len(products))
	for i, p := range products {
		entries[i] = match.Entry{ID: p.ID, Name: p.Name, NameHi: p.NameHi, Aliases: p.Aliases}
		byID[p.ID] = p
	}

	out := make([]resolved, 0, len(in.Items))
	for _, it := range in.Items {
		ids := match.Find(entries, it.ProductText)
		if len(ids) == 0 {
			r := w.reply(ReplyClarify, tNotFound(it.ProductText))
			return nil, &r
		}
		if len(ids) > 1 {
			options := make([]store.Product, len(ids))
			for i, id := range ids {
				options[i] = byID[id]
			}
			r := w.reply(ReplyClarify, tAmbiguous(it.ProductText, options))
			return nil, &r
		}
		p := byID[ids[0]]
		qty, problem := baseQuantity(it, p)
		if problem != qtyOK {
			if !in.Action.ChangesStock() {
				// A question still gets an answer, just without the quantity.
				qty = 0
			} else {
				r := w.reply(ReplyClarify, problemText(problem, p))
				return nil, &r
			}
		}
		out = append(out, resolved{product: p, qty: qty})
	}
	return out, nil
}

// baseQuantity converts the spoken quantity into the product's base units.
func baseQuantity(it intent.Item, p store.Product) (int64, qtyProblem) {
	if it.Quantity <= 0 {
		return 0, qtyMissing
	}
	unit := it.Unit
	if unit == "" {
		unit = p.Unit
	}
	if unit.Dimension() != p.Unit.Dimension() {
		return 0, qtyUnitMismatch
	}
	if unit.Dimension() == model.DimCount && it.Quantity != math.Trunc(it.Quantity) {
		return 0, qtyWholeOnly
	}
	base := int64(math.Round(it.Quantity * float64(unit.BaseFactor())))
	if base <= 0 {
		return 0, qtyMissing
	}
	return base, qtyOK
}

func problemText(problem qtyProblem, p store.Product) func(form) string {
	switch problem {
	case qtyUnitMismatch:
		return tUnitMismatch(p)
	case qtyWholeOnly:
		return tWholeOnly(p)
	default:
		return tNeedQuantity(p)
	}
}

func lowStockReply(products []store.Product, w writer) Reply {
	var low []store.Product
	for _, p := range products {
		if p.IsLow() {
			low = append(low, p)
		}
	}
	r := w.reply(ReplyAnswer, tLowStock(low))
	for _, p := range low {
		r.Items = append(r.Items, Item{
			Name: p.Name, After: amount(p.Stock, p.Unit, w.displayForm()), Low: true,
		})
	}
	return r
}

func stockReply(items []resolved, w writer) Reply {
	parts := make([]func(form) string, len(items))
	lines := make([]Item, len(items))
	for i, it := range items {
		if it.qty > 0 {
			parts[i] = tEnough(it.product, it.qty)
		} else {
			parts[i] = tStock(it.product)
		}
		lines[i] = Item{
			Name:  it.product.Name,
			After: amount(it.product.Stock, it.product.Unit, w.displayForm()),
			Low:   it.product.IsLow(),
		}
	}
	r := w.reply(ReplyAnswer, joined(parts))
	r.Items = lines
	return r
}

func priceReply(items []resolved, w writer) Reply {
	parts := make([]func(form) string, len(items))
	for i, it := range items {
		parts[i] = tPrice(it.product)
	}
	return w.reply(ReplyAnswer, joined(parts))
}

// propose stores a pending change and asks for confirmation.
func (s *Service) propose(ctx context.Context, shopID string, role model.Role, text string,
	action intent.Action, items []resolved, w writer) (Reply, error) {
	kind := model.MoveReceived
	if action == intent.ActionRecordSale {
		kind = model.MoveSale
	}

	// Combine repeats of one product so before/after stay correct.
	var changes []change
	index := map[int64]int{}
	for _, it := range items {
		if i, ok := index[it.product.ID]; ok {
			changes[i].qty += it.qty
			continue
		}
		index[it.product.ID] = len(changes)
		changes = append(changes, change{product: it.product, qty: it.qty})
	}

	pending := store.Pending{Kind: kind, Role: role, Transcript: text, Lang: w.lang}
	for i := range changes {
		c := &changes[i]
		delta := c.qty
		if kind == model.MoveSale {
			if c.product.Stock < c.qty {
				r := w.reply(ReplyClarify, tNotEnoughToSell(c.product))
				return r, nil
			}
			delta = -c.qty
		}
		c.after = c.product.Stock + delta
		pending.Changes = append(pending.Changes, store.Change{ProductID: c.product.ID, Delta: delta})
	}

	id, err := s.store.CreatePending(ctx, shopID, pending, time.Now(), pendingTTL)
	if err != nil {
		return Reply{}, err
	}
	r := w.reply(ReplyConfirm, tConfirm(kind, changes))
	r.PendingID = id
	for _, c := range changes {
		r.Items = append(r.Items, Item{
			Name:   c.product.Name,
			Amount: amount(c.qty, c.product.Unit, w.displayForm()),
			Before: amount(c.product.Stock, c.product.Unit, w.displayForm()),
			After:  amount(c.after, c.product.Unit, w.displayForm()),
		})
	}
	return r, nil
}

// joined concatenates several templates into one.
func joined(parts []func(form) string) func(form) string {
	return func(f form) string {
		texts := make([]string, len(parts))
		for i, p := range parts {
			texts[i] = p(f)
		}
		return strings.Join(texts, " ")
	}
}
