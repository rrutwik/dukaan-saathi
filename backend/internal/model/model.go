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
	MoveEdit     MovementKind = "edit"
	MoveUndo     MovementKind = "undo"
)

// ParseMovementKind converts a stored string into a MovementKind.
func ParseMovementKind(s string) (MovementKind, error) {
	return parseOneOf(s, []MovementKind{MoveSale, MoveReceived, MoveEdit, MoveUndo}, "movement kind")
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
