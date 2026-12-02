// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package suggest

import (
	"slices"
	"testing"
)

func TestDistance(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want int
	}{
		{"", "", 0},
		{"", "abc", 3},
		{"type", "type", 0},
		{"typ", "type", 1},
		{"tpye", "type", 1},
		{"sleep", "slep", 1},
		{"kitten", "sitting", 3},
		{"ca", "abc", 3},
		{"héllo", "hello", 1},
	} {
		if got := distance(tt.a, tt.b); got != tt.want {
			t.Errorf("distance(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
		if got := distance(tt.b, tt.a); got != tt.want {
			t.Errorf("distance(%q, %q) = %d, want %d", tt.b, tt.a, got, tt.want)
		}
	}
}

func TestClosest(t *testing.T) {
	commands := []string{"Type", "Sleep", "Screenshot", "Enter", "End", "Set", "Show", "Hide", "TypingSpeed", "Up"}
	for _, tt := range []struct {
		name, want string
	}{
		{"Typ", "Type"},
		{"type", "Type"},
		{"TYPE", "Type"},
		{"Tpye", "Type"},
		{"Sreenshot", "Screenshot"},
		{"Entr", "Enter"},
		{"up", "Up"},
		{"TypingSpd", "TypingSpeed"},
		{"Sit", "Set"},
		{"Ent", "End"}, // One edit, where Enter is two.
		{"Wait", ""},
		{"x", ""},
		{"Type", ""}, // A candidate is not its own suggestion.
	} {
		got, ok := Closest(tt.name, slices.Values(commands))
		if ok != (tt.want != "") || ok && got != tt.want {
			t.Errorf("Closest(%q) = %q, %v, want %q", tt.name, got, ok, tt.want)
		}
	}
	if got := DidYouMean("Slep", slices.Values(commands)); got != `, did you mean "Sleep"?` {
		t.Errorf("DidYouMean = %q", got)
	}
	if got := DidYouMean("Nope", slices.Values(commands)); got != "" {
		t.Errorf("DidYouMean = %q, want none", got)
	}
}
