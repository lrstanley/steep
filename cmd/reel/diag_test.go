// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"getsteep.dev/steep/cmd/reel/internal/tape"
)

// TestDiagnostics checks how tape errors are written: the position first,
// then the line with a caret under the column, past tabs and wide
// characters, and plain text to a writer that is not a terminal.
func TestDiagnostics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.tape")
	if err := os.WriteFile(path, []byte("Type \"hi\"\r\n\tTyp \"x\"\n# 日本 Foo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := func(line, col int, msg string) *tape.Error {
		return &tape.Error{Pos: tape.Pos{File: path, Line: line, Col: col}, Err: errors.New(msg)}
	}
	tests := []struct {
		err  error
		want string
	}{
		{at(1, 6, "one"), path + ":1:6: error: one\n  1 | Type \"hi\"\n    |      ^\n"},
		{at(2, 2, "two"), path + ":2:2: error: two\n  2 | \tTyp \"x\"\n    | \t^\n"},
		{at(3, 10, "three"), path + ":3:10: error: three\n  3 | # 日本 Foo\n    |        ^\n"},
		{at(9, 1, "past the end"), path + ":9:1: error: past the end\n"},
		{&tape.Error{Pos: tape.Pos{Line: 1, Col: 1}, Err: errors.New("no file")}, path + ":1:1: error: no file\n  1 | Type \"hi\"\n    | ^\n"},
		{&tape.Error{Err: errors.New("no position")}, path + ": error: no position\n"},
		{errors.New("plain"), path + ": error: plain\n"},
		{errors.New("tape: no room"), path + ": error: no room\n"},
	}
	for _, tt := range tests {
		var b strings.Builder
		writeDiagnostic(&b, sources{}, path, "error", tt.err)
		if b.String() != tt.want {
			t.Errorf("writeDiagnostic(%v) =\n%s\nwant\n%s", tt.err, b.String(), tt.want)
		}
	}
}

// TestWriteError checks that main writes each tape error it fails with on
// its own line, quoting the tape, and any other error as it is.
func TestWriteError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.tape")
	if err := os.WriteFile(path, []byte("Typ\nSet Foo 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pos := func(line, col int) tape.Pos { return tape.Pos{File: path, Line: line, Col: col} }
	var b strings.Builder
	writeError(&b, errors.Join(&tape.Error{Pos: pos(1, 1), Err: errors.New("one")}, &tape.Error{Pos: pos(2, 5), Err: errors.New("two")}))
	want := "error: tape: " + path + ":1:1: one\n  1 | Typ\n    | ^\n" +
		"error: tape: " + path + ":2:5: two\n  2 | Set Foo 1\n    |     ^\n"
	if b.String() != want {
		t.Errorf("writeError =\n%s\nwant\n%s", b.String(), want)
	}
	b.Reset()
	writeError(&b, errors.Join(&tape.Error{Pos: pos(1, 1), Err: errors.New("one")}, errors.New("other")))
	if want = "error: tape: " + path + ":1:1: one\nother\n"; b.String() != want {
		t.Errorf("writeError =\n%s\nwant\n%s", b.String(), want)
	}
}
