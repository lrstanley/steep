// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package reel

import (
	"context"
	"errors"
	"image/color"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"getsteep.dev/steep/reel/vt"
	"github.com/charmbracelet/x/ansi"
)

// styledScreen is the screen of a session written out, as a wait checks it.
func styledScreen(t *testing.T, cols, rows int, out string) ScreenText {
	t.Helper()
	s := openTest(t, cols, rows)
	write(t, s, out)
	screen, err := s.ScreenText()
	if err != nil {
		t.Fatal(err)
	}
	return screen
}

func TestStyled(t *testing.T) {
	t.Parallel()
	// A red bold "error", a grey one, a reversed "item" after a 世, and an
	// RGB "ok" on the cursor's row.
	screen := styledScreen(t, 20, 3,
		"\x1b[1;31merror\x1b[m \x1b[90merror\x1b[m\r\n"+
			"世 \x1b[7mitem\x1b[m item\r\n"+
			"\x1b[38;2;255;0;0mok\x1b[m $ ")
	red := TextStyle{Fg: ansi.Red, Attrs: vt.AttrBold}
	errs := Contains("error")
	for name, tc := range map[string]struct {
		cond    Condition
		ok      bool
		matches []Match
	}{
		"fg":               {Styled(errs, red), true, []Match{{Text: "error"}}},
		"fg other":         {Styled(errs, TextStyle{Fg: ansi.BrightBlack}), true, []Match{{Text: "error", Col: 6}}},
		"indexed":          {Styled(errs, TextStyle{Fg: ansi.IndexedColor(1)}), true, []Match{{Text: "error"}}},
		"vt indexed":       {Styled(errs, TextStyle{Fg: vt.Indexed(1)}), true, []Match{{Text: "error"}}},
		"palette not rgb":  {Styled(errs, TextStyle{Fg: color.RGBA{R: 205, A: 255}}), false, nil},
		"rgb":              {Styled(Contains("ok"), TextStyle{Fg: color.RGBA{R: 255, A: 255}}), true, []Match{{Text: "ok", Row: 2}}},
		"rgb not palette":  {Styled(Contains("ok"), TextStyle{Fg: ansi.BrightRed}), false, nil},
		"attrs":            {Styled(errs, TextStyle{Attrs: vt.AttrBold | vt.AttrItalic}), false, nil},
		"not attrs":        {Styled(errs, TextStyle{NotAttrs: vt.AttrBold}), true, []Match{{Text: "error", Col: 6}}},
		"zero":             {Styled(errs, TextStyle{}), true, []Match{{Text: "error"}, {Text: "error", Col: 6}}},
		"spaces":           {Styled(Contains("error error"), red), false, nil},
		"wide":             {Styled(Contains("item"), TextStyle{Attrs: vt.AttrReverse}), true, []Match{{Text: "item", Row: 1, Col: 3}}},
		"wide char":        {Styled(Contains("世"), TextStyle{NotAttrs: vt.AttrReverse}), true, []Match{{Text: "世", Row: 1}}},
		"underline":        {Styled(errs, TextStyle{Underline: vt.UnderlineSingle}), false, nil},
		"not holding":      {Styled(Contains("nope"), TextStyle{}), false, nil},
		"locates nothing":  {Styled(NotContains("nope"), TextStyle{}), false, nil},
		"nth":              {Nth(-1, Styled(Contains("item"), TextStyle{NotAttrs: vt.AttrReverse})), true, []Match{{Text: "item", Row: 1, Col: 8}}},
		"after":            {After(Contains("世"), Styled(Contains("item"), TextStyle{Attrs: vt.AttrReverse})), true, []Match{{Text: "item", Row: 1, Col: 3}}},
		"after none":       {After(Contains("item"), Styled(Contains("item"), TextStyle{Attrs: vt.AttrReverse})), false, nil},
		"below":            {Below(Contains("世"), Styled(Contains("ok"), TextStyle{Fg: color.RGBA{R: 255, A: 255}})), true, []Match{{Text: "ok", Row: 2}}},
		"cursor line":      {OnCursorLine(Styled(Contains("ok"), TextStyle{Fg: color.RGBA{R: 255, A: 255}})), true, []Match{{Text: "ok", Row: 2}}},
		"cursor line none": {OnCursorLine(Styled(Contains("ok"), TextStyle{Bg: ansi.Red})), false, nil},
		"multi-row": {
			Styled(Matches(regexp.MustCompile(`error\s+世`)), TextStyle{NotAttrs: vt.AttrReverse}), true,
			[]Match{{Text: "error" + strings.Repeat(" ", 9) + "\n世", Col: 6}},
		},
	} {
		matches, ok := tc.cond.Check(screen)
		if ok != tc.ok || !reflect.DeepEqual(matches, tc.matches) {
			t.Errorf("%s: Check = %+v, %v, want %+v, %v", name, matches, ok, tc.matches, tc.ok)
		}
	}

	// Text alone has no style.
	if _, ok := Styled(errs, TextStyle{}).Check(ScreenText{Text: "error"}); ok {
		t.Error("Styled held for text alone")
	}
}

func TestStyledDescribe(t *testing.T) {
	t.Parallel()
	screen := styledScreen(t, 20, 2, "\x1b[90merror\x1b[m e\x1b[2;4mrr\x1b[m\r\n\x1b[1;31merror\x1b[m")
	red := TextStyle{Fg: ansi.Red, Attrs: vt.AttrBold, NotAttrs: vt.AttrReverse}
	for _, tc := range []struct {
		cond     Condition
		name     string
		explains string
	}{
		{
			Styled(Contains("error"), red),
			`contains ["error"] styled fg 1, bold, not reverse`,
			`found "error" at row 0, col 0 with fg 8; want fg 1, bold, not reverse`,
		},
		{
			Styled(Matches(regexp.MustCompile(`e\w*`)), TextStyle{}),
			`matches "e\\w*" styled any style`, "",
		},
		{
			Styled(Contains("err"), TextStyle{NotAttrs: vt.AttrFaint}),
			`contains ["err"] styled not faint`,
			`found "err" at row 0, col 6, whose "r" at row 0, col 7 with faint, underline; want not faint`,
		},
		{
			Styled(Contains("r"), TextStyle{Fg: color.RGBA{R: 255, A: 255}, Bg: ansi.Blue, Underline: vt.UnderlineCurly}),
			`contains ["r"] styled fg #ff0000, bg 4, curly underline`,
			"found \"r\" at row 0, col 1 with fg 8; want fg #ff0000, bg 4, curly underline\n" +
				"found \"r\" at row 0, col 2 with fg 8; want fg #ff0000, bg 4, curly underline\n" +
				"found \"r\" at row 0, col 4 with fg 8; want fg #ff0000, bg 4, curly underline\n...",
		},
		{Styled(Contains("nope"), red), `contains ["nope"] styled fg 1, bold, not reverse`, ""},
		{Styled(NotContains("nope"), red), `not contains ["nope"] styled fg 1, bold, not reverse`, `not contains ["nope"] locates no text to check the style of`},
		{
			Nth(2, Styled(Contains("error"), TextStyle{Fg: ansi.BrightBlack})),
			`2nd match of contains ["error"] styled fg 8`,
			`found "error" at row 1, col 0 with fg 1, bold; want fg 8`,
		},
		{
			Below(Contains("rr"), Styled(Contains("error"), TextStyle{Fg: ansi.BrightBlack})),
			`contains ["error"] styled fg 8 below contains ["rr"]`,
			`found "error" at row 1, col 0 with fg 1, bold; want fg 8`,
		},
		{Below(Contains("nope"), Styled(Contains("error"), red)), `contains ["error"] styled fg 1, bold, not reverse below contains ["nope"]`, ""},
	} {
		if got := tc.cond.String(); got != tc.name {
			t.Errorf("String = %q, want %q", got, tc.name)
		}
		if got := Explain(tc.cond, screen); got != tc.explains {
			t.Errorf("%s: Explain = %q, want %q", tc.name, got, tc.explains)
		}
	}
	if got := Explain(Styled(Contains("e"), TextStyle{}), ScreenText{Text: "e"}); got != "the text has no style to check" {
		t.Errorf("Explain of text alone = %q", got)
	}
	if got := Explain(Contains("nope"), screen); got != "" {
		t.Errorf("Explain of a condition that doesn't explain = %q", got)
	}
}

func TestSessionWaitStyled(t *testing.T) {
	t.Parallel()
	s := openTest(t, 10, 2)
	write(t, s, "\x1b[90msaved\x1b[m")
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	green := Styled(Contains("saved"), TextStyle{Fg: ansi.Green})
	_, err := s.Wait(ctx, green)
	werr, ok := errors.AsType[*WaitError](err)
	if !ok || werr.Why != `found "saved" at row 0, col 0 with fg 8; want fg 2` {
		t.Fatalf("Wait = %#v", err)
	}

	writeLater(t, s, 10*time.Millisecond, "\r\x1b[32msaved\x1b[m")
	got, err := s.Wait(t.Context(), green)
	if err != nil || !strings.HasPrefix(got.Text, "saved") || len(got.Matches) != 1 {
		t.Fatalf("Wait = %+v, %v", got, err)
	}
}
