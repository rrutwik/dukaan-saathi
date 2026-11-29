// Package intent turns a shopkeeper's words into a structured Intent.
// The LLM behind it only reads the sentence; it never sees or changes
// stock. Go code decides what happens next.
package intent

import (
	"context"
	"errors"
	"time"

	"hackos/internal/model"
)

// Action is what one step of a command asks for.
type Action string

const (
	// Questions.
	ActionCheckStock   Action = "check_stock"
	ActionCheckPrice   Action = "check_price"
	ActionLowStock     Action = "low_stock"
	ActionExpiring     Action = "expiring"
	ActionReorder      Action = "reorder"
	ActionTodaySummary Action = "today_summary"
	ActionSellFirst    Action = "sell_first"
	// Stock changes.
	ActionRecordSale     Action = "record_sale"
	ActionRecordReceived Action = "record_received"
	ActionRecordDiscard  Action = "record_discard"

	// ActionAck is the shopkeeper only telling or agreeing ("theek hai",
	// "maine order kar diya"): nothing to answer or record.
	ActionAck     Action = "ack"
	ActionUnknown Action = "unknown"
)

// Actions lists every action, in the order given to the LLM.
var Actions = []Action{
	ActionCheckStock, ActionCheckPrice, ActionLowStock, ActionExpiring, ActionReorder,
	ActionTodaySummary, ActionSellFirst, ActionRecordSale, ActionRecordReceived,
	ActionRecordDiscard, ActionAck, ActionUnknown,
}

// ChangesStock reports whether the action would change stock if confirmed.
func (a Action) ChangesStock() bool {
	return a == ActionRecordSale || a == ActionRecordReceived || a == ActionRecordDiscard
}

// NeedsProduct reports whether the action is about one product.
func (a Action) NeedsProduct() bool {
	switch a {
	case ActionCheckStock, ActionCheckPrice, ActionRecordSale, ActionRecordReceived, ActionRecordDiscard:
		return true
	}
	return false
}

// MovementKind maps a change action to the movement it creates.
func (a Action) MovementKind() model.MovementKind {
	switch a {
	case ActionRecordSale:
		return model.MoveSale
	case ActionRecordReceived:
		return model.MoveReceived
	default:
		return model.MoveDiscard
	}
}

// Spoken is the language the command was mostly said in.
type Spoken string

const (
	SpokenHindi    Spoken = "hi"
	SpokenEnglish  Spoken = "en"
	SpokenHinglish Spoken = "hinglish"
)

// Spokens lists every Spoken value.
var Spokens = []Spoken{SpokenHindi, SpokenEnglish, SpokenHinglish}

// ReplyLang is the reply language for "Same as I speak": English for
// English, Hindi for Hindi and Hinglish.
func (s Spoken) ReplyLang() model.Lang {
	if s == SpokenEnglish {
		return model.LangEnglish
	}
	return model.LangHindi
}

// Step is one thing the command asks for, in spoken order.
type Step struct {
	Action      Action
	ProductText string     // as said, in Roman letters; "" for shop-wide questions
	Quantity    float64    // 0 when no quantity was said
	All         bool       // "sab", "saara", "all": the whole stock of the product
	Unit        model.Unit // empty when no unit was said
	NumberWords string     // the quantity's words as said, e.g. "pandrah"
	CostRupees  float64    // purchase price per unit; 0 = not said
	MRPRupees   float64    // printed MRP per unit; 0 = not said
	SaleRupees  float64    // price sold at per unit; 0 = not said
	Expiry      model.Date // "" = not said
	On          model.Date // when it happened; "" = today

	// Set by validation when something said couldn't be used.
	BadExpiry bool // an expiry was said but wasn't a valid date
	BadDate   bool // a date was said but wasn't valid or was out of range
}

// Intent is the parsed command.
type Intent struct {
	Steps      []Step
	Spoken     Spoken
	HeardRoman string  // the whole command in Roman letters
	Confidence float64 // 0 to 1
}

// HasChanges reports whether any step would change stock.
func (in Intent) HasChanges() bool {
	for _, s := range in.Steps {
		if s.Action.ChangesStock() {
			return true
		}
	}
	return false
}

// Exchange is the previous command and the assistant's reply, so a
// follow-up ("5", "nahi, 15", "aur Maggi?") can be understood.
type Exchange struct {
	Said  string
	Reply string
}

// Context is what a command is read against.
type Context struct {
	// Today lets the model resolve "kal", "parso" and expiry dates.
	Today model.Date
	// Earlier is the previous exchange, or nil when there is none or it is old.
	Earlier *Exchange
}

// Parser turns text into an Intent.
type Parser interface {
	Parse(ctx context.Context, text string, c Context) (Intent, error)
}

var (
	// ErrKeyNotSet means no LLM API key is configured.
	ErrKeyNotSet = errors.New("llm api key not set")
	// ErrBadKey means the provider rejected the key.
	ErrBadKey = errors.New("llm api key rejected")
	// ErrBusy means the provider is rate limiting or unavailable. The
	// returned error is a *BusyError; use errors.As to read RetryAfter.
	ErrBusy = errors.New("llm provider busy")
)

// BusyError is a retryable provider failure.
type BusyError struct {
	RetryAfter time.Duration // 0 when the provider gave no hint
	Cause      string
}

func (e *BusyError) Error() string { return "llm provider busy: " + e.Cause }

// Is makes errors.Is(err, ErrBusy) true.
func (e *BusyError) Is(target error) bool { return target == ErrBusy }

// NoKeyParser is used when LLM_API_KEY is empty.
type NoKeyParser struct{}

// Parse always reports that the key is not set.
func (NoKeyParser) Parse(context.Context, string, Context) (Intent, error) {
	return Intent{}, ErrKeyNotSet
}
