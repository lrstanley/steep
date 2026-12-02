// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package play

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"getsteep.dev/steep/cmd/reel/internal/look"
	syntax "getsteep.dev/steep/cmd/reel/internal/tape"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/render"
)

// Result is what [Tape.Run] recorded.
type Result struct {
	// Timeline is the session's timeline, as recorded, including the marks
	// of Hide, Show, Screenshot, and Mark commands and one labeled
	// "tape:end" after the last command.
	Timeline *reel.Timeline
	// Profile is what the run's outputs were, or with [WithoutRecording]
	// would have been, written with.
	Profile reel.Profile
	// Warnings are about settings reel ignores or only approximates, each
	// starting with the position of its command.
	Warnings []string
}

// RunOption configures [Tape.Run].
type RunOption func(*runConfig)

type runConfig struct {
	program  func(ctx context.Context, s *reel.Session) error
	look     look.Look
	profile  reel.Profile
	noRecord bool
}

// WithProgram runs the tape's commands against an in-process program
// instead of its Set Shell shell: fn is started on the session in its own
// goroutine, and should read the session's input and write its output
// until ctx is done, which it is once the commands have run. An error fn
// returns before then fails the run. A tape with Set Shell, Env, or Require
// is an error, since there is no shell for them.
func WithProgram(fn func(ctx context.Context, s *reel.Session) error) RunOption {
	return func(cfg *runConfig) { cfg.program = fn }
}

// WithLook sets how the recording looks over the tape's settings: the
// fields l sets replace the tape's.
func WithLook(l look.Look) RunOption {
	return func(cfg *runConfig) { cfg.look = l }
}

// WithProfile sets outputs and effects over the tape's: p's outputs, when
// it has any, replace the tape's Output commands (but not its Screenshots),
// and its effects are added to the tape's. Its encoding options, path
// variables, and limits are kept; the rest of it comes from the tape and
// [WithLook]. A tape cannot set limits, so it cannot raise its own.
func WithProfile(p reel.Profile) RunOption {
	return func(cfg *runConfig) { cfg.profile = p }
}

// WithoutRecording runs the tape without writing its outputs, such as to
// export [Result.Timeline] with [Result.Profile] only when the run fails.
func WithoutRecording() RunOption {
	return func(cfg *runConfig) { cfg.noRecord = true }
}

// Run runs the tape and writes its outputs. It checks every Require and
// output first, then opens a session, starts the target (its shell, or see
// [WithProgram]), runs the commands, and writes the outputs with
// [reel.Record] as the commands run.
//
// Timing is wall-clock: Sleep and typing really wait. An error from a
// command is a [*syntax.Error] at its position; a Wait that times out, or
// that the program exits during, wraps the [*reel.WaitError], and reports
// the screen it last saw. Once the
// session is open, the Result holds its timeline even when Run fails.
//
// The screen is Columns by Rows when both are set. Otherwise it is the
// most cells of FontSize that fit Width by Height pixels with the padding,
// margin, and window bar (see [render.Renderer.Fit]). With Columns and Rows
// set, a Width or Height without FontSize sizes the font to fit them
// instead (see [reel.Profile.Fit]).
func (t *Tape) Run(ctx context.Context, opts ...RunOption) (*Result, error) {
	var cfg runConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	res := &Result{}
	for _, w := range t.warnings {
		res.Warnings = append(res.Warnings, w.Pos.String()+": "+w.Err.Error())
	}
	if cfg.program != nil && t.host.Text != "" {
		return res, &syntax.Error{Pos: t.host.Pos, Err: fmt.Errorf("%s needs a shell, and the target is a program", t.host.Text)}
	}
	for _, req := range t.requires {
		if _, err := exec.LookPath(req.Text); err != nil {
			return res, &syntax.Error{Pos: req.Pos, Err: fmt.Errorf("unmet Require: %w", err)}
		}
	}
	st := t.settings
	st.Look = st.Merge(cfg.look)
	pl, err := t.plan(st, cfg, &res.Warnings)
	if err != nil {
		return res, err
	}
	res.Profile = pl.profile

	s, err := reel.Open(ctx, pl.cols, pl.rows, reel.WithTitle(pl.profile.Title), reel.WithCursorBlink(st.cursorBlink), reel.WithLimits(pl.profile.Limits))
	if err != nil {
		return res, err
	}
	defer s.Close()
	res.Timeline = s.Timeline()
	err = setColors(s, pl.palette)
	if err != nil {
		return res, err
	}

	stop := func() error { return nil }
	if !cfg.noRecord {
		recCtx, abandon := context.WithCancel(ctx)
		defer abandon()
		rec, recErr := reel.Record(recCtx, s, pl.profile)
		if recErr != nil {
			return res, recErr
		}
		stopped := false
		defer func() {
			if !stopped {
				abandon()
				_ = rec.Stop()
			}
		}()
		stop = func() error {
			stopped = true
			return rec.Stop()
		}
	}

	runCtx, fail := context.WithCancelCause(ctx)
	defer fail(nil)
	teardown, err := t.start(ctx, s, st, cfg.program, fail)
	if err != nil {
		return res, err
	}
	defer teardown()

	err = t.Play(runCtx, s)
	if err != nil {
		return res, err
	}
	err = s.Mark(endMark)
	if err != nil {
		return res, err
	}
	// teardown waits for a program, so its error, from any time before it
	// was stopped, is known after it.
	teardown()
	if err = context.Cause(runCtx); err != nil {
		return res, fmt.Errorf("tape: %w", err)
	}
	return res, stop()
}

// Play runs the tape's commands on s, which is already running its
// program, as [Tape.Run] does once it has started one. The tape's settings
// and outputs are not used, beyond the typing speeds and wait timeouts its
// commands were compiled with. An error is a [*syntax.Error] at the
// position of the command that failed, of the cause of ctx once it is
// done, such as a program that failed.
func (t *Tape) Play(ctx context.Context, s *reel.Session) error {
	r := &runner{s: s}
	for _, l := range t.steps {
		err := context.Cause(ctx)
		if err == nil {
			err = l.step.run(ctx, r)
		}
		if err != nil {
			return &syntax.Error{Pos: l.pos, Err: cmp.Or(context.Cause(ctx), err)}
		}
	}
	return nil
}

// start starts the target on s, and returns what stops it. fail is called
// with the error of a program that ends before it is stopped.
func (t *Tape) start(ctx context.Context, s *reel.Session, st settings, program func(context.Context, *reel.Session) error, fail context.CancelCauseFunc) (func(), error) {
	ctx, stop := context.WithCancel(ctx)
	if program == nil {
		sh := shells[st.shell]
		cmd := exec.CommandContext(ctx, sh.args[0], sh.args[1:]...) //nolint:gosec // A tape runs what it says.
		cmd.Env = slices.Concat(reel.Environ(""), sh.env, t.env)
		since := s.Terminal().OutputSeq()
		p, err := reel.Exec(ctx, s, cmd)
		if err != nil {
			stop()
			return nil, err
		}
		// Closing the session hangs up on the shell, and stop kills what
		// ignores that.
		teardown := sync.OnceFunc(func() {
			_ = s.Close()
			stop()
			_, _ = p.Wait()
		})
		// Keys typed before the shell reads them are echoed ahead of its
		// prompt, so wait for it to start, for at most WaitTimeout, as output
		// that never stops never goes quiet.
		wctx, cancel := context.WithTimeout(ctx, st.waitTimeout)
		defer cancel()
		err = waitShell(wctx, s, p, since, st.waitTimeout)
		if err != nil && !errors.Is(wctx.Err(), context.DeadlineExceeded) {
			teardown()
			return nil, err
		}
		return teardown, nil
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		err := program(ctx, s)
		if ctx.Err() != nil {
			return
		}
		status := 0
		if err != nil {
			fail(fmt.Errorf("program: %w", err))
			status = 1
		}
		_ = s.Exited(status)
	}()
	return sync.OnceFunc(func() {
		stop()
		_ = s.Close()
		<-done
	}), nil
}

// waitShell waits for the shell p runs on s to start, given the output
// sequence since from before it did: until its line editor reads keys one
// at a time (see [reel.Process.Canonical]), which it does once it is ready
// for a command, and the prompt's output has settled. Where the mode is
// unknown, its first output going quiet for shellQuiet does instead, and
// for a shell that keeps canonical mode, having no line editor, for
// canonicalQuiet. With no output at all, it waits for limit.
func waitShell(ctx context.Context, s *reel.Session, p *reel.Process, since uint64, limit time.Duration) error {
	if _, ok := p.Canonical(); !ok {
		return s.WaitIdle(ctx, since, shellQuiet, limit)
	}
	term := s.Terminal()
	tick := time.NewTicker(canonicalPoll)
	defer tick.Stop()
	start := time.Now()
	var last time.Time // When the latest output was seen, if any was.
	for {
		canonical, ok := p.Canonical()
		if !ok { // The shell exited.
			return nil
		}
		if !canonical {
			return s.WaitIdle(ctx, term.OutputSeq(), promptSettle, promptSettle)
		}
		now := time.Now()
		if seq := term.OutputSeq(); seq != since && !term.Held() {
			since, last = seq, now
		}
		if last.IsZero() && now.Sub(start) >= limit || !last.IsZero() && now.Sub(last) >= canonicalQuiet {
			return nil
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
}

const (
	// canonicalPoll is how often [waitShell] reads the terminal's mode.
	canonicalPoll = time.Millisecond
	// promptSettle is how long a shell's output must go quiet after its
	// line editor takes its input, for its prompt to be drawn. The editor
	// takes it just before drawing.
	promptSettle = 20 * time.Millisecond
	// shellQuiet is how long a starting shell's output must go quiet where
	// the terminal's mode is unknown.
	shellQuiet = 200 * time.Millisecond
	// canonicalQuiet is how long a starting shell's output must go quiet
	// while the terminal stays in canonical mode. On Unix, every shell Set
	// Shell names has a line editor, which leaves it once the shell has
	// started, so this is longer than shellQuiet, to wait out a pause in a
	// slow startup that printed something. Only a shell without one waits
	// for all of it.
	canonicalQuiet = time.Second
)

// setColors makes the theme's colors the terminal's defaults, so a program
// that asks for them, such as to pick light or dark colors, gets them.
func setColors(s *reel.Session, pal render.Palette) error {
	var errs []error
	if pal.DefaultForeground != nil {
		errs = append(errs, s.SetDefaultForeground(pal.DefaultForeground))
	}
	if pal.DefaultBackground != nil {
		errs = append(errs, s.SetDefaultBackground(pal.DefaultBackground))
	}
	if pal.Cursor != nil {
		errs = append(errs, s.SetDefaultCursorColor(pal.Cursor))
	}
	return errors.Join(errs...)
}

// plan is what a run needs from the settings: the screen, the theme, and
// the profile.
type plan struct {
	cols, rows int
	palette    render.Palette
	profile    reel.Profile
}

func (t *Tape) plan(st settings, cfg runConfig, warnings *[]string) (plan, error) {
	pl := plan{cols: st.cols, rows: st.rows, profile: cfg.profile}
	pal, _, err := st.Palette()
	if err != nil {
		return pl, err
	}
	pl.palette = pal

	// With Columns and Rows, a Width or Height without FontSize sizes the
	// font to fit them; otherwise the font sizes the screen.
	fontSize := defaultFontSize
	if st.FontSize != nil {
		fontSize = *st.FontSize
	}
	fit := pl.cols > 0 && pl.rows > 0 && st.sizeSet && st.FontSize == nil
	if fit {
		fontSize = 0
		pl.profile.Fit = image.Pt(st.width, st.height)
	}
	// The named look goes under the tape's settings, and VHS's padding
	// under it.
	st.Look, err = st.Resolve(fontSize)
	if err != nil {
		return pl, err
	}
	st.Padding = cmp.Or(st.Padding, new(defaultPadding))
	opts, warns, err := st.Render(fontSize)
	if err != nil {
		return pl, err
	}
	*warnings = append(*warnings, warns...)
	pl.profile.Render = opts
	if pl.cols == 0 || pl.rows == 0 {
		r, renderErr := render.New(opts...)
		if renderErr != nil {
			return pl, renderErr
		}
		cols, rows := r.Fit(st.width, st.height)
		_ = r.Close()
		pl.cols, pl.rows = cmp.Or(pl.cols, cols), cmp.Or(pl.rows, rows)
		if pl.cols == 0 || pl.rows == 0 {
			return pl, fmt.Errorf("tape: Width %d by Height %d has no room for text at FontSize %v, with the padding and margin", st.width, st.height, fontSize)
		}
	}

	outputs := t.outputs
	if len(cfg.profile.Outputs) > 0 {
		if len(t.outputs) > 0 {
			*warnings = append(*warnings, fmt.Sprintf("the outputs given replace the tape's %d Output commands", len(t.outputs)))
		}
		outputs = cfg.profile.Outputs
	}
	pl.profile.Outputs = slices.Concat(outputs, t.shots)
	if len(pl.profile.Outputs) == 0 && !cfg.noRecord {
		return pl, errors.New("tape: no outputs; add one, such as Output demo.gif")
	}
	if t.hide != nil {
		for _, f := range outputs {
			if filepath.Ext(f.Path) == ".cast" {
				return pl, &syntax.Error{Pos: *t.hide, Err: fmt.Errorf("an asciicast output (%s) holds the recording uncut, so the tape cannot Hide", f.Path)}
			}
		}
	}
	st.Profile(&pl.profile)
	pl.profile.Effects = slices.Concat(cfg.profile.Effects, t.effects, t.hideEffects(), st.Effects())
	// Captions draw by default, by the profile's own Captions effect if it
	// has one.
	if captions, _ := st.Captions(); !effects.HasCaptions(pl.profile.Effects) {
		pl.profile.Effects = append(pl.profile.Effects, captions)
	}
	return pl, nil
}

// hideEffects returns the [effects.Hide] that cuts what the tape's Hide
// and Show commands hide, if any.
func (t *Tape) hideEffects() []reel.Effect {
	var rules []effects.HideRule
	if t.leadingHide {
		rules = append(rules, effects.HideBetween("", showMark))
	}
	if t.spans {
		rules = append(rules, effects.HideBetween(hideMark, showMark))
	}
	if t.hideRest {
		rules = append(rules, effects.HideBetween(hideRestMark, ""))
	}
	if len(rules) == 0 {
		return nil
	}
	return []reel.Effect{effects.Hide(rules...)}
}

// step is one command a run carries out.
type step interface {
	run(ctx context.Context, r *runner) error
}

// runner is what steps share in a run.
type runner struct {
	s *reel.Session
	// clipboard is what Copy copied, for Paste. It is the run's own, not the
	// host's clipboard, as VHS uses.
	clipboard string
}

// sleep waits for d, or until ctx is done.
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

// maxLag is how far behind its pauses a command's input may fall before
// its [pacer] starts over from where it is, as [reel.Delay]'s does.
const maxLag = 250 * time.Millisecond

// pacer times the pauses of one command's input by deadline, as
// [reel.Delay]'s do: each step is due delay after the one before was due,
// so the time sending takes, and the host's lag waking from a sleep, do not
// add up over a long Type. A step more than maxLag late is due delay after
// now instead, rather than sent at once with the others it is behind on.
// Unlike [reel.Delay]'s, a pause ends with ctx.
type pacer struct {
	delay time.Duration
	next  time.Time
}

func newPacer(delay time.Duration) *pacer {
	return &pacer{delay: delay, next: time.Now()}
}

// pause waits, after a step is sent, until the next one is due, or until
// ctx is done.
func (p *pacer) pause(ctx context.Context) error {
	if p.delay <= 0 {
		return nil
	}
	now := time.Now()
	p.next = p.next.Add(p.delay)
	if now.Sub(p.next) > maxLag {
		p.next = now.Add(p.delay)
	}
	return sleep(ctx, p.next.Sub(now))
}

// repeat runs press n times, each followed by a [pacer]'s pause of d.
func repeat(ctx context.Context, n int, d time.Duration, press func() error) error {
	pace := newPacer(d)
	for range n {
		if err := context.Cause(ctx); err != nil {
			return err
		}
		if err := press(); err != nil {
			return err
		}
		if err := pace.pause(ctx); err != nil {
			return err
		}
	}
	return nil
}

type typeStep struct {
	text  string
	delay time.Duration
}

func (c typeStep) run(ctx context.Context, r *runner) error { return Type(ctx, r.s, c.text, c.delay) }

// Type types text into s, a key every delay (see [pacer]), until ctx is
// done.
func Type(ctx context.Context, s *reel.Session, text string, delay time.Duration) error {
	if delay <= 0 {
		return s.Type(text)
	}
	pace := newPacer(delay)
	for _, key := range text {
		if err := s.Type(string(key)); err != nil {
			return err
		}
		if err := pace.pause(ctx); err != nil {
			return err
		}
	}
	return nil
}

// keyStep presses a key, named as [vt.ParseKey] names it.
type keyStep struct {
	key    string
	delay  time.Duration
	repeat int
}

func (c keyStep) run(ctx context.Context, r *runner) error {
	return Press(ctx, r.s, c.key, c.repeat, c.delay)
}

// Press presses the key [vt.ParseKey] names n times, a press every delay
// (see [pacer]), until ctx is done.
func Press(ctx context.Context, s *reel.Session, key string, n int, delay time.Duration) error {
	return repeat(ctx, n, delay, func() error { return s.Key(key) })
}

// scrollStep scrolls the viewport a row at a time, as VHS does.
type scrollStep struct {
	up     bool
	delay  time.Duration
	repeat int
}

func (c scrollStep) run(ctx context.Context, r *runner) error {
	scroll := r.s.ScrollDown
	if c.up {
		scroll = r.s.ScrollUp
	}
	return repeat(ctx, c.repeat, c.delay, func() error { return scroll(1) })
}

type sleepStep struct{ d time.Duration }

func (c sleepStep) run(ctx context.Context, _ *runner) error { return sleep(ctx, c.d) }

// waitStep waits for a regular expression to match the cursor's line, or
// with screen, the screen, each line without its trailing spaces, as VHS
// matches.
type waitStep struct {
	screen  bool
	timeout time.Duration
	re      *regexp.Regexp
}

func (c waitStep) run(ctx context.Context, r *runner) error {
	var cond reel.Condition = trimmedMatch{c.re}
	if !c.screen {
		cond = reel.OnCursorLine(cond)
	}
	wctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	_, err := r.s.Wait(wctx, cond)
	var werr *reel.WaitError
	var exit *reel.ExitError
	what := cond.String()
	if c.screen {
		what += " on the screen"
	}
	switch {
	case !errors.As(err, &werr) || ctx.Err() != nil:
	case errors.As(err, &exit):
		return fmt.Errorf("wait for %s failed: the program exited with status %d; the screen was:\n%s\n%w", what, exit.Status, TrimScreen(werr.Last), err)
	case errors.Is(werr.Err, context.DeadlineExceeded):
		return fmt.Errorf("wait for %s timed out after %v; the screen was:\n%s\n%w", what, c.timeout, TrimScreen(werr.Last), err)
	}
	return err
}

// trimmedMatch is a [reel.Condition] that holds when re matches the text,
// each line without its trailing spaces.
type trimmedMatch struct{ re *regexp.Regexp }

func (m trimmedMatch) Check(screen reel.ScreenText) ([]reel.Match, bool) {
	return nil, m.re.MatchString(trimLines(screen.Text))
}

func (m trimmedMatch) String() string { return fmt.Sprintf("/%s/", m.re) }

// trimLines removes the spaces at the end of each line of text.
func trimLines(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// TrimScreen is a screen's text without the spaces at the end of each line,
// or blank lines at its end.
func TrimScreen(text string) string {
	return strings.TrimRight(trimLines(text), "\n")
}

// resizeStep resizes the terminal.
type resizeStep struct{ cols, rows int }

func (c resizeStep) run(_ context.Context, r *runner) error { return r.s.Resize(c.cols, c.rows) }

type markStep struct{ label string }

func (c markStep) run(_ context.Context, r *runner) error { return r.s.Mark(c.label) }

// annotateStep places an annotation, such as a caption.
type annotateStep struct{ a reel.Annotation }

func (c annotateStep) run(_ context.Context, r *runner) error { return r.s.Annotate(c.a) }

type copyStep struct{ text string }

func (c copyStep) run(_ context.Context, r *runner) error {
	r.clipboard = c.text
	return nil
}

type pasteStep struct{}

func (pasteStep) run(_ context.Context, r *runner) error {
	if r.clipboard == "" {
		return nil
	}
	return r.s.Paste(r.clipboard)
}
