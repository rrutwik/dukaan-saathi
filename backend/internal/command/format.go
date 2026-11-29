package command

import (
	"fmt"
	"math"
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

const (
	// paisePerRupee converts stored prices to rupees.
	paisePerRupee = 100
	// Indian digit grouping (1,23,456): the last group has 3 digits, the
	// rest have 2.
	lastGroupDigits  = 3
	otherGroupDigits = 2
	// rateDecimals is how many decimals a per-day rate shows.
	rateDecimals = 1
)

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

// addSpeech appends a sentence that is spoken but not shown, because the
// screen already shows the same fact another way (e.g. a number check).
func (w writer) addSpeech(r *Reply, fn func(form) string) {
	f := formHindiSpeech
	if w.lang == model.LangEnglish {
		f = formEnglish
	}
	r.Speech += " " + fn(f)
}

// displayForm is the form used for item lines and notes on screen.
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

// amount formats base units in the product's display unit: "1.5 kg", "43 packets".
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

// rate formats a per-day rate in base units: "about 9 packets a day".
func rate(perDay float64, u model.Unit, f form) string {
	display := perDay / float64(u.BaseFactor())
	scale := math.Pow(10, rateDecimals)
	n := strconv.FormatFloat(math.Round(display*scale)/scale, 'f', -1, 64)
	w := unitWord(u, display != 1, f)
	return pick(f,
		fmt.Sprintf("about %s %s a day", n, w),
		fmt.Sprintf("roz lagbhag %s %s", n, w),
		fmt.Sprintf("रोज़ लगभग %s %s", n, w))
}

// daysLeft formats how long stock lasts: "less than a day", "about 3 days".
func daysLeft(days float64, f form) string {
	if days < 1 {
		return pick(f, "less than a day", "1 din se kam", "एक दिन से कम")
	}
	n := int(math.Round(days))
	if n == 1 {
		return pick(f, "about 1 day", "lagbhag 1 din", "लगभग एक दिन")
	}
	return pick(f, fmt.Sprintf("about %d days", n), fmt.Sprintf("lagbhag %d din", n), fmt.Sprintf("लगभग %d दिन", n))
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

// price formats paise: "₹45", "₹1,240.50", or "45 रुपये 50 पैसे" for speech.
func price(paise int64, f form) string {
	if paise < 0 {
		return "−" + price(-paise, f)
	}
	rupees, rest := paise/paisePerRupee, paise%paisePerRupee
	if f == formHindiSpeech {
		s := fmt.Sprintf("%d रुपये", rupees)
		if rest > 0 {
			s += fmt.Sprintf(" %d पैसे", rest)
		}
		return s
	}
	if rest == 0 {
		return "₹" + groupIndian(rupees)
	}
	return fmt.Sprintf("₹%s.%02d", groupIndian(rupees), rest)
}

// groupIndian writes n with Indian digit groups: 1,23,456.
func groupIndian(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= lastGroupDigits {
		return s
	}
	head, tail := s[:len(s)-lastGroupDigits], s[len(s)-lastGroupDigits:]
	var parts []string
	for len(head) > otherGroupDigits {
		parts = append([]string{head[len(head)-otherGroupDigits:]}, parts...)
		head = head[:len(head)-otherGroupDigits]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, ",") + "," + tail
}

var monthsEnglish = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
var monthsHindi = [...]string{"जनवरी", "फ़रवरी", "मार्च", "अप्रैल", "मई", "जून", "जुलाई", "अगस्त", "सितंबर", "अक्टूबर", "नवंबर", "दिसंबर"}

// dateText formats a date as "24 Dec", or "24 दिसंबर" for speech.
func dateText(d model.Date, f form) string {
	t := d.Time()
	if f == formHindiSpeech {
		return fmt.Sprintf("%d %s", t.Day(), monthsHindi[t.Month()-1])
	}
	return fmt.Sprintf("%d %s", t.Day(), monthsEnglish[t.Month()-1])
}

// priceLabel is "MRP" for packed goods and "rate" for loose goods, which
// have no printed MRP.
func priceLabel(u model.Unit, f form) string {
	if u.Loose() {
		return pick(f, "rate", "rate", "रेट")
	}
	return pick(f, "MRP", "MRP", "एमआरपी")
}

// orList joins names as "a, b or c" in form f.
func orList(names []string, f form) string {
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	last := pick(f, " or ", " ya ", " या ")
	return strings.Join(names[:len(names)-1], ", ") + last + names[len(names)-1]
}

// rupeesToPaise converts a spoken rupee amount; 0 stays 0.
func rupeesToPaise(r float64) int64 { return int64(math.Round(r * paisePerRupee)) }
