// Package search provides fuzzy matching functionality for workflow-orchestrator.
package search

import (
	"strings"
)

// FuzzyScore computes a fuzzy match score between query and target.
// It returns the score (higher is better) and the indices of matched characters.
//
// The algorithm uses dynamic programming to find the best matching subsequence.
// It applies bonuses for:
//   - Prefix matches (query matches start of target)
//   - Word boundary matches (after space, hyphen, etc.)
//   - Consecutive character matches
//
// And penalties for:
//   - Gaps between matched characters
func FuzzyScore(query, target string) (int, []int) {
	if query == "" {
		return 0, []int{}
	}

	queryLower := strings.ToLower(query)
	targetLower := strings.ToLower(target)
	queryLen := len(queryLower)
	targetLen := len(targetLower)

	if queryLen > targetLen {
		return 0, []int{}
	}

	// DP table: dp[i][j] = best score for matching query[:i] with target[:j]
	dp := make([][]int, queryLen+1)
	for i := range dp {
		dp[i] = make([]int, targetLen+1)
	}

	// Track matched indices for reconstruction
	// parent[i][j] stores the previous (i, j) position
	parent := make([][]int, queryLen+1)
	parentIdx := make([][]int, queryLen+1)
	for i := range parent {
		parent[i] = make([]int, targetLen+1)
		parentIdx[i] = make([]int, targetLen+1)
	}

	// Initialize first row (empty query)
	for j := 0; j <= targetLen; j++ {
		dp[0][j] = 0
	}

	// Fill the DP table
	for i := 1; i <= queryLen; i++ {
		for j := 1; j <= targetLen; j++ {
			q := queryLower[i-1]
			t := targetLower[j-1]

			bestScore := -1
			bestPrevI := -1
			bestPrevJ := -1

			// Option 1: Skip target character
			if dp[i][j-1] > bestScore {
				bestScore = dp[i][j-1]
				bestPrevI = i
				bestPrevJ = j - 1
			}

			// Option 2: Match query character with target character
			if q == t {
				score := 0
				prevScore := dp[i-1][j-1]

				// Calculate score for this match
				if j == 1 {
					// First character of target - prefix bonus
					score = prevScore + 10
				} else if j > 1 && isBoundary(rune(targetLower[j-2])) {
					// Character after word boundary
					score = prevScore + 10
				} else {
					score = prevScore
				}

				// Bonus for consecutive match
				if j > 1 && i > 1 && dp[i-1][j-1] > dp[i-1][j-2] {
					if targetLower[j-2] == queryLower[i-2] {
						score += 5
					}
				}

				if score > bestScore {
					bestScore = score
					bestPrevI = i - 1
					bestPrevJ = j - 1
				}
			}

			dp[i][j] = bestScore
			parent[i][j] = bestPrevI
			parentIdx[i][j] = bestPrevJ
		}
	}

	// Find best match end position
	bestScore := -1
	bestJ := -1
	for j := 1; j <= targetLen; j++ {
		if dp[queryLen][j] > bestScore {
			bestScore = dp[queryLen][j]
			bestJ = j
		}
	}

	if bestScore < 0 {
		return 0, []int{}
	}

	// Reconstruct matched indices
	matchedIndices := make([]int, 0, queryLen)
	i := queryLen
	j := bestJ
	for i > 0 && j > 0 {
		if parent[i][j] == i-1 && parentIdx[i][j] == j-1 {
			// This character was matched
			matchedIndices = append(matchedIndices, j-1)
			i--
			j--
		} else {
			// Skip this target character
			j--
		}
	}

	// Reverse to get indices in order
	for left, right := 0, len(matchedIndices)-1; left < right; left, right = left+1, right-1 {
		matchedIndices[left], matchedIndices[right] = matchedIndices[right], matchedIndices[left]
	}

	// Apply penalties for gaps
	finalScore := bestScore
	for i := 1; i < len(matchedIndices); i++ {
		gap := matchedIndices[i] - matchedIndices[i-1]
		if gap > 1 {
			finalScore -= (gap - 1)
		}
	}

	return finalScore, matchedIndices
}

// FuzzyMatch reports whether query matches target using fuzzy matching.
func FuzzyMatch(query, target string) bool {
	score, _ := FuzzyScore(query, target)
	return score > 0
}
