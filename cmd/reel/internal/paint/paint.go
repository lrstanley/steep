// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package paint writes the cells of reel's terminal as text with SGR
// styles and OSC 8 links, to show them in another terminal.
package paint

import (
	"cmp"
	"image/color"
	"strings"

	"getsteep.dev/steep/reel/vt"
	"github.com/charmbracelet/x/ansi"
)

// Colors are the colors that a cell's style leaves to the terminal. Fg and
// Bg are the default foreground and background, nil to leave them to the
// terminal painted in. Palette is the 16 ANSI colors, nil to leave them to
// it too. Program is the indexed colors the program set. Reverse is reverse
// video (DECSCNM), which swaps the default colors.
type Colors struct {
	Fg, Bg  color.Color
	Palette *[16]color.Color
	Program *vt.Palette
	Reverse bool
}

// Row returns row y of buf as text with the SGR sequences sgr gives for its
// styles, and OSC 8 links, closed at its end, up to cols columns, without a
// wide character cut in two.
func Row(buf *vt.Buffer, y, cols int, sgr func(vt.Style) string) string {
	var b strings.Builder
	style := vt.Style{Attrs: ^vt.Attr(0)} // No cell's, so the first sets its own.
	var link vt.Link
	for x := range min(buf.Width(), cols) {
		c := buf.CellAt(x, y)
		if c == nil {
			c = &vt.EmptyCell
		}
		if c.Width == 0 {
			continue // The tail of a wide character.
		}
		if c.Style != style {
			style = c.Style
			b.WriteString(sgr(style))
		}
		if c.Link != link {
			link = c.Link
			b.WriteString(ansi.SetHyperlink(link.URL, link.Params))
		}
		switch {
		case x+c.Width > cols, c.Content == "":
			b.WriteByte(' ')
		default:
			b.WriteString(c.Content)
		}
	}
	if link != (vt.Link{}) {
		b.WriteString(ansi.ResetHyperlink())
	}
	return b.String()
}

// SGR returns the SGR sequence that sets s, from the default style, with
// the colors s leaves to the terminal from c.
//
// Under reverse video, a cell shows its colors with the default ones
// swapped. Its colors swapped, and it inverted, shows the same, which SGR
// can say even of default colors left to the terminal painted in.
func SGR(s vt.Style, c Colors) string {
	if c.Reverse {
		s.Fg, s.Bg = s.Bg, s.Fg
		s.Attrs ^= vt.AttrReverse
	}
	st := ansi.NewStyle().Reset()
	attrs := []struct {
		attr vt.Attr
		set  func(ansi.Style) ansi.Style
	}{
		{vt.AttrBold, ansi.Style.Bold},
		{vt.AttrFaint, ansi.Style.Faint},
		{vt.AttrItalic, func(s ansi.Style) ansi.Style { return s.Italic(true) }},
		{vt.AttrBlink, func(s ansi.Style) ansi.Style { return s.Blink(true) }},
		{vt.AttrRapidBlink, func(s ansi.Style) ansi.Style { return s.RapidBlink(true) }},
		{vt.AttrReverse, func(s ansi.Style) ansi.Style { return s.Reverse(true) }},
		{vt.AttrConceal, func(s ansi.Style) ansi.Style { return s.Conceal(true) }},
		{vt.AttrStrikethrough, func(s ansi.Style) ansi.Style { return s.Strikethrough(true) }},
	}
	for _, a := range attrs {
		if s.Attrs&a.attr != 0 {
			st = a.set(st)
		}
	}
	if s.Underline != vt.UnderlineNone {
		st = st.UnderlineStyle(ansi.Underline(s.Underline))
	}
	if fg := cmp.Or(s.Fg, c.Fg); fg != nil {
		st = st.ForegroundColor(c.ansi(fg))
	}
	if bg := cmp.Or(s.Bg, c.Bg); bg != nil {
		st = st.BackgroundColor(c.ansi(bg))
	}
	if s.UnderlineColor != nil {
		st = st.UnderlineColor(c.ansi(s.UnderlineColor))
	}
	return st.String()
}

// ansi returns col as SGR encodes it. An indexed color is the color the
// program set for it, or else one of c's 16 ANSI colors, or else its index,
// so the terminal painted in draws it from its own palette, as the
// program's terminal did.
func (c Colors) ansi(col color.Color) ansi.Color {
	i, ok := col.(vt.Indexed)
	if !ok {
		return col
	}
	if set, isSet := c.Program.Color(uint8(i)); isSet {
		return set
	}
	if i < 16 && c.Palette != nil && c.Palette[i] != nil {
		return c.Palette[i]
	}
	return ansi.IndexedColor(i)
}

// Screen returns buf's rows as lines of text in their colors and styles,
// for printing in another terminal without taking it over: the only
// escapes in it are SGR and OSC 8, and each line ends with both reset, so
// the terminal's colors, palette, cursor, and modes are left as they were.
//
// What the program set for its whole terminal goes into the cells instead:
// the default colors in c are written into each cell without its own, and
// with a default background, or reverse video, every cell is written,
// blank or not, so the screen's background covers all of it. Otherwise,
// as with the screen's text, the blank cells at the end of each row, and
// the blank rows at the end, are left out.
func Screen(buf *vt.Buffer, c Colors) string {
	fill := c.Bg != nil || c.Reverse
	reset := ansi.NewStyle().Reset().String()
	lines := make([]string, buf.Height())
	for y := range lines {
		end := buf.Width()
		for !fill && end > 0 && blank(buf.CellAt(end-1, y)) {
			end--
		}
		// A line needs no reset before its first style, nor after, unless
		// it has one.
		styled := false
		lines[y] = Row(buf, y, end, func(s vt.Style) string {
			seq := SGR(s, c)
			if !styled && seq == reset {
				return ""
			}
			styled = true
			return seq
		})
		if styled {
			lines[y] += ansi.ResetStyle
		}
	}
	for !fill && len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// blank reports whether c shows nothing, with the default colors. The tail
// of a wide character is not blank: the character needs it.
func blank(c *vt.Cell) bool {
	if c == nil {
		return true
	}
	st := c.Style
	return c.Width != 0 && (c.Content == "" || c.Content == " ") && st.Bg == nil &&
		st.Attrs&(vt.AttrReverse|vt.AttrStrikethrough) == 0 && st.Underline == vt.UnderlineNone
}
