// Package match finds products from loosely spelled names, as they come
// out of speech recognition or the LLM ("sarf" finds Surf Excel).
package match

import (
	"slices"
	"strings"
	"unicode"
)

// Entry is one product and every name it is known by.
type Entry struct {
	ID      int64
	Name    string
	NameHi  string
	Aliases []string
}

// score ranks how well a query matched; lower is better.
type score int

const (
	// scoreExact: the whole query equals a name or alias (after loosening).
	scoreExact score = 0
	// scoreToken: one side's words are all contained in the other's.
	scoreToken score = 1
	// scoreFuzzyBase is added to the edit distance for near misses.
	scoreFuzzyBase score = 2
	// scoreNone means no match.
	scoreNone score = 1 << 30
)

const (
	// shortQueryRunes and below get no typo allowance: too many false hits.
	shortQueryRunes = 3
	// mediumQueryRunes and below allow one typo.
	mediumQueryRunes = 5
	// longQueryRunes and below allow two typos; longer allow three.
	longQueryRunes = 9
)

// Find returns the products that best match query. One id means a match,
// more than one means the query is ambiguous, none means not found.
func Find(entries []Entry, query string) []int64 {
	q := prepare(query)
	if q.joined == "" {
		return nil
	}
	best := scoreNone
	var ids []int64
	for _, e := range entries {
		s := entryScore(e, q)
		switch {
		case s < best:
			best = s
			ids = []int64{e.ID}
		case s == best && s != scoreNone:
			ids = append(ids, e.ID)
		}
	}
	return ids
}

// Clean is how a nickname is stored: lowercase words with single spaces.
func Clean(s string) string { return strings.Join(strings.Fields(normalise(s)), " ") }

// Search returns ids of entries matching query for the Inventory screen,
// best matches first. An empty query returns every entry in order.
func Search(entries []Entry, query string) []int64 {
	q := prepare(query)
	if q.joined == "" {
		ids := make([]int64, len(entries))
		for i, e := range entries {
			ids[i] = e.ID
		}
		return ids
	}
	type hit struct {
		id    int64
		score score
		order int
	}
	var hits []hit
	for i, e := range entries {
		s := entryScore(e, q)
		if s == scoreNone && containsQuery(e, q) {
			s = scoreToken
		}
		if s != scoreNone {
			hits = append(hits, hit{e.ID, s, i})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		if a.score != b.score {
			return int(a.score - b.score)
		}
		return a.order - b.order
	})
	ids := make([]int64, len(hits))
	for i, h := range hits {
		ids[i] = h.id
	}
	return ids
}

// prepared is a name split into loosened words, plus the words joined.
type prepared struct {
	words  []string
	joined string
}

func prepare(s string) prepared {
	var words []string
	for w := range strings.FieldsSeq(normalise(s)) {
		if lw := loosen(w); lw != "" {
			words = append(words, lw)
		}
	}
	return prepared{words: words, joined: strings.Join(words, "")}
}

func entryScore(e Entry, q prepared) score {
	best := scoreNone
	for _, name := range keys(e) {
		if s := keyScore(prepare(name), q); s < best {
			best = s
		}
	}
	return best
}

func keyScore(k, q prepared) score {
	if k.joined == "" {
		return scoreNone
	}
	if k.joined == q.joined {
		return scoreExact
	}
	if subset(q.words, k.words) || subset(k.words, q.words) {
		return scoreToken
	}
	allowed := typoAllowance(len([]rune(q.joined)))
	if allowed == 0 {
		return scoreNone
	}
	best := scoreNone
	if d := distance(q.joined, k.joined); d <= allowed {
		best = scoreFuzzyBase + score(d)
	}
	// A one-word query may be a misspelling of one word of a longer name.
	if len(q.words) == 1 {
		for _, w := range k.words {
			if d := distance(q.joined, w); d <= allowed && scoreFuzzyBase+score(d) < best {
				best = scoreFuzzyBase + score(d)
			}
		}
	}
	return best
}

func containsQuery(e Entry, q prepared) bool {
	for _, name := range keys(e) {
		if strings.Contains(prepare(name).joined, q.joined) {
			return true
		}
	}
	return false
}

func keys(e Entry) []string {
	out := append([]string{e.Name}, e.Aliases...)
	if e.NameHi != "" {
		out = append(out, e.NameHi)
	}
	return out
}

func typoAllowance(runes int) int {
	switch {
	case runes <= shortQueryRunes:
		return 0
	case runes <= mediumQueryRunes:
		return 1
	case runes <= longQueryRunes:
		return 2
	default:
		return 3
	}
}

// subset reports whether every word of a is in b.
func subset(a, b []string) bool {
	if len(a) == 0 {
		return false
	}
	for _, w := range a {
		if !slices.Contains(b, w) {
			return false
		}
	}
	return true
}

// normalise lowercases s and turns everything but letters and digits into
// spaces. "Parle-G" becomes "parle g". Devanagari letters and vowel signs are kept.
func normalise(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	return b.String()
}

// looseSpellings maps common Roman-Hindi spelling variants to one form,
// so "cheeni" and "chini", or "zeera" and "jeera", compare equal.
var looseSpellings = strings.NewReplacer(
	"ee", "i",
	"oo", "u",
	"aa", "a",
	"sh", "s",
	"ph", "f",
	"w", "v",
	"z", "j",
	"q", "k",
)

// loosen applies looseSpellings and collapses doubled letters.
func loosen(word string) string {
	w := looseSpellings.Replace(word)
	var b strings.Builder
	var prev rune
	for i, r := range w {
		if i > 0 && r == prev {
			continue
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

// distance is the Levenshtein edit distance between a and b, in runes.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}
