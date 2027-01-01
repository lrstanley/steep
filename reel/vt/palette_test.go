// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vt

import (
	"fmt"
	"image/color"
	"testing"
)

// builtinRed is the emulator's own color 1, as OSC 4 replies with it.
const builtinRed = "cccc/6666/6666"

// testPalette returns a palette with c at each of the indexes.
func testPalette(c color.NRGBA, indexes ...uint8) *Palette {
	p := new(Palette)
	for _, i := range indexes {
		p.Set(i, c)
	}
	return p
}

// setDefaultPalette sets p on term.
func setDefaultPalette(t *testing.T, term *Terminal, p *Palette) {
	t.Helper()
	if err := term.SetDefaultPalette(p); err != nil {
		t.Fatal(err)
	}
}

// wantIndexed checks the color that term replies with for index i, as the
// rgb: value of its OSC 4 reply.
func wantIndexed(t *testing.T, term *Terminal, i int, want string) {
	t.Helper()
	reply, err := term.WriteReplies(fmt.Appendf(nil, "\x1b]4;%d;?\x07", i))
	if err != nil {
		t.Fatal(err)
	}
	if want = fmt.Sprintf("\x1b]4;%d;rgb:%s\x07", i, want); string(reply) != want {
		t.Errorf("OSC 4 query reply = %q, want %q", reply, want)
	}
}

// TestSetDefaultPalette checks that a program is told the host's indexed
// colors, and the emulator's own for those the host didn't set, as the host
// changes and clears them.
func TestSetDefaultPalette(t *testing.T) {
	t.Parallel()
	term := openTest(t, 8, 2)
	wantIndexed(t, term, 1, builtinRed)

	p := testPalette(color.NRGBA{R: 0xf7, G: 0x76, B: 0x8e, A: 0xff}, 1, 255)
	setDefaultPalette(t, term, p)
	// The terminal has its own copy.
	p.Set(1, color.NRGBA{A: 0xff})
	wantIndexed(t, term, 1, "f7f7/7676/8e8e")
	wantIndexed(t, term, 255, "f7f7/7676/8e8e")
	wantIndexed(t, term, 16, "0000/0000/0000")
	wantIndexed(t, term, 231, "ffff/ffff/ffff")
	if got := term.State().Palette; got != nil {
		t.Errorf("State.Palette with only host colors = %q, want nil", paletteVT(got))
	}

	// A new palette replaces the last one rather than adding to it.
	setDefaultPalette(t, term, testPalette(color.NRGBA{G: 0xff, A: 0xff}, 2))
	wantIndexed(t, term, 1, builtinRed)
	wantIndexed(t, term, 2, "0000/ffff/0000")

	// A full reset, of the program or the host, keeps it.
	writeTerm(t, term, "\x1bc")
	wantIndexed(t, term, 2, "0000/ffff/0000")
	if err := term.Reset(); err != nil {
		t.Fatal(err)
	}
	wantIndexed(t, term, 2, "0000/ffff/0000")

	for _, empty := range []*Palette{nil, new(Palette)} {
		setDefaultPalette(t, term, testPalette(color.NRGBA{B: 0xff, A: 0xff}, 1))
		wantIndexed(t, term, 1, "0000/0000/ffff")
		setDefaultPalette(t, term, empty)
		wantIndexed(t, term, 1, builtinRed)
	}
}

// TestSetDefaultPaletteProgramColors checks that a color the program set
// wins over the host's, through changes of it, until OSC 104 goes back to
// the host's current one, and that State.Palette has only the program's.
func TestSetDefaultPaletteProgramColors(t *testing.T) {
	t.Parallel()
	term := openTest(t, 8, 2)
	mine := color.NRGBA{R: 1, G: 2, B: 3, A: 0xff}
	red, blue := color.NRGBA{R: 0xff, A: 0xff}, color.NRGBA{B: 0xff, A: 0xff}
	checkState := func(want *Palette) {
		t.Helper()
		if got := term.State().Palette; !samePalette(got, want) {
			t.Errorf("State.Palette = %q, want %q", paletteVT(got), paletteVT(want))
		}
	}

	setDefaultPalette(t, term, testPalette(red, 1, 2))
	writeTerm(t, term, "\x1b]4;1;#010203\x07")
	wantIndexed(t, term, 1, "0101/0202/0303")
	wantIndexed(t, term, 2, "ffff/0000/0000")
	checkState(testPalette(mine, 1))

	// State is read again right after each change, with no write between.
	setDefaultPalette(t, term, testPalette(blue, 1, 2))
	checkState(testPalette(mine, 1))
	wantIndexed(t, term, 1, "0101/0202/0303")
	wantIndexed(t, term, 2, "0000/0000/ffff")

	// State leaves the program's color out while the host's is the same. It
	// is back once they differ, since it is still the program's.
	setDefaultPalette(t, term, testPalette(mine, 1))
	checkState(nil)
	setDefaultPalette(t, term, testPalette(blue, 1))
	checkState(testPalette(mine, 1))
	wantIndexed(t, term, 1, "0101/0202/0303")

	writeTerm(t, term, "\x1b]104;1\x07")
	wantIndexed(t, term, 1, "0000/0000/ffff")
	checkState(nil)

	// Clearing the host's leaves the program's.
	writeTerm(t, term, "\x1b]4;1;#010203\x07")
	setDefaultPalette(t, term, nil)
	checkState(testPalette(mine, 1))
	wantIndexed(t, term, 1, "0101/0202/0303")
	writeTerm(t, term, "\x1b]104\x07")
	wantIndexed(t, term, 1, builtinRed)
}

// TestSetDefaultPaletteSnapshot checks that a restore brings back the host's
// palette and the program's colors over it, on the same terminal and on
// another.
func TestSetDefaultPaletteSnapshot(t *testing.T) {
	t.Parallel()
	term, other := openTest(t, 8, 2), openTest(t, 8, 2)
	red, blue := color.NRGBA{R: 0xff, A: 0xff}, color.NRGBA{B: 0xff, A: 0xff}
	setDefaultPalette(t, term, testPalette(red, 1, 2))
	writeTerm(t, term, "\x1b]4;1;#010203\x07")
	snap, err := term.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for _, to := range []*Terminal{term, other} {
		setDefaultPalette(t, to, testPalette(blue, 1, 2, 3))
		if err = to.Restore(snap); err != nil {
			t.Fatal(err)
		}
		if got := to.State().Palette; !samePalette(got, testPalette(color.NRGBA{R: 1, G: 2, B: 3, A: 0xff}, 1)) {
			t.Errorf("State.Palette after a restore = %q", paletteVT(got))
		}
		wantIndexed(t, to, 1, "0101/0202/0303")
		wantIndexed(t, to, 2, "ffff/0000/0000")
		wantIndexed(t, to, 3, "f0f0/c6c6/7474")
		writeTerm(t, to, "\x1b]104\x07")
		wantIndexed(t, to, 1, "ffff/0000/0000")
		// It can still be changed and cleared.
		setDefaultPalette(t, to, nil)
		wantIndexed(t, to, 1, builtinRed)
	}
}
