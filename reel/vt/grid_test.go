// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vt

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// TestScreenRowSameWords checks that a row is read again when what its cells
// stand for changes, but the words the emulator has for them do not.
func TestScreenRowSameWords(t *testing.T) {
	t.Parallel()
	const linkEnd = "\x1b]8;;\x1b\\"
	for _, tc := range []struct{ name, before, after string }{
		{"skin tone", "\x1b[?2027h👍🏻", "\r👍🏽"},
		{"combining accent", "e\u0301", "\re\u0300"},
		{"link", "\x1b]8;;http://a\x1b\\x" + linkEnd, "\r\x1b]8;;http://b\x1b\\x" + linkEnd},
		{"link id", "\x1b]8;id=1;http://a\x1b\\x" + linkEnd, "\r\x1b]8;id=2;http://a\x1b\\x" + linkEnd},
		{"style after erasing the line", "\x1b[31mx\x1b[m", "\r\x1b[2K\x1b[32mx\x1b[m"},
		{"style after erasing the screen", "\x1b[31mx\x1b[m", "\x1b[2J\x1b[H\x1b[32mx\x1b[m"},
		{"style on the alternate screen", "\x1b[31mx\x1b[m", "\x1b[?1049h\x1b[H\x1b[32mx\x1b[m"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			term, fresh := openTest(t, 8, 2), openTest(t, 8, 2)
			writeTerm(t, term, tc.before)
			old := term.Screen()
			writeTerm(t, term, tc.after)
			got := term.Screen()
			// The same output, on a terminal whose screen was not read between.
			writeTerm(t, fresh, tc.before+tc.after)
			want := fresh.Screen()

			if *want.CellAt(0, 0) == *old.CellAt(0, 0) {
				t.Fatalf("cell %+v is the same before and after", *old.CellAt(0, 0))
			}
			if !slices.Equal(got.cells, want.cells) {
				t.Errorf("cell = %+v, want %+v", *got.CellAt(0, 0), *want.CellAt(0, 0))
			}
			if got.Generation() == old.Generation() {
				t.Error("generation did not change")
			}
		})
	}
}

// TestScreenSameRepaint checks that writing the same cells again leaves the
// generation as it was, whatever the cells have.
func TestScreenSameRepaint(t *testing.T) {
	t.Parallel()
	term := openTest(t, 20, 2)
	const line = "\x1b[?2027h\x1b[Hab\x1b[1;32mcd\x1b[m👍🏽e\u0301\x1b]8;;http://a\x1b\\x\x1b]8;;\x1b\\"
	writeTerm(t, term, line)
	before := term.GridGeneration()
	writeTerm(t, term, line)
	if got := term.GridGeneration(); got != before {
		t.Errorf("generation = %d, want %d", got, before)
	}
}

// TestScreenStyleRuns checks each cell's style in a row where styles repeat,
// next to each other and apart.
func TestScreenStyleRuns(t *testing.T) {
	t.Parallel()
	term := openTest(t, 8, 1)
	writeTerm(t, term, "\x1b[31maa\x1b[1;32mbb\x1b[0mc\x1b[31ma\x1b[44m \x1b[0m")
	red, bold := Style{Fg: Indexed(1)}, Style{Fg: Indexed(2), Attrs: AttrBold}
	scr := term.Screen()
	for x, want := range []Style{red, red, bold, bold, {}, red, {Fg: Indexed(1), Bg: Indexed(4)}, {}} {
		if got := scr.CellAt(x, 0).Style; got != want {
			t.Errorf("style at %d = %+v, want %+v", x, got, want)
		}
	}
}

func BenchmarkRepaintStyled(b *testing.B) {
	line := "\x1b[1;32m" + strings.Repeat("x", 40) + "\x1b[0;44m" + strings.Repeat("y", 40) + "\x1b[m"
	screen := "\x1b[H" + strings.Repeat(line+"\r\n", 23) + line
	for _, bc := range []struct {
		name   string
		frames [2]string
	}{
		{"same", [2]string{screen, screen}},
		{"changed", [2]string{screen, strings.ReplaceAll(screen, "x", "z")}},
		{"one cell", [2]string{"\x1b[Hx", "\x1b[Hz"}},
	} {
		b.Run(bc.name, func(b *testing.B) {
			term, err := testRuntime.Open(context.Background(), 80, 24)
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = term.Close() })
			if _, err = term.Write([]byte(screen)); err != nil {
				b.Fatal(err)
			}
			_ = term.GridGeneration()
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				if _, err = term.Write([]byte(bc.frames[i%2])); err != nil {
					b.Fatal(err)
				}
				_ = term.GridGeneration()
			}
		})
	}
}
