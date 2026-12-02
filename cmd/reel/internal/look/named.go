// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package look

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"

	"getsteep.dev/steep/reel/render"
	"github.com/lucasb-eyer/go-colorful"
)

// baseFontSize is the renderer's default font size in pixels, which a
// named look's sizes are for when no font size is given.
const baseFontSize = 18.0

// named are the named looks (see [Look.Base]), each made for a palette and a
// font size in pixels.
var named = map[string]func(pal render.Palette, fontSize float64) Look{
	// bare is the terminal alone: no window bar, padding, margin, rounded
	// corners, or shadow.
	"bare": func(render.Palette, float64) Look {
		return Look{
			Padding: new(0), Margin: new(0), BorderRadius: new(0),
			WindowBar: new(false), Shadow: new(none),
		}
	},
	// default sets nothing, so it is reel's defaults, or VHS's for a tape.
	"default": func(render.Palette, float64) Look { return Look{} },
	// framed is a window with a bar and rounded corners, casting a shadow
	// onto a gradient of the theme's background.
	"framed": func(pal render.Palette, fontSize float64) Look {
		em := func(n float64) *int { return new(int(math.Round(n * fontSize))) }
		bd := deriveBackdrop(pal)
		return Look{
			WindowBar: new(true), Padding: em(1), Margin: em(2.5), BorderRadius: em(0.5),
			Backdrop: new(bd.gradient()),
			Shadow:   new(fmt.Sprintf("0 %d %d %s", *em(0.6), *em(1.6), bd.shadowHex())),
		}
	},
}

// Names returns the names of the named looks, sorted.
func Names() []string {
	names := make([]string, 0, len(named))
	for name := range named {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// lookupNamed returns the named look called name, in any case.
func lookupNamed(name string) (func(render.Palette, float64) Look, error) {
	fn, ok := named[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return nil, fmt.Errorf("unknown look %q, want one of %s", name, strings.Join(Names(), ", "))
	}
	return fn, nil
}

// Resolve returns l over the named look its Base picks, made for l's theme
// and a font of fontSize pixels, or of the renderer's default size when it
// is zero. What l sets wins over the named look, whichever layer set it.
// The result has no Base, so resolving it again changes nothing.
func (l Look) Resolve(fontSize float64) (Look, error) {
	if l.Base == nil {
		return l, nil
	}
	fn, err := lookupNamed(*l.Base)
	if err != nil {
		return l, err
	}
	pal, _, err := l.Palette()
	if err != nil {
		return l, err
	}
	if fontSize <= 0 {
		fontSize = baseFontSize
	}
	l = fn(pal, fontSize).Merge(l)
	l.Base = nil
	return l, nil
}

// backdrop is a backdrop gradient and shadow color derived from a palette,
// in OKLCH.
type backdrop struct {
	from, to colorful.Color
	shadow   colorful.Color
	alpha    float64
}

// deriveBackdrop derives a backdrop from the palette's default background
// and foreground, so it suits the theme: a gradient a little darker than
// the window, with a little more chroma, and a shadow of the same hue.
// The renderer's default colors stand in for those the palette lacks.
func deriveBackdrop(pal render.Palette) backdrop {
	bg := toColorful(pal.DefaultBackground, color.Black)
	fg := toColorful(pal.DefaultForeground, color.White)
	l, c, h := bg.OkLch()
	fl, _, _ := fg.OkLch()
	light := l > fl
	// A gray background has no hue of its own, so the gradient borrows a
	// cool blue's.
	if c < 0.01 {
		h = 255
	}
	c = min(c+0.03, 0.12)

	var d backdrop
	if light {
		d.from = inGamut(l-0.06, c, h-12)
		d.to = inGamut(l-0.14, c+0.01, h+12)
		d.shadow, d.alpha = inGamut(0.3, c, h), 0.3
	} else {
		// A backdrop darker than a dark window is near black, so it is a
		// little lighter instead, and lighter yet behind a very dark one.
		d.from = inGamut(max(l+0.1, 0.28), c, h-12)
		d.to = inGamut(max(l+0.02, 0.2), c+0.01, h+12)
		d.shadow, d.alpha = inGamut(0.08, c/2, h), 0.6
	}
	return d
}

// gradient returns the backdrop's gradient, as [ParseBackdrop] reads it.
func (d backdrop) gradient() string {
	return fmt.Sprintf("160deg %s %s", d.from.Hex(), d.to.Hex())
}

// shadowHex returns the shadow's color, as [ParseShadow] reads it.
func (d backdrop) shadowHex() string {
	return fmt.Sprintf("%s%02x", d.shadow.Hex(), int(math.Round(d.alpha*255)))
}

// toColorful converts c, or fallback when c is nil, ignoring alpha.
func toColorful(c, fallback color.Color) colorful.Color {
	if c == nil {
		c = fallback
	}
	r, g, b, _ := color.NRGBAModel.Convert(c).RGBA()
	return colorful.Color{R: float64(r) / 0xffff, G: float64(g) / 0xffff, B: float64(b) / 0xffff}
}

// inGamut returns the OKLCH color l, c, h, with its chroma lowered until it
// is an sRGB color, so its hue and lightness hold.
func inGamut(l, c, h float64) colorful.Color {
	l = min(max(l, 0), 1)
	for ; c > 0; c -= 0.005 {
		if col := colorful.OkLch(l, c, math.Mod(h+360, 360)); col.IsValid() {
			return col
		}
	}
	return colorful.OkLch(l, 0, 0).Clamped()
}
