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

// Action is what the shopkeeper wants.
type Action string

const (
	ActionCheckStock     Action = "check_stock"
	ActionCheckPrice     Action = "check_price"
	ActionLowStock       Action = "low_stock"
	ActionRecordSale     Action = "record_sale"
	ActionRecordReceived Action = "record_received"
	ActionUnknown        Action = "unknown"
)

// Actions lists every action, in the order given to the LLM.
var Actions = []Action{
	ActionCheckStock, ActionCheckPrice, ActionLowStock,
	ActionRecordSale, ActionRecordReceived, ActionUnknown,
}

// ChangesStock reports whether the action would change stock if confirmed.
func (a Action) ChangesStock() bool {
	return a == ActionRecordSale || a == ActionRecordReceived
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

// Item is one product mentioned in the command.
type Item struct {
	ProductText string     // as said, in Roman letters
	Quantity    float64    // 0 when no quantity was said
	Unit        model.Unit // empty when no unit was said
	NumberWords string     // the quantity's words as said, e.g. "pandrah"
}

// Intent is the parsed command.
type Intent struct {
	Action     Action
	Items      []Item
	Spoken     Spoken
	HeardRoman string  // the whole command in Roman letters
	Confidence float64 // 0 to 1
}

// Parser turns text into an Intent.
type Parser interface {
	Parse(ctx context.Context, text string) (Intent, error)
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
func (NoKeyParser) Parse(context.Context, string) (Intent, error) { return Intent{}, ErrKeyNotSet }
