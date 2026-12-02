// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"getsteep.dev/steep/cmd/reel/internal/play"
	"getsteep.dev/steep/cmd/reel/internal/tape"
	"getsteep.dev/steep/reel"
)

// CheckCmd checks tapes without running them.
type CheckCmd struct {
	TapeFlags `embed:""`

	Paths  []string `arg:"" type:"path" placeholder:"TAPE|DIR" help:"Tapes to check, and directories of *.tape files."`
	Strict bool     `name:"strict" help:"Fail on warnings too, such as a Set that is ignored or a Require program that is not installed."`
	// MaxCells is the one limit of [LimitFlags] a tape can be checked
	// against without running it.
	MaxCells string `name:"max-cells" env:"REEL_MAX_CELLS" placeholder:"N|COLSxROWS|none" help:"Largest terminal, in cells (default 250000)."`
}

// Run checks each tape, printing every error and warning, and fails when
// any tape has errors, or with --strict warnings.
func (c *CheckCmd) Run() error {
	paths, err := tapesIn(c.Paths)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		return errors.New("no tapes")
	}
	lim, err := LimitFlags{MaxCells: c.MaxCells}.limits()
	if err != nil {
		return err
	}
	failed := 0
	src := sources{}
	for _, path := range paths {
		if !c.check(os.Stdout, src, path, lim) {
			failed++
		}
	}
	if failed > 0 {
		return &exitError{code: 1, err: fmt.Errorf("%d of %d tapes failed the check", failed, len(paths))}
	}
	return nil
}

// check parses and compiles the tape at path, with the test commands, and
// checks it as a run would before it starts, writing its errors and
// warnings to w, quoting the lines of src. It reports whether the tape
// passes.
func (c *CheckCmd) check(w io.Writer, src sources, path string, lim reel.Limits) bool {
	tp, err := c.compile(path, testCommands(path, false)...)
	var warnings []*tape.Error
	if err == nil {
		warnings, err = tp.Check(play.WithProfile(reel.Profile{Limits: lim}))
	}
	for _, warning := range warnings {
		writeDiagnostic(w, src, path, "warning", warning)
	}
	for _, e := range leafErrors(err) {
		writeDiagnostic(w, src, path, "error", e)
	}
	return err == nil && (!c.Strict || len(warnings) == 0)
}
