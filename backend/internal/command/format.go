package command

import (
	"fmt"
	"strconv"
	"strings"

	"hackos/internal/model"
	"hackos/internal/store"
)

// form is one way of writing a reply. English replies use formEnglish for
// both screen and speech; Hindi replies show formHindiRoman and speak
// formHindiSpeech, because Sarvam pronounces Devanagari more reliably.
type form int

const (
	formEnglish form = iota
	formHindiRoman
	formHindiSpeech
)

// paisePerRupee converts stored prices to rupees.
const paisePerRupee = 100

// writer produces replies in one language.
type writer struct {
	lang model.Lang
}

// reply builds a Reply whose text comes from fn, called once per form.
func (w writer) reply(kind ReplyKind, fn func(form) string) Reply {
	r := Reply{Kind: kind, Lang: w.lang}
	if w.lang == model.LangEnglish {
		r.Display = fn(formEnglish)
		r.Speech = r.Display
	} else {
		r.Display = fn(formHindiRoman)
		r.Speech = fn(formHindiSpeech)
	}
	return r
}

// displayForm is the form used for item lines on screen.
func (w writer) displayForm() form {
	if w.lang == model.LangEnglish {
		return formEnglish
	}
	return formHindiRoman
}

// pick returns the text for form f.
func pick(f form, english, hindiRoman, hindiSpeech string) string {
	switch f {
	case formEnglish:
		return english
	case formHindiRoman:
		return hindiRoman
	default:
		return hindiSpeech
	}
}

// name is the product's name for form f. Speech uses the Devanagari name.
func name(p store.Product, f form) string {
	if f == formHindiSpeech && p.NameHi != "" {
		return p.NameHi
	}
	return p.Name
}

// amount formats base units in the product's display unit: "1.5 kg", "43 packet".
func amount(base int64, u model.Unit, f form) string {
	return number(base, u) + " " + unitWord(u, base != u.BaseFactor(), f)
}

// number formats base units as a plain number in the display unit.
func number(base int64, u model.Unit) string {
	factor := u.BaseFactor()
	if base%factor == 0 {
		return strconv.FormatInt(base/factor, 10)
	}
	return strconv.FormatFloat(float64(base)/float64(factor), 'f', -1, 64)
}

func unitWord(u model.Unit, plural bool, f form) string {
	switch f {
	case formEnglish:
		switch u {
		case model.UnitKg:
			return "kg"
		case model.UnitG:
			return "g"
		case model.UnitL:
			return "L"
		case model.UnitML:
			return "ml"
		case model.UnitPacket:
			if plural {
				return "packets"
			}
			return "packet"
		default:
			if plural {
				return "pieces"
			}
			return "piece"
		}
	case formHindiRoman:
		switch u {
		case model.UnitKg:
			return "kg"
		case model.UnitG:
			return "gram"
		case model.UnitL:
			return "litre"
		case model.UnitML:
			return "ml"
		case model.UnitPacket:
			return "packet"
		default:
			return "piece"
		}
	default:
		switch u {
		case model.UnitKg:
			return "किलो"
		case model.UnitG:
			return "ग्राम"
		case model.UnitL:
			return "लीटर"
		case model.UnitML:
			return "एमएल"
		case model.UnitPacket:
			return "पैकेट"
		default:
			return "पीस"
		}
	}
}

// price formats paise: "₹45", "₹45.50", or "45 रुपये 50 पैसे" for speech.
func price(paise int64, f form) string {
	rupees, rest := paise/paisePerRupee, paise%paisePerRupee
	if f == formHindiSpeech {
		s := fmt.Sprintf("%d रुपये", rupees)
		if rest > 0 {
			s += fmt.Sprintf(" %d पैसे", rest)
		}
		return s
	}
	if rest == 0 {
		return fmt.Sprintf("₹%d", rupees)
	}
	return fmt.Sprintf("₹%d.%02d", rupees, rest)
}

// orList joins names as "a, b or c" in form f.
func orList(names []string, f form) string {
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	last := pick(f, " or ", " ya ", " या ")
	return strings.Join(names[:len(names)-1], ", ") + last + names[len(names)-1]
}
