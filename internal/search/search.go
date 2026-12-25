// Package search decides which apps a query matches, and in what order.
package search

import (
	"slices"
	"strings"
	"unicode/utf8"

	"apptray/internal/desktop"
)

// How a match is scored. The numbers only matter relative to each other:
// they exist to push the name you meant to the top of the list.
const (
	bonusWordStart   = 10 // "fox" hitting the F of "Firefox" or the W of "GNU Wget"
	bonusConsecutive = 5  // the letter follows the previous match directly
	penaltyGap       = 1  // charged per character skipped to find this letter
)

// Score reports whether query's characters appear in s in order — a fuzzy
// match, so "lof" finds "LibreOffice Writer" — and how good the match is.
// Higher is better. An empty query matches everything with a score of 0.
//
// The search is greedy: each letter takes the first position it can. That is
// not always the highest-scoring arrangement (a full fuzzy finder solves this
// with dynamic programming), but it is one pass, easy to reason about, and
// right for the handful of apps a menu holds.
func Score(s, query string) (int, bool) {
	return scoreLower(strings.ToLower(s), strings.ToLower(strings.TrimSpace(query)))
}

// scoreLower does the actual scoring on already-lowercased strings, to avoid
// re-lowercasing when the caller already has the lowercased form (e.g. from
// a precomputed field). It allocates nothing: it runs on every program on
// $PATH, at every keystroke after ">".
func scoreLower(hay, q string) (int, bool) {
	if len(q) == 0 {
		return 0, true
	}
	score := 0
	at, atRune := 0, 0  // where in hay the next letter may start looking: bytes, runes
	prev := -2          // the rune index the previous letter matched; -2 so it is never "adjacent"
	before := rune(' ') // the rune before hay[at], for word starts: none counts as a boundary
	for _, want := range q {
		pos := -1
		for at < len(hay) {
			r, size := rune(hay[at]), 1
			if r >= utf8.RuneSelf {
				r, size = utf8.DecodeRuneInString(hay[at:])
			}
			if r == want {
				pos = atRune
				switch {
				case pos == prev+1:
					score += bonusConsecutive
				case pos == 0 || isBoundary(before):
					score += bonusWordStart
				}
				at, before = at+size, r
				atRune++
				break
			}
			at, before = at+size, r
			atRune++
			score -= penaltyGap // a letter skipped to find this one
		}
		if pos < 0 {
			return 0, false // a letter the name does not have: not a match
		}
		prev = pos
	}
	return score, true
}

// Match is Score without the score, for the places that only need yes or no.
func Match(s, query string) bool {
	_, ok := Score(s, query)
	return ok
}

// isBoundary reports whether r ends a word, so the character after it counts
// as the start of the next one.
func isBoundary(r rune) bool {
	switch r {
	case ' ', '-', '_', '.', '/', ':':
		return true
	}
	return false
}

// Filter returns the entries matching query, best match first.
// An empty query returns everything, untouched and in its original order.
//
// Matches come in two tiers, and every name match outranks every other kind:
//
//  1. the query fuzzily matches the app's Name, ranked by Score
//  2. otherwise, the query appears in what the app is or does (see
//     describedBy), so "patch" finds qpwgraph by its "Patchbay" keyword
//
// Without the tiers, typing "fire" could put an app whose keywords mention
// fire above Firefox itself.
func Filter(entries []desktop.Entry, query string) []desktop.Entry {
	return FilterBoosted(entries, query, nil)
}

// FilterBoosted is Filter with a bonus added to each match's score, within
// its tier: how apptray ranks the apps you use above the ones you don't.
// Keep the bonus small next to Score's numbers, so it settles near-ties
// ("c": the Code you open daily over Chromium) without overturning a much
// better match. A nil boost is Filter.
func FilterBoosted(entries []desktop.Entry, query string, boost func(desktop.Entry) int) []desktop.Entry {
	if strings.TrimSpace(query) == "" {
		return entries
	}

	type hit struct {
		entry int // index into entries: an Entry is too big to copy around
		tier  int // 0: the name matched. 1: a description did.
		score int
	}

	queryLower := strings.ToLower(strings.TrimSpace(query))
	var hits []hit
	for i := range entries {
		e := &entries[i]
		bonus := 0
		if boost != nil {
			bonus = boost(*e)
		}
		if score, ok := scoreLower(nameLower(e), queryLower); ok {
			hits = append(hits, hit{i, 0, score + bonus})
		} else if describesLower(e, queryLower) != "" {
			hits = append(hits, hit{i, 1, bonus})
		}
	}

	// Stable, so equal scores keep the alphabetical order desktop.Scan gave
	// us. An unstable sort would let the list reshuffle between keystrokes.
	slices.SortStableFunc(hits, func(a, b hit) int {
		if a.tier != b.tier {
			return a.tier - b.tier
		}
		return b.score - a.score
	})

	out := make([]desktop.Entry, len(hits))
	for i, h := range hits {
		out[i] = entries[h.entry]
	}
	return out
}

// nameLower is e's lower-cased name: precomputed by desktop.ParseFile, and
// worked out here for an Entry built by hand.
func nameLower(e *desktop.Entry) string {
	if e.NameLower == "" && e.Name != "" {
		return strings.ToLower(e.Name)
	}
	return e.NameLower
}

// MatchEntry reports whether query finds e, by name or by description: the
// same rule as Filter, for the places that only need yes or no.
func MatchEntry(e desktop.Entry, query string) bool {
	return Match(e.Name, query) || describedBy(e, query)
}

// describedBy reports whether query appears in one of the fields that say
// what an app is rather than what it is called. See Describes.
func describedBy(e desktop.Entry, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	return q == "" || describesLower(&e, q) != ""
}

// Describes returns the field of e that query appears in, among the ones
// that say what an app is rather than what it is called: GenericName
// ("PipeWire Graph"), Keywords ("Patchbay"), Categories ("Audio") and the
// program it runs ("code" for "Visual Studio Code"). These are the fields
// rofi's drun mode searches by default. It returns "" when none matches.
//
// The launcher shows the result next to an app found this way, so you can
// see why "patch" brought up qpwgraph.
//
// It is a plain substring test, not fuzzy. Keyword lists are long, and
// letters-in-order across all of them would match almost any query.
func Describes(e desktop.Entry, query string) string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return ""
	}
	return describesLower(&e, q)
}

// describesLower is Describes for a query already trimmed and lower-cased.
// It runs on every app at every keystroke, so it allocates nothing.
func describesLower(e *desktop.Entry, q string) string {
	if containsFold(e.GenericName, q) {
		return e.GenericName
	}
	if p := e.ProgramName(); containsFold(p, q) {
		return p
	}
	for _, f := range e.Keywords {
		if containsFold(f, q) {
			return f
		}
	}
	for _, f := range e.Categories {
		if containsFold(f, q) {
			return f
		}
	}
	return ""
}

// containsFold reports whether lower-case q appears in s, ignoring case,
// without lower-casing s into a new string when s is ASCII.
func containsFold(s, q string) bool {
	if q == "" || len(s) < len(q) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return strings.Contains(strings.ToLower(s), q)
		}
	}
	for i := 0; i+len(q) <= len(s); i++ {
		j := 0
		for j < len(q) && lowerASCII(s[i+j]) == q[j] {
			j++
		}
		if j == len(q) {
			return true
		}
	}
	return false
}

func lowerASCII(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// FuzzySearch is FilterBoosted with FuzzyScore in place of Score: each name
// is scored by the best placement of the query's letters, not the first.
// The tiers, the boost and the stable order are FilterBoosted's.
func FuzzySearch(query string, entries []desktop.Entry, boost func(desktop.Entry) int) []desktop.Entry {
	if strings.TrimSpace(query) == "" {
		return entries
	}

	type hit struct {
		entry int // index into entries
		tier  int // 0: name matched, 1: description matched
		score int
	}

	queryLower := strings.ToLower(strings.TrimSpace(query))
	var hits []hit
	var m matcher // reused for every name: no allocation per entry
	for i := range entries {
		e := &entries[i]
		bonus := 0
		if boost != nil {
			bonus = boost(*e)
		}
		if score, ok := m.score(nameLower(e), queryLower, false); ok {
			hits = append(hits, hit{i, 0, score + bonus})
		} else if describesLower(e, queryLower) != "" {
			hits = append(hits, hit{i, 1, bonus})
		}
	}

	// Stable: equal scores keep desktop.Scan's alphabetical order.
	slices.SortStableFunc(hits, func(a, b hit) int {
		if a.tier != b.tier {
			return a.tier - b.tier
		}
		return b.score - a.score
	})

	out := make([]desktop.Entry, len(hits))
	for i, h := range hits {
		out[i] = entries[h.entry]
	}
	return out
}
