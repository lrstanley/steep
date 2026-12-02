// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build unix

package pty

import (
	"slices"
	"testing"
)

func TestEnv(t *testing.T) {
	t.Parallel()
	if got := Env([]string{"A=1"}); !slices.Equal(got, []string{"A=1", "TERM=" + Term, "COLORTERM=truecolor"}) {
		t.Fatalf("Env = %q, want TERM and COLORTERM added", got)
	}
	if kept := Env([]string{"TERM=screen", "COLORTERM=no"}); !slices.Equal(kept, []string{"TERM=screen", "COLORTERM=no"}) {
		t.Fatalf("Env = %q, want TERM and COLORTERM kept", kept)
	}
}

func TestHost(t *testing.T) {
	t.Parallel()
	utf8 := "LC_CTYPE=" + utf8CType()
	for _, tc := range []struct {
		name      string
		env, want []string
	}{
		{
			"terminal",
			[]string{
				"LANG=en_US.UTF-8", "TERM=xterm-kitty", "COLORTERM=truecolor", "TERM_PROGRAM=Apple_Terminal",
				"KITTY_WINDOW_ID=1", "TMUX=/tmp/tmux", "ZELLIJ=0", "COLUMNS=80", "NO_COLOR=1", "FORCE_COLOR=1",
				"CLICOLOR_FORCE=1", "PATH=/bin", "TERMINFO=/opt/terminfo", "KITTYX=1",
			},
			[]string{"LANG=en_US.UTF-8", "PATH=/bin", "TERMINFO=/opt/terminfo", "KITTYX=1"},
		},
		{"no locale", []string{"PATH=/bin"}, []string{"PATH=/bin", utf8}},
		{"C", []string{"LANG=C"}, []string{"LANG=C", utf8}},
		{"utf8", []string{"LANG=C.utf8"}, []string{"LANG=C.utf8"}},
		{"ctype", []string{"LANG=C", "LC_CTYPE=en_GB.UTF-8"}, []string{"LANG=C", "LC_CTYPE=en_GB.UTF-8"}},
		{"ctype not utf8", []string{"LANG=en_US.UTF-8", "LC_CTYPE=C"}, []string{"LANG=en_US.UTF-8", "LC_CTYPE=C", utf8}},
		{"all", []string{"LANG=en_US.UTF-8", "LC_ALL=C"}, []string{"LANG=en_US.UTF-8", "LC_ALL=C", "LC_ALL=" + utf8CType()}},
	} {
		if got := Host(tc.env); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Host = %q, want %q", tc.name, got, tc.want)
		}
	}
}
