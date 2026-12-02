// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package play

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"getsteep.dev/steep/reel"
)

// TestCheck checks tapes without running them: their warnings, Require
// programs, settings that fail to render, and the terminal's size.
func TestCheck(t *testing.T) {
	tests := []struct {
		name, src string
		opts      []RunOption
		// warnings are parts of the warnings, in order, with their
		// positions; err is part of the error.
		warnings []string
		err      string
	}{
		{name: "clean", src: "Type \"hi\"\nEnter"},
		{
			name:     "warnings",
			src:      "Require reel-no-such-program\nSet WindowBar Rings\nType \"hi\"\nSet Width 400",
			warnings: []string{"2:5: WindowBar Rings is drawn as Colorful", "4:5: Set Width after the first command is ignored", "1:1: unmet Require"},
		},
		{name: "no room", src: "Set Width 10\nSet Height 10", err: "has no room for text"},
		{name: "cells", src: "Set Columns 100\nSet Rows 10", opts: []RunOption{WithProfile(reel.Profile{Limits: reel.Limits{Cells: 999}})}, err: "cells"},
		{
			name: "resize", src: "Set Columns 10\nSet Rows 10\nType \"hi\"\nResize 20 10\nResize 100 2",
			opts: []RunOption{WithProfile(reel.Profile{Limits: reel.Limits{Cells: 199}})},
			err:  "4:1: reel: a terminal of 200 cells is over the limit of 199\ntape: 5:1:",
		},
		{name: "host", src: "Env A b", opts: []RunOption{WithProgram(echo)}, err: "1:1: Env needs a shell"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tp, err := parseString(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			warnings, err := tp.Check(tt.opts...)
			if tt.err == "" && err != nil || tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)) {
				t.Errorf("err = %v, want %q", err, tt.err)
			}
			if len(warnings) != len(tt.warnings) {
				t.Fatalf("warnings = %v, want %q", warnings, tt.warnings)
			}
			for i, w := range warnings {
				if got := w.Pos.String() + ": " + w.Err.Error(); !strings.Contains(got, tt.warnings[i]) {
					t.Errorf("warning %d = %q, want %q", i, got, tt.warnings[i])
				}
			}
		})
	}
}

// TestCheckLimit checks that a terminal over the cells limit is a
// [*reel.LimitError], so the CLI can name the flag that raises it.
func TestCheckLimit(t *testing.T) {
	tp, err := parseString("Set Columns 1000\nSet Rows 1000")
	if err != nil {
		t.Fatal(err)
	}
	_, err = tp.Check()
	var le *reel.LimitError
	if !errors.As(err, &le) || le.Limit != reel.LimitCells || le.Value != 1_000_000 {
		t.Errorf("err = %v, want a cells limit error", err)
	}
	if _, err = tp.Check(WithProfile(reel.Profile{Limits: reel.Limits{Cells: -1}})); err != nil {
		t.Errorf("err with no limit = %v", err)
	}
}

// TestCheckWritesNothing checks that checking a tape with outputs and
// screenshots in a directory that does not exist creates nothing.
func TestCheckWritesNothing(t *testing.T) {
	dir := t.TempDir()
	out := filepath.ToSlash(filepath.Join(dir, "out"))
	tp, err := parseString("Output \"" + out + "/demo.gif\"\nType \"hi\"\nScreenshot \"" + out + "/shots/hi.png\"")
	if err != nil {
		t.Fatal(err)
	}
	warnings, err := tp.Check()
	if err != nil || len(warnings) > 0 {
		t.Fatalf("Check = %v, %v", warnings, err)
	}
	if _, err = os.Stat(filepath.Join(dir, "out")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Check created %s: %v", out, err)
	}
}
