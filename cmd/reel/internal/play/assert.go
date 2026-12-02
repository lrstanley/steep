// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package play

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"getsteep.dev/steep/cmd/reel/internal/suggest"
	syntax "getsteep.dev/steep/cmd/reel/internal/tape"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/vt"
)

// WithAssertions adds the commands that check the screen, failing the
// tape when it isn't as they say, as reel test runs tapes:
//
//	Assert[+Screen|+Line][@timeout] "text"|/regexp/ [style...]
//	AssertAbsent[+Screen|+Line][@duration] "text"|/regexp/ [style...]
//
// Assert passes as soon as the text is on the screen, and fails when it
// isn't by the timeout, WaitTimeout's by default, as Wait does. With
// @duration, AssertAbsent fails if the text shows at any point during it,
// and without, if it is on the screen now. Both check the whole screen, or
// with +Line the cursor's line, each line without its trailing spaces.
//
// The style words narrow the text to where it has a style (see
// [reel.Styled]): Fg and Bg, each followed by a color, as a palette number
// such as 9 or "#rrggbb", and Bold, Faint, Italic, Underline, Reverse,
// Strikethrough, and Blink.
//
// Without it, they are commands still, so a tape that has them fails to
// compile, rather than reading them as the text of the command before.
func WithAssertions() CompileOption {
	return func(c *compiler) { c.assertions = true }
}

// assertStep checks for cond, described as what, for up to d: until it
// holds, or with absent, that it doesn't hold at any point, or now when d
// is 0.
type assertStep struct {
	absent bool
	d      time.Duration
	what   string
	cond   reel.Condition
}

func (c *compiler) assert(cmd syntax.Command) error {
	name := cmd.Name.Text
	if !c.assertions {
		return c.errorf(cmd.Name.Pos, "%s runs only in reel test", name)
	}
	a := assertStep{absent: name == "AssertAbsent"}
	if !a.absent {
		a.d = c.tape.settings.waitTimeout
	}
	line := false
	for i, scope := range cmd.Mods {
		switch {
		case i > 0:
			return c.errorf(scope.Pos, "%s takes one of +Screen or +Line", name)
		case scope.Text == scopeLine:
			line = true
		case scope.Text != scopeScreen:
			return c.errorf(scope.Pos, "%s+ expects Screen or Line%s", name, suggest.DidYouMean(scope.Text, slices.Values(scopes)))
		}
	}
	if cmd.At != nil {
		d, err := cmd.At.Duration()
		if err == nil && d <= 0 {
			err = errors.New("expects a positive duration")
		}
		if err != nil {
			return c.errorf(cmd.At.Pos, "%s@: %w", name, err)
		}
		a.d = d
	}

	t, ok := c.take()
	var re *regexp.Regexp
	switch {
	case ok && t.Kind == syntax.Regex:
		var err error
		if re, err = regexp.Compile(t.Text); err != nil {
			return c.errorf(t.Pos, "%s: %w", name, err)
		}
		a.what = "/" + t.Text + "/"
	case ok && t.IsString() && t.Text != "":
		re = regexp.MustCompile(regexp.QuoteMeta(t.Text))
		a.what = fmt.Sprintf("%q", t.Text)
	default:
		return c.errorf(cmd.Name.Pos, `%s expects "text" or /regexp/`, name)
	}
	a.cond = trimRows{reel.Matches(re)}
	style, styled, err := c.textStyle(name)
	if err != nil {
		return err
	}
	if styled {
		a.cond = reel.Styled(a.cond, style)
		a.what += " styled " + style.String()
	}
	if line {
		a.cond = reel.OnCursorLine(a.cond)
		a.what += " on the cursor line"
	} else {
		a.what += " on the screen"
	}
	c.add(cmd.Name.Pos, a)
	return nil
}

// styleAttrs are the attributes an assertion's style words name.
var styleAttrs = map[string]vt.Attr{
	"Bold": vt.AttrBold, "Faint": vt.AttrFaint, "Italic": vt.AttrItalic, "Reverse": vt.AttrReverse,
	"Strikethrough": vt.AttrStrikethrough, "Blink": vt.AttrBlink,
}

// textStyle reads the style words of the assertion name, and reports
// whether there were any.
func (c *compiler) textStyle(name string) (reel.TextStyle, bool, error) {
	var style reel.TextStyle
	styled := false
	for {
		t, more := c.take()
		if !more {
			return style, styled, nil
		}
		styled = true
		if attr, ok := styleAttrs[t.Text]; ok && t.Kind == syntax.Word {
			style.Attrs |= attr
			continue
		}
		switch {
		case t.Kind == syntax.Word && t.Text == "Underline":
			style.Underline = vt.UnderlineSingle
		case t.Kind == syntax.Word && (t.Text == "Fg" || t.Text == "Bg"):
			v, given := c.take()
			var col reel.ScreenColor
			if !given || v.Kind != syntax.Number && v.Kind != syntax.String || col.UnmarshalText([]byte(v.Text)) != nil || col.Color == nil {
				return style, false, c.errorf(t.Pos, `%s: %s expects a color, such as 9 or "#ff0000"`, name, t.Text)
			}
			if t.Text == "Fg" {
				style.Fg = col.Color
			} else {
				style.Bg = col.Color
			}
		default:
			return style, false, c.errorf(t.Pos,
				"%s: unexpected %q; the style words are Fg, Bg, Bold, Faint, Italic, Underline, Reverse, Strikethrough, and Blink",
				name, t.Text)
		}
	}
}

func (a assertStep) run(ctx context.Context, r *runner) error {
	if a.absent && a.d == 0 {
		screen, err := r.s.ScreenText()
		if err != nil {
			return err
		}
		if matches, ok := a.cond.Check(screen); ok {
			return fmt.Errorf("assertion failed: %s is %s; the screen was:\n%s", a.what, where(matches), TrimScreen(screen.Text))
		}
		return nil
	}
	start := time.Now()
	wctx, cancel := context.WithTimeout(ctx, a.d)
	defer cancel()
	res, err := r.s.Wait(wctx, a.cond)
	var werr *reel.WaitError
	var exit *reel.ExitError
	failed := errors.As(err, &werr) && ctx.Err() == nil
	exited := failed && errors.As(err, &exit)
	timedOut := failed && errors.Is(werr.Err, context.DeadlineExceeded)
	switch {
	case a.absent && err == nil:
		return fmt.Errorf("assertion failed: %s showed %s after %v of %v; the screen was:\n%s",
			a.what, where(res.Matches), time.Since(start).Round(time.Millisecond), a.d, TrimScreen(res.Text))
	case a.absent && (timedOut || exited):
		// An exited program's screen no longer changes.
		return nil
	case timedOut || exited:
		when := fmt.Sprintf("within %v", a.d)
		if exited {
			when = fmt.Sprintf("before the program exited with status %d", exit.Status)
		}
		why := werr.Why
		if why != "" {
			why += "\n"
		}
		return fmt.Errorf("assertion failed: %s did not show %s\n%sthe screen was:\n%s", a.what, when, why, TrimScreen(werr.Last))
	}
	return err
}

// where says where the first of matches is, such as "at row 2, col 4", or
// "there" when there are none.
func where(matches []reel.Match) string {
	if len(matches) == 0 {
		return "there"
	}
	return fmt.Sprintf("at row %d, col %d", matches[0].Row, matches[0].Col)
}
