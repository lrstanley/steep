// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"getsteep.dev/steep/cmd/reel/internal/spec"
	"getsteep.dev/steep/reel/effects"

	"getsteep.dev/steep/cmd/reel/internal/paint"
	"getsteep.dev/steep/cmd/reel/internal/play"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/region"
	"getsteep.dev/steep/reel/vt"
)

// Config is how [Serve] starts a session.
type Config struct {
	Dir, Name  string
	Cols, Rows int
	Command    []string
	// Env is added to the host's environment; WorkDir is the program's
	// working directory.
	Env     []string
	WorkDir string
	// Linger is how long the server stays up once the program exits, so
	// its last screen and recording can still be read.
	Linger time.Duration
	// Timeout stops the session, and the program, once no request has
	// come for this long, so a session left running does not run for good.
	// A request in progress, such as a long wait, holds it off, and info
	// requests, which listing the sessions makes, do not count. Zero never
	// stops it.
	Timeout time.Duration
	// Ready is called once the session is listening, or with the error
	// that stopped it from starting.
	Ready func(error)
}

// server is a running session.
type server struct {
	s    *reel.Session
	info Info
	// input is held by the request sending the program input, so that the
	// keys of two requests do not interleave.
	input sync.Mutex
	// mu guards info's exit status.
	mu       sync.Mutex
	exited   chan struct{}
	stop     context.CancelFunc
	stopOnce sync.Once
	// defaultFg and defaultBg are the emulator's default colors, from
	// before the program ran, to tell the colors it sets from them.
	defaultFg, defaultBg color.NRGBA

	// idle stops the server once no request has come for a while.
	idle *idleTimer
}

// idleTimer calls a function once no request has been in progress for d.
type idleTimer struct {
	mu   sync.Mutex
	t    *time.Timer
	d    time.Duration
	busy int       // Requests in progress.
	last time.Time // When the last one ended.
}

// newIdleTimer returns an idle timer that calls stop, or nil, which never
// does, when d is not above 0.
func newIdleTimer(d time.Duration, stop func()) *idleTimer {
	if d <= 0 {
		return nil
	}
	it := &idleTimer{d: d}
	it.t = time.AfterFunc(d, func() {
		it.mu.Lock()
		defer it.mu.Unlock()
		// A request may have begun, or begun and ended, as it fired.
		if it.busy == 0 && time.Since(it.last) >= it.d {
			stop()
		}
	})
	return it
}

// hold holds the timer off for a request, until the request calls release
// at its end.
func (it *idleTimer) hold() (release func()) {
	if it == nil {
		return func() {}
	}
	it.mu.Lock()
	defer it.mu.Unlock()
	it.busy++
	it.t.Stop()
	return func() {
		it.mu.Lock()
		defer it.mu.Unlock()
		it.busy--
		if it.busy == 0 {
			it.last = time.Now()
			it.t.Reset(it.d)
		}
	}
}

// close stops the timer.
func (it *idleTimer) close() {
	if it != nil {
		it.t.Stop()
	}
}

// caption returns the annotation of the caption or callout req asks for.
func caption(req Request) (reel.Annotation, error) {
	if !req.Callout {
		opts, err := spec.Caption(req.Spec)
		if err != nil {
			return reel.Annotation{}, err
		}
		return effects.NewCaption(req.Text, opts...)
	}
	region, opts, err := spec.Callout(req.Spec)
	if err != nil {
		return reel.Annotation{}, err
	}
	return effects.NewCallout(region, req.Text, opts...)
}

// Serve starts the program cfg names on a session, and serves requests
// for it until a stop request, or cfg.Linger after the program exits, or
// ctx is done.
func Serve(ctx context.Context, cfg Config) (err error) {
	ready := func(readyErr error) {
		if cfg.Ready != nil {
			cfg.Ready(readyErr)
			cfg.Ready = nil
		}
	}
	defer func() { ready(err) }()
	if !ValidName(cfg.Name) {
		return errInvalidName(cfg.Name)
	}
	if len(cfg.Command) == 0 {
		return errors.New("no command")
	}
	// The name's lock, held for the server's life, makes the server the
	// only one that removes or binds its socket.
	lk, err := lock(filepath.Join(cfg.Dir, cfg.Name+".lock"))
	if errors.Is(err, errLocked) {
		return fmt.Errorf("session %q is already running", cfg.Name)
	}
	if err != nil {
		return err
	}
	defer lk.Close()
	sock := Socket(cfg.Dir, cfg.Name)
	if sockErr := checkSocket(sock); sockErr != nil {
		return sockErr
	}
	_ = os.Remove(sock) // A stale socket of a server that is gone.

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "unix", sock)
	if err != nil {
		return err
	}
	defer os.Remove(sock)
	defer ln.Close()
	s, err := reel.Open(ctx, cfg.Cols, cfg.Rows, reel.WithTitle(cfg.Name))
	if err != nil {
		return err
	}
	defer s.Close()
	defaultFg, defaultBg := s.Terminal().Foreground(), s.Terminal().Background()
	cmd := exec.CommandContext(ctx, cfg.Command[0], cfg.Command[1:]...) //nolint:gosec // Running it is the point.
	cmd.Dir = cfg.WorkDir
	if cfg.Env != nil {
		cmd.Env = append(reel.Environ(cmd.Dir), cfg.Env...)
	}
	p, err := reel.Exec(ctx, s, cmd)
	if err != nil {
		return err
	}

	srv := &server{
		s:         s,
		exited:    make(chan struct{}),
		stop:      stop,
		defaultFg: defaultFg, defaultBg: defaultBg,
		info: Info{
			Name: cfg.Name, PID: cmd.Process.Pid, Command: cfg.Command,
			Cols: cfg.Cols, Rows: cfg.Rows, Started: time.Now(),
		},
	}
	go func() {
		status, _ := p.Wait()
		srv.mu.Lock()
		srv.info.Exited, srv.info.Status = true, status
		srv.mu.Unlock()
		close(srv.exited)
		select {
		case <-time.After(cfg.Linger):
			stop()
		case <-ctx.Done():
		}
	}()
	srv.idle = newIdleTimer(cfg.Timeout, func() { srv.stopOnce.Do(srv.stop) })
	defer srv.idle.close()
	context.AfterFunc(ctx, func() { _ = ln.Close() })
	ready(nil)

	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			if ctx.Err() != nil {
				return nil
			}
			return acceptErr
		}
		wg.Go(func() { srv.serve(ctx, conn) })
	}
}

// MaxRequestBytes bounds a request, so a client cannot make the server
// read one without end, such as an unterminated string.
const MaxRequestBytes = 1 << 20

// errRequestTooLarge is the error reading a request past MaxRequestBytes.
var errRequestTooLarge = fmt.Errorf("request is larger than %d bytes", MaxRequestBytes)

// serve answers the one request of conn.
func (srv *server) serve(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	var req Request
	var resp *Response
	in := &io.LimitedReader{R: conn, N: MaxRequestBytes}
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		if in.N == 0 {
			err = errRequestTooLarge
		}
		resp = &Response{Error: fmt.Sprintf("invalid request: %v", err), Code: CodeInvalid}
	} else {
		// Listing sessions sends info, which should not keep them up.
		if req.Op != OpInfo {
			defer srv.idle.hold()()
		}
		resp = srv.handle(ctx, req)
	}
	_ = json.NewEncoder(conn).Encode(resp)
	// Windows resets a connection closed with input unread, which can
	// discard the response before the client reads it; ending the output,
	// then waiting a moment for the client to close, closes it cleanly.
	if uc, ok := conn.(*net.UnixConn); ok && uc.CloseWrite() == nil {
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		_, _ = io.Copy(io.Discard, conn)
	}
	if req.Op == OpStop && resp.Error == "" {
		srv.stopOnce.Do(srv.stop)
	}
}

// inputOps are the ops that send the program input, and so need it not to
// have exited, and run one at a time.
var inputOps = map[string]bool{
	OpType: true, OpKey: true, OpPaste: true, OpClick: true, OpHover: true, OpDrag: true, OpWheel: true, OpDo: true,
}

// buttons are the mouse buttons a click or drag names, and wheelButtons the
// directions a wheel turn does.
var (
	buttons      = map[string]vt.MouseButton{"": vt.MouseLeft, "left": vt.MouseLeft, "middle": vt.MouseMiddle, "right": vt.MouseRight}
	wheelButtons = map[string]vt.MouseButton{
		"up": vt.MouseWheelUp, "down": vt.MouseWheelDown, "left": vt.MouseWheelLeft, "right": vt.MouseWheelRight,
	}
)

// mouse answers a click, drag, hover, or wheel op.
func mouse(ctx context.Context, s *reel.Session, req Request) *Response {
	at, to := image.Pt(req.X, req.Y), image.Pt(req.ToX, req.ToY)
	cells := []image.Point{at}
	if req.Op == OpDrag {
		cells = append(cells, to)
	}
	button, ok := buttons[req.Button]
	if req.Op == OpWheel {
		button, ok = wheelButtons[req.Button]
	}
	switch {
	case req.Op == OpWheel && !ok:
		return &Response{Error: fmt.Sprintf("unknown wheel direction %q, want up, down, left, or right", req.Button), Code: CodeInvalid}
	case req.Op != OpHover && !ok:
		return &Response{Error: fmt.Sprintf("unknown button %q, want left, middle, or right", req.Button), Code: CodeInvalid}
	}
	if err := play.OnScreen(s, req.Op, cells...); err != nil {
		return &Response{Error: err.Error(), Code: CodeInvalid}
	}
	var err error
	switch req.Op {
	case OpClick:
		err = s.Click(button, at.X, at.Y)
	case OpDrag:
		err = play.Drag(ctx, s, button, at, to, req.Delay)
	case OpWheel:
		err = play.Wheel(ctx, s, button, at.X, at.Y, max(req.Repeat, 1), req.Delay)
	default:
		err = s.Mouse(vt.MouseMotion, vt.MouseUnknown, at.X, at.Y)
	}
	if err != nil {
		return failed(err)
	}
	return &Response{}
}

func (srv *server) handle(ctx context.Context, req Request) *Response {
	s := srv.s
	if inputOps[req.Op] {
		srv.input.Lock()
		defer srv.input.Unlock()
		select {
		case <-srv.exited:
			return &Response{Error: "the program has exited", Code: CodeExited}
		default:
		}
	}
	var err error
	resp := &Response{}
	switch req.Op {
	case OpInfo:
		srv.mu.Lock()
		info := srv.info
		srv.mu.Unlock()
		info.Cols, info.Rows = s.Terminal().Size()
		resp.Info = &info
	case OpType:
		err = play.Type(ctx, s, req.Text, req.Delay)
	case OpKey:
		for _, k := range req.Keys {
			if err = play.Press(ctx, s, k, max(req.Repeat, 1), req.Delay); err != nil {
				break
			}
		}
	case OpPaste:
		err = s.Paste(req.Text)
	case OpClick, OpDrag, OpHover, OpWheel:
		return mouse(ctx, s, req)
	case OpScroll:
		if req.Repeat < 0 {
			err = s.ScrollDown(-req.Repeat)
		} else {
			err = s.ScrollUp(req.Repeat)
		}
	case OpResize:
		err = s.Resize(req.Cols, req.Rows)
	case OpMark:
		err = s.Mark(req.Label)
	case OpCaption:
		a, capErr := caption(req)
		if capErr != nil {
			return &Response{Error: capErr.Error(), Code: CodeInvalid}
		}
		err = s.Annotate(a)
	case OpEndCaption:
		a := effects.EndCaption()
		if req.Callout {
			a = effects.EndCallout()
		}
		err = s.Annotate(a)
	case OpWait:
		return srv.wait(ctx, req.Wait)
	case OpScreen:
		text, screenErr := s.ScreenText()
		if screenErr != nil {
			return failed(screenErr)
		}
		resp.Text = play.TrimScreen(text.Text)
		if req.JSON {
			resp.Screen = s.Screen()
		}
		if req.ANSI {
			resp.ANSI = srv.ansi()
		}
	case OpCast:
		var buf bytes.Buffer
		_, err = s.Timeline().WriteCast(ctx, &buf, reel.CastV2)
		resp.Cast = buf.Bytes()
	case OpDo:
		var tp *play.Tape
		if tp, err = play.Parse(strings.NewReader(req.Text)); err == nil {
			err = tp.Play(ctx, s)
		}
	case OpStop:
	default:
		return &Response{Error: fmt.Sprintf("unknown op %q", req.Op), Code: CodeInvalid}
	}
	if err != nil {
		return failed(err)
	}
	return resp
}

func failed(err error) *Response {
	return &Response{Error: err.Error(), Code: CodeFailed}
}

// settleOptions returns the options of w's idle wait: its Ignore and Only
// regions.
func settleOptions(w *Wait) ([]reel.SettleOption, error) {
	var opts []reel.SettleOption
	for _, set := range []struct {
		name    string
		specs   []string
		options func(...region.Region) reel.SettleOption
	}{{"ignore", w.Ignore, reel.SettleIgnore}, {"only", w.Only, reel.SettleOnly}} {
		for _, s := range set.specs {
			r, err := spec.Region(s)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", set.name, err)
			}
			opts = append(opts, set.options(r))
		}
	}
	return opts, nil
}

// wait answers an [OpWait].
func (srv *server) wait(ctx context.Context, w *Wait) *Response {
	if w == nil {
		return &Response{Error: "wait: nothing to wait for", Code: CodeInvalid}
	}
	timeout := w.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if w.Idle <= 0 && (len(w.Ignore) > 0 || len(w.Only) > 0) {
		return &Response{Error: "wait: ignore and only need idle", Code: CodeInvalid}
	}
	var cond reel.Condition
	switch {
	case w.Text != "":
		cond = reel.Contains(w.Text)
	case w.Gone != "":
		cond = reel.NotContains(w.Gone)
	case w.Regexp != "":
		re, reErr := regexp.Compile(w.Regexp)
		if reErr != nil {
			return &Response{Error: fmt.Sprintf("wait: %v", reErr), Code: CodeInvalid}
		}
		cond = reel.Matches(re)
	case w.Idle > 0:
		opts, optsErr := settleOptions(w)
		if optsErr != nil {
			return &Response{Error: fmt.Sprintf("wait: %v", optsErr), Code: CodeInvalid}
		}
		text, settleErr := srv.s.WaitSettle(ctx, w.Idle, opts...)
		return waited(text, settleErr, timeout)
	default:
		return &Response{Error: "wait: give text, gone, regexp, or idle", Code: CodeInvalid}
	}
	if w.CursorLine {
		cond = reel.OnCursorLine(cond)
	}
	res, err := srv.s.Wait(ctx, cond)
	return waited(res.Text, err, timeout)
}

// waited is the response to a wait that ended with text on the screen and
// err.
func waited(text string, err error, timeout time.Duration) *Response {
	var werr *reel.WaitError
	var exit *reel.ExitError
	switch {
	case err == nil:
		return &Response{Text: play.TrimScreen(text)}
	case errors.As(err, &werr) && errors.Is(werr.Err, context.DeadlineExceeded):
		return &Response{Error: fmt.Sprintf("wait for %s timed out after %v", werr.Wait, timeout), Code: CodeTimeout, Text: play.TrimScreen(werr.Last)}
	case errors.As(err, &werr) && errors.As(err, &exit):
		return &Response{Error: fmt.Sprintf("wait for %s failed: the program exited with status %d", werr.Wait, exit.Status), Code: CodeExited, Text: play.TrimScreen(werr.Last)}
	}
	return failed(err)
}

// ansi returns the screen's text in its colors and styles (see
// [paint.Screen]).
func (srv *server) ansi() string {
	term := srv.s.Terminal()
	st := term.State()
	c := paint.Colors{Reverse: st.ReverseColors, Program: st.Palette}
	// A program that sets either default color sets the look of the whole
	// screen, so both are written out, to keep them apart in a terminal
	// whose own defaults differ.
	if st.Foreground != srv.defaultFg || st.Background != srv.defaultBg {
		c.Fg, c.Bg = st.Foreground, st.Background
	}
	return paint.Screen(term.Screen(), c)
}
