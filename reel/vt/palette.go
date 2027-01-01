// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vt

import (
	"bytes"
	"image/color"

	"getsteep.dev/steep/reel/vt/internal/wasmvt"
)

// Palette is a color for some of the 256 indexed colors. The zero value has
// none.
type Palette struct {
	set    [4]uint64
	colors [256]color.NRGBA
}

// Color returns the color at index i, and whether p has one. A nil p has
// none.
func (p *Palette) Color(i uint8) (color.NRGBA, bool) {
	if p == nil || p.set[i>>6]&(1<<(i&63)) == 0 {
		return color.NRGBA{}, false
	}
	return p.colors[i], true
}

// Set sets the color at index i, for building a palette. A palette from a
// [State] is shared and must not be changed.
func (p *Palette) Set(i uint8, c color.NRGBA) {
	p.set[i>>6] |= 1 << (i & 63)
	p.colors[i] = c
}

// samePalette reports whether a and b have the same colors.
func samePalette(a, b *Palette) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

// SetDefaultPalette sets the indexed colors the program has not set itself,
// which it is told when it asks with OSC 4 ; n ; ?. It replaces the last
// palette set here: an index p has no color for is the emulator's own, and
// nil clears them all. p is copied, and alpha is ignored. A color the program
// set with OSC 4 stays in front of the host's until the program resets it
// with OSC 104. An error, as when the emulator is out of memory, may leave
// the host's cleared.
//
// It does not change what is drawn. Cells hold the index, and [State.Palette]
// only the program's colors, so a drawer maps the rest with a palette of its
// own, which should have the same colors.
//
// The program is not told of a change. One that enabled mode 2031 may ask
// again after the report [Terminal.SetDefaultBackground] sends, so when
// changing both, set the palette first.
func (t *Terminal) SetDefaultPalette(p *Palette) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.idle {
		return errClosed
	}
	t.paletteFresh = false
	// Null is the emulator's own palette, which fills in what p leaves out.
	if err := t.mod.SetOption(t.term, wasmvt.TerminalOptionColorPalette, 0); err != nil || p == nil {
		return err
	}
	if err := t.mod.Get(t.term, wasmvt.TerminalDataColorPaletteDefault, t.scratch); err != nil {
		return err
	}
	rgb := t.mod.Slice(t.scratch, paletteSize)
	for i := range 256 {
		if c, ok := p.Color(uint8(i)); ok {
			rgb[i*3], rgb[i*3+1], rgb[i*3+2] = c.R, c.G, c.B
		}
	}
	return t.mod.SetOption(t.term, wasmvt.TerminalOptionColorPalette, t.scratch)
}

// paletteSize is the size of a GhosttyColorRgb[256] in bytes.
const paletteSize = 256 * wasmvt.SizeColorRgb

// paletteLocked returns the indexed colors the program set with OSC 4 and has
// not reset: those of the current palette that differ from the default one.
// It is nil when there are none, and t.palette while they are unchanged, so
// states share it.
func (t *Terminal) paletteLocked() *Palette {
	if t.paletteFresh {
		return t.palette
	}
	cur, def := t.scratch, t.scratch+paletteSize
	// Both reads always succeed: a palette is never unset.
	if t.mod.Get(t.term, wasmvt.TerminalDataColorPalette, cur) != nil ||
		t.mod.Get(t.term, wasmvt.TerminalDataColorPaletteDefault, def) != nil {
		return t.palette
	}
	t.paletteFresh = true
	a, b := t.mod.Slice(cur, paletteSize), t.mod.Slice(def, paletteSize)
	if bytes.Equal(a, b) {
		t.palette = nil
		return nil
	}
	var next Palette
	for i := range 256 {
		c, d := a[i*3:i*3+3], b[i*3:i*3+3]
		if c[0] != d[0] || c[1] != d[1] || c[2] != d[2] {
			next.Set(uint8(i), color.NRGBA{R: c[0], G: c[1], B: c[2], A: 0xff})
		}
	}
	if t.palette == nil || *t.palette != next {
		t.palette = new(Palette)
		*t.palette = next
	}
	return t.palette
}
