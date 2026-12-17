package ui

import (
	"slices"
	"strings"
	"unicode"

	"github.com/tortoise10h/avo/internal/store"
)

// SearchMatch pairs a saved command with its fuzzy relevance score and original index.
type SearchMatch struct {
	Command store.Command
	Index   int
	Score   int
}

const (
	weightName        = 140
	weightTag         = 80
	weightDescription = 40
	weightTemplate    = 20

	scoreMatch       = 10
	scoreExact       = 40
	scorePrefix      = 15
	scoreBoundary    = 18
	scoreConsecutive = 24
	penaltyGap       = 1
)

// FilterCommands performs case-insensitive fuzzy search over saved commands,
// matching across Name, Tags, Description, and Template.
//
// Whitespace-separated query terms use AND semantics (every term must match at
// least one searchable field). When query is empty or whitespace-only, all
// commands are returned in their original order.
func FilterCommands(commands []store.Command, query string) []SearchMatch {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		out := make([]SearchMatch, len(commands))
		for i, cmd := range commands {
			out[i] = SearchMatch{
				Command: cmd,
				Index:   i,
			}
		}
		return out
	}

	terms := strings.Fields(trimmed)
	matches := make([]SearchMatch, 0, len(commands))
	for i, cmd := range commands {
		score, ok := matchCommand(cmd, trimmed, terms)
		if !ok {
			continue
		}
		matches = append(matches, SearchMatch{
			Command: cmd,
			Index:   i,
			Score:   score,
		})
	}

	slices.SortStableFunc(matches, func(a, b SearchMatch) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		return a.Index - b.Index
	})

	return matches
}

// filterComboboxOptions performs case-insensitive fuzzy search over combobox
// presets using AND semantics across whitespace-separated query terms.
// When query is empty or whitespace-only, all options are returned in their
// original order.
func filterComboboxOptions(options []string, query string) []string {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return slices.Clone(options)
	}

	terms := strings.Fields(trimmed)
	type scoredOpt struct {
		value string
		index int
		score int
	}

	scored := make([]scoredOpt, 0, len(options))
	for i, opt := range options {
		total := 0
		matchedAll := true
		for _, term := range terms {
			s, ok := fuzzyScore(term, opt)
			if !ok {
				matchedAll = false
				break
			}
			total += s
		}
		if !matchedAll {
			continue
		}
		scored = append(scored, scoredOpt{
			value: opt,
			index: i,
			score: total,
		})
	}

	slices.SortStableFunc(scored, func(a, b scoredOpt) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		return a.index - b.index
	})

	out := make([]string, len(scored))
	for i, s := range scored {
		out[i] = s.value
	}
	return out
}

func matchCommand(cmd store.Command, fullQuery string, terms []string) (int, bool) {
	total := 0

	for _, term := range terms {
		best := -1

		if s, ok := fuzzyScore(term, cmd.Name); ok {
			if cand := s + weightName; cand > best {
				best = cand
			}
		}

		for _, tag := range cmd.Tags {
			if s, ok := fuzzyScore(term, tag); ok {
				if cand := s + weightTag; cand > best {
					best = cand
				}
			}
		}

		if cmd.Description != "" {
			if s, ok := fuzzyScoreText(term, cmd.Description); ok {
				if cand := s + weightDescription; cand > best {
					best = cand
				}
			}
		}

		if cmd.Template != "" {
			if s, ok := fuzzyScoreText(term, cmd.Template); ok {
				if cand := s + weightTemplate; cand > best {
					best = cand
				}
			}
		}

		if best < 0 {
			return 0, false
		}
		total += best
	}

	// Bonus when a multi-term query also matches the command name directly as a whole.
	if len(terms) > 1 {
		if s, ok := fuzzyScore(fullQuery, cmd.Name); ok {
			total += s / 2
		}
	}

	return total, true
}

// fuzzyScoreText matches a single query term against longer multi-word text
// (command descriptions and templates). It matches if the term appears as a
// case-insensitive substring or fuzzy-matches an individual whitespace-delimited
// token, avoiding noisy false positives scattered across unrelated words.
func fuzzyScoreText(pattern, text string) (int, bool) {
	best := -1
	if strings.Contains(strings.ToLower(text), strings.ToLower(pattern)) {
		if s, ok := fuzzyScore(pattern, text); ok && s > best {
			best = s
		}
	}
	for _, word := range strings.Fields(text) {
		if s, ok := fuzzyScore(pattern, word); ok && s > best {
			best = s
		}
	}
	if best < 0 {
		return 0, false
	}
	return best, true
}

// fuzzyScore computes an optimal O(|pattern| * |target|) subsequence alignment
// score between pattern and target (case-insensitive). Returns (0, false) if
// pattern is not a subsequence of target.
func fuzzyScore(pattern, target string) (int, bool) {
	p := []rune(strings.ToLower(pattern))
	if len(p) == 0 {
		return 0, true
	}

	origT := []rune(target)
	t := []rune(strings.ToLower(target))
	if len(t) < len(p) {
		return 0, false
	}

	// Fast linear subsequence reject before allocating DP state.
	pi := 0
	for ti := 0; ti < len(t) && pi < len(p); ti++ {
		if t[ti] == p[pi] {
			pi++
		}
	}
	if pi < len(p) {
		return 0, false
	}

	const negInf = -1 << 29
	n := len(t)
	prev := make([]int, n)
	curr := make([]int, n)

	// Row 0: match p[0] at every occurrence in target.
	for j := 0; j < n; j++ {
		if t[j] != p[0] {
			prev[j] = negInf
			continue
		}
		s := scoreMatch
		if j == 0 {
			s += scorePrefix + scoreBoundary
		} else if isWordBoundary(origT, j) {
			s += scoreBoundary
		}
		prev[j] = s
	}

	// Rows 1..len(p)-1: optimal alignment tracking best consecutive and gapped predecessor.
	for i := 1; i < len(p); i++ {
		bestGap := negInf
		for j := 0; j < n; j++ {
			if bestGap != negInf {
				bestGap -= penaltyGap
			}
			// Position j-2 becomes a non-adjacent (gapped) candidate for j (gap of 1).
			if j >= 2 && prev[j-2] != negInf {
				if cand := prev[j-2] - penaltyGap; cand > bestGap {
					bestGap = cand
				}
			}

			if t[j] != p[i] {
				curr[j] = negInf
				continue
			}

			bestPrev := negInf
			if j >= 1 && prev[j-1] != negInf {
				bestPrev = prev[j-1] + scoreConsecutive
			}
			if bestGap != negInf {
				cand := bestGap
				if isWordBoundary(origT, j) {
					cand += scoreBoundary
				}
				if cand > bestPrev {
					bestPrev = cand
				}
			}

			if bestPrev == negInf {
				curr[j] = negInf
				continue
			}
			curr[j] = bestPrev + scoreMatch
		}
		prev, curr = curr, prev
	}

	best := negInf
	for j := 0; j < n; j++ {
		if prev[j] > best {
			best = prev[j]
		}
	}
	if best == negInf {
		return 0, false
	}

	if len(p) == len(t) {
		best += scoreExact
	}

	// Mild preference for tighter target strings when scores otherwise tie.
	extra := len(t) - len(p)
	if extra > 30 {
		extra = 30
	}
	best -= extra / 3

	if best < 0 {
		best = 0
	}
	return best, true
}

func isWordBoundary(runes []rune, idx int) bool {
	if idx <= 0 {
		return true
	}
	prev := runes[idx-1]
	curr := runes[idx]
	switch prev {
	case '-', '_', '/', ':', '.', ' ', '\t', '=', '{', '}', '[', ']':
		return true
	}
	return unicode.IsLower(prev) && unicode.IsUpper(curr)
}
