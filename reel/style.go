// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package reel

import (
	"fmt"
	"image/color"
	"strings"

	"getsteep.dev/steep/reel/vt"
	"github.com/charmbracelet/x/ansi"
)

// TextStyle is the style [Styled] looks for in the cells of text. Each part
// of it that is set must hold for every cell; its zero value holds for any.
type TextStyle struct {
	// Fg and Bg are the colors the cells must have, when not nil. A palette
	// color, such as [ansi.Red] or lipgloss.Color("9"), is a cell of that
	// palette color, and an RGB one, such as lipgloss.Color("#ff0000"), a
	// cell of that RGB color. The two never match each other, since the
	// palette's colors are the theme's.
	Fg, Bg color.Color
	// Attrs are the attributes the cells must all have, such as
	// [vt.AttrBold]|[vt.AttrReverse], and NotAttrs those they must not.
	Attrs, NotAttrs vt.Attr
	// Underline is the underline the cells must have, when not
	// [vt.UnderlineNone].
	Underline vt.Underline
}

// holds reports whether st has the style.
func (t TextStyle) holds(st vt.Style) bool {
	return (t.Fg == nil || sameColor(t.Fg, st.Fg)) &&
		(t.Bg == nil || sameColor(t.Bg, st.Bg)) &&
		st.Attrs&t.Attrs == t.Attrs && st.Attrs&t.NotAttrs == 0 &&
		(t.Underline == vt.UnderlineNone || st.Underline == t.Underline)
}

// String describes the style, such as "fg 9, bold, not reverse".
func (t TextStyle) String() string {
	parts := styleParts(nil, vt.Style{Fg: t.Fg, Bg: t.Bg, Underline: t.Underline, Attrs: t.Attrs})
	for _, a := range attrNames {
		if t.NotAttrs&a.attr != 0 {
			parts = append(parts, "not "+a.name)
		}
	}
	if len(parts) == 0 {
		return "any style"
	}
	return strings.Join(parts, ", ")
}

// Styled is a [Condition] that holds when c does, and every cell of at least
// one of its matches has style, such as red error text, or a selected item
// in reverse video. Its matches are those of c whose cells have the style.
// It needs the screen's cells, so does not hold for text alone, and does
// not hold for a condition that locates nothing, such as [NotContains].
//
// A match's cells include those of any spaces in it, so a pattern that
// matches the spaces around text checks their style too.
//
//	// An "error" in bold red.
//	reel.Styled(reel.Contains("error"), reel.TextStyle{Fg: ansi.Red, Attrs: vt.AttrBold})
func Styled(c Condition, style TextStyle) Condition { return styled{c: c, style: style} }

type styled struct {
	c     Condition
	style TextStyle
}

func (s styled) Check(screen ScreenText) ([]Match, bool) {
	// c first, as the cells are a copy of the screen made only when asked.
	matches, ok := s.c.Check(screen)
	if !ok || !screen.hasCells() {
		return nil, false
	}
	var kept []Match
	for _, m := range matches {
		if _, _, cell := s.unstyled(screen, m); cell == nil {
			kept = append(kept, m)
		}
	}
	return kept, len(kept) > 0
}

// Explain says, for each match of c whose cells do not all have the style,
// the style of its first cell that does not.
func (s styled) Explain(screen ScreenText) string {
	if !screen.hasCells() {
		return "the text has no style to check"
	}
	matches, ok := s.c.Check(screen)
	if !ok {
		return Explain(s.c, screen)
	}
	if len(matches) == 0 {
		return s.c.String() + " locates no text to check the style of"
	}
	const most = 3
	var b strings.Builder
	shown := 0
	for _, m := range matches {
		row, col, cell := s.unstyled(screen, m)
		if cell == nil {
			continue
		}
		if shown == most {
			b.WriteString("\n...")
			break
		}
		if shown > 0 {
			b.WriteByte('\n')
		}
		shown++
		// Where they are on the whole screen, for a part of it.
		mrow, mcol := screen.onCells(m.Row, m.Col)
		fmt.Fprintf(&b, "found %q at row %d, col %d", m.Text, mrow, mcol)
		if row != m.Row || col != m.Col {
			row, col = screen.onCells(row, col)
			fmt.Fprintf(&b, ", whose %q at row %d, col %d", cell.Content, row, col)
		}
		fmt.Fprintf(&b, " with %s; want %s", describeStyle(cell.Style), s.style)
	}
	return b.String()
}

func (s styled) String() string { return fmt.Sprintf("%s styled %s", s.c, s.style) }

// unstyled returns the first cell of m that does not have the style, and
// where it is, or a nil cell when they all have it. A cell off the screen
// does not, and is a blank one.
func (s styled) unstyled(screen ScreenText, m Match) (row, col int, cell *vt.Cell) {
	for i, line := range strings.Split(m.Text, "\n") {
		row, col = m.Row+i, 0
		if i == 0 {
			col = m.Col
		}
		for x := col; x < col+ansi.StringWidth(line); x++ {
			c := screen.CellAt(row, x)
			switch {
			case c == nil:
				return row, x, &vt.Cell{}
			case c.Width == 0:
				// The rest of a wide character, styled as its start.
			case !s.style.holds(c.Style):
				return row, x, c
			}
		}
	}
	return 0, 0, nil
}

// Explainer is a [Condition] that can say why it does not hold for a
// screen, such as for a failed test's message. [Styled] says which style
// its text has instead, and the conditions that narrow another ask it.
type Explainer interface {
	// Explain says why the condition does not hold for screen, or where it
	// holds only in part, or returns "" when it has nothing to say.
	Explain(screen ScreenText) string
}

// Explain returns why cond does not hold for screen, if cond is an
// [Explainer] that says, or "".
func Explain(cond Condition, screen ScreenText) string {
	if e, ok := cond.(Explainer); ok {
		return e.Explain(screen)
	}
	return ""
}

// paletteIndex returns c's index in the palette, if it is a palette color.
func paletteIndex(c color.Color) (int, bool) {
	switch c := c.(type) {
	case ansi.BasicColor:
		return int(c), true
	case ansi.IndexedColor:
		return int(c), true
	case vt.Indexed:
		return int(c), true
	}
	return 0, false
}

// sameColor reports whether a cell's color got is want: the same palette
// color, or the same RGB one.
func sameColor(want, got color.Color) bool {
	if got == nil {
		return false
	}
	wi, wantPalette := paletteIndex(want)
	gi, gotPalette := paletteIndex(got)
	if wantPalette || gotPalette {
		return wantPalette && gotPalette && wi == gi
	}
	wr, wg, wb, _ := want.RGBA()
	gr, gg, gb, _ := got.RGBA()
	return wr>>8 == gr>>8 && wg>>8 == gg>>8 && wb>>8 == gb>>8
}

// attrNames are the names of the attributes, as a style is described.
var attrNames = [...]struct {
	attr vt.Attr
	name string
}{
	{vt.AttrBold, "bold"},
	{vt.AttrFaint, "faint"},
	{vt.AttrItalic, "italic"},
	{vt.AttrBlink, "blink"},
	{vt.AttrRapidBlink, "rapid blink"},
	{vt.AttrReverse, "reverse"},
	{vt.AttrConceal, "conceal"},
	{vt.AttrStrikethrough, "strikethrough"},
}

// underlineNames are the names of the underline styles, by [vt.Underline].
var underlineNames = [...]string{"", "underline", "double underline", "curly underline", "dotted underline", "dashed underline"}

// styleParts appends the parts of st that are set to parts, such as
// "fg #ff0000" and "bold", and returns the result.
func styleParts(parts []string, st vt.Style) []string {
	for _, c := range [...]struct {
		name string
		c    color.Color
	}{{"fg", st.Fg}, {"bg", st.Bg}} {
		if c.c != nil {
			text, _ := ScreenColor{c.c}.MarshalText()
			parts = append(parts, c.name+" "+string(text))
		}
	}
	for _, a := range attrNames {
		if st.Attrs&a.attr != 0 {
			parts = append(parts, a.name)
		}
	}
	if int(st.Underline) < len(underlineNames) && st.Underline != vt.UnderlineNone {
		parts = append(parts, underlineNames[st.Underline])
	}
	return parts
}

// describeStyle describes a cell's style, such as "fg 8, faint", or "the
// default style".
func describeStyle(st vt.Style) string {
	parts := styleParts(nil, st)
	if len(parts) == 0 {
		return "the default style"
	}
	return strings.Join(parts, ", ")
}
