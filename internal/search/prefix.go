package search

import (
	"slices"
	"strings"

	"apptray/internal/desktop"
)

// PrefixSearch is FilterBoosted for searchmode = prefix: among the names
// that match, an exact name comes first, then names that start with what
// you typed, then the rest, each by score (boost included). Apps found only
// by what they do (see Describes) come after every name match, as in
// FilterBoosted: "fox" must never put an app whose keyword is "fox" above
// Firefox.
func PrefixSearch(query string, entries []desktop.Entry, boost func(desktop.Entry) int) []desktop.Entry {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return entries
	}

	const (
		exact = iota
		prefix
		inName
		described
	)
	type hit struct {
		entry int // index into entries
		tier  int
		score int
	}
	var hits []hit
	for i := range entries {
		e := &entries[i]
		bonus := 0
		if boost != nil {
			bonus = boost(*e)
		}
		name := nameLower(e)
		if score, ok := scoreLower(name, q); ok {
			tier := inName
			switch {
			case name == q:
				tier = exact
			case strings.HasPrefix(name, q):
				tier = prefix
			}
			hits = append(hits, hit{i, tier, score + bonus})
		} else if describesLower(e, q) != "" {
			hits = append(hits, hit{i, described, bonus})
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
