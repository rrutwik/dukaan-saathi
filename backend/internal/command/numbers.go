package command

import (
	"math"
	"strconv"
)

// lookAlikes pairs numbers that are easily misheard for each other, in
// Hindi (pandrah 15 / pachaas 50) and in English (fifteen / fifty). A
// change with one of them shows the digits large and says "not 50".
var lookAlikes = map[int]int{
	13: 30, 14: 40, 15: 50, 16: 60, 17: 70, 18: 80, 19: 90,
	30: 13, 40: 14, 50: 15, 60: 16, 70: 17, 80: 18, 90: 19,
}

// lookAlike returns the sound-alike of a spoken quantity, if it has one.
func lookAlike(q float64) (int, bool) {
	if q != math.Trunc(q) {
		return 0, false
	}
	other, ok := lookAlikes[int(q)]
	return other, ok
}

// numberWords are the look-alike numbers as words, so the spoken check
// says "pandrah" rather than leaving digits to the voice.
var numberWords = map[int][3]string{ // English, Hindi Roman, Hindi Devanagari
	13: {"thirteen", "terah", "तेरह"},
	14: {"fourteen", "chaudah", "चौदह"},
	15: {"fifteen", "pandrah", "पंद्रह"},
	16: {"sixteen", "solah", "सोलह"},
	17: {"seventeen", "satrah", "सत्रह"},
	18: {"eighteen", "atharah", "अठारह"},
	19: {"nineteen", "unnis", "उन्नीस"},
	30: {"thirty", "tees", "तीस"},
	40: {"forty", "chalis", "चालीस"},
	50: {"fifty", "pachaas", "पचास"},
	60: {"sixty", "saath", "साठ"},
	70: {"seventy", "sattar", "सत्तर"},
	80: {"eighty", "assi", "अस्सी"},
	90: {"ninety", "nabbe", "नब्बे"},
}

// numberWord writes n as a word in form f, or in digits when it has none.
func numberWord(n int, f form) string {
	w, ok := numberWords[n]
	if !ok {
		return strconv.Itoa(n)
	}
	return pick(f, w[0], w[1], w[2])
}
