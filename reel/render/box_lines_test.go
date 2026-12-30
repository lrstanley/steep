// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package render

import (
	"image"
	"image/color"
	"testing"
)

func TestBoxHalfLinesReachOnlyTheirEdges(t *testing.T) {
	t.Parallel()

	type edges struct{ left, right, up, down bool }
	tests := map[string]edges{
		"╴": {left: true}, "╸": {left: true},
		"╶": {right: true}, "╺": {right: true},
		"╵": {up: true}, "╹": {up: true},
		"╷": {down: true}, "╻": {down: true},
		"╼": {left: true, right: true}, "╾": {left: true, right: true},
		"╽": {up: true, down: true}, "╿": {up: true, down: true},
	}
	fg, bg, palette := blockTestPalette()
	for glyph, want := range tests {
		for _, size := range []int{12, 14, 20} {
			d := MustNew(WithScale(scaleFor(size)), palette)
			scr := blockRow(glyph, 1, fg, bg)
			img := drawNRGBA(t, d, scr)
			cell := d.layoutSnapshot(t, image.Point{}, scr).cellBounds(0, 0)

			ink, ok := inkBounds(img, cell, bg)
			if !ok {
				t.Fatalf("size=%d %s: no ink", size, glyph)
			}
			got := edges{
				left:  ink.Min.X == cell.Min.X,
				right: ink.Max.X == cell.Max.X,
				up:    ink.Min.Y == cell.Min.Y,
				down:  ink.Max.Y == cell.Max.Y,
			}
			if got != want {
				t.Errorf("size=%d %s: ink %v in cell %v reaches %+v, want %+v", size, glyph, ink, cell, got, want)
			}
			// A stroke is thin across its axis: no stub grows off it.
			if horizontal := want.left || want.right; horizontal && ink.Dy() > cell.Dy()/3 {
				t.Errorf("size=%d %s: ink %v is %d px tall in a %d px cell", size, glyph, ink, ink.Dy(), cell.Dy())
			} else if !horizontal && ink.Dx() > cell.Dx()/2 {
				t.Errorf("size=%d %s: ink %v is %d px wide in a %d px cell", size, glyph, ink, ink.Dx(), cell.Dx())
			}
		}
	}
}

// TestBoxStraightLinesFillLargeCells uses cells larger than the font's glyphs,
// so that a line only reaches both edges by being stretched.
func TestBoxStraightLinesFillLargeCells(t *testing.T) {
	t.Parallel()

	fg, bg, palette := blockTestPalette()
	d := MustNew(WithCellWidth(0.5), WithCellHeight(0.5), palette)
	for _, glyph := range []string{"─", "━", "═", "│", "┃", "║"} {
		scr := blockRow(glyph, 1, fg, bg)
		cell := d.layoutSnapshot(t, image.Point{}, scr).cellBounds(0, 0)
		ink, ok := inkBounds(drawNRGBA(t, d, scr), cell, bg)
		if !ok {
			t.Fatalf("%s: no ink", glyph)
		}
		if ink.Dx() != cell.Dx() && ink.Dy() != cell.Dy() {
			t.Errorf("%s: ink %v does not cross the cell %v", glyph, ink, cell)
		}
	}
}

func TestBoxDashedLinesKeepGaps(t *testing.T) {
	t.Parallel()

	fg, bg, palette := blockTestPalette()
	for _, glyph := range []string{"┄", "┈", "╌", "┅"} {
		d := MustNew(WithScale(scaleFor(20)), palette)
		scr := blockRow(glyph, 1, fg, bg)
		img := drawNRGBA(t, d, scr)
		cell := d.layoutSnapshot(t, image.Point{}, scr).cellBounds(0, 0)

		// Some row crosses ink, then a gap, then ink again. Gaps between small
		// dashes are antialiased, so ink is anything past halfway to fg.
		dashed := false
		for y := cell.Min.Y; y < cell.Max.Y && !dashed; y++ {
			runs := fgRuns(cell.Dx(), func(i int) bool {
				return int(img.NRGBAAt(cell.Min.X+i, y).R) > (int(fg.R)+int(bg.R))/2
			})
			dashed = len(runs) > 1
		}
		if !dashed {
			t.Errorf("%s: no row has more than one dash", glyph)
		}
	}
}

// TestBoxDrawingHasNoBlocks checks that strokes are never stretched into
// filled areas: no solid square in the cell is wider than half of it.
func TestBoxDrawingHasNoBlocks(t *testing.T) {
	t.Parallel()

	fg, bg, palette := blockTestPalette()
	for _, size := range []int{12, 14, 20} {
		d := MustNew(WithScale(scaleFor(size)), palette)
		for r := rune(0x2500); r <= 0x257F; r++ {
			scr := blockRow(string(r), 1, fg, bg)
			img := drawNRGBA(t, d, scr)
			cell := d.layoutSnapshot(t, image.Point{}, scr).cellBounds(0, 0)
			if _, ok := inkBounds(img, cell, bg); !ok {
				t.Errorf("size=%d %c (%U): no ink", size, r, r)
			}
			if side := largestSolidSquare(img, cell, fg, bg); side > cell.Dx()/2 {
				t.Errorf("size=%d %c (%U): solid %dx%d px area in a %v cell", size, r, r, side, side, cell.Size())
			}
		}
	}
}

// largestSolidSquare returns the side of the largest square in area that is
// all ink: past halfway from bg to fg, as stroke edges are antialiased.
func largestSolidSquare(img *image.NRGBA, area image.Rectangle, fg, bg color.NRGBA) int {
	largest := 0
	// row[i+1] is the side of the largest square whose bottom-right corner is
	// column i of the current row.
	row := make([]int, area.Dx()+1)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		diagonal := 0
		for i := range area.Dx() {
			above := row[i+1]
			if int(img.NRGBAAt(area.Min.X+i, y).R) > (int(fg.R)+int(bg.R))/2 {
				row[i+1] = min(diagonal, above, row[i]) + 1
			} else {
				row[i+1] = 0
			}
			largest = max(largest, row[i+1])
			diagonal = above
		}
	}
	return largest
}

func TestBoxDiagonalsStayThin(t *testing.T) {
	t.Parallel()

	fg, bg, palette := blockTestPalette()
	for _, size := range []int{12, 14, 20} {
		d := MustNew(WithScale(scaleFor(size)), palette)
		for _, glyph := range []string{"╱", "╲", "╳"} {
			scr := blockRow(glyph, 1, fg, bg)
			img := drawNRGBA(t, d, scr)
			cell := d.layoutSnapshot(t, image.Point{}, scr).cellBounds(0, 0)
			for y := cell.Min.Y; y < cell.Max.Y; y++ {
				for _, run := range fgRuns(cell.Dx(), func(i int) bool { return img.NRGBAAt(cell.Min.X+i, y) == fg }) {
					if n := run[1] - run[0]; n > cell.Dx()/2 {
						t.Errorf("size=%d %s: row %d has a %d px run in a %d px cell", size, glyph, y, n, cell.Dx())
					}
				}
			}
		}
	}
}
