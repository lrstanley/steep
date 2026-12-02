// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sink

import (
	"image"
	"math"

	xdraw "golang.org/x/image/draw"
)

// placer places frames that are not the canvas's size on it, keeping the
// image it scales them in, and the scaler for their size, between frames.
type placer struct {
	scaled *image.RGBA
	scaler xdraw.Scaler
	from   image.Point
}

// place draws src onto dst, a canvas of another size, as the GIF and video
// sinks place a frame that is not the canvas's size: centered, scaled down
// to fit when it is larger in either direction, keeping its shape, and with
// the rest of dst transparent. dst must start at the origin and be tightly
// packed.
func (p *placer) place(dst *image.NRGBA, src image.Image) {
	clear(dst.Pix)
	sb := src.Bounds()
	r := placeRect(dst.Rect.Size(), sb.Size())
	if r.Size() == sb.Size() {
		s := asNRGBA(src)
		w := r.Dx() * 4
		for y := range r.Dy() {
			si := s.PixOffset(sb.Min.X, sb.Min.Y+y)
			copy(dst.Pix[dst.PixOffset(r.Min.X, r.Min.Y+y):][:w], s.Pix[si:si+w])
		}
		return
	}
	// x/image/draw is fast into premultiplied RGBA, so the frame is scaled
	// there and converted once.
	if p.scaled == nil || p.scaled.Rect.Size() != r.Size() || p.from != sb.Size() {
		p.scaled = image.NewRGBA(image.Rectangle{Max: r.Size()})
		p.scaler = xdraw.CatmullRom.NewScaler(r.Dx(), r.Dy(), sb.Dx(), sb.Dy())
		p.from = sb.Size()
	}
	scaled := p.scaled
	p.scaler.Scale(scaled, scaled.Rect, src, sb, xdraw.Src, nil)
	for y := range r.Dy() {
		row := dst.Pix[dst.PixOffset(r.Min.X, r.Min.Y+y):][:r.Dx()*4]
		in := scaled.Pix[y*scaled.Stride:][:len(row)]
		for i := 0; i < len(row); i += 4 {
			switch a := in[i+3]; a {
			case 0:
			case 0xff:
				copy(row[i:i+4], in[i:i+4])
			default:
				for c := range 3 {
					// The filter may leave a channel above alpha.
					row[i+c] = uint8(min(0xff, (uint32(in[i+c])*0xff+uint32(a)/2)/uint32(a))) //nolint:gosec // <= 0xff.
				}
				row[i+3] = a
			}
		}
	}
}

// placeRect is where [placer.place] draws a frame of size on a canvas of
// canvas: centered, and scaled down to fit, keeping its shape, when it is
// larger in either direction.
func placeRect(canvas, size image.Point) image.Rectangle {
	if size.X > canvas.X || size.Y > canvas.Y {
		k := min(float64(canvas.X)/float64(size.X), float64(canvas.Y)/float64(size.Y))
		size = image.Pt(
			min(canvas.X, max(1, int(math.Round(float64(size.X)*k)))),
			min(canvas.Y, max(1, int(math.Round(float64(size.Y)*k)))),
		)
	}
	at := canvas.Sub(size).Div(2)
	return image.Rectangle{Min: at, Max: at.Add(size)}
}
