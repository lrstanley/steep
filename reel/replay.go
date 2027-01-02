// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package reel

import (
	"cmp"
	"context"
	"image/color"
	"strings"
	"time"

	"getsteep.dev/steep/reel/vt"
)

// Replays use their own terminal pools so they never wait on running
// sessions, and exports and cuts never wait on running recordings.
// replayRuntime lends terminals for one export, which holds no other while
// it waits, so its limit cannot deadlock. recordRuntime lends them for the
// life of a [Record], which its caller holds for as long as it chooses, so
// it has no limit, as sessions do.
var (
	replayRuntime = vt.NewRuntime(0)
	recordRuntime = vt.NewRuntime(-1)
)

// replay feeds a timeline's events into a fresh terminal one at a time and
// passes the frames of the timeline's window to frame. Events before the
// window are applied too, to reach the state the window starts in.
type replay struct {
	term *vt.Terminal
	// ctx stops the replay at the next event, animation frame, or chunk of
	// output once it is done.
	ctx context.Context //nolint:containedctx // A replay lives for one call.
	// base is the header colors applied as terminal defaults: nil where the
	// header has none or matches the terminal's own.
	base    Colors
	focused bool
	// limits bound the terminal's size.
	limits Limits

	// skipPristine drops frames that look like a fresh terminal (pristine)
	// before the first real frame and after the last, per
	// [Header.SkipPristine]. Pristine frames after a real one are held in
	// blanks until the next real frame, and dropped if none comes.
	skipPristine bool
	pristine     vt.State
	blanks       []CellFrame

	// sent is the last frame's state; an event must change its look (see
	// [vt.State.SameLook]), including focus or colors, to make a new frame.
	sent     vt.State
	haveSent bool

	// now is the offset of the event being applied: the terminal's clock,
	// so program events are stamped on the timeline.
	now time.Duration

	// start is the index of the window's first event, from its offset.
	start int
	from  time.Duration
	// n is the number of events applied.
	n int
	// early is set when a frame occurred before the window; the window then
	// opens on the terminal at its start, held in opening until the
	// terminal changes again.
	early   bool
	opening *CellFrame
	emitted bool

	// frame receives the window's frames in order; if nil, the replay only
	// applies events.
	frame func(CellFrame) error
	// mark, if set, is called for each [Mark] in the window, after the
	// events before it are applied.
	mark func(Mark) error
}

// newReplay opens a terminal from rt, with opts after the header's, for a
// timeline with header h whose window starts at event index start, offset
// from. A terminal, at the start or after a [Resize], larger than lim allows
// is an error.
func newReplay(ctx context.Context, rt *vt.Runtime, h Header, start int, from time.Duration, lim Limits, opts ...vt.Option) (*replay, error) {
	if err := lim.checkCells(h.Cols, h.Rows); err != nil {
		return nil, err
	}
	r := &replay{ctx: ctx, focused: true, skipPristine: h.SkipPristine, start: start, from: from, limits: lim}
	term, err := rt.Open(ctx, h.Cols, h.Rows, append([]vt.Option{
		vt.WithScrollbackLines(h.Scrollback),
		scrollbackBytes(h.ScrollbackBytes),
		vt.WithClock(func() time.Duration { return r.now }),
		vt.WithCellSize(h.CellWidth, h.CellHeight),
		kittyStorage(h.KittyStorage),
		vt.WithCursorBlink(h.CursorBlink),
		vt.WithGraphemeClusters(!h.NoGraphemeClusters),
	}, opts...)...)
	if err != nil {
		return nil, err
	}
	// Nothing reads query replies.
	term.CloseReader()
	r.term = term
	if c := h.Theme.Fg; c != nil && nrgba(c) != term.Foreground() {
		r.base.Fg = c
	}
	if c := h.Theme.Bg; c != nil && nrgba(c) != term.Background() {
		r.base.Bg = c
	}
	if c, ok := term.CursorColor(); h.Theme.Cursor != nil && (!ok || nrgba(h.Theme.Cursor) != c) {
		r.base.Cursor = h.Theme.Cursor
	}
	if r.base != (Colors{}) {
		if err = r.setColors(Colors{}); err != nil {
			_ = term.Close()
			return nil, err
		}
	}
	r.pristine = term.State()
	return r, nil
}

// kittyStorage is the vt option for [Header.KittyStorage] n, whose zero is
// vt's default.
func kittyStorage(n uint64) vt.Option {
	if n == 0 {
		return nil
	}
	return vt.WithKittyStorage(n)
}

// scrollbackBytes is the vt option for [Header.ScrollbackBytes] n, whose zero
// is vt's default.
func scrollbackBytes(n int) vt.Option {
	if n == 0 {
		return nil
	}
	return vt.WithScrollbackBytes(n)
}

func nrgba(c color.Color) color.NRGBA {
	n, _ := color.NRGBAModel.Convert(c).(color.NRGBA)
	return n
}

func (r *replay) close() error { return r.term.Close() }

// restore puts the replay back at cp, a checkpoint of a replay of the same
// timeline with no frames to pass on.
func (r *replay) restore(cp *checkpoint) error {
	if err := r.term.Restore(cp.snap); err != nil {
		return err
	}
	r.n, r.now, r.focused = cp.n, cp.now, cp.focused
	return nil
}

// setColors applies a [Theme] event's colors, falling back to the header's.
func (r *replay) setColors(c Colors) error {
	if err := r.term.SetDefaultForeground(cmp.Or(c.Fg, r.base.Fg)); err != nil {
		return err
	}
	if err := r.term.SetDefaultBackground(cmp.Or(c.Bg, r.base.Bg)); err != nil {
		return err
	}
	return r.term.SetDefaultCursorColor(cmp.Or(c.Cursor, r.base.Cursor))
}

// apply applies the next event and passes on the resulting frame, if any.
func (r *replay) apply(ev Event) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	inWindow := r.n >= r.start
	if r.n == r.start {
		if err := r.animate(min(r.from, ev.At()), false); err != nil {
			return err
		}
		if r.early && r.frame != nil {
			// Capture what the pre-window events left as the opening frame.
			cf := r.current(r.from)
			r.opening = &cf
		}
	}
	if err := r.animate(ev.At(), inWindow); err != nil {
		return err
	}
	if ev, ok := ev.(Resize); ok {
		// Checked before the event counts as applied, so it stays next.
		if err := r.limits.checkCells(ev.Cols, ev.Rows); err != nil {
			return err
		}
	}
	r.n++
	r.now = ev.At()
	var err error
	switch ev := ev.(type) {
	case Output:
		err = r.write(ev.Data)
	case Resize:
		err = r.term.Resize(ev.Cols, ev.Rows)
	case Focus:
		r.focused = ev.On
	case Scroll:
		// The scrollback of a replay that started mid-timeline may be shorter
		// than the one the event was recorded against, so the offset clamps.
		err = r.term.ScrollTo(ev.Offset)
	case ScrollbackSize:
		err = r.term.SetScrollbackMaxLines(ev.Lines)
	case Theme:
		err = r.setColors(ev.Colors)
	case Mark:
		if inWindow && r.mark != nil {
			return r.mark(ev)
		}
		return nil
	case Exit:
		// The program can no longer end a hold, and the session ends it too.
		r.term.EndHold()
	default:
		return nil
	}
	if err != nil {
		return err
	}
	return r.commit(ev.At(), inWindow)
}

// animate passes on the Kitty animation frames due before until, each at
// the time it is due, and the frame a synchronized-output hold shows when
// it times out before until (see [vt.HoldTimeout]).
func (r *replay) animate(until time.Duration, inWindow bool) error {
	if r.frame == nil {
		return nil
	}
	for {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		due, ok := r.term.AnimationDue()
		// The terminal has already ticked at now, so a frame due then or
		// before is one it showed.
		animation := ok && due > r.now
		if end, held := r.term.HoldExpires(); held && (!animation || end < due) {
			due, ok, animation = end, true, false
		}
		if !ok || due >= until || due <= r.now {
			return nil
		}
		r.now = due
		if animation {
			r.term.Animate()
		}
		if err := r.commit(due, inWindow); err != nil {
			return err
		}
	}
}

// writeChunk is how much output write feeds the terminal between checks of
// the context, so one huge event cannot hold up canceling.
const writeChunk = 1 << 20

// write feeds data to the terminal, in chunks.
func (r *replay) write(data []byte) error {
	for len(data) > 0 {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		n := min(len(data), writeChunk)
		if _, err := r.term.Write(data[:n]); err != nil {
			return err
		}
		data = data[n:]
	}
	return nil
}

// state returns the terminal's state with the timeline's focus.
func (r *replay) state() vt.State {
	st := r.term.State()
	st.Focused = r.focused
	return st
}

// current returns the terminal as shown now, stamped at.
func (r *replay) current(at time.Duration) CellFrame {
	return CellFrame{Screen: r.term.Screen(), State: r.state(), At: at}
}

// commit passes on the terminal as a frame at at, unless it is in
// synchronized output, looks unchanged, or is pristine before the first
// real frame. Pristine frames after one are held until the next real frame.
func (r *replay) commit(at time.Duration, inWindow bool) error {
	if r.frame == nil || r.term.Held() {
		return nil
	}
	st := r.state()
	if r.haveSent && r.sent.SameLook(st) {
		return nil
	}
	pristine := r.skipPristine && r.isPristine(st)
	if pristine && !r.haveSent {
		return nil
	}
	r.haveSent, r.sent = true, st
	if !inWindow {
		r.early = true
		return nil
	}
	cf := CellFrame{Screen: r.term.Screen(), State: st, At: at}
	if pristine {
		r.blanks = append(r.blanks, cf)
		return nil
	}
	for _, b := range r.blanks {
		if err := r.send(b); err != nil {
			return err
		}
	}
	r.blanks = r.blanks[:0]
	return r.send(cf)
}

// isPristine reports whether st and the screen look like the fresh
// terminal. The cursor's blink and shape are ignored, as a program may
// leave its caret style set as it exits, as Bubble Tea does.
func (r *replay) isPristine(st vt.State) bool {
	p := r.pristine
	return st.Title == p.Title &&
		st.ShownProgress() == p.ShownProgress() &&
		st.ProgramStatusGeneration == p.ProgramStatusGeneration &&
		st.AltScreen == p.AltScreen &&
		st.Foreground == p.Foreground &&
		st.Background == p.Background &&
		st.ReverseColors == p.ReverseColors &&
		len(st.PromptMarks) == len(p.PromptMarks) &&
		st.Cursor.X == p.Cursor.X && st.Cursor.Y == p.Cursor.Y &&
		st.Cursor.Visible == p.Cursor.Visible &&
		len(r.term.Images()) == 0 &&
		strings.TrimSpace(r.term.Text()) == ""
}

// send passes on cf, preceded by the opening frame if cf comes after the
// window's start.
func (r *replay) send(cf CellFrame) error {
	if o := r.opening; o != nil {
		r.opening = nil
		if cf.At > r.from {
			if err := r.frame(*o); err != nil {
				return err
			}
		}
	}
	r.emitted = true
	return r.frame(cf)
}

// finish ensures the recording has at least one frame: the pending opening
// frame, or else the current terminal if nothing was emitted. Held
// pristine frames are dropped, so the last real frame plays to the end.
func (r *replay) finish() error {
	r.blanks = nil
	switch {
	case r.frame == nil:
		return nil
	case r.opening != nil:
		cf := *r.opening
		r.opening = nil
		r.emitted = true
		return r.frame(cf)
	case !r.emitted:
		r.emitted = true
		return r.frame(r.current(r.from))
	}
	return nil
}
