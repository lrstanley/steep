// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sink

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"testing"
	"time"

	"getsteep.dev/steep/reel/sink/internal/testutil"
)

// playGIF returns each frame of g as a viewer shows it, applying each
// frame's disposal before the next is drawn, with the background as
// transparent, as browsers do.
func playGIF(g *gif.GIF) []*image.NRGBA {
	screen := image.Rect(0, 0, g.Config.Width, g.Config.Height)
	canvas := image.NewNRGBA(screen)
	var shown []*image.NRGBA
	for i, img := range g.Image {
		before := cloneNRGBA(canvas)
		draw.Draw(canvas, img.Rect, img, img.Rect.Min, draw.Over)
		shown = append(shown, cloneNRGBA(canvas))
		switch g.Disposal[i] {
		case gif.DisposalBackground:
			draw.Draw(canvas, img.Rect, image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = before
		}
	}
	return shown
}

// TestGIFTurnsTransparent checks that a frame transparent where the one
// before was opaque shows as transparent there, as a smaller frame placed on
// the canvas is around it, with and without dirty rects.
func TestGIFTurnsTransparent(t *testing.T) {
	t.Parallel()
	red := color.NRGBA{R: 0xff, A: 0xff}
	blue := color.NRGBA{B: 0xff, A: 0xff}
	full := solidNRGBA(40, 20, red)
	marked := cloneNRGBA(full)
	testutil.PaintRect(marked, image.Rect(2, 2, 4, 4), blue)
	// A cursor-sized change, which dirty rects draw as an overlay that is
	// restored after.
	frames := []*image.NRGBA{
		full,
		marked,
		solidNRGBA(20, 10, blue), // centered, transparent around
		solidNRGBA(20, 10, red),
		full,
		solidNRGBA(10, 4, red),
	}
	for _, opt := range []OptimizeFlags{OptimizeAll, OptimizeFrames, OptimizeNone} {
		var buf bytes.Buffer
		enc, err := NewGIF(&buf, WithOptimize(opt))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range frames {
			if err = enc.WriteFrame(Frame{Image: f, Delay: 100 * time.Millisecond}); err != nil {
				t.Fatal(err)
			}
		}
		if err = enc.Close(); err != nil {
			t.Fatal(err)
		}
		g, err := gif.DecodeAll(&buf)
		if err != nil {
			t.Fatal(err)
		}
		shown := playGIF(g)
		if len(shown) != len(frames) {
			t.Fatalf("optimize %v: %d frames shown, want %d", opt, len(shown), len(frames))
		}
		for i, f := range frames {
			want := image.NewNRGBA(full.Rect)
			new(placer).place(want, f)
			for y := range want.Rect.Dy() {
				for x := range want.Rect.Dx() {
					got, w := shown[i].NRGBAAt(x, y), want.NRGBAAt(x, y)
					if got.A != w.A || w.A != 0 && got != w {
						t.Fatalf("optimize %v: frame %d at %d,%d = %v, want %v", opt, i, x, y, got, w)
					}
				}
			}
		}
	}
}
