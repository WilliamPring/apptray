// Package search decides which apps a query matches, and in what order.
package search

import (
	"path/filepath"
	"slices"
	"strings"

	"workflow-orchestrator/internal/desktop"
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
// a precomputed field). This is an optimization for the launcher, which
// lowercases entry names once at scan time.
func scoreLower(hay, q string) (int, bool) {
	if len(q) == 0 {
		return 0, true
	}
	hayR := []rune(hay)
	qR := []rune(q)

	score := 0
	at := 0    // where in hay the next letter may start looking
	prev := -2 // where the previous letter matched; -2 so it is never "adjacent"

	for _, want := range qR {
		pos := -1
		for i := at; i < len(hayR); i++ {
			if hayR[i] == want {
				pos = i
				break
			}
		}
		if pos < 0 {
			return 0, false // a letter the name does not have: not a match
		}

		switch {
		case pos == prev+1:
			score += bonusConsecutive
		case pos == 0 || isBoundary(hayR[pos-1]):
			score += bonusWordStart
		}
		score -= (pos - at) * penaltyGap

		prev, at = pos, pos+1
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
// its tier: how workflow-orchestrator ranks the apps you use above the ones you don't.
// Keep the bonus small next to Score's numbers, so it settles near-ties
// ("c": the Code you open daily over Chromium) without overturning a much
// better match. A nil boost is Filter.
func FilterBoosted(entries []desktop.Entry, query string, boost func(desktop.Entry) int) []desktop.Entry {
	if strings.TrimSpace(query) == "" {
		return entries
	}

	type hit struct {
		entry desktop.Entry
		tier  int // 0: the name matched. 1: a description did.
		score int
	}

	queryLower := strings.ToLower(strings.TrimSpace(query))
	var hits []hit
	for _, e := range entries {
		bonus := 0
		if boost != nil {
			bonus = boost(e)
		}
		if score, ok := scoreLower(e.NameLower, queryLower); ok {
			hits = append(hits, hit{e, 0, score + bonus})
		} else if describedBy(e, query) {
			hits = append(hits, hit{e, 1, bonus})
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
		out[i] = h.entry
	}
	return out
}

// MatchEntry reports whether query finds e, by name or by description: the
// same rule as Filter, for the places that only need yes or no.
func MatchEntry(e desktop.Entry, query string) bool {
	return Match(e.Name, query) || describedBy(e, query)
}

// describedBy reports whether query appears in one of the fields that say
// what an app is rather than what it is called. See Describes.
func describedBy(e desktop.Entry, query string) bool {
	if strings.TrimSpace(query) == "" {
		return true
	}
	return Describes(e, query) != ""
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
	fields := []string{e.GenericName, program(e.Exec)}
	fields = append(fields, e.Keywords...)
	fields = append(fields, e.Categories...)
	for _, f := range fields {
		if f != "" && strings.Contains(strings.ToLower(f), q) {
			return f
		}
	}
	return ""
}

// program is the name of the executable an Exec= line runs, without its
// directory: "/usr/bin/code --new-window %F" gives "code".
func program(execLine string) string {
	argv, err := desktop.Command(execLine)
	if err != nil {
		return ""
	}
	return filepath.Base(argv[0])
}

// FuzzySearch performs fuzzy search on the entries using FuzzyScore.
// Matches in two tiers like the original search:
//   - Tier 0: fuzzy match on the app's Name
//   - Tier 1: substring match on descriptions (generic name, keywords, categories, program name)
// Returns entries sorted by tier then score, with alphabetical tiebreak.
func FuzzySearch(query string, entries []desktop.Entry) []desktop.Entry {
	if strings.TrimSpace(query) == "" {
		return entries
	}

	type hit struct {
		entry desktop.Entry
		tier  int // 0: name matched, 1: description matched
		score int
	}

	queryLower := strings.ToLower(strings.TrimSpace(query))
	var hits []hit

	for _, e := range entries {
		// Tier 0: fuzzy match on name
		if score, _ := FuzzyScore(queryLower, e.NameLower); score > 0 {
			hits = append(hits, hit{e, 0, score})
		} else if describedBy(e, query) {
			// Tier 1: description match (same as original search)
			hits = append(hits, hit{e, 1, 0})
		}
	}

	// Sort by tier (lower is better), then score (higher is better), then name
	slices.SortStableFunc(hits, func(a, b hit) int {
		if a.tier != b.tier {
			return a.tier - b.tier
		}
		if a.score != b.score {
			return b.score - a.score
		}
		return strings.Compare(a.entry.NameLower, b.entry.NameLower)
	})

	out := make([]desktop.Entry, len(hits))
	for i, h := range hits {
		out[i] = h.entry
	}
	return out
}
