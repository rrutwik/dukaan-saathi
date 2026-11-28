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
	// Retry means the same command may work if sent again; the client
	// shows a retry button, enabled after RetryAfterSec seconds.
	Retry         bool `json:"retry,omitempty"`
	RetryAfterSec int  `json:"retry_after_sec,omitempty"`
}

// Item is one product line in a reply card.
type Item struct {
	Name   string `json:"name"`
	Amount string `json:"amount,omitempty"` // quantity asked, sold or received
	Before string `json:"before,omitempty"` // stock before a change
	After  string `json:"after,omitempty"`  // stock after a change, or current stock
	Low    bool   `json:"low,omitempty"`
}
