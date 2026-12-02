// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"getsteep.dev/steep/cmd/reel/internal/tape"
)

// reportResults are a passing tape, and two failing ones: at a command,
// with a long message, and without a position.
func reportResults(t *testing.T) []tapeResult {
	t.Helper()
	dir := t.TempDir()
	failing := filepath.Join(dir, "fail.tape")
	if err := os.WriteFile(failing, []byte("Type \"x\"\n  Assert@1s \"a|b\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	long := "assertion failed: <a|b> did not show\nthe screen was:\n" + strings.Repeat("row\n", 50) + "```"
	return []tapeResult{
		{path: filepath.Join(dir, "ok.tape"), took: 1500 * time.Millisecond},
		{path: failing, took: 2 * time.Second, err: &tape.Error{Pos: tape.Pos{File: failing, Line: 2, Col: 3}, Err: errors.New(long)}},
		{path: "missing.tape", took: 0, err: errors.New("open missing.tape: no such file")},
	}
}

func TestWriteSummary(t *testing.T) {
	t.Parallel()
	results := reportResults(t)
	path := filepath.Join(t.TempDir(), "summary.md")
	if err := os.WriteFile(path, []byte("# Earlier\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeSummary(path, results); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{
		"# Earlier\n## reel test\n\n1 passed, 2 failed\n",
		"| ✅ | " + results[0].path + " | 1.5s | | |\n",
		"| ❌ | " + results[1].path + " | 2s | " + results[1].path + `:2 ` + "`" + `Assert@1s "a\|b"` + "`" + ` | assertion failed: &lt;a\|b&gt; did not show |`,
		"| ❌ | missing.tape | 0s | | open missing.tape: no such file |\n",
		"<details><summary>" + results[1].path + "</summary>\n\n````text\nassertion failed: <a|b> did not show\nthe screen was:\nrow\n",
		"row\n... 13 more lines\n````\n\n</details>\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("summary has no %q:\n%s", want, got)
		}
	}
}

func TestWriteJUnit(t *testing.T) {
	t.Parallel()
	results := reportResults(t)
	path := filepath.Join(t.TempDir(), "junit.xml")
	if err := writeJUnit(path, results); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc junitSuites
	if err = xml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Tests != 3 || doc.Failures != 2 || len(doc.Suites) != 1 || len(doc.Suites[0].Cases) != 3 {
		t.Fatalf("report = %+v", doc)
	}
	if !strings.Contains(string(b), `time="3.500"`) {
		t.Errorf("report has no total time of 3.500s:\n%s", b)
	}
	pass, fail, other := doc.Suites[0].Cases[0], doc.Suites[0].Cases[1], doc.Suites[0].Cases[2]
	if pass.Failure != nil || pass.Name != results[0].path || pass.ClassName != filepath.ToSlash(filepath.Dir(results[0].path)) {
		t.Errorf("passing case = %+v", pass)
	}
	if fail.Failure == nil || fail.Line != 2 || fail.Failure.Message != "assertion failed: <a|b> did not show" ||
		!strings.HasPrefix(fail.Failure.Text, results[1].path+`:2: Assert@1s "a|b"`+"\nassertion failed:") {
		t.Errorf("failing case = %+v", fail)
	}
	if other.Failure == nil || other.Line != 0 || other.Failure.Text != "open missing.tape: no such file" {
		t.Errorf("case without a position = %+v", other)
	}
}
