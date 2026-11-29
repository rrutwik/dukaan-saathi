// Package model holds the fixed sets shared across the backend. Strings
// appear only at the JSON and database boundary and are parsed once there.
package model

import "fmt"

// Unit is the unit a product is counted and shown in.
type Unit string

const (
	UnitKg     Unit = "kg"
	UnitG      Unit = "g"
	UnitL      Unit = "l"
	UnitML     Unit = "ml"
	UnitPacket Unit = "packet"
	UnitPiece  Unit = "piece"
)

// Units lists every valid unit.
var Units = []Unit{UnitKg, UnitG, UnitL, UnitML, UnitPacket, UnitPiece}

// baseUnitsPerKilo is grams per kilogram and millilitres per litre.
const baseUnitsPerKilo = 1000

// Dimension groups units that convert into each other.
type Dimension string

const (
	DimMass   Dimension = "mass"
	DimVolume Dimension = "volume"
	DimCount  Dimension = "count"
)

// ParseUnit converts a stored or received string into a Unit.
func ParseUnit(s string) (Unit, error) { return parseOneOf(s, Units, "unit") }

// Dimension reports what the unit measures.
func (u Unit) Dimension() Dimension {
	switch u {
	case UnitKg, UnitG:
		return DimMass
	case UnitL, UnitML:
		return DimVolume
	default:
		return DimCount
	}
}

// Loose reports whether goods in this unit are weighed or measured out
// (sugar by the kg, oil by the litre). Loose goods have no printed MRP: the
// price is the shop's own rate and may change. Packets and pieces carry a
// printed MRP, which is a legal ceiling.
func (u Unit) Loose() bool { return u.Dimension() != DimCount }

// BaseFactor is how many base units (grams, millilitres or pieces) one u holds.
// Stock is always stored as a whole number of base units.
func (u Unit) BaseFactor() int64 {
	switch u {
	case UnitKg, UnitL:
		return baseUnitsPerKilo
	default:
		return 1
	}
}

// Role is who is using the app. It is a mode switch, not a login.
type Role string

const (
	RoleOwner  Role = "owner"
	RoleHelper Role = "helper"
)

// ParseRole converts a received string into a Role.
func ParseRole(s string) (Role, error) {
	return parseOneOf(s, []Role{RoleOwner, RoleHelper}, "role")
}

// MovementKind is why a product's stock changed.
type MovementKind string

const (
	MoveSale     MovementKind = "sale"
	MoveReceived MovementKind = "received"
	// MoveDiscard is stock thrown away: expired or damaged.
	MoveDiscard MovementKind = "discard"
	MoveEdit    MovementKind = "edit"
	MoveUndo    MovementKind = "undo"
)

// ParseMovementKind converts a stored string into a MovementKind.
func ParseMovementKind(s string) (MovementKind, error) {
	return parseOneOf(s, []MovementKind{MoveSale, MoveReceived, MoveDiscard, MoveEdit, MoveUndo}, "movement kind")
}

// MayRecord reports whether the role may record a stock change of kind k.
// A helper is the owner's worker: they sell and clear expired or damaged
// stock. Deliveries carry cost, MRP and supplier decisions, so they are
// the owner's, as are all edits in Inventory.
func (r Role) MayRecord(k MovementKind) bool {
	return r == RoleOwner || k == MoveSale || k == MoveDiscard
}

// MaySetPrice reports whether the role may sell at a price other than the
// MRP or the current rate. A discount is a business decision.
func (r Role) MaySetPrice() bool { return r == RoleOwner }

// SeesBusiness reports whether the role sees the owner's business side:
// profit, cost, losses, and suggestions that are decisions (order, return,
// discount, dead stock). A helper sees what they act on: expired stock to
// remove and which batch to sell first.
func (r Role) SeesBusiness() bool { return r == RoleOwner }

// UsageKind is a kind of paid provider call, counted for the daily caps.
type UsageKind string

const (
	UsageLLM UsageKind = "llm" // one command parsed
	UsageSTT UsageKind = "stt" // one voice clip transcribed
	UsageTTS UsageKind = "tts" // one reply spoken by the provider
)

// Money returns the value in paise of qty base units at pricePaise per
// display unit of u, rounded to the nearest paisa.
func Money(qty, pricePaise int64, u Unit) int64 {
	f := u.BaseFactor()
	return (qty*pricePaise + f/2) / f
}

// ReplyLanguage is the owner's setting for the language of replies.
type ReplyLanguage string

const (
	ReplySameAsSpoken ReplyLanguage = "same_as_spoken"
	ReplyHindi        ReplyLanguage = "hi"
	ReplyEnglish      ReplyLanguage = "en"
)

// ParseReplyLanguage converts a stored or received string into a ReplyLanguage.
func ParseReplyLanguage(s string) (ReplyLanguage, error) {
	return parseOneOf(s, []ReplyLanguage{ReplySameAsSpoken, ReplyHindi, ReplyEnglish}, "reply language")
}

// Lang is the language one reply is written in. Hindi replies are shown in
// Roman script and spoken from Devanagari.
type Lang string

const (
	LangHindi   Lang = "hi"
	LangEnglish Lang = "en"
)

// ParseLang converts a stored string into a Lang.
func ParseLang(s string) (Lang, error) {
	return parseOneOf(s, []Lang{LangHindi, LangEnglish}, "language")
}

func parseOneOf[T ~string](s string, valid []T, what string) (T, error) {
	for _, v := range valid {
		if string(v) == s {
			return v, nil
		}
	}
	var zero T
	return zero, fmt.Errorf("unknown %s %q", what, s)
}
