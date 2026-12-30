// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package raster

import (
	"image"
	"image/color"
	"image/draw"

	"getsteep.dev/steep/reel/render/internal/alpha"
	"getsteep.dev/steep/reel/render/types"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

type boxGlyphMask struct {
	dr    image.Rectangle
	alpha *image.Alpha
}

// layoutSpriteMask returns the mask for glyphs that are drawn from the cell
// geometry (sprites, and box drawing built from the face's glyph) instead of
// straight from the font.
func layoutSpriteMask(ctx GlyphContext, layout *Layout) (boxGlyphMask, bool) {
	switch {
	case layout.Kind == KindSprite:
		return buildSpriteGlyphMask(layout.Area, layout.Cluster.Base)
	case layout.Kind == KindGrid && isBoxDrawingRune(layout.Cluster.Base):
		return buildBoxGlyphMask(layout.Face, layout.Dot, layout.Area, layout.Cluster.Base, ctx.Metrics())
	}
	return boxGlyphMask{}, false
}

func drawBoxGlyphMask(img draw.Image, fg color.NRGBA, m boxGlyphMask) {
	draw.DrawMask(img, m.dr, image.NewUniform(fg), image.Point{}, m.alpha, image.Point{}, draw.Over)
}

func isBoxDrawingRune(r rune) bool {
	return r >= 0x2500 && r <= 0x257F
}

// BoxStrokeAxis classifies box-drawing ink orientation for dilation.
type BoxStrokeAxis uint8

const (
	BoxStrokeHorizontal BoxStrokeAxis = iota
	BoxStrokeVertical
	BoxStrokeBoth
)

func boxStrokeAxisFromInk(ink image.Rectangle) BoxStrokeAxis {
	w, h := ink.Dx(), ink.Dy()
	if w >= h*2 {
		return BoxStrokeHorizontal
	}
	if h >= w*2 {
		return BoxStrokeVertical
	}
	return BoxStrokeBoth
}

// boxStrokeExtents names which cell edges a half line reaches.
type boxStrokeExtents struct {
	Right, Left, Down, Up bool
}

// boxHalfLine returns the edges a half line (U+2574 through U+257F) reaches
// and the axis it runs along. A half line stops at the cell center, so ink
// alone cannot tell which edge it points to. The light and heavy pairs reach
// both edges.
func boxHalfLine(r rune) (boxStrokeExtents, BoxStrokeAxis, bool) {
	switch r {
	case '╴', '╸':
		return boxStrokeExtents{Left: true}, BoxStrokeHorizontal, true
	case '╶', '╺':
		return boxStrokeExtents{Right: true}, BoxStrokeHorizontal, true
	case '╵', '╹':
		return boxStrokeExtents{Up: true}, BoxStrokeVertical, true
	case '╷', '╻':
		return boxStrokeExtents{Down: true}, BoxStrokeVertical, true
	case '╼', '╾':
		return boxStrokeExtents{Left: true, Right: true}, BoxStrokeHorizontal, true
	case '╽', '╿':
		return boxStrokeExtents{Up: true, Down: true}, BoxStrokeVertical, true
	}
	return boxStrokeExtents{}, 0, false
}

// boxStraightAxis returns the axis of a solid line that crosses the whole cell.
// The two strokes of a double line can be about as tall as they are wide, so
// ink alone cannot tell the axis.
func boxStraightAxis(r rune) (BoxStrokeAxis, bool) {
	switch r {
	case '─', '━', '═':
		return BoxStrokeHorizontal, true
	case '│', '┃', '║':
		return BoxStrokeVertical, true
	}
	return 0, false
}

// boxVerticalOverlapTop is the upward extension for straight vertical strokes so
// they meet font-only top-corner glyphs that stop slightly short of the cell bottom.
const boxVerticalOverlapTop = 1

func boxVerticalExtendMinY(area image.Rectangle) int {
	if area.Min.Y >= boxVerticalOverlapTop {
		return area.Min.Y - boxVerticalOverlapTop
	}
	return area.Min.Y
}

func extendBoxBothInk(area, ink image.Rectangle, ext boxStrokeExtents) image.Rectangle {
	out := ink
	if ext.Right {
		out.Max.X = area.Max.X
	}
	if ext.Left {
		out.Min.X = area.Min.X
	}
	if ext.Down {
		out.Max.Y = area.Max.Y
	}
	if ext.Up {
		out.Min.Y = area.Min.Y
	}
	return out
}

// ExtendBoxInkToEdges stretches the ink bounds of a straight line to the cell
// edges along axis.
func ExtendBoxInkToEdges(area, ink image.Rectangle, axis BoxStrokeAxis) image.Rectangle {
	if axis == BoxStrokeVertical {
		return image.Rect(ink.Min.X, boxVerticalExtendMinY(area), ink.Max.X, area.Max.Y)
	}
	return image.Rect(area.Min.X, ink.Min.Y, area.Max.X, ink.Max.Y)
}

// BoxGlyphDilateRadius returns horizontal and vertical dilation radii for box ink.
func BoxGlyphDilateRadius(axis BoxStrokeAxis, ink image.Rectangle, thickness int) (rx, ry int) {
	if thickness <= 0 {
		return 0, 0
	}
	w, h := ink.Dx(), ink.Dy()
	switch axis {
	case BoxStrokeHorizontal:
		return 0, (max(0, thickness-h) + 1) / 2
	case BoxStrokeVertical:
		return (max(0, thickness-w) + 1) / 2, 0
	case BoxStrokeBoth:
		return (max(0, thickness-w) + 1) / 2, (max(0, thickness-h) + 1) / 2
	}
	return 0, 0
}

func boxGlyphDilateRadius(axis BoxStrokeAxis, ink image.Rectangle, thickness int) (rx, ry int) {
	return BoxGlyphDilateRadius(axis, ink, thickness)
}

func buildBoxGlyphMask(face font.Face, dot fixed.Point26_6, area image.Rectangle, r rune, metrics types.Metrics) (boxGlyphMask, bool) {
	dr, mask, maskp, _, ok := face.Glyph(dot, r)
	if !ok || dr.Empty() || mask == nil {
		return boxGlyphMask{}, false
	}
	alphaImg := alpha.RasterGlyph(dr, mask, maskp)
	ink, ok := alpha.InkBounds(alphaImg)
	if !ok {
		return boxGlyphMask{}, false
	}

	thickness := metrics.BoxThickness.Int()
	ext, halfAxis, half := boxHalfLine(r)
	axis, straight := boxStraightAxis(r)

	// Only straight and half lines stretch to the cell edges. Everything else
	// renders the font shape: junctions meet the straight strokes around them,
	// dashed lines keep their gaps, and diagonals their slope.
	if !half && !straight {
		rx, ry := boxGlyphDilateRadius(boxStrokeAxisFromInk(ink), ink, thickness)
		var out boxGlyphMask
		if rx == 0 && ry == 0 {
			out = boxGlyphMask{dr: dr, alpha: alphaImg}
		} else {
			dilated := alpha.Dilate(alphaImg, rx, ry)
			out = boxGlyphMask{
				dr:    image.Rect(dr.Min.X-rx, dr.Min.Y-ry, dr.Max.X+rx, dr.Max.Y+ry),
				alpha: dilated,
			}
		}
		return out, true
	}

	absInk := ink.Add(dr.Min)
	var extendedInk image.Rectangle
	var extendedAlpha *image.Alpha
	if half {
		// A heavy half line can be about as wide as it is tall, so take the
		// axis from the rune. It also keeps dilation to the stroke's width.
		axis = halfAxis
		extendedInk = extendBoxBothInk(area, absInk, ext)
		extendedAlpha = extendBoxAlphaTowards(area, dr, alphaImg, ink, ext, extendedInk)
	} else {
		extendedInk = ExtendBoxInkToEdges(area, absInk, axis)
		extendedAlpha = extendBoxAlphaToEdges(area, dr, alphaImg, ink, axis, extendedInk)
	}

	localInk := extendedInk.Sub(extendedInk.Min)
	rx, ry := boxGlyphDilateRadius(axis, localInk, thickness)
	var out boxGlyphMask
	if rx == 0 && ry == 0 {
		out = boxGlyphMask{dr: extendedInk, alpha: extendedAlpha}
	} else {
		dilated := alpha.Dilate(extendedAlpha, rx, ry)
		out = boxGlyphMask{
			dr:    image.Rect(extendedInk.Min.X-rx, extendedInk.Min.Y-ry, extendedInk.Max.X+rx, extendedInk.Max.Y+ry),
			alpha: dilated,
		}
	}
	return out, true
}

func extendBoxAlphaToEdges(area, dr image.Rectangle, alphaImg *image.Alpha, ink image.Rectangle, axis BoxStrokeAxis, extendedInk image.Rectangle) *image.Alpha {
	absInk := ink.Add(dr.Min)
	out := image.NewAlpha(image.Rect(0, 0, extendedInk.Dx(), extendedInk.Dy()))

	if axis == BoxStrokeVertical {
		for x := absInk.Min.X; x < absInk.Max.X; x++ {
			a := boxColumnMaxAlpha(alphaImg, ink, x-dr.Min.X)
			for y := boxVerticalExtendMinY(area); y < area.Max.Y; y++ {
				boxSetAlpha(out, extendedInk, x, y, a)
			}
		}
		return out
	}
	for y := absInk.Min.Y; y < absInk.Max.Y; y++ {
		a := boxRowMaxAlpha(alphaImg, ink, y-dr.Min.Y)
		for x := area.Min.X; x < area.Max.X; x++ {
			boxSetAlpha(out, extendedInk, x, y, a)
		}
	}
	return out
}

// extendBoxAlphaTowards returns the glyph's ink over extendedInk, with its
// strokes extended to the cell edges ext names.
func extendBoxAlphaTowards(area, dr image.Rectangle, alphaImg *image.Alpha, ink image.Rectangle, ext boxStrokeExtents, extendedInk image.Rectangle) *image.Alpha {
	absInk := ink.Add(dr.Min)
	out := image.NewAlpha(image.Rect(0, 0, extendedInk.Dx(), extendedInk.Dy()))
	for y := ink.Min.Y; y < ink.Max.Y; y++ {
		for x := ink.Min.X; x < ink.Max.X; x++ {
			boxSetAlpha(out, extendedInk, x+dr.Min.X, y+dr.Min.Y, alphaImg.AlphaAt(x, y).A)
		}
	}
	if ext.Right {
		for y := absInk.Min.Y; y < absInk.Max.Y; y++ {
			a := boxRowMaxAlpha(alphaImg, ink, y-dr.Min.Y)
			for x := absInk.Max.X; x < area.Max.X; x++ {
				boxSetAlpha(out, extendedInk, x, y, a)
			}
		}
	}
	if ext.Left {
		for y := absInk.Min.Y; y < absInk.Max.Y; y++ {
			a := boxRowMaxAlpha(alphaImg, ink, y-dr.Min.Y)
			for x := area.Min.X; x < absInk.Min.X; x++ {
				boxSetAlpha(out, extendedInk, x, y, a)
			}
		}
	}
	if ext.Down {
		for x := absInk.Min.X; x < absInk.Max.X; x++ {
			a := boxColumnMaxAlpha(alphaImg, ink, x-dr.Min.X)
			for y := absInk.Max.Y; y < area.Max.Y; y++ {
				boxSetAlpha(out, extendedInk, x, y, a)
			}
		}
	}
	if ext.Up {
		for x := absInk.Min.X; x < absInk.Max.X; x++ {
			a := boxColumnMaxAlpha(alphaImg, ink, x-dr.Min.X)
			for y := area.Min.Y; y < absInk.Min.Y; y++ {
				boxSetAlpha(out, extendedInk, x, y, a)
			}
		}
	}
	return out
}

func boxSetAlpha(out *image.Alpha, bounds image.Rectangle, x, y int, a uint8) {
	alpha.SetMax(out, x-bounds.Min.X, y-bounds.Min.Y, a)
}

func boxRowMaxAlpha(alphaImg *image.Alpha, ink image.Rectangle, y int) uint8 {
	var maxA uint8
	for x := ink.Min.X; x < ink.Max.X; x++ {
		if a := alphaImg.AlphaAt(x, y).A; a > maxA {
			maxA = a
		}
	}
	return maxA
}

func boxColumnMaxAlpha(alphaImg *image.Alpha, ink image.Rectangle, x int) uint8 {
	var maxA uint8
	for y := ink.Min.Y; y < ink.Max.Y; y++ {
		if a := alphaImg.AlphaAt(x, y).A; a > maxA {
			maxA = a
		}
	}
	return maxA
}
