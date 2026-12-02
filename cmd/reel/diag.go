// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/cmd/reel/internal/tape"
	"github.com/charmbracelet/x/ansi"
)

// The styles of diagnostics, which [lipgloss.Fprint] drops for a writer
// that is not a terminal, or with NO_COLOR.
var (
	diagStyles = map[string]lipgloss.Style{
		"error":   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Red),
		"warning": lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Yellow),
	}
	diagWhere  = lipgloss.NewStyle().Bold(true)
	diagGutter = lipgloss.NewStyle().Faint(true)
)

// leafErrors returns the errors err joins, with [errors.Join] or the
// like, in order and at any depth, or err alone.
func leafErrors(err error) []error {
	if err == nil {
		return nil
	}
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}
	var out []error
	for _, e := range joined.Unwrap() {
		out = append(out, leafErrors(e)...)
	}
	return out
}

// sources are the lines of the tapes diagnostics quote, by file name, read
// once each; a file that cannot be read has none.
type sources map[string][]string

// line returns line n of file, from 1, without its line ending.
func (s sources) line(file string, n int) (string, bool) {
	lines, ok := s[file]
	if !ok {
		if data, err := os.ReadFile(file); err == nil {
			lines = strings.Split(string(data), "\n")
		}
		s[file] = lines
	}
	if n < 1 || n > len(lines) {
		return "", false
	}
	return strings.TrimSuffix(lines[n-1], "\r"), true
}

// excerpt returns the line of the tape at pos, under a gutter with its
// number, and a caret under pos's column, in style, as compilers quote
// code; or "" when the line cannot be read.
func (s sources) excerpt(pos tape.Pos, style lipgloss.Style) string {
	if pos.File == "" {
		return ""
	}
	text, ok := s.line(pos.File, pos.Line)
	if !ok {
		return ""
	}
	num := strconv.Itoa(pos.Line)
	gutter := strings.Repeat(" ", len(num))
	// Col counts bytes; the caret is padded to the width the text before
	// it takes, keeping its tabs.
	var pad strings.Builder
	for _, r := range text[:min(max(pos.Col-1, 0), len(text))] {
		if r == '\t' {
			pad.WriteByte('\t')
		} else {
			pad.WriteString(strings.Repeat(" ", max(ansi.StringWidth(string(r)), 1)))
		}
	}
	return diagGutter.Render("  "+num+" | ") + text + "\n" +
		diagGutter.Render("  "+gutter+" | ") + pad.String() + style.Render("^") + "\n"
}

// writeDiagnostic writes err, an error or warning as kind says, as
// compilers do: "file:line:col: kind: message" for a [*tape.Error] at a
// position, then the line of the tape with a caret under the column, and
// "path: kind: message", with the path of the tape, for any other, without
// the "tape: " some start with, which the path says.
func writeDiagnostic(w io.Writer, src sources, path, kind string, err error) {
	style := diagStyles[kind]
	where, msg, excerpt := path, strings.TrimPrefix(err.Error(), "tape: "), ""
	if te, ok := errors.AsType[*tape.Error](err); ok {
		msg = te.Err.Error()
		pos := te.Pos
		if pos.Line > 0 && pos.File == "" {
			pos.File = path
		}
		if pos.Line > 0 {
			where = pos.String()
			excerpt = src.excerpt(pos, style)
		}
	}
	_, _ = lipgloss.Fprint(w, diagWhere.Render(where+":")+" "+style.Render(kind+":")+" "+msg+"\n"+excerpt)
}

// writeError writes err as main does when a command fails with it:
// "error: " and its message. Each tape error it joins is written so, with
// the line of the tape it is at.
func writeError(w io.Writer, err error) {
	errs := leafErrors(err)
	tapeErrs := make([]*tape.Error, len(errs))
	for i, e := range errs {
		te, ok := errors.AsType[*tape.Error](e)
		if !ok || te.Pos.Line == 0 {
			fmt.Fprintf(w, "error: %s\n", err)
			return
		}
		tapeErrs[i] = te
	}
	src := sources{}
	for i, e := range errs {
		_, _ = lipgloss.Fprint(w, "error: "+e.Error()+"\n"+src.excerpt(tapeErrs[i].Pos, diagStyles["error"]))
	}
}
