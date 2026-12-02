// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package suggest finds the name a misspelled one likely meant, for errors
// that ask "did you mean".
package suggest

import (
	"fmt"
	"iter"
	"strings"
	"unicode/utf8"
)

// Closest returns the candidate nearest name, ignoring case, when it is
// near enough to be what name misspells: at most a third of name's length
// in edits, and at least one, where an edit inserts, deletes, or replaces a
// character, or swaps two adjacent ones. Of candidates equally near, it
// returns the first in sorted order, so the result does not depend on the
// order of candidates.
func Closest(name string, candidates iter.Seq[string]) (string, bool) {
	lower := strings.ToLower(name)
	limit := max(1, utf8.RuneCountInString(name)/3)
	best, bestDist := "", limit+1
	for c := range candidates {
		if c == name {
			continue
		}
		d := distance(lower, strings.ToLower(c))
		if d < bestDist || d == bestDist && c < best {
			best, bestDist = c, d
		}
	}
	return best, bestDist <= limit
}

// DidYouMean returns `, did you mean "X"?` for the [Closest] candidate X,
// to end an error about name with, or "" without one.
func DidYouMean(name string, candidates iter.Seq[string]) string {
	if c, ok := Closest(name, candidates); ok {
		return fmt.Sprintf(", did you mean %q?", c)
	}
	return ""
}

// distance returns the optimal string alignment distance between a and b,
// in runes: Levenshtein's, with a swap of two adjacent runes one edit.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	// Three rows of the table: two back, the last, and this one.
	prev2 := make([]int, len(rb)+1)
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
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(rb)]
}
