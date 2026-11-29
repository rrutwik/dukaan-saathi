package command

import "hackos/internal/model"

// ReplyKind tells the client how to show a reply.
type ReplyKind string

const (
	// ReplyAnswer is a plain answer; nothing waits on the user.
	ReplyAnswer ReplyKind = "answer"
	// ReplyConfirm proposes a stock change; it needs Yes or No.
	ReplyConfirm ReplyKind = "confirm"
	// ReplyClarify means nothing happened; the user should say it again.
	ReplyClarify ReplyKind = "clarify"
	// ReplyError means a provider or server problem.
	ReplyError ReplyKind = "error"
	// ReplyKeyMissing means the LLM key is not configured.
	ReplyKeyMissing ReplyKind = "key_missing"
)

// Reply is what the client shows in a reply card and speaks aloud.
type Reply struct {
	Kind      ReplyKind  `json:"kind"`
	Display   string     `json:"display"` // English, or Hindi in Roman script
	Speech    string     `json:"speech"`  // English, or Hindi in Devanagari
	Lang      model.Lang `json:"lang"`
	Heard     string     `json:"heard,omitempty"` // what was understood, in Roman script
	PendingID int64      `json:"pending_id,omitempty"`
	Items     []Item     `json:"items,omitempty"`
	// Notes list things that were said but couldn't be used, so nothing
	// is dropped silently. Shown on screen, not spoken.
	Notes []string `json:"notes,omitempty"`
	// Retry means the same command may work if sent again; the client
	// shows a retry button, enabled after RetryAfterSec seconds.
	Retry         bool `json:"retry,omitempty"`
	RetryAfterSec int  `json:"retry_after_sec,omitempty"`
	// Unsure marks a confirm card for a command that wasn't clearly
	// understood: it asks "Did you say …?" before anything changes.
	Unsure bool `json:"unsure,omitempty"`
	// Checks are numbers with a sound-alike (15 and 50), shown large.
	Checks []Check `json:"checks,omitempty"`
	// UndoSec is how long the change just saved can still be undone.
	UndoSec int `json:"undo_sec,omitempty"`
}

// Check asks the user to look closely at a number that sounds like
// another one: pandrah 15 and pachaas 50.
type Check struct {
	Product string `json:"product"`
	Said    string `json:"said"` // in digits, e.g. "15"
	Not     string `json:"not"`  // the sound-alike, e.g. "50"
}

// Item is one product line in a reply card.
type Item struct {
	Name   string `json:"name"`
	Amount string `json:"amount,omitempty"` // quantity changed or asked
	Before string `json:"before,omitempty"` // stock before a change
	After  string `json:"after,omitempty"`  // stock after a change, or current stock
	Detail string `json:"detail,omitempty"` // batch, price or expiry details
	// Lines are one small line per change to this product, in a confirm card.
	Lines []string `json:"lines,omitempty"`
	Low   bool     `json:"low,omitempty"`
}
