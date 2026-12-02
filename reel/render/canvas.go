// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package render

import (
	"image"
)

// maxFitTries bounds how many scales [Renderer.fitted] tries for a screen
// too large for the canvas. The first is nearly always the one.
const maxFitTries = 8

// SetCanvas sets the size of the image d draws every screen into, for a
// recording whose terminal changes size while its frames keep one size, such
// as that of its first. The zero size, the default, draws each screen at the
// size of its own image.
//
// A screen whose image is smaller than the canvas is drawn centered on it,
// with the backdrop filling the canvas and the shadow around the window, as
// a window resized on a desktop would be. One whose image is larger in
// either direction is drawn with smaller text, at about the largest scale
// it fits at, and centered the same way; when it fits at no font size, it
// is drawn at its own size. [Renderer.Layout] returns where each screen is
// drawn, and [Renderer.Draw] and [Renderer.Repaint] then take a destination
// at least the size of the canvas for a screen they place on it.
// [Renderer.Derive] does not copy the canvas.
func (d *Renderer) SetCanvas(size image.Point) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if size.X <= 0 || size.Y <= 0 {
		size = image.Point{}
	}
	if size != d.canvas {
		d.canvas = size
		d.frameReady = false
	}
}

// fitCache is the renderer [Renderer.fitted] built for the screen size and
// canvas of key, nil when the screen fits at no scale.
type fitCache struct {
	key fitKey
	r   *Renderer
}

type fitKey struct {
	canvas     image.Point
	cols, rows int
}

// place returns the layout of a cols by rows screen as d draws it: on the
// canvas, centered, when there is one and the screen's own image (its
// layout without a canvas) fits it, and otherwise that image.
// [Renderer.placeFrame] places a frame alike.
func (d *Renderer) place(cols, rows int) Layout {
	l := d.layout(cols, rows)
	size := l.Image.Size()
	if d.canvas == (image.Point{}) || size == d.canvas || size.X > d.canvas.X || size.Y > d.canvas.Y {
		return l
	}
	at := d.canvas.Sub(size).Div(2)
	l.Image = image.Rectangle{Max: d.canvas}
	l.Grid = l.Grid.Add(at)
	return l
}

// fitted returns the renderer that draws a cols by rows screen whose image is
// too large for the canvas: one configured as d is, at a smaller scale, with
// the same canvas. It is nil when there is no canvas, the image fits it, or
// it fits at no scale. It is built on first use, and kept until a screen of
// another size or another canvas needs one.
func (d *Renderer) fitted(cols, rows int) *Renderer {
	if d.canvas == (image.Point{}) {
		return nil
	}
	if size := d.layout(cols, rows).Image.Size(); size.X <= d.canvas.X && size.Y <= d.canvas.Y {
		return nil
	}
	key := fitKey{canvas: d.canvas, cols: cols, rows: rows}
	if d.fit.key == key {
		return d.fit.r
	}
	_ = d.closeFitted()
	d.fit = fitCache{key: key, r: d.fitRenderer(cols, rows)}
	return d.fit.r
}

// fitRenderer builds the renderer of [Renderer.fitted], or returns nil.
// The cells and what is sized by them scale, but the margin and padding do
// not, so each try scales the rest by how much too large it still is.
func (d *Renderer) fitRenderer(cols, rows int) *Renderer {
	fixed := 2 * (d.opts.Margin.Int() + d.opts.Padding.Int())
	room := d.canvas.Sub(image.Pt(fixed, fixed))
	if room.X <= 0 || room.Y <= 0 {
		return nil
	}
	c := &Renderer{opts: d.opts}
	scale, size := d.opts.Scale, d.layout(cols, rows).Image.Size()
	for range maxFitTries {
		k := min(float64(room.X)/float64(size.X-fixed), float64(room.Y)/float64(size.Y-fixed))
		// Cells are whole pixels, so a scale that should fit may round up
		// past it; each try is smaller than the last.
		scale *= min(k, 0.99)
		if scale < ScaleForFontSize(minFitFontPx) {
			break
		}
		c.opts.Scale, c.opts.ScaleSet = scale, true
		if err := c.buildRenderer(); err != nil {
			break
		}
		if size = c.layout(cols, rows).Image.Size(); size.X <= d.canvas.X && size.Y <= d.canvas.Y {
			c.canvas = d.canvas
			return c
		}
	}
	_ = c.Close()
	return nil
}

// closeFitted closes the renderer of [Renderer.fitted], if any.
func (d *Renderer) closeFitted() error {
	var err error
	if d.fit.r != nil {
		err = d.fit.r.Close()
	}
	d.fit = fitCache{}
	return err
}
