// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package paint

import (
	"image/color"
	"testing"

	"getsteep.dev/steep/reel/vt"
)

func TestRowWide(t *testing.T) {
	term, err := vt.NewRuntime(1).Open(t.Context(), 4, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	_, _ = term.Write([]byte("a世b"))
	buf := term.Screen()
	plain := func(vt.Style) string { return "" }
	if got := Row(buf, 0, 4, plain); got != "a世b" {
		t.Errorf("row = %q", got)
	}
	if got := Row(buf, 0, 2, plain); got != "a " {
		t.Errorf("row cut in a wide character = %q, want it blanked", got)
	}
}

func TestScreen(t *testing.T) {
	red := vt.Style{Fg: vt.Indexed(1)}
	rgb := color.NRGBA{R: 1, G: 2, B: 3, A: 0xff}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 0xff}
	var program vt.Palette
	program.Set(2, color.NRGBA{R: 9, G: 8, B: 7, A: 0xff})

	build := func(rows ...[]vt.Cell) *vt.Buffer {
		buf := vt.NewBuffer(6, 3)
		for y, row := range rows {
			for x, c := range row {
				if c != (vt.Cell{}) { // A zero cell is a wide character's tail, which SetCell places.
					buf.SetCell(x, y, &c)
				}
			}
		}
		return buf
	}
	cell := func(s string, st vt.Style) vt.Cell { return vt.Cell{Content: s, Style: st, Width: 1} }
	filled := "\x1b[0;38;2;255;255;255;48;2;1;2;3m      \x1b[m"
	inverted := "\x1b[0;7;38;2;255;255;255;48;2;1;2;3m"

	tests := []struct {
		name   string
		buf    *vt.Buffer
		colors Colors
		want   string
	}{
		{
			name: "plain is trimmed",
			buf:  build([]vt.Cell{cell("a", vt.Style{}), cell("b", vt.Style{})}),
			want: "ab",
		},
		{
			name: "styles and colors",
			buf: build([]vt.Cell{
				cell("r", red), cell("i", vt.Style{Fg: vt.Indexed(12), Attrs: vt.AttrBold | vt.AttrItalic}),
				cell("x", vt.Style{Fg: vt.Indexed(200), Bg: rgb, Underline: vt.UnderlineCurly}),
			}),
			want: "\x1b[0;38;5;1mr\x1b[0;1;3;38;5;12mi\x1b[0;4:3;38;5;200;48;2;1;2;3mx\x1b[m",
		},
		{
			name: "a trailing background is kept",
			buf:  build(nil, []vt.Cell{cell("a", vt.Style{}), cell(" ", vt.Style{Bg: vt.Indexed(4)})}),
			want: "\na\x1b[0;48;5;4m \x1b[m",
		},
		{
			name:   "a color the program set is written as RGB",
			buf:    build([]vt.Cell{cell("g", vt.Style{Fg: vt.Indexed(2)})}),
			colors: Colors{Program: &program},
			want:   "\x1b[0;38;2;9;8;7mg\x1b[m",
		},
		{
			name: "a wide character at the end keeps its tail",
			buf:  build([]vt.Cell{cell("a", vt.Style{}), {Content: "世", Width: 2}}),
			want: "a世",
		},
		{
			name: "hyperlinks end with their line",
			buf:  build([]vt.Cell{{Content: "l", Width: 1, Link: vt.Link{URL: "https://x"}}, cell("a", red)}),
			want: "\x1b]8;;https://x\x07l\x1b[0;38;5;1m\x1b]8;;\x07a\x1b[m",
		},
		{
			name:   "a set background fills every cell",
			buf:    build([]vt.Cell{cell("a", red)}),
			colors: Colors{Fg: white, Bg: rgb},
			want: "\x1b[0;38;5;1;48;2;1;2;3ma\x1b[0;38;2;255;255;255;48;2;1;2;3m     \x1b[m\n" +
				filled + "\n" + filled,
		},
		{
			name:   "reverse video swaps and inverts",
			buf:    build([]vt.Cell{cell("a", red), cell("b", vt.Style{Attrs: vt.AttrReverse})}),
			colors: Colors{Reverse: true},
			want:   "\x1b[0;7;48;5;1ma\x1b[0mb\x1b[0;7m    \x1b[m\n\x1b[0;7m      \x1b[m\n\x1b[0;7m      \x1b[m",
		},
		{
			name:   "reverse video swaps set colors",
			buf:    build([]vt.Cell{cell("a", red), cell("b", vt.Style{Bg: rgb})}),
			colors: Colors{Fg: white, Bg: rgb, Reverse: true},
			// Inverted, a shows red on the white background, b its own rgb
			// background with the rgb default foreground, and the rest
			// rgb on white.
			want: "\x1b[0;7;38;2;255;255;255;48;5;1ma\x1b[0;7;38;2;1;2;3;48;2;1;2;3mb" + inverted + "    \x1b[m\n" +
				inverted + "      \x1b[m\n" + inverted + "      \x1b[m",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Screen(tt.buf, tt.colors); got != tt.want {
				t.Errorf("Screen\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}
