// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package play

import (
	"errors"
	"fmt"
	"math"
	"os/exec"

	syntax "getsteep.dev/steep/cmd/reel/internal/tape"
	"getsteep.dev/steep/reel"
)

// Check checks what [Tape.Run] checks before it starts the target, without
// running or writing anything: the settings as they render, the outputs,
// and the terminal's size, at the start and after each Resize, against the
// limits of [WithProfile]. A tape with no outputs is not an error, as it
// may be run with outputs of its own or as a test. Its options are those
// of Run.
//
// It returns the warnings Run would give, each a [*syntax.Error] at its
// command, or at no position (a zero [syntax.Pos]) for those of the
// settings as a whole. A Require program that is not installed is a
// warning, not an error, as the tape may be meant for another machine.
func (t *Tape) Check(opts ...RunOption) (warnings []*syntax.Error, err error) {
	var cfg runConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	warnings = append(warnings, t.warnings...)
	if cfg.program != nil && t.host.Text != "" {
		return warnings, &syntax.Error{Pos: t.host.Pos, Err: fmt.Errorf("%s needs a shell, and the target is a program", t.host.Text)}
	}
	for _, req := range t.requires {
		if _, lookErr := exec.LookPath(req.Text); lookErr != nil {
			warnings = append(warnings, &syntax.Error{Pos: req.Pos, Err: fmt.Errorf("unmet Require: %w", lookErr)})
		}
	}
	st := t.settings
	st.Look = st.Merge(cfg.look)
	cfg.noRecord = true
	var planWarnings []string
	pl, err := t.plan(st, cfg, &planWarnings)
	for _, w := range planWarnings {
		warnings = append(warnings, &syntax.Error{Err: errors.New(w)})
	}
	if err != nil {
		return warnings, err
	}
	errs := []error{checkCells(pl.profile.Limits, pl.cols, pl.rows)}
	for _, l := range t.steps {
		if r, ok := l.step.(resizeStep); ok {
			if cellsErr := checkCells(pl.profile.Limits, r.cols, r.rows); cellsErr != nil {
				errs = append(errs, &syntax.Error{Pos: l.pos, Err: cellsErr})
			}
		}
	}
	return warnings, errors.Join(errs...)
}

// checkCells returns a [*reel.LimitError] when a cols by rows terminal is
// over l.Cells, as [reel.Open] and [reel.Session.Resize] do.
func checkCells(l reel.Limits, cols, rows int) error {
	limit := l.Cells
	if limit == 0 {
		limit = reel.DefaultCells
	}
	if limit < 0 || cols <= 0 || rows <= 0 || cols <= limit/rows {
		return nil
	}
	cells := int64(math.MaxInt64)
	if int64(cols) <= math.MaxInt64/int64(rows) {
		cells = int64(cols) * int64(rows)
	}
	return &reel.LimitError{Limit: reel.LimitCells, Value: cells, Max: int64(limit)}
}
