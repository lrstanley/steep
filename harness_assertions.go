// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package steep

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/reel"
)

// WaitFinished waits for the program to finish. It fails the test if the
// program failed: it returned an error other than [tea.ErrProgramKilled],
// or it panicked, which Bubble Tea reports as killed. A command's nonzero
// exit status is not an error (see [Harness.ExitStatus]).
func (h *Harness) WaitFinished(opts ...Option) {
	h.tb.Helper()
	meta := WaitMeta{Kind: WaitKindFinished}
	defer h.hook(HookClose, meta)()
	cfg := collectOptions(h.tb, h.mergedOpts(opts...)...)
	w := cfg.startWait(waitNote{WaitMeta: meta})
	defer w.finish()
	h.waitFinished(cfg, w)
}

// waitFinished waits for the program to finish, setting the outcome on w.
func (h *Harness) waitFinished(cfg options, w *waitRecord) {
	h.tb.Helper()

	ctx, cancel := context.WithTimeoutCause(cfg.ctx, cfg.timeout, errWaitTimeout)
	defer cancel()
	select {
	case <-h.done:
		if programFailed(h.runErr) {
			w.ended(outcomeFailed)
			h.tb.Fatalf("the program failed: %v", h.runErr)
		}
		w.ended(outcomeSatisfied)
	case <-ctx.Done():
		w.ended(doneOutcome(ctx))
		h.tb.Fatalf("waiting for the program to finish: %v", context.Cause(ctx))
	}
}

// programFailed reports whether err, from the program's end, is a failure of
// the program. Killing it, as the harness does one that won't quit, isn't.
func programFailed(err error) bool {
	if errors.Is(err, tea.ErrProgramPanic) {
		return true
	}
	return err != nil && !errors.Is(err, tea.ErrProgramKilled)
}

// Sleep lets the program run for d, such as to hold on a screen in a
// recording or let an animation run. It fails the test if the context is
// canceled first.
//
// Prefer waiting for the expected screen, such as with [Harness.Wait], which
// does not depend on how fast the program runs.
func (h *Harness) Sleep(d time.Duration, opts ...Option) *Harness {
	h.tb.Helper()
	meta := WaitMeta{Kind: WaitKindSleep}
	defer h.hook(HookWait, meta)()

	cfg := collectOptions(h.tb, h.mergedOpts(opts...)...)
	w := h.startWait(waitNote{WaitMeta: meta, DurationMS: d.Milliseconds()})
	defer w.finish()
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		w.ended(outcomeSatisfied)
	case <-cfg.ctx.Done():
		w.ended(outcomeCanceled)
		h.tb.Fatalf("sleep canceled: %v", cfg.ctx.Err())
	}
	return h
}

// WaitSettle waits until [Harness.View] has not changed for the settle
// timeout ([WithSettle]) (see [reel.Session.WaitSettle]).
func (h *Harness) WaitSettle(opts ...Option) *Harness {
	h.tb.Helper()
	meta := WaitMeta{Kind: WaitKindSettle}
	defer h.hook(HookWait, meta)()
	cfg := collectOptions(h.tb, h.mergedOpts(opts...)...)
	w := cfg.startWait(waitNote{WaitMeta: meta, SettleMS: cfg.settleTimeout.Milliseconds()})
	defer w.finish()
	ctx, cancel := context.WithTimeoutCause(cfg.ctx, cfg.timeout, errWaitTimeout)
	defer cancel()
	if _, err := h.session.WaitSettle(ctx, cfg.settleTimeout, cfg.settleScreen...); err != nil {
		w.ended(doneOutcome(ctx))
		cfg.Fatalf(h.tb, "%v (for %s)\nlast output:\n%s", err, cfg.settleTimeout, waitLast(err))
	}
	w.ended(outcomeSatisfied)
	return h
}

// WaitFor waits until cond holds for the screen (see [reel.Session.Wait]),
// such as [reel.Matches] for a regular expression, [reel.ScreenFunc] for a
// condition of the test's own on the screen's text, [reel.OnCursorLine]
// for one on the cursor's line, or [reel.Styled] for text in a color or
// attribute. cond is checked whenever the screen changes.
func (h *Harness) WaitFor(cond reel.Condition, opts ...Option) *Harness {
	h.tb.Helper()
	note := waitNote{Kind: WaitKindCondition, Condition: cond.String()}
	defer h.hook(HookWait, note.WaitMeta)()
	h.waitScreen(cond, note, opts)
	return h
}

// Wait waits until view output contains contents. contents is a string, a
// []byte sequence, or every string in a []string.
func (h *Harness) Wait[T string | []byte | []string](contents T, opts ...Option) *Harness {
	h.tb.Helper()
	note := waitNote{Kind: WaitKindText, Text: texts(contents)}
	defer h.hook(HookWait, note.WaitMeta)()
	h.waitScreen(reel.Contains(note.Text...), note, append(opts, withReason("Wait(%q)", contents)))
	return h
}

// WaitNot waits until view output contains none of contents. contents is a
// string, a []byte sequence, or any string in a []string.
func (h *Harness) WaitNot[T string | []byte | []string](contents T, opts ...Option) *Harness {
	h.tb.Helper()
	note := waitNote{Kind: WaitKindNotText, Text: texts(contents)}
	defer h.hook(HookWait, note.WaitMeta)()
	h.waitScreen(reel.NotContains(note.Text...), note, append(opts, withReason("WaitNot(%q)", contents)))
	return h
}

// waitScreen records note and waits for cond with [reel.Session.Wait],
// recording its end, and fails the test if the timeout ([WithTimeout])
// passes first. It returns what cond found.
func (h *Harness) waitScreen(cond reel.Condition, note waitNote, opts []Option) []reel.Match {
	h.tb.Helper()
	cfg := collectOptions(h.tb, h.mergedOpts(opts...)...)
	w := cfg.startWait(note)
	defer w.finish()
	ctx, cancel := context.WithTimeoutCause(cfg.ctx, cfg.timeout, errWaitTimeout)
	defer cancel()
	res, err := h.session.Wait(ctx, cond)
	if err != nil {
		w.ended(doneOutcome(ctx))
		cfg.Fatalf(h.tb, "%v\n%slast output:\n%s", err, waitWhy(err), waitLast(err))
	}
	w.satisfied(res.Matches)
	return res.Matches
}

// waitLast returns the last screen a failed [reel.Session] wait saw.
func waitLast(err error) string {
	if werr, ok := errors.AsType[*reel.WaitError](err); ok {
		return werr.Last
	}
	return ""
}

// waitWhy returns why the condition of a failed [reel.Session] wait did not
// hold, as a line of a failure message, or "" (see [reel.Explain]).
func waitWhy(err error) string {
	if werr, ok := errors.AsType[*reel.WaitError](err); ok {
		return explained(werr.Why)
	}
	return ""
}

// AssertFor reports an error unless cond holds for the screen, such as
// [reel.Matches] for a regular expression, [reel.OnCursorLine] for a
// condition on the cursor's line, or [reel.Styled] for text in a color or
// attribute.
func (h *Harness) AssertFor(cond reel.Condition, opts ...Option) *Harness {
	h.tb.Helper()
	n := conditionNote(cond, false)
	defer h.hook(HookAssert, n.AssertMeta)()
	h.assertScreen(cond, n, opts)
	return h
}

// RequireFor is [Harness.AssertFor], failing the test immediately unless
// cond holds.
func (h *Harness) RequireFor(cond reel.Condition, opts ...Option) *Harness {
	h.tb.Helper()
	n := conditionNote(cond, true)
	defer h.hook(HookAssert, n.AssertMeta)()
	h.assertScreen(cond, n, opts)
	return h
}

// Assert reports an error unless content appears in view output. content is
// a string or every string in a []string.
func (h *Harness) Assert[T string | []string](content T, opts ...Option) *Harness {
	h.tb.Helper()
	n := textNote(AssertKindContains, texts(content), false)
	defer h.hook(HookAssert, n.AssertMeta)()
	h.assertScreen(reel.Contains(n.Text...), n, opts)
	return h
}

// Require fails the test immediately unless content appears in view output.
// content is a string or every string in a []string.
func (h *Harness) Require[T string | []string](content T, opts ...Option) *Harness {
	h.tb.Helper()
	n := textNote(AssertKindContains, texts(content), true)
	defer h.hook(HookAssert, n.AssertMeta)()
	h.assertScreen(reel.Contains(n.Text...), n, opts)
	return h
}

// AssertNot reports an error if content appears in view output. content is a
// string or any string in a []string.
func (h *Harness) AssertNot[T string | []string](content T, opts ...Option) *Harness {
	h.tb.Helper()
	n := textNote(AssertKindNotContains, texts(content), false)
	defer h.hook(HookAssert, n.AssertMeta)()
	h.assertScreen(reel.NotContains(n.Text...), n, opts)
	return h
}

// RequireNot fails the test immediately if content appears in view output.
// content is a string or any string in a []string.
func (h *Harness) RequireNot[T string | []string](content T, opts ...Option) *Harness {
	h.tb.Helper()
	n := textNote(AssertKindNotContains, texts(content), true)
	defer h.hook(HookAssert, n.AssertMeta)()
	h.assertScreen(reel.NotContains(n.Text...), n, opts)
	return h
}

// assertScreen is [checkAssert] of the screen, cursor included.
func (h *Harness) assertScreen(cond reel.Condition, n assertNote, opts []Option) {
	h.tb.Helper()
	screen, err := h.session.ScreenText()
	if err != nil {
		h.check(err)
		return
	}
	checkAssert(h.tb, collectOptions(h.tb, h.mergedOpts(opts...)...), screen, cond, n)
}

// AssertHeight reports an error unless view output has height rows. It
// allows the test to continue.
func (h *Harness) AssertHeight(height int, opts ...Option) *Harness {
	h.tb.Helper()
	defer h.hook(HookAssert, AssertMeta{Kind: AssertKindHeight})()
	AssertHeight(h.tb, h.View, height, h.mergedOpts(opts...)...)
	return h
}

// RequireHeight fails the test immediately unless view output has height
// rows.
func (h *Harness) RequireHeight(height int, opts ...Option) *Harness {
	h.tb.Helper()
	defer h.hook(HookAssert, AssertMeta{Kind: AssertKindHeight, Required: true})()
	RequireHeight(h.tb, h.View, height, h.mergedOpts(opts...)...)
	return h
}

// AssertWidth reports an error unless view output has width columns. It
// allows the test to continue.
func (h *Harness) AssertWidth(width int, opts ...Option) *Harness {
	h.tb.Helper()
	defer h.hook(HookAssert, AssertMeta{Kind: AssertKindWidth})()
	AssertWidth(h.tb, h.View, width, h.mergedOpts(opts...)...)
	return h
}

// RequireWidth fails the test immediately unless view output has width
// columns.
func (h *Harness) RequireWidth(width int, opts ...Option) *Harness {
	h.tb.Helper()
	defer h.hook(HookAssert, AssertMeta{Kind: AssertKindWidth, Required: true})()
	RequireWidth(h.tb, h.View, width, h.mergedOpts(opts...)...)
	return h
}

// AssertDimensions reports an error unless view output has width columns
// and height rows.
//
// See also [Harness.Dimensions].
func (h *Harness) AssertDimensions(width, height int, opts ...Option) *Harness {
	h.tb.Helper()
	defer h.hook(HookAssert, AssertMeta{Kind: AssertKindDimensions})()
	AssertDimensions(h.tb, h.View, width, height, h.mergedOpts(opts...)...)
	return h
}

// RequireDimensions fails the test immediately unless view output has width
// columns and height rows.
func (h *Harness) RequireDimensions(width, height int, opts ...Option) *Harness {
	h.tb.Helper()
	defer h.hook(HookAssert, AssertMeta{Kind: AssertKindDimensions, Required: true})()
	RequireDimensions(h.tb, h.View, width, height, h.mergedOpts(opts...)...)
	return h
}

// AssertMaxBytes calls act, and reports an error if the program wrote more
// than n bytes to the terminal while it ran. It catches a program that draws
// far more than what changed, which the screen doesn't show, but which is slow
// over SSH and can flicker.
//
// act does something and waits for what comes of it. What the program writes
// once act returns isn't counted, and what it was still writing before is, so
// wait for it to settle on both sides:
//
//	h.WaitSettle().AssertMaxBytes(200, func() {
//		h.Key("down").Wait("> two").WaitSettle()
//	})
//
// The bytes are those that reach the terminal, with the escape sequences, and
// the few that [Harness.ClearScrollback] sends it for the test. How many a
// change takes depends on the version of Bubble Tea, so leave n some room.
func (h *Harness) AssertMaxBytes(n int, act func(), opts ...Option) *Harness {
	h.tb.Helper()
	out := h.outputOf(act)
	defer h.hook(HookAssert, AssertMeta{Kind: AssertKindBytes})()
	h.assertMaxBytes(n, out, false, opts)
	return h
}

// RequireMaxBytes is [Harness.AssertMaxBytes], failing the test immediately if
// the program wrote more.
func (h *Harness) RequireMaxBytes(n int, act func(), opts ...Option) *Harness {
	h.tb.Helper()
	out := h.outputOf(act)
	defer h.hook(HookAssert, AssertMeta{Kind: AssertKindBytes, Required: true})()
	h.assertMaxBytes(n, out, true, opts)
	return h
}

// outputOf calls act, and returns what the program wrote while it ran.
func (h *Harness) outputOf(act func()) []byte {
	h.tb.Helper()
	timeline := h.session.Timeline()
	start := timeline.Len()
	act()
	var out []byte
	for ev := range timeline.EventsFrom(start) {
		if o, ok := ev.(reel.Output); ok {
			out = append(out, o.Data...)
		}
	}
	return out
}

// maxBytesShown is how much output a failed [Harness.AssertMaxBytes] shows.
const maxBytesShown = 2048

func (h *Harness) assertMaxBytes(n int, out []byte, required bool, opts []Option) {
	h.tb.Helper()
	got, more := len(out), ""
	if got > maxBytesShown {
		out, more = out[:maxBytesShown], fmt.Sprintf("\n(and %d more bytes)", got-maxBytesShown)
	}
	finishAssert(h.tb, collectOptions(h.tb, h.mergedOpts(opts...)...), assertNote{
		Kind: AssertKindBytes, Required: required,
		Pass:     got <= n,
		MaxBytes: &n, Bytes: &got,
	}, "expected the program to write at most %d bytes, got %d:\n%q%s", n, got, out, more)
}
