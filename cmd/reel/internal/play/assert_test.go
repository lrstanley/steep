// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package play

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	syntax "getsteep.dev/steep/cmd/reel/internal/tape"
	"getsteep.dev/steep/reel"
)

// flasher is an in-process program that shows a bold red "error" and a
// "$ " prompt, then a "flash" that it clears 50ms later.
func flasher(ctx context.Context, s *reel.Session) error {
	if _, err := s.Write([]byte("\x1b[1;31merror\x1b[m\r\n$ ")); err != nil {
		return err
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := s.Write([]byte("\x1b7\x1b[1;20Hflash\x1b8")); err != nil {
		return err
	}
	time.Sleep(50 * time.Millisecond)
	if _, err := s.Write([]byte("\x1b7\x1b[1;20H     \x1b8")); err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}

// runAsserts runs the commands cmds of a tape of reel test against flasher.
func runAsserts(t *testing.T, cmds string) error {
	t.Helper()
	tp, err := parseString("Set Columns 30\nSet Rows 3\n"+cmds, WithAssertions())
	if err != nil {
		t.Fatal(err)
	}
	_, err = tp.Run(t.Context(), WithProgram(flasher), WithoutRecording())
	return err
}

func TestAsserts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cmds string
		err  string
	}{
		{cmds: `Assert "error"`},
		{cmds: `Assert+Screen /err+or/`},
		{cmds: `Assert+Line "$"`},
		{cmds: `Assert "error" Fg 1 Bold`},
		{cmds: `Assert "error" Fg "1" Bold Fg 1`},
		{cmds: "Assert \"$\"\nAssertAbsent \"nope\""},
		{cmds: "Assert \"$\"\nAssertAbsent \"error\" Italic"},
		{cmds: "Assert \"$\"\nAssertAbsent+Line \"error\""},
		{cmds: `AssertAbsent@50ms "nope"`},
		{
			cmds: `Assert+Line@100ms "error"`,
			err:  "3:1: assertion failed: \"error\" on the cursor line did not show within 100ms\nthe screen was:\nerror",
		},
		{
			cmds: `Assert@100ms "error" Fg "#ff0000" Underline`,
			err: "assertion failed: \"error\" styled fg #ff0000, underline on the screen did not show within 100ms\n" +
				"found \"error\" at row 0, col 0 with fg 1, bold; want fg #ff0000, underline\nthe screen was:\nerror",
		},
		{cmds: "Assert \"$\"\nAssertAbsent /\\$/", err: "4:1: assertion failed: /\\$/ on the screen is at row 1, col 0; the screen was:\nerror"},
		{cmds: `AssertAbsent@1s "flash"`, err: `assertion failed: "flash" on the screen showed at row 0, col 19 after `},
	} {
		err := runAsserts(t, tc.cmds)
		switch {
		case tc.err == "" && err != nil:
			t.Errorf("%s: %v", tc.cmds, err)
		case tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)):
			t.Errorf("%s: error = %v, want one containing %q", tc.cmds, err, tc.err)
		}
	}
}

// TestAssertExited checks that once the program has exited, AssertAbsent
// holds without waiting out its time, and Assert fails saying so.
func TestAssertExited(t *testing.T) {
	t.Parallel()
	quitter := func(_ context.Context, s *reel.Session) error {
		_, err := s.Write([]byte("bye"))
		return err
	}
	for _, tc := range []struct{ cmds, err string }{
		{cmds: "Assert \"bye\"\nAssertAbsent@1m \"error\""},
		{cmds: "Assert \"bye\"\nAssert@1m \"error\"", err: "assertion failed: \"error\" on the screen did not show before the program exited with status 0"},
	} {
		tp, err := parseString("Set Columns 30\nSet Rows 3\n"+tc.cmds, WithAssertions())
		if err != nil {
			t.Fatal(err)
		}
		_, err = tp.Run(t.Context(), WithProgram(quitter), WithoutRecording())
		switch {
		case tc.err == "" && err != nil:
			t.Errorf("%s: %v", tc.cmds, err)
		case tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)):
			t.Errorf("%s: error = %v, want one containing %q", tc.cmds, err, tc.err)
		}
	}
}

func TestAssertRejects(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ src, err string }{
		{`Assert`, `1:1: Assert expects "text" or /regexp/`},
		{`Assert ""`, `1:1: Assert expects "text" or /regexp/`},
		{`Assert /(/`, "1:8: Assert: error parsing regexp"},
		{`Assert+Word "x"`, "1:8: Assert+ expects Screen or Line"},
		{`Assert+Line+Screen "x"`, "1:13: Assert takes one of +Screen or +Line"},
		{`AssertAbsent@0s "x"`, "1:14: AssertAbsent@: expects a positive duration"},
		{`Assert@soon "x"`, "1:8: Assert@:"},
		{`Assert "x" Purple`, `1:12: Assert: unexpected "Purple"; the style words are Fg, Bg,`},
		{`Assert "x" Fg`, `1:12: Assert: Fg expects a color, such as 9 or "#ff0000"`},
		{`Assert "x" Bg "red"`, `1:12: Assert: Bg expects a color`},
		{`Assert "x" Fg 256`, `1:12: Assert: Fg expects a color`},
	} {
		_, err := parseString(tc.src, WithAssertions())
		if _, ok := errors.AsType[*syntax.Error](err); !ok || !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%s: error = %v, want a tape error containing %q", tc.src, err, tc.err)
		}
	}
	// Without WithAssertions, as reel run compiles tapes, they fail.
	if _, err := parseString("Type x\nAssertAbsent \"x\""); err == nil || !strings.Contains(err.Error(), "2:1: AssertAbsent runs only in reel test") {
		t.Errorf("error = %v, want one that Assert runs only in reel test", err)
	}
}
