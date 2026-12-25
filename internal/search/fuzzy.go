package search

import (
	"strings"
	"unicode/utf8"
)

// FuzzyScore scores query against target, case-insensitively, by the best
// way of placing query's letters in order in target: a word-start bonus for
// a letter that begins a word, a bonus for a letter that follows the previous
// one directly, and a penalty for every letter skipped. It returns the score
// and the rune positions in target the letters were placed at, or 0 and nil
// when target does not hold query's letters in order.
//
// It uses the same points as Score, but where Score places each letter at
// the first spot it can, FuzzyScore finds the best placement: "code" in "VS
// Code Insiders" lands on the word "Code", not on letters scattered before
// it. That costs a pass over target per letter of query (dynamic
// programming), so FuzzySearch only does it for names that match at all.
//
// A match can score 0 or less (letters far apart, none at a word start): it
// is still a match, only a poor one.
func FuzzyScore(query, target string) (int, []int) {
	var m matcher
	score, ok := m.score(strings.ToLower(target), strings.ToLower(strings.TrimSpace(query)), true)
	if !ok {
		return 0, nil
	}
	return score, m.positions
}

// FuzzyMatch reports whether target holds query's letters in order.
func FuzzyMatch(query, target string) bool {
	_, ok := Score(target, query)
	return ok
}

// matcher holds FuzzyScore's working memory, so a caller scoring many names
// in a row (FuzzySearch, on every keystroke) allocates it once, not per name.
type matcher struct {
	hay, q    []rune
	cur, prev []int // the best score with the current/previous letter placed at each position
	from      []int // positions: where each placement came from, row by row
	positions []int
}

// minScore stands for "cannot be placed here". Far below any real score,
// and far enough from the int limits that adding to it cannot overflow.
const minScore = -1 << 40

// score is FuzzyScore on already lower-cased strings. With positions, it
// also records where each letter went, in m.positions.
func (m *matcher) score(hay, q string, positions bool) (int, bool) {
	if q == "" {
		m.positions = m.positions[:0]
		return 0, true
	}
	// Most names do not match: rule them out in one cheap pass first.
	if !subsequence(hay, q) {
		return 0, false
	}
	m.hay, m.q = appendRunes(m.hay[:0], hay), appendRunes(m.q[:0], q)
	n, k := len(m.hay), len(m.q)
	m.cur, m.prev = grow(m.cur, n), grow(m.prev, n)
	if positions {
		m.from = grow(m.from, n*k)
	}

	// Row i: the best score for q[:i+1] with q[i] placed at j.
	//
	//	placed right after the previous letter: prev[j-1] + bonusConsecutive
	//	placed after a gap:  max over p < j-1 of prev[p] - (j-p-1) + wordStart(j)
	//
	// The second is a running maximum of prev[p]+p, so each row is one pass.
	for j := range n {
		m.cur[j] = minScore
		if m.hay[j] == m.q[0] {
			m.cur[j] = m.wordStart(j) - j*penaltyGap // letters skipped before the first count too
		}
	}
	for i := 1; i < k; i++ {
		m.cur, m.prev = m.prev, m.cur
		best, bestAt := minScore, -1 // max of prev[p]+p for p < j-1
		for j := range n {
			if j >= 2 && m.prev[j-2] != minScore && m.prev[j-2]+(j-2) > best {
				best, bestAt = m.prev[j-2]+(j-2), j-2
			}
			m.cur[j] = minScore
			if m.hay[j] != m.q[i] {
				continue
			}
			from := -1
			if j >= 1 && m.prev[j-1] != minScore {
				m.cur[j], from = m.prev[j-1]+bonusConsecutive, j-1
			}
			if bestAt >= 0 {
				if s := best - (j-1)*penaltyGap + m.wordStart(j); s > m.cur[j] {
					m.cur[j], from = s, bestAt
				}
			}
			if positions {
				m.from[i*n+j] = from
			}
		}
	}

	score, at := minScore, -1
	for j, s := range m.cur[:n] {
		if s > score {
			score, at = s, j
		}
	}
	if at < 0 {
		return 0, false // unreachable after subsequence, but cheap to be sure
	}
	if positions {
		m.positions = grow(m.positions, k)
		for i := k - 1; i >= 0; i-- {
			m.positions[i] = at
			if i > 0 {
				at = m.from[i*n+at]
			}
		}
	}
	return score, true
}

// wordStart is bonusWordStart when hay[j] begins a word, else 0.
func (m *matcher) wordStart(j int) int {
	if j == 0 || isBoundary(m.hay[j-1]) {
		return bonusWordStart
	}
	return 0
}

// subsequence reports whether q's runes appear in hay in order, without
// allocating: the test every match must pass, and most names fail early.
func subsequence(hay, q string) bool {
	at := 0
	for _, want := range q {
		if want < utf8.RuneSelf {
			i := strings.IndexByte(hay[at:], byte(want))
			if i < 0 {
				return false
			}
			at += i + 1
			continue
		}
		i := strings.IndexRune(hay[at:], want)
		if i < 0 {
			return false
		}
		at += i + utf8.RuneLen(want)
	}
	return true
}

func appendRunes(dst []rune, s string) []rune {
	for _, r := range s {
		dst = append(dst, r)
	}
	return dst
}

// grow returns s with length n, reusing its memory when it is big enough.
func grow(s []int, n int) []int {
	if cap(s) < n {
		return make([]int, n, n+n/2)
	}
	return s[:n]
}
