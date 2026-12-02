// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package render

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"getsteep.dev/steep/reel/vt"
)

// canvasFor returns the canvas of a cols by rows screen drawn by d.
func canvasFor(d *Renderer, cols, rows int) image.Point {
	return d.Layout(cols, rows).Image.Size()
}

// TestCanvasPlacesSmallerScreen checks that a screen smaller than the canvas
// is drawn as at its own size, centered on the canvas, with the backdrop
// filling the rest.
func TestCanvasPlacesSmallerScreen(t *testing.T) {
	t.Parallel()
	back := color.NRGBA{R: 0x30, G: 0x60, B: 0x90, A: 0xff}
	opts := []Option{WithMargin(6), WithPadding(4), WithWindowChrome(true), WithBackdrop(Solid(back))}
	d := MustNew(opts...)
	defer d.Close()
	scr := vt.NewBuffer(8, 2)
	putText(scr, 0, 0, "hi there", vt.Style{})
	own := drawNRGBA(t, d, scr)
	ownLayout := d.Layout(8, 2)

	canvas := canvasFor(d, 20, 6)
	d.SetCanvas(canvas)
	l := d.Layout(8, 2)
	at := canvas.Sub(own.Rect.Size()).Div(2)
	if l.Image != (image.Rectangle{Max: canvas}) {
		t.Fatalf("Layout image = %v, want the canvas %v", l.Image, canvas)
	}
	if want := ownLayout.Grid.Add(at); l.Grid != want || l.Cell != ownLayout.Cell {
		t.Fatalf("Layout grid, cell = %v, %v, want %v, %v", l.Grid, l.Cell, want, ownLayout.Cell)
	}
	if got := d.Layout(20, 6); got.Image.Size() != canvas || got.Grid != MustNew(opts...).Layout(20, 6).Grid {
		t.Errorf("the canvas's own size is laid out as %+v, want as without a canvas", got)
	}

	img := image.NewNRGBA(l.Image)
	d.Draw(img, scr, focused, 0)
	for y := range canvas.Y {
		for x := range canvas.X {
			want := back
			if p := image.Pt(x, y).Sub(at); p.In(own.Rect) {
				want = own.NRGBAAt(p.X, p.Y)
			}
			if got := img.NRGBAAt(x, y); got != want {
				t.Fatalf("pixel %d,%d = %v, want %v", x, y, got, want)
			}
		}
	}

	d.SetCanvas(image.Point{})
	if got := drawNRGBA(t, d, scr); !bytes.Equal(got.Pix, own.Pix) || got.Rect != own.Rect {
		t.Error("without the canvas, the screen is not drawn at its own size again")
	}
}

// TestCanvasBackdropSeamless checks that a gradient backdrop and the shadow
// are drawn for the canvas around a smaller window: away from the window,
// the canvas is the backdrop of an image of its size.
func TestCanvasBackdropSeamless(t *testing.T) {
	t.Parallel()
	d := MustNew(WithMargin(10), WithBorderRadius(4), WithShadow(0, 3, 4, nil),
		WithBackdrop(LinearGradient(135, color.NRGBA{R: 0xff, A: 0xff}, color.NRGBA{B: 0xff, A: 0xff})))
	defer d.Close()
	canvas := canvasFor(d, 24, 8)
	d.SetCanvas(canvas)
	backdrop := image.NewNRGBA(image.Rectangle{Max: canvas})
	d.Underlay(backdrop, backdrop.Rect)

	scr := vt.NewBuffer(6, 2)
	l := d.Layout(6, 2)
	img := image.NewNRGBA(l.Image)
	d.Draw(img, scr, focused, 0)
	// The window with its shadow, which reaches a little past it.
	win := l.Grid.Inset(-d.opts.Padding.Int() - 12)
	for y := range canvas.Y {
		for x := range canvas.X {
			if image.Pt(x, y).In(win) {
				continue
			}
			if got, want := img.NRGBAAt(x, y), backdrop.NRGBAAt(x, y); got != want {
				t.Fatalf("pixel %d,%d = %v, want the canvas's backdrop %v", x, y, got, want)
			}
		}
	}
	// The shadow is under the window, not where it would be at its own size.
	below := image.Pt((l.Grid.Min.X+l.Grid.Max.X)/2, l.Grid.Max.Y+d.opts.Padding.Int()+2)
	if img.NRGBAAt(below.X, below.Y) == backdrop.NRGBAAt(below.X, below.Y) {
		t.Errorf("no shadow below the window at %v", below)
	}
}

// TestCanvasFitsLargerScreen checks that a screen larger than the canvas is
// drawn with smaller cells, centered, on an image of the canvas's size.
func TestCanvasFitsLargerScreen(t *testing.T) {
	t.Parallel()
	back := color.NRGBA{R: 0x30, G: 0x60, B: 0x90, A: 0xff}
	bg := color.NRGBA{R: 0x10, G: 0x10, B: 0x10, A: 0xff}
	d := MustNew(WithMargin(6), WithPadding(4), WithBackdrop(Solid(back)), WithPalette(Palette{DefaultBackground: bg}))
	defer d.Close()
	base := d.Layout(1, 1).Cell
	canvas := canvasFor(d, 20, 6)
	d.SetCanvas(canvas)

	for _, size := range []image.Point{{40, 6}, {20, 12}, {50, 30}} {
		l := d.Layout(size.X, size.Y)
		if l.Image != (image.Rectangle{Max: canvas}) {
			t.Fatalf("%v: Layout image = %v, want the canvas %v", size, l.Image, canvas)
		}
		if l.Cell.X >= base.X || l.Cell.Y >= base.Y || l.Scale >= d.Metrics().Scale {
			t.Errorf("%v: cell %v at scale %v, want smaller than %v at %v", size, l.Cell, l.Scale, base, d.Metrics().Scale)
		}
		if !l.Grid.In(l.Image) || l.Grid.Size() != image.Pt(size.X*l.Cell.X, size.Y*l.Cell.Y) {
			t.Errorf("%v: grid %v of %v cells is not within %v", size, l.Grid, l.Cell, l.Image)
		}
		// Centered, to within the pixel the halves round to.
		left, right := l.Grid.Min.X, canvas.X-l.Grid.Max.X
		top, bottom := l.Grid.Min.Y, canvas.Y-l.Grid.Max.Y
		if abs(left-right) > 1 || abs(top-bottom) > 1 {
			t.Errorf("%v: grid %v is not centered on %v", size, l.Grid, canvas)
		}
		img := image.NewNRGBA(l.Image)
		d.Draw(img, vt.NewBuffer(size.X, size.Y), focused, 0)
		if got := img.NRGBAAt(l.Grid.Min.X+1, l.Grid.Min.Y+1); got != bg {
			t.Errorf("%v: grid = %v, want the background %v", size, got, bg)
		}
		if got := img.NRGBAAt(0, 0); got != back {
			t.Errorf("%v: corner = %v, want the backdrop %v", size, got, back)
		}
	}
}

func abs(n int) int { return max(n, -n) }

// TestCanvasIncremental checks that drawing through a resize and back with a
// canvas comes out as a fresh draw of each frame, so the frame cache stays
// right for frames of one size and is not taken for one of another.
func TestCanvasIncremental(t *testing.T) {
	t.Parallel()
	opts := []Option{
		WithMargin(8), WithWindowChrome(true), WithShadow(0, 2, 3, nil),
		WithBackdrop(LinearGradient(90, color.NRGBA{G: 0x80, A: 0xff}, color.NRGBA{R: 0x80, A: 0xff})),
	}
	d := MustNew(opts...)
	defer d.Close()
	canvas := canvasFor(d, 12, 4)
	d.SetCanvas(canvas)

	big := vt.NewBuffer(12, 4)
	small := vt.NewBuffer(6, 2)
	large := vt.NewBuffer(16, 5)
	steps := []struct {
		scr  *vt.Buffer
		text string
		row  int
	}{
		{big, "one", 0},
		{big, "two", 1},
		{small, "small", 0},
		{small, "again", 1},
		{large, "large", 2},
		{large, "wider", 3},
		{big, "back", 2},
		{big, "more", 3},
	}
	for i, s := range steps {
		s.scr.ClearDirty()
		putText(s.scr, 0, s.row, s.text, vt.Style{})
		got := drawNRGBA(t, d, s.scr)
		fresh := MustNew(opts...)
		fresh.SetCanvas(canvas)
		want := drawNRGBA(t, fresh, s.scr)
		_ = fresh.Close()
		if got.Rect != want.Rect || !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("step %d (%dx%d %q): the incremental draw differs from a fresh one", i, s.scr.Width(), s.scr.Height(), s.text)
		}
	}
}
