// Package search_ranking provides result ranking functionality for workflow-orchestrator's search.
package search

import (
	"slices"
	"strings"

	"workflow-orchestrator/internal/desktop"
)

// RankResults sorts search results by:
// 1. Match quality: exact match > prefix match > fuzzy match
// 2. Frecency (higher first)
// 3. Alphabetical (for ties)
//
// matches should be the output of FilterBoosted() or similar filtering.
// frecencies maps app IDs to their frecency scores (higher = more used).
func RankResults(query string, matches []desktop.Entry, frecencies map[string]float64) []desktop.Entry {
	if len(matches) == 0 {
		return matches
	}

	type rankedEntry struct {
		entry     desktop.Entry
		matchType int     // 0 = exact, 1 = prefix, 2 = fuzzy
		frecency  float64
	}

	ranked := make([]rankedEntry, 0, len(matches))
	queryLower := stringLower(query)

	for _, e := range matches {
		entryLower := stringLower(e.Name)
		queryR := []rune(queryLower)
		entryR := []rune(entryLower)

		var matchType int

		// Exact match: query equals entry name (case-insensitive)
		if len(queryR) == len(entryR) {
			exact := true
			for i := range queryR {
				if queryR[i] != entryR[i] {
					exact = false
					break
				}
			}
			if exact {
				matchType = 0
			} else {
				// Check for prefix match
				if len(queryR) <= len(entryR) {
					prefix := true
					for i := range queryR {
						if queryR[i] != entryR[i] {
							prefix = false
							break
						}
					}
					if prefix {
						matchType = 1
					} else {
						matchType = 2
					}
				} else {
					matchType = 2
				}
			}
		} else if len(queryR) <= len(entryR) {
			// Prefix match: query is prefix of entry
			prefix := true
			for i := range queryR {
				if queryR[i] != entryR[i] {
					prefix = false
					break
				}
			}
			if prefix {
				matchType = 1
			} else {
				matchType = 2
			}
		} else {
			matchType = 2
		}

		frecency, hasFrecency := frecencies[e.ID]
		if !hasFrecency {
			frecency = 0
		}

		ranked = append(ranked, rankedEntry{
			entry:    e,
			matchType: matchType,
			frecency: frecency,
		})
	}

	// Sort by: match type (lower is better), frecency (higher is better), name (alphabetical)
	slices.SortStableFunc(ranked, func(a, b rankedEntry) int {
		if a.matchType != b.matchType {
			return a.matchType - b.matchType
		}
		if a.frecency != b.frecency {
			if a.frecency > b.frecency {
				return -1
			}
			return 1
		}
		return strings.Compare(a.entry.Name, b.entry.Name)
	})

	out := make([]desktop.Entry, len(ranked))
	for i, re := range ranked {
		out[i] = re.entry
	}
	return out
}

// stringLower is a helper to lowercase a string efficiently.
func stringLower(s string) string {
	// Use the same approach as the existing search package
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			result[i] = c + ('a' - 'A')
		} else {
			result[i] = c
		}
	}
	return string(result)
}
