// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package look

import (
	"image/color"
	"math"
	"strings"
	"testing"

	tint "github.com/lrstanley/bubbletint/v2"
)

// TestResolve checks that what a look sets wins over its named look, and
// that the named look is made for the theme and font size.
func TestResolve(t *testing.T) {
	l, err := Look{Base: new("Framed"), Theme: new("Dracula"), Margin: new(10), WindowBar: new(false)}.Resolve(20)
	if err != nil {
		t.Fatal(err)
	}
	if l.Base != nil || *l.Margin != 10 || *l.WindowBar || *l.Padding != 20 || *l.BorderRadius != 10 ||
		!strings.HasPrefix(*l.Backdrop, "160deg #") || !strings.HasPrefix(*l.Shadow, "0 12 32 #") {
		t.Errorf("Resolve = %+v, want framed for a 20px font, with the margin and window bar given", l)
	}
	again, err := l.Resolve(20)
	if err != nil || again != l {
		t.Errorf("Resolve again = %+v, %v; want it unchanged", again, err)
	}

	if l, err = (Look{Base: new("default")}).Resolve(0); err != nil || l != (Look{}) {
		t.Errorf("Resolve(default) = %+v, %v; want nothing set", l, err)
	}
	if l, err = (Look{Base: new("bare")}).Resolve(0); err != nil || *l.Padding != 0 || *l.WindowBar || *l.Shadow != none {
		t.Errorf("Resolve(bare) = %+v, %v; want no padding, window bar, or shadow", l, err)
	}
	if _, err = (Look{Base: new("fancy")}).Resolve(0); err == nil || !strings.Contains(err.Error(), "bare, default, framed") {
		t.Errorf("Resolve(fancy) = %v, want the looks named", err)
	}
	if err = (Look{Base: new("fancy")}).Validate(); err == nil {
		t.Error("Validate(fancy) = nil, want an error")
	}
}

// TestFramedThemes checks framed's colors for every theme in the catalog,
// and none: they parse, and the backdrop stands apart from the window.
func TestFramedThemes(t *testing.T) {
	names := []string{""}
	for _, tt := range tint.DefaultTints() {
		names = append(names, tt.ID)
	}
	for _, name := range names {
		l := Look{Base: new("framed")}
		if name != "" {
			l.Theme = new(name)
		}
		if err := l.Validate(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, _, err := l.Render(0); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		pal, _, _ := l.Palette()
		bg := toColorful(pal.DefaultBackground, color.Black)
		d := deriveBackdrop(pal)
		bl, _, _ := bg.OkLch()
		fl, _, _ := d.from.OkLch()
		tl, _, _ := d.to.OkLch()
		if gap := math.Abs((fl+tl)/2 - bl); gap < 0.05 {
			t.Errorf("%s: backdrop %s is %.3f from the background in lightness, want 0.05 or more", name, d.gradient(), gap)
		}
	}
}
