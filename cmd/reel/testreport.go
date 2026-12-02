// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"getsteep.dev/steep/cmd/reel/internal/tape"
)

// tapeResult is how one tape of reel test went.
type tapeResult struct {
	path string
	took time.Duration
	err  error
}

// failure is where a failed tape failed, as its error says: the position,
// the command written there, and the message, without the position.
func (r tapeResult) failure() (pos tape.Pos, command, msg string) {
	msg = r.err.Error()
	var terr *tape.Error
	if !errors.As(r.err, &terr) {
		return tape.Pos{}, "", msg
	}
	if msg == terr.Error() {
		// The position is given apart, so the message is only the cause.
		msg = terr.Err.Error()
	}
	return terr.Pos, commandAt(terr.Pos), msg
}

// commandAt returns the line of the tape pos is on, from pos on, or "" when
// it can't be read.
func commandAt(pos tape.Pos) string {
	if pos.File == "" || pos.Line < 1 {
		return ""
	}
	src, err := os.ReadFile(pos.File)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(src), "\n")
	if pos.Line > len(lines) {
		return ""
	}
	line := lines[pos.Line-1]
	if pos.Col >= 1 && pos.Col <= len(line) {
		line = line[pos.Col-1:]
	}
	return strings.TrimSpace(line)
}

// summaryDetailLines is at most how many lines of a failure's message a
// summary shows.
const summaryDetailLines = 40

// writeSummary appends a Markdown report of results to the file path, such
// as $GITHUB_STEP_SUMMARY: a table of the tapes, and the message of each
// that failed.
func writeSummary(path string, results []tapeResult) error {
	var b bytes.Buffer
	failed := 0
	for _, r := range results {
		if r.err != nil {
			failed++
		}
	}
	fmt.Fprintf(&b, "## reel test\n\n%d passed, %d failed\n\n", len(results)-failed, failed)
	b.WriteString("| | Tape | Time | Failed at | Error |\n| --- | --- | --- | --- | --- |\n")
	for _, r := range results {
		if r.err == nil {
			fmt.Fprintf(&b, "| ✅ | %s | %v | | |\n", cell(r.path), r.took)
			continue
		}
		pos, cmd, msg := r.failure()
		where := " "
		if pos.Line > 0 {
			where = " " + cell(fmt.Sprintf("%s:%d", pos.File, pos.Line))
			if cmd != "" {
				where += " " + code(cmd)
			}
			where += " "
		}
		first, _, _ := strings.Cut(msg, "\n")
		fmt.Fprintf(&b, "| ❌ | %s | %v |%s| %s |\n", cell(r.path), r.took, where, cell(first))
	}
	for _, r := range results {
		if r.err == nil {
			continue
		}
		_, _, msg := r.failure()
		lines := strings.Split(msg, "\n")
		if len(lines) > summaryDetailLines {
			lines = append(lines[:summaryDetailLines], fmt.Sprintf("... %d more lines", len(lines)-summaryDetailLines))
		}
		fence := "```"
		for strings.Contains(msg, fence) {
			fence += "`"
		}
		fmt.Fprintf(&b, "\n<details><summary>%s</summary>\n\n%stext\n%s\n%s\n\n</details>\n",
			htmlEscape(r.path), fence, strings.Join(lines, "\n"), fence)
	}
	b.WriteString("\n")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // A report to read, as $GITHUB_STEP_SUMMARY is.
	if err != nil {
		return fmt.Errorf("summary: %w", err)
	}
	_, err = f.Write(b.Bytes())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("summary: %w", err)
	}
	return nil
}

// cell returns s for a cell of a Markdown table: on one line, with its |
// escaped, and its HTML too, since GitHub renders tags in tables.
func cell(s string) string {
	s = strings.ReplaceAll(htmlEscape(s), "|", `\|`)
	return strings.ReplaceAll(s, "\n", " ")
}

// code returns s as inline code in a table cell, whose | GitHub reads
// escaped as \| even in code.
func code(s string) string {
	fence := "`"
	for strings.Contains(s, fence) {
		fence += "`"
	}
	s = strings.ReplaceAll(s, "|", `\|`)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		s = " " + s + " "
	}
	return fence + s + fence
}

// htmlEscape escapes the characters of s that HTML would read as markup.
func htmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// junitSuites and the types in them are the JUnit XML report reel test
// writes, as CI systems read it.
type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Time     seconds      `xml:"time,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Time     seconds     `xml:"time,attr"`
	Cases    []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name      string        `xml:"name,attr"`
	ClassName string        `xml:"classname,attr"`
	File      string        `xml:"file,attr"`
	Line      int           `xml:"line,attr,omitempty"`
	Time      seconds       `xml:"time,attr"`
	Failure   *junitFailure `xml:"failure"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Text    string `xml:",cdata"`
}

// seconds is a duration in a JUnit report, in seconds.
type seconds time.Duration

func (d seconds) MarshalText() ([]byte, error) { //nolint:unparam // An encoding.TextMarshaler.
	return fmt.Appendf(nil, "%.3f", time.Duration(d).Seconds()), nil
}

func (d *seconds) UnmarshalText(text []byte) error {
	f, err := strconv.ParseFloat(string(text), 64)
	*d = seconds(f * float64(time.Second))
	return err
}

// writeJUnit writes a JUnit XML report of results to the file path: a test
// case for each tape, named by its path, in one suite.
func writeJUnit(path string, results []tapeResult) error {
	suite := junitSuite{Name: "reel test", Tests: len(results)}
	for _, r := range results {
		c := junitCase{Name: r.path, ClassName: filepath.ToSlash(filepath.Dir(r.path)), File: r.path, Time: seconds(r.took)}
		if r.err != nil {
			suite.Failures++
			pos, cmd, msg := r.failure()
			c.Line = pos.Line
			first, _, _ := strings.Cut(msg, "\n")
			text := msg
			if cmd != "" {
				text = fmt.Sprintf("%s:%d: %s\n%s", pos.File, pos.Line, cmd, msg)
			}
			c.Failure = &junitFailure{Message: first, Type: "failure", Text: text}
		}
		suite.Time += c.Time
		suite.Cases = append(suite.Cases, c)
	}
	doc := junitSuites{Tests: suite.Tests, Failures: suite.Failures, Time: suite.Time, Suites: []junitSuite{suite}}
	var b bytes.Buffer
	b.WriteString(xml.Header)
	enc := xml.NewEncoder(&b)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("junit: %w", err)
	}
	b.WriteString("\n")
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil { //nolint:gosec // A report for CI to read.
		return fmt.Errorf("junit: %w", err)
	}
	return nil
}
