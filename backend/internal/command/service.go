// Package command turns a parsed intent into an answer or a proposed stock
// change. It applies the safety rules: stock never changes without a
// confirmed pending change, and an unsure command never proposes one.
package command

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"hackos/internal/insight"
	"hackos/internal/intent"
	"hackos/internal/ledger"
	"hackos/internal/match"
	"hackos/internal/model"
	"hackos/internal/quota"
	"hackos/internal/speech"
	"hackos/internal/store"
)

const (
	// confidenceThreshold: below this, a stock change is never proposed.
	confidenceThreshold = 0.7
	// pendingTTL is how long a proposed change waits for Yes.
	pendingTTL = 2 * time.Minute
	// minCommandRunes: shorter input is noise and is never sent to the LLM.
	minCommandRunes = 2
	// maxListed caps how many suggestions one reply reads out.
	maxListed = 5
)

// Deps are what a Service needs.
type Deps struct {
	Store      *store.Store
	Parser     intent.Parser      // text → intent
	Voice      intent.VoiceParser // audio → transcript and intent
	Speaker    speech.Speaker     // reply text → audio
	Quota      *quota.Guard
	LLMReady   bool // an LLM key is set
	VoiceReady bool // a speech-to-text key is set
	TTSReady   bool // a text-to-speech key is set
	Log        *slog.Logger
}

// Service runs commands for one backend.
type Service struct {
	Deps
}

// New builds a Service.
func New(d Deps) *Service { return &Service{Deps: d} }

// Run handles one typed command. earlier is the previous exchange, for
// follow-ups; nil when there is none.
func (s *Service) Run(ctx context.Context, shopID string, role model.Role, text string,
	earlier *intent.Exchange) (Reply, error) {
	sh, err := s.Store.GetShop(ctx, shopID)
	if err != nil {
		return Reply{}, err
	}
	w := writer{lang: chooseLang(sh.ReplyLanguage, "")}

	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) < minCommandRunes {
		return w.reply(ReplyClarify, tNotUnderstood()), nil
	}

	now := time.Now()
	if r, ok, err := s.takeLLM(ctx, shopID, now, w); err != nil || !ok {
		return r, err
	}
	today := model.Today(now)
	in, err := s.Parser.Parse(ctx, text, intent.Context{Today: today, Earlier: earlier})
	if err != nil {
		r := s.parseFailed(err, w)
		s.logCommand(shopID, role, sourceTyped, text, nil, r)
		return r, nil
	}
	return s.answer(ctx, sh, shopID, role, sourceTyped, text, in, now)
}

// source is how a command came in, for the log.
type source string

const (
	sourceTyped source = "typed"
	sourceVoice source = "voice"
)

// logCommand writes one line per command: who sent it, what was said or
// heard, what the LLM made of it (nil when it couldn't parse) and the reply.
func (s *Service) logCommand(shopID string, role model.Role, src source, text string, in *intent.Intent, r Reply) {
	attrs := []any{
		"shop", shopID,
		"role", string(role),
		"source", string(src),
		"text", text,
		"reply_kind", string(r.Kind),
		"reply", r.Display,
	}
	if in != nil {
		steps := make([]string, 0, len(in.Steps))
		for _, st := range in.Steps {
			steps = append(steps, strings.TrimSpace(fmt.Sprintf("%s %s %g %s", st.Action, st.ProductText, st.Quantity, st.Unit)))
		}
		attrs = append(attrs,
			"heard", in.HeardRoman,
			"spoken", string(in.Spoken),
			"confidence", in.Confidence,
			"steps", steps,
		)
	}
	if r.PendingID != 0 {
		attrs = append(attrs, "pending", r.PendingID, "unsure", r.Unsure)
	}
	s.Log.Info("command", attrs...)
}

// VoiceReply is a reply to a spoken command, with the words heard.
type VoiceReply struct {
	Transcript string `json:"transcript"`
	Reply      Reply  `json:"reply"`
}

// RunVoice handles one recorded command: speech-to-text, then the same
// rules as a typed command.
func (s *Service) RunVoice(ctx context.Context, shopID string, role model.Role, a speech.Audio,
	earlier *intent.Exchange) (VoiceReply, error) {
	sh, err := s.Store.GetShop(ctx, shopID)
	if err != nil {
		return VoiceReply{}, err
	}
	w := writer{lang: chooseLang(sh.ReplyLanguage, "")}
	if !s.VoiceReady {
		return VoiceReply{Reply: w.reply(ReplyKeyMissing, tVoiceKeyMissing())}, nil
	}

	now := time.Now()
	if ok, err := s.Quota.Take(ctx, shopID, model.UsageSTT, now); err != nil {
		return VoiceReply{}, err
	} else if !ok {
		return VoiceReply{Reply: w.reply(ReplyError, tVoiceLimit())}, nil
	}
	if r, ok, err := s.takeLLM(ctx, shopID, now, w); err != nil || !ok {
		return VoiceReply{Reply: r}, err
	}

	products, err := s.Store.ListProducts(ctx, shopID)
	if err != nil {
		return VoiceReply{}, err
	}
	today := model.Today(now)
	transcript, in, err := s.Voice.ParseVoice(ctx, a, hints(products), intent.Context{Today: today, Earlier: earlier})
	if err != nil {
		r := s.voiceFailed(err, w)
		s.logCommand(shopID, role, sourceVoice, transcript, nil, r)
		return VoiceReply{Transcript: transcript, Reply: r}, nil
	}
	r, err := s.answer(ctx, sh, shopID, role, sourceVoice, transcript, in, now)
	return VoiceReply{Transcript: transcript, Reply: r}, err
}

// answer applies the rules to a parsed intent.
func (s *Service) answer(ctx context.Context, sh store.Shop, shopID string, role model.Role, src source, text string,
	in intent.Intent, now time.Time) (Reply, error) {
	w := writer{lang: chooseLang(sh.ReplyLanguage, in.Spoken)}
	t := &turn{s: s, shopID: shopID, role: role, text: text, now: now, today: model.Today(now), w: w}
	r, err := t.handle(ctx, in)
	if err != nil {
		return Reply{}, err
	}
	r.Heard = in.HeardRoman
	s.logCommand(shopID, role, src, text, &in, r)
	return r, nil
}

// takeLLM counts one LLM call. ok is false, with the reply to send, when
// today's cap is reached. Without a key nothing is counted.
func (s *Service) takeLLM(ctx context.Context, shopID string, now time.Time, w writer) (Reply, bool, error) {
	if !s.LLMReady {
		return Reply{}, true, nil
	}
	ok, err := s.Quota.Take(ctx, shopID, model.UsageLLM, now)
	if err != nil {
		return Reply{}, false, err
	}
	if !ok {
		return w.reply(ReplyError, tDailyLimit()), false, nil
	}
	return Reply{}, true, nil
}

// hints are product names for speech recognition, names first, then aliases.
func hints(products []store.Product) []string {
	var names, aliases []string
	for _, p := range products {
		names = append(names, p.Name)
		aliases = append(aliases, p.Aliases...)
	}
	return append(names, aliases...)
}

func (s *Service) voiceFailed(err error, w writer) Reply {
	var busy *speech.BusyError
	switch {
	case errors.Is(err, speech.ErrNothingHeard):
		return w.reply(ReplyClarify, tNothingHeard())
	case errors.Is(err, speech.ErrKeyNotSet):
		return w.reply(ReplyKeyMissing, tVoiceKeyMissing())
	case errors.Is(err, speech.ErrBadKey):
		return w.reply(ReplyError, tVoiceBadKey())
	case errors.As(err, &busy):
		s.Log.Warn("stt failed", "err", err)
		r := w.reply(ReplyError, tBusy())
		r.Retry, r.RetryAfterSec = true, int(busy.RetryAfter.Seconds())
		return r
	case errors.Is(err, intent.ErrKeyNotSet), errors.Is(err, intent.ErrBadKey), errors.Is(err, intent.ErrBusy):
		return s.parseFailed(err, w)
	default:
		s.Log.Warn("voice failed", "err", err)
		r := w.reply(ReplyError, tBusy())
		r.Retry = true
		return r
	}
}

// Speak turns a reply into audio with the provider. ok is false when the
// browser's own voice should be used instead: no key, today's cap reached,
// or the provider failed.
func (s *Service) Speak(ctx context.Context, shopID, text string, lang model.Lang) (speech.Clip, bool, error) {
	if !s.TTSReady {
		return speech.Clip{}, false, nil
	}
	ok, err := s.Quota.Take(ctx, shopID, model.UsageTTS, time.Now())
	if err != nil || !ok {
		return speech.Clip{}, false, err
	}
	clip, err := s.Speaker.Speak(ctx, text, lang)
	if err != nil {
		s.Log.Warn("tts failed", "err", err)
		return speech.Clip{}, false, nil
	}
	return clip, true, nil
}

// Confirm applies a pending change after the user taps Yes. The steps are
// replayed on the current stock, so a change made in between is caught.
func (s *Service) Confirm(ctx context.Context, shopID string, id int64) (Reply, error) {
	now := time.Now()
	today := model.Today(now)
	c, err := s.Store.ConfirmPending(ctx, shopID, id, now)
	w, werr := s.writerFor(ctx, shopID, c.Pending.Lang)
	if werr != nil {
		return Reply{}, werr
	}
	switch {
	case errors.Is(err, store.ErrAlreadyConfirmed):
		return s.alreadyDone(ctx, shopID, c.Pending.Steps, w, today)
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrExpired):
		return w.reply(ReplyClarify, tExpired()), nil
	case err != nil:
		products, perr := s.Store.ListProducts(ctx, shopID)
		if perr != nil {
			return Reply{}, perr
		}
		if t, ok := ledgerErrorText(err, indexProducts(products), c.Pending.Steps); ok {
			return w.reply(ReplyClarify, t), nil
		}
		return Reply{}, err
	}

	var done []doneProduct
	var items []Item
	seen := map[int64]bool{}
	f := w.displayForm()
	for i, step := range c.Pending.Steps {
		if seen[step.ProductID] {
			continue
		}
		seen[step.ProductID] = true
		p := c.Products[step.ProductID]
		done = append(done, doneProduct{product: p, sellable: p.Sellable(today)})
		items = append(items, Item{
			Name:   p.Name,
			Before: amount(c.Result.Steps[i].Before, p.Unit, f),
			After:  amount(p.Stock(), p.Unit, f),
			Low:    p.IsLow(today),
		})
	}
	r := w.reply(ReplyAnswer, tDone(done))
	r.Items = items
	r.UndoSec = int(store.UndoWindow.Seconds())
	return r, nil
}

// Cancel drops a pending change after the user taps No.
func (s *Service) Cancel(ctx context.Context, shopID string, id int64) (Reply, error) {
	p, cerr := s.Store.CancelPending(ctx, shopID, id)
	if cerr != nil && !errors.Is(cerr, store.ErrNotFound) && !errors.Is(cerr, store.ErrAlreadyConfirmed) {
		return Reply{}, cerr
	}
	w, err := s.writerFor(ctx, shopID, p.Lang)
	if err != nil {
		return Reply{}, err
	}
	if errors.Is(cerr, store.ErrAlreadyConfirmed) {
		return s.alreadyDone(ctx, shopID, p.Steps, w, model.Today(time.Now()))
	}
	return w.reply(ReplyAnswer, tCancelled()), nil
}

// alreadyDone answers a second Yes (or a late No) for a change that was
// saved: it says so, with today's stock, so it isn't said and counted again.
func (s *Service) alreadyDone(ctx context.Context, shopID string, steps []ledger.Step, w writer,
	today model.Date) (Reply, error) {
	products, err := s.Store.ListProducts(ctx, shopID)
	if err != nil {
		return Reply{}, err
	}
	byID := indexProducts(products)
	var done []doneProduct
	seen := map[int64]bool{}
	for _, step := range steps {
		p, ok := byID[step.ProductID]
		if !ok || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		done = append(done, doneProduct{product: p, sellable: p.Sellable(today)})
	}
	return w.reply(ReplyAnswer, tAlreadyDone(done)), nil
}

// writerFor uses the pending change's language, or the shop setting when unknown.
func (s *Service) writerFor(ctx context.Context, shopID string, lang model.Lang) (writer, error) {
	if lang != "" {
		return writer{lang: lang}, nil
	}
	sh, err := s.Store.GetShop(ctx, shopID)
	if err != nil {
		return writer{}, err
	}
	return writer{lang: chooseLang(sh.ReplyLanguage, "")}, nil
}

// chooseLang applies the reply-language setting. "Same as I speak" follows
// the language most of the words were in, and defaults to English when
// that isn't known yet (for example "key not set").
func chooseLang(setting model.ReplyLanguage, spoken intent.Spoken) model.Lang {
	switch setting {
	case model.ReplyHindi:
		return model.LangHindi
	case model.ReplyEnglish:
		return model.LangEnglish
	}
	if spoken == "" {
		return model.LangEnglish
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
		s.Log.Warn("llm parse failed", "err", err)
		r := w.reply(ReplyError, tBusy())
		r.Retry = true
		var busy *intent.BusyError
		if errors.As(err, &busy) {
			r.RetryAfterSec = int(busy.RetryAfter.Seconds())
		}
		return r
	}
}

// turn is one command being handled: questions are answered as they come,
// and change steps are collected into one pending change.
type turn struct {
	s      *Service
	shopID string
	role   model.Role
	text   string
	now    time.Time
	today  model.Date
	w      writer

	products []store.Product
	byID     map[int64]store.Product
	entries  []match.Entry
	input    *insight.Input // loaded on first use

	answers []text
	items   []Item
	notes   []string
	steps   []ledger.Step
	checks  []Check // look-alike numbers in the changes
	unsure  bool    // low confidence: the card asks "Did you say …?"
	heard   string  // the command in Roman letters, for that question
}

func (t *turn) handle(ctx context.Context, in intent.Intent) (Reply, error) {
	var steps []intent.Step
	unknown, ack := false, false
	for _, st := range in.Steps {
		switch st.Action {
		case intent.ActionUnknown:
			unknown = true
		case intent.ActionAck:
			ack = true
		default:
			steps = append(steps, st)
		}
	}
	if len(steps) == 0 {
		if ack && !unknown {
			// "Theek hai, sab mangwa liya": nothing to do, and never a repeat
			// of the last answer.
			return t.w.reply(ReplyAnswer, tAck(t.role)), nil
		}
		return t.w.reply(ReplyClarify, tNotUnderstood()), nil
	}
	// Unsure: nothing changes on its own; the card asks "Did you say …?"
	// with what would change, and only Yes saves it.
	t.unsure = in.HasChanges() && in.Confidence < confidenceThreshold
	t.heard = cmp.Or(in.HeardRoman, t.text)

	products, err := t.s.Store.ListProducts(ctx, t.shopID)
	if err != nil {
		return Reply{}, err
	}
	t.products = products
	t.byID = indexProducts(products)
	t.entries = make([]match.Entry, len(products))
	for i, p := range products {
		t.entries[i] = match.Entry{ID: p.ID, Name: p.Name, NameHi: p.NameHi, Aliases: p.Aliases}
	}
	if unknown {
		t.note(nUnknownPart())
	}

	for _, st := range steps {
		var clarify *Reply
		if st.Action.ChangesStock() {
			clarify = t.change(st)
		} else {
			clarify, err = t.answer(ctx, st)
			if err != nil {
				return Reply{}, err
			}
		}
		if clarify != nil {
			return *clarify, nil
		}
	}
	return t.finish(ctx)
}

// note adds a screen-only note, once.
func (t *turn) note(n text) {
	s := n(t.w.displayForm())
	if s != "" && !slices.Contains(t.notes, s) {
		t.notes = append(t.notes, s)
	}
}

func (t *turn) clarify(fn text) *Reply {
	r := t.w.reply(ReplyClarify, fn)
	r.Notes = t.notes
	return &r
}

// find matches a spoken product to exactly one product.
func (t *turn) find(productText string) (store.Product, *Reply) {
	if productText == "" {
		return store.Product{}, t.clarify(tNotUnderstood())
	}
	ids := match.Find(t.entries, productText)
	switch len(ids) {
	case 0:
		return store.Product{}, t.clarify(tNotFound(productText))
	case 1:
		return t.byID[ids[0]], nil
	}
	options := make([]store.Product, len(ids))
	for i, id := range ids {
		options[i] = t.byID[id]
	}
	return store.Product{}, t.clarify(tAmbiguous(productText, options))
}

// insights loads suppliers and sales history the first time a question needs them.
func (t *turn) insights(ctx context.Context) (insight.Input, error) {
	if t.input != nil {
		return *t.input, nil
	}
	sups, err := t.s.Store.ListSuppliers(ctx, t.shopID)
	if err != nil {
		return insight.Input{}, err
	}
	sales, err := t.s.Store.SalesSince(ctx, t.shopID, t.today.AddDays(-insight.HistoryDays))
	if err != nil {
		return insight.Input{}, err
	}
	t.input = &insight.Input{Products: t.products, Suppliers: sups, Sales: sales, Today: t.today}
	return *t.input, nil
}

// answer handles one question step.
func (t *turn) answer(ctx context.Context, st intent.Step) (*Reply, error) {
	f := t.w.displayForm()
	switch st.Action {
	case intent.ActionCheckStock:
		p, r := t.find(st.ProductText)
		if r != nil {
			return r, nil
		}
		if qty, problem := baseQuantity(st, p); problem == qtyOK {
			t.answers = append(t.answers, tEnough(p, qty, t.today))
		} else {
			t.answers = append(t.answers, tStock(p, t.today))
		}
		t.items = append(t.items, Item{
			Name: p.Name, After: amount(p.Sellable(t.today), p.Unit, f), Low: p.IsLow(t.today),
		})

	case intent.ActionCheckPrice:
		p, r := t.find(st.ProductText)
		if r != nil {
			return r, nil
		}
		t.answers = append(t.answers, tPrice(p))

	case intent.ActionSellFirst:
		p, r := t.find(st.ProductText)
		if r != nil {
			return r, nil
		}
		sf := insight.SellOrderFor(p, t.today)
		t.answers = append(t.answers, tSellFirst(sf, t.today))
		for _, b := range sf.Order {
			t.items = append(t.items, Item{Name: p.Name, Detail: batchText(b, p.Unit, f)})
		}

	case intent.ActionLowStock:
		return nil, t.lowStock(ctx)

	case intent.ActionExpiring:
		in, err := t.insights(ctx)
		if err != nil {
			return nil, err
		}
		var risks []insight.ExpiryRisk
		for _, r := range insight.ExpiryRisks(in) {
			// A helper hears only what they act on, not return or discount decisions.
			if t.role.SeesBusiness() || r.Action == insight.ActRemove || r.Action == insight.ActSellFirst {
				risks = append(risks, r)
			}
		}
		risks = risks[:min(len(risks), maxListed)]
		t.answers = append(t.answers, tRisks(risks))
		for _, r := range risks {
			t.items = append(t.items, Item{
				Name: r.Product.Name, Amount: amount(r.AtRisk, r.Product.Unit, f),
				Detail: batchText(r.Batch, r.Product.Unit, f),
			})
		}

	case intent.ActionReorder:
		if !t.role.SeesBusiness() {
			// Ordering is the owner's decision; a helper gets what is running low.
			return nil, t.lowStock(ctx)
		}
		in, err := t.insights(ctx)
		if err != nil {
			return nil, err
		}
		list := insight.Reorders(in)
		list = list[:min(len(list), maxListed)]
		t.answers = append(t.answers, tReorders(list))
		for _, r := range list {
			t.items = append(t.items, Item{
				Name: r.Product.Name, Amount: amount(r.Qty, r.Product.Unit, f),
				After: amount(r.Sellable, r.Product.Unit, f), Low: r.Low,
			})
		}

	case intent.ActionTodaySummary:
		ms, err := t.s.Store.MovementsOn(ctx, t.shopID, t.today)
		if err != nil {
			return nil, err
		}
		t.answers = append(t.answers, tToday(insight.Summarize(ms), t.role.SeesBusiness()))
	}
	return nil, nil
}

// lowStock answers "what is running low", with how long each item lasts.
func (t *turn) lowStock(ctx context.Context) error {
	in, err := t.insights(ctx)
	if err != nil {
		return err
	}
	f := t.w.displayForm()
	speeds := insight.PerDay(in.Sales, t.today)
	var low []lowItem
	for _, p := range t.products {
		if !p.IsLow(t.today) {
			continue
		}
		sellable := p.Sellable(t.today)
		low = append(low, lowItem{product: p, sellable: sellable, daysLeft: insight.DaysLeft(sellable, speeds[p.ID])})
		t.items = append(t.items, Item{Name: p.Name, After: amount(sellable, p.Unit, f), Low: true})
	}
	t.answers = append(t.answers, tLowStock(low))
	return nil
}

// change turns one change step into a ledger step.
func (t *turn) change(st intent.Step) *Reply {
	p, r := t.find(st.ProductText)
	if r != nil {
		return r
	}
	kind := st.Action.MovementKind()
	if !t.role.MayRecord(kind) {
		return t.clarify(tOwnerOnlyDelivery())
	}
	if st.SaleRupees > 0 && kind == model.MoveSale && !t.role.MaySetPrice() {
		return t.clarify(tOwnerOnlyPrice(p))
	}
	step := ledger.Step{Kind: kind, ProductID: p.ID, On: t.today}
	if st.BadDate {
		t.note(nBadDate())
	} else if st.On != "" {
		step.On = st.On
	}

	switch {
	case st.All && kind != model.MoveReceived:
		// "Sab bik gaya" means whatever is left after the earlier steps.
		after := p.Ledger()
		if res, err := ledger.Apply(t.ledgerState(), t.steps, t.today); err == nil {
			after = res.Products[p.ID]
		}
		step.Qty = after.Stock()
		if kind == model.MoveSale {
			step.Qty = after.Sellable(t.today)
		}
		if step.Qty == 0 {
			return t.clarify(tStock(p, t.today))
		}
	default:
		qty, problem := baseQuantity(st, p)
		if problem != qtyOK {
			return t.clarify(problemText(problem, p))
		}
		step.Qty = qty
		if other, ok := lookAlike(st.Quantity); ok {
			t.checks = append(t.checks, Check{
				Product: p.Name, Said: strconv.Itoa(int(st.Quantity)), Not: strconv.Itoa(other),
			})
		}
	}

	switch kind {
	case model.MoveReceived:
		step.MRPPaise = rupeesToPaise(st.MRPRupees)
		step.CostPaise = rupeesToPaise(st.CostRupees)
		// A cost above the MRP or rate is almost always a total price taken
		// as the price per unit, which would show every sale as a loss.
		if mrp := cmp.Or(step.MRPPaise, p.MRPPaise); step.CostPaise > mrp {
			return t.clarify(tCostAboveMRP(p, step.CostPaise, mrp))
		}
		switch {
		case st.BadExpiry:
			t.note(nBadExpiry())
		case st.Expiry != "" && st.Expiry < t.today:
			return t.clarify(tExpiryPast(p, st.Expiry))
		default:
			step.ExpiresOn = st.Expiry
		}
	case model.MoveSale:
		step.SalePaise = rupeesToPaise(st.SaleRupees)
		if st.CostRupees > 0 || st.MRPRupees > 0 {
			t.note(nIgnoredPrice())
		}
	default:
		if st.CostRupees > 0 || st.MRPRupees > 0 || st.SaleRupees > 0 {
			t.note(nIgnoredPrice())
		}
	}
	t.steps = append(t.steps, step)
	return nil
}

func (t *turn) ledgerState() map[int64]ledger.Product {
	state := make(map[int64]ledger.Product, len(t.products))
	for _, p := range t.products {
		state[p.ID] = p.Ledger()
	}
	return state
}

// finish answers, or previews the changes and asks for confirmation.
func (t *turn) finish(ctx context.Context) (Reply, error) {
	if len(t.steps) == 0 {
		r := t.w.reply(ReplyAnswer, each(t.answers, " "))
		r.Items, r.Notes = t.items, t.notes
		return r, nil
	}

	res, err := ledger.Apply(t.ledgerState(), t.steps, t.today)
	if err != nil {
		fn, ok := ledgerErrorText(err, t.byID, t.steps)
		if !ok {
			return Reply{}, err
		}
		r := t.w.reply(ReplyClarify, each(append(t.answers, fn), " "))
		r.Items, r.Notes = t.items, t.notes
		return r, nil
	}

	changes := make([]change, len(t.steps))
	for i, step := range t.steps {
		c := change{step: step, product: t.byID[step.ProductID], result: res.Steps[i]}
		for _, e := range res.Effects {
			if e.Step == i {
				c.effects = append(c.effects, e)
			}
		}
		changes[i] = c
	}

	id, err := t.s.Store.CreatePending(ctx, t.shopID, store.Pending{
		Role: t.role, Transcript: t.text, Lang: t.w.lang, Steps: t.steps,
	}, t.now, pendingTTL)
	if err != nil {
		return Reply{}, err
	}

	groups := groupByProduct(changes)
	heard := ""
	if t.unsure {
		heard = t.heard
	}
	r := t.w.reply(ReplyConfirm, each(append(t.answers, tConfirm(groups, t.today, heard)), " "))
	r.PendingID = id
	r.Items, r.Notes = t.items, t.notes
	r.Unsure, r.Checks = t.unsure, t.checks
	if len(t.checks) > 0 {
		t.w.addSpeech(&r, tChecks(t.checks))
	}
	f := t.w.displayForm()
	for _, g := range groups {
		u := g.product.Unit
		r.Items = append(r.Items, Item{
			Name:   g.product.Name,
			Before: amount(g.before(), u, f),
			After:  amount(g.after(), u, f),
			Lines:  changeLines(g, t.today, f),
		})
	}
	return r, nil
}

// ledgerErrorText explains a ledger refusal. ok is false for other errors.
func ledgerErrorText(err error, byID map[int64]store.Product, steps []ledger.Step) (text, bool) {
	var above *ledger.AboveMRPError
	var short *ledger.NotEnoughError
	var unknown *ledger.UnknownProductError
	switch {
	case errors.As(err, &above):
		return tAboveMRP(byID[above.ProductID], above.PricePaise, above.MRPPaise), true
	case errors.As(err, &short):
		return tNotEnough(byID[short.ProductID], short, steps[short.Step].Kind), true
	case errors.As(err, &unknown):
		return tExpired(), true
	}
	return nil, false
}

func indexProducts(products []store.Product) map[int64]store.Product {
	byID := make(map[int64]store.Product, len(products))
	for _, p := range products {
		byID[p.ID] = p
	}
	return byID
}

// qtyProblem is why a spoken quantity can't be used.
type qtyProblem int

const (
	qtyOK qtyProblem = iota
	qtyMissing
	qtyUnitMismatch
	qtyWholeOnly
)

// baseQuantity converts the spoken quantity into the product's base units.
func baseQuantity(st intent.Step, p store.Product) (int64, qtyProblem) {
	if st.Quantity <= 0 {
		return 0, qtyMissing
	}
	unit := st.Unit
	if unit == "" {
		unit = p.Unit
	}
	if unit.Dimension() != p.Unit.Dimension() {
		return 0, qtyUnitMismatch
	}
	if unit.Dimension() == model.DimCount && st.Quantity != math.Trunc(st.Quantity) {
		return 0, qtyWholeOnly
	}
	base := int64(math.Round(st.Quantity * float64(unit.BaseFactor())))
	if base <= 0 {
		return 0, qtyMissing
	}
	return base, qtyOK
}

func problemText(problem qtyProblem, p store.Product) text {
	switch problem {
	case qtyUnitMismatch:
		return tUnitMismatch(p)
	case qtyWholeOnly:
		return tWholeOnly(p)
	default:
		return tNeedQuantity(p)
	}
}
