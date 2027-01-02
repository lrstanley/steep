// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vt

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// writeLines writes n numbered lines.
func writeLines(t *testing.T, term *Terminal, n int) {
	t.Helper()
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "line %d\r\n", i)
	}
	writeTerm(t, term, b.String())
}

// TestScrollbackBytes checks that WithScrollbackBytes lets a terminal keep
// the lines WithScrollbackLines asks for, which the default memory limit does
// not, and that resets and snapshots keep the limit and a pool does not.
func TestScrollbackBytes(t *testing.T) {
	t.Parallel()
	const lines = 5000
	rt := NewRuntime(1)
	open := func(opts ...Option) *Terminal {
		t.Helper()
		term, err := rt.Open(t.Context(), 80, 24, append(opts, WithScrollbackLines(lines))...)
		if err != nil {
			t.Fatal(err)
		}
		return term
	}
	// want checks how much history a full terminal has. libghostty-vt drops
	// whole pages, so it is within a page of the cap. The default limit is a
	// page or two, far from it.
	want := func(term *Terminal, what string, full bool) {
		t.Helper()
		writeLines(t, term, 2*lines)
		got := term.ScrollbackLen()
		if full && (got < lines-1000 || got > lines+1000) || !full && (got == 0 || got > 2000) {
			t.Errorf("%s: %d lines of scrollback, want the full %d: %t", what, got, lines, full)
		}
	}

	term := open()
	want(term, "default", false)
	if err := term.SetScrollbackMaxBytes(16 << 20); err != nil {
		t.Fatal(err)
	}
	want(term, "raised later", true)
	if err := term.SetScrollbackMaxBytes(-1); err != nil {
		t.Fatal(err)
	}
	if got := term.ScrollbackLen(); got == 0 || got > 2000 {
		t.Errorf("lowered to the default: %d lines of scrollback", got)
	}
	_ = term.Close()

	term = open(WithScrollbackBytes(16<<20), WithSnapshots())
	want(term, "option", true)
	writeTerm(t, term, "\x1bc")
	want(term, "program reset", true)
	if err := term.Reset(); err != nil {
		t.Fatal(err)
	}
	want(term, "Reset", true)
	before := term.Scrollback()
	snap, err := term.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	_ = term.Close()

	term = open()
	want(term, "pooled", false)
	if err = term.Restore(snap); err != nil {
		t.Fatal(err)
	}
	if got := term.Scrollback(); len(got) != len(before) || got[0][5] != before[0][5] {
		t.Errorf("restored %d lines of scrollback, want %d", len(got), len(before))
	}
	want(term, "restored", true)

	if err = term.SetScrollbackMaxBytes(0); err != nil {
		t.Fatal(err)
	}
	writeLines(t, term, 100)
	if got := term.ScrollbackLen(); got != 0 {
		t.Errorf("zero bytes: %d lines of scrollback, want none", got)
	}
	// A line cap alone does not bring history back while the limit is zero.
	if err = term.SetScrollbackMaxLines(lines); err != nil {
		t.Fatal(err)
	}
	writeLines(t, term, 100)
	if got := term.ScrollbackLen(); got != 0 {
		t.Errorf("zero bytes with a line cap: %d lines of scrollback, want none", got)
	}
	if err = term.SetScrollbackMaxBytes(16 << 20); err != nil {
		t.Fatal(err)
	}
	want(term, "enabled again", true)
	_ = term.Close()
	if err = term.SetScrollbackMaxBytes(1); err == nil {
		t.Error("SetScrollbackMaxBytes on a closed terminal gives no error")
	}
}

// TestScrollbackBytesMax checks the limits negative and large values give.
func TestScrollbackBytesMax(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]int{
		math.MaxInt: MaxScrollbackBytes, MaxScrollbackBytes: MaxScrollbackBytes,
		500: 500, 0: 0, -1: DefaultScrollbackBytes,
	} {
		term, err := NewRuntime(-1).Open(t.Context(), 4, 2, WithScrollbackBytes(n))
		if err != nil {
			t.Fatal(err)
		}
		if term.scrollbackBytes != want {
			t.Errorf("WithScrollbackBytes(%d) keeps %d bytes, want %d", n, term.scrollbackBytes, want)
		}
		if err = term.SetScrollbackMaxBytes(n); err != nil {
			t.Fatal(err)
		}
		if term.scrollbackBytes != want {
			t.Errorf("SetScrollbackMaxBytes(%d) keeps %d bytes, want %d", n, term.scrollbackBytes, want)
		}
		_ = term.Close()
	}
}
