// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"getsteep.dev/steep/reel"
)

// TestCheck checks tapes as reel check does: every error and warning with
// its position, the test commands accepted, and nothing written.
func TestCheck(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	out := filepath.Join(dir, "out")
	test := write("test.tape", "Output \""+filepath.ToSlash(out)+"/test.gif\"\nType \"hi\" Enter\nSnapshot hi\n")
	warned := write("warned.tape", "Type \"hi\"\nSet Width 400\n")
	bad := write("bad.tape", "Type \"hi\"\nWait+Scren\nSnapshot \"a/b\"\n")

	tests := []struct {
		path   string
		strict bool
		ok     bool
		want   []string
	}{
		{path: test, ok: true},
		{path: warned, ok: true, want: []string{warned + ":2:5: warning: Set Width after the first command is ignored"}},
		{path: warned, strict: true, want: []string{warned + ":2:5: warning: "}},
		{path: bad, want: []string{
			bad + ":2:6: error: Wait+ expects Line or Screen",
			bad + `:3:10: error: the name of a Snapshot, "a/b", must be a file name`,
		}},
	}
	for _, tt := range tests {
		var b strings.Builder
		c := &CheckCmd{Strict: tt.strict}
		if ok := c.check(&b, sources{}, tt.path, reel.Limits{}); ok != tt.ok {
			t.Errorf("check %s strict=%v = %v, want %v\n%s", tt.path, tt.strict, ok, tt.ok, b.String())
		}
		for _, want := range tt.want {
			if !strings.Contains(b.String(), want) {
				t.Errorf("check %s printed:\n%s\nwant %q", tt.path, b.String(), want)
			}
		}
		if len(tt.want) == 0 && b.Len() > 0 {
			t.Errorf("check %s printed:\n%s\nwant nothing", tt.path, b.String())
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("check created out/: %v", err)
	}
}
