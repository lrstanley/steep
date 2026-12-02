// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build unix

package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"getsteep.dev/steep/reel"
)

// serve starts a session of sh in a new directory, and returns the
// directory and the session's result once it stops. opts change its
// config.
func serve(t *testing.T, linger time.Duration, opts ...func(*Config)) (dir string, done <-chan error) {
	t.Helper()
	// Socket paths are limited to about 100 bytes, which t.TempDir can pass.
	dir, err := os.MkdirTemp("", "reel") //nolint:usetesting // See above.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	ready := make(chan error, 1)
	served := make(chan error, 1)
	cfg := Config{
		Dir: dir, Name: "sh", Cols: 40, Rows: 5, Linger: linger,
		Command: []string{"sh"}, Env: []string{"PS1=$ "},
		Ready: func(err error) { ready <- err },
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	go func() { served <- Serve(t.Context(), cfg) }()
	if err = <-ready; err != nil {
		t.Fatal(err)
	}
	return dir, served
}

func call(t *testing.T, dir string, req Request) *Response {
	t.Helper()
	resp, err := Call(t.Context(), dir, "sh", req)
	if err != nil {
		t.Fatalf("%s: %v", req.Op, err)
	}
	return resp
}

func TestSession(t *testing.T) {
	dir, done := serve(t, time.Minute)
	// Typed before the shell reads it, the line would be echoed ahead of the
	// prompt, so the output would follow the prompt on its line.
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Text: "$ ", Timeout: 5 * time.Second}})
	call(t, dir, Request{Op: OpType, Text: "echo hel''lo\r"})
	if resp := call(t, dir, Request{Op: OpWait, Wait: &Wait{Regexp: "(?m)^hello", Timeout: 5 * time.Second}}); !strings.Contains(resp.Text, "hello") {
		t.Errorf("wait text = %q", resp.Text)
	}
	call(t, dir, Request{Op: OpMark, Label: "step:1"})
	call(t, dir, Request{Op: OpCaption, Text: "a caption", Spec: "pause=auto"})
	call(t, dir, Request{Op: OpCaption, Callout: true, Text: "the greeting", Spec: "text=hello;spotlight"})
	call(t, dir, Request{Op: OpEndCaption, Callout: true})
	call(t, dir, Request{Op: OpEndCaption})
	if _, err := Call(t.Context(), dir, "sh", Request{Op: OpCaption, Text: "x", Spec: "side=diagonal"}); err == nil {
		t.Error("caption with a bad side: no error")
	}
	if resp := call(t, dir, Request{Op: OpScreen, JSON: true}); resp.Screen == nil || resp.Screen.Cols != 40 || strings.HasSuffix(resp.Text, " ") {
		t.Errorf("screen = %+v, text %q; want the 40-column screen, tidied", resp.Screen, resp.Text)
	}
	call(t, dir, Request{Op: OpDo, Text: "Type \"echo do-ne\"\nEnter\nWait+Screen /do-ne\\n/"})

	_, err := Call(t.Context(), dir, "sh", Request{Op: OpWait, Wait: &Wait{Text: "never", Timeout: 100 * time.Millisecond}})
	var lerr *Error
	if !errors.As(err, &lerr) || lerr.Code != CodeTimeout || !strings.Contains(lerr.Screen, "do-ne") {
		t.Errorf("wait error = %#v, want a timeout with the screen", err)
	}
	_, err = Call(t.Context(), dir, "sh", Request{Op: "dance"})
	if !errors.As(err, &lerr) || lerr.Code != CodeInvalid {
		t.Errorf("unknown op error = %v, want invalid", err)
	}

	infos, err := List(t.Context(), dir)
	if err != nil || len(infos) != 1 || infos[0].Name != "sh" || infos[0].Exited {
		t.Fatalf("List = %+v, %v", infos, err)
	}
	tl, err := reel.ReadTimeline(bytes.NewReader(call(t, dir, Request{Op: OpCast}).Cast))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tl.Between("step:1", ""); err != nil {
		t.Errorf("cast lacks the mark: %v", err)
	}
	var notes []string
	for a := range tl.Annotations() {
		if strings.HasPrefix(a.Kind, "reel.caption") {
			notes = append(notes, a.Kind+" "+string(a.Data))
		}
	}
	wantNotes := []string{
		`reel.caption {"text":"a caption","pause_auto":true}`,
		`reel.caption {"text":"the greeting","anchor":{"type":"text","text":"hello"},"spotlight":true}`,
		`reel.caption.end {"callout":true}`,
		`reel.caption.end `,
	}
	if !slices.Equal(notes, wantNotes) {
		t.Errorf("caption annotations\n%q\nwant\n%q", notes, wantNotes)
	}

	call(t, dir, Request{Op: OpStop})
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if _, err = Call(t.Context(), dir, "sh", Request{Op: OpInfo}); !errors.Is(err, ErrNoSession) {
		t.Errorf("after stop: %v, want no session", err)
	}
}

// TestSessionMouse checks the mouse ops, against a shell that has turned on
// SGR reports of every mouse event, and that they reject cells off the
// screen.
func TestSessionMouse(t *testing.T) {
	dir, done := serve(t, 0)
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Text: "$ ", Timeout: 5 * time.Second}})
	call(t, dir, Request{Op: OpType, Text: `printf '\033[?1003h\033[?1006hmouse-on\n'` + "\r"})
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Regexp: "(?m)^mouse-on", Timeout: 5 * time.Second}})

	call(t, dir, Request{Op: OpClick, Button: "right", X: 1, Y: 2})
	call(t, dir, Request{Op: OpHover, X: 3, Y: 0})
	call(t, dir, Request{Op: OpDrag, X: 0, Y: 4, ToX: 2, ToY: 4})
	call(t, dir, Request{Op: OpWheel, Button: "down", X: 39, Y: 4, Repeat: 2})
	call(t, dir, Request{Op: OpWheel, Button: "left", X: 0, Y: 0})
	for _, req := range []Request{
		{Op: OpClick, X: 40, Y: 0},
		{Op: OpHover, X: 0, Y: -1},
		{Op: OpDrag, X: 0, Y: 0, ToX: 0, ToY: 5},
		{Op: OpWheel, Button: "down", X: -1, Y: 0},
		{Op: OpWheel, Button: "sideways"},
		{Op: OpDrag, Button: "thumb"},
	} {
		var lerr *Error
		if _, err := Call(t.Context(), dir, "sh", req); !errors.As(err, &lerr) || lerr.Code != CodeInvalid {
			t.Errorf("%+v: error = %v, want invalid", req, err)
		}
	}

	tl, err := reel.ReadTimeline(bytes.NewReader(call(t, dir, Request{Op: OpCast}).Cast))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for in := range tl.Inputs() {
		if rest, ok := strings.CutPrefix(string(in.Data), "\x1b[<"); ok {
			got = append(got, rest)
		}
	}
	want := []string{
		"2;2;3M", "2;2;3m",
		"35;4;1M",
		"0;1;5M", "32;2;5M", "32;3;5M", "0;3;5m",
		"65;40;5M", "65;40;5M",
		"66;1;1M",
	}
	if !slices.Equal(got, want) {
		t.Errorf("mouse input:\n got %q\nwant %q", got, want)
	}
	call(t, dir, Request{Op: OpStop})
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}

// TestSessionWaitIdleRegions checks idle waits on a screen whose last row
// ticks, as a status bar's clock would.
func TestSessionWaitIdleRegions(t *testing.T) {
	dir, done := serve(t, time.Minute)
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Text: "$ ", Timeout: 5 * time.Second}})
	call(t, dir, Request{Op: OpType, Text: `i=0; while :; do i=$((i+1)); printf '\0337\033[5;1Htick %d\0338' $i; sleep 0.02; done &` + "\r"})
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Text: "tick", Timeout: 5 * time.Second}})

	wait := func(w Wait) (*Response, error) { return Call(t.Context(), dir, "sh", Request{Op: OpWait, Wait: &w}) }
	var lerr *Error
	if _, err := wait(Wait{Idle: 200 * time.Millisecond, Timeout: 500 * time.Millisecond}); !errors.As(err, &lerr) || lerr.Code != CodeTimeout {
		t.Errorf("idle with a ticking row = %v, want a timeout", err)
	}
	for _, w := range []Wait{
		{Ignore: []string{"row=-1"}},
		{Ignore: []string{"re=tick \\d+"}},
		{Only: []string{"rows=0-4"}},
	} {
		w.Idle, w.Timeout = 200*time.Millisecond, 5*time.Second
		if resp, err := wait(w); err != nil || !strings.Contains(resp.Text, "tick") {
			t.Errorf("idle %+v = %+v, %v, want the screen", w, resp, err)
		}
	}
	if _, err := wait(Wait{Idle: 100 * time.Millisecond, Only: []string{"text=never"}, Timeout: 300 * time.Millisecond}); !errors.As(err, &lerr) || lerr.Code != CodeTimeout {
		t.Errorf("idle on a region not on the screen = %v, want a timeout", err)
	}
	for _, w := range []Wait{
		{Text: "$ ", Ignore: []string{"row=-1"}},
		{Idle: time.Second, Only: []string{"pixel=1"}},
		{Idle: time.Second, Ignore: []string{"re=("}},
	} {
		if _, err := wait(w); !errors.As(err, &lerr) || lerr.Code != CodeInvalid {
			t.Errorf("wait %+v = %v, want invalid", w, err)
		}
	}

	call(t, dir, Request{Op: OpType, Text: "kill $!\r"})
	call(t, dir, Request{Op: OpStop})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// TestResponseText checks that a blank screen's response still has "text",
// so its JSON has the same keys as any other.
func TestResponseText(t *testing.T) {
	b, err := json.Marshal(Response{Screen: &reel.Screen{}})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(`"text":""`)) {
		t.Errorf("JSON = %s, want an empty text", b)
	}
}

// TestSessionExited checks that a session stays up after its program
// exits, refusing input, until it lingers out.
func TestSessionExited(t *testing.T) {
	dir, done := serve(t, 300*time.Millisecond)
	call(t, dir, Request{Op: OpType, Text: "exit 3\r"})
	deadline := time.Now().Add(5 * time.Second)
	for {
		info := call(t, dir, Request{Op: OpInfo}).Info
		if info.Exited {
			if info.Status != 3 {
				t.Errorf("status = %d, want 3", info.Status)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the program never exited")
		}
		time.Sleep(20 * time.Millisecond)
	}
	_, err := Call(t.Context(), dir, "sh", Request{Op: OpType, Text: "x"})
	var lerr *Error
	if !errors.As(err, &lerr) || lerr.Code != CodeExited {
		t.Errorf("type after exit = %v, want exited", err)
	}
	// A wait for what the program left on the screen still works, and one for
	// what it never will show fails rather than timing out.
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Text: "exit 3", Timeout: time.Minute}})
	resp, err := Call(t.Context(), dir, "sh", Request{Op: OpWait, Wait: &Wait{Text: "never", Timeout: time.Minute}})
	if !errors.As(err, &lerr) || lerr.Code != CodeExited || !strings.Contains(err.Error(), "status 3") ||
		resp == nil || !strings.Contains(resp.Text, "exit 3") {
		t.Errorf("wait after exit = %+v, %v, want exited with the screen", resp, err)
	}
	select {
	case err = <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the session did not linger out")
	}
}

// TestSessionWorkDir checks that a program started in a directory, with an
// environment of its own, has that directory as PWD.
func TestSessionWorkDir(t *testing.T) {
	work, err := os.MkdirTemp("", "wd") //nolint:usetesting // Short, to fit the screen.
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(work) })
	dir, done := serve(t, time.Minute, func(c *Config) {
		c.Command, c.WorkDir = []string{"printenv", "PWD"}, work
	})
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Text: work, Timeout: 5 * time.Second}})
	call(t, dir, Request{Op: OpStop})
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}

func TestServeRejects(t *testing.T) {
	dir, _ := serve(t, time.Minute)
	err := Serve(context.Background(), Config{Dir: dir, Name: "sh", Cols: 10, Rows: 2, Command: []string{"sh"}})
	if err == nil || !strings.Contains(err.Error(), "already running") {
		t.Errorf("second session = %v, want already running", err)
	}
	err = Serve(context.Background(), Config{Dir: dir, Name: "../x", Cols: 10, Rows: 2, Command: []string{"sh"}})
	if err == nil || !strings.Contains(err.Error(), "invalid session name") {
		t.Errorf("bad name = %v", err)
	}
}

// TestRequestTooLarge checks that the server answers a request past
// MaxRequestBytes, such as an unterminated string, with an error rather
// than reading it without end.
func TestRequestTooLarge(t *testing.T) {
	dir, done := serve(t, time.Minute)
	conn, err := net.Dial("unix", Socket(dir, "sh"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// The client never ends the string; it writes until the server hangs up.
	go func() {
		_, _ = conn.Write([]byte(`{"op":"type","text":"`))
		chunk := bytes.Repeat([]byte("a"), 64<<10)
		for range 2 * MaxRequestBytes / len(chunk) {
			if _, werr := conn.Write(chunk); werr != nil {
				return
			}
		}
	}()
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	var resp Response
	if err = json.NewDecoder(conn).Decode(&resp); err != nil {
		t.Fatalf("reading the response: %v", err)
	}
	if resp.Code != CodeInvalid || !strings.Contains(resp.Error, "larger than 1048576 bytes") {
		t.Errorf("response = %+v, want an invalid request that is too large", resp)
	}
	// The session still answers requests of a reasonable size.
	call(t, dir, Request{Op: OpType, Text: strings.Repeat("a", 64<<10)})
	call(t, dir, Request{Op: OpStop})
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSessionTimeout(t *testing.T) {
	const timeout = 300 * time.Millisecond
	dir, done := serve(t, time.Minute, func(c *Config) { c.Timeout = timeout })

	// A wait that outlasts the timeout holds it off.
	start := time.Now()
	_, err := Call(t.Context(), dir, "sh", Request{Op: OpWait, Wait: &Wait{Text: "never", Timeout: 3 * timeout}})
	var lerr *Error
	if !errors.As(err, &lerr) || lerr.Code != CodeTimeout {
		t.Fatalf("long wait = %v, want it to time out on its own", err)
	}

	// Info, which listing makes, does not hold it off.
	deadline := time.After(10 * time.Second)
	for {
		select {
		case err = <-done:
			if err != nil {
				t.Fatal(err)
			}
			if took := time.Since(start); took < 4*timeout {
				t.Errorf("stopped after %v, want the wait's %v and then the timeout's %v", took, 3*timeout, timeout)
			}
			if _, err = Call(t.Context(), dir, "sh", Request{Op: OpInfo}); !errors.Is(err, ErrNoSession) {
				t.Errorf("info after the timeout = %v, want no session", err)
			}
			return
		case <-time.After(timeout / 4):
			_, _ = Call(t.Context(), dir, "sh", Request{Op: OpInfo})
		case <-deadline:
			t.Fatal("the session did not time out")
		}
	}
}

func TestSessionScreenANSI(t *testing.T) {
	dir, done := serve(t, time.Minute)
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Text: "$ ", Timeout: 5 * time.Second}})
	call(t, dir, Request{Op: OpType, Text: `printf '\033[1;31mred\033[m plain\n'` + "\r"})
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Regexp: "(?m)^red plain", Timeout: 5 * time.Second}})
	resp := call(t, dir, Request{Op: OpScreen, ANSI: true})
	if !strings.Contains(resp.ANSI, "\x1b[0;1;38;5;1mred\x1b[0m plain") {
		t.Errorf("ansi = %q, want the red text in its style", resp.ANSI)
	}
	if strings.Contains(resp.ANSI, "48;2") {
		t.Errorf("ansi = %q, want no background with the default colors", resp.ANSI)
	}

	// A background the program sets is written into every cell.
	call(t, dir, Request{Op: OpType, Text: `printf '\033]11;#102030\007'; clear` + "\r"})
	call(t, dir, Request{Op: OpWait, Wait: &Wait{Gone: "red", Timeout: 5 * time.Second}})
	resp = call(t, dir, Request{Op: OpScreen, ANSI: true})
	lines := strings.Split(resp.ANSI, "\n")
	if len(lines) != 5 || !strings.Contains(lines[4], "48;2;16;32;48m"+strings.Repeat(" ", 40)+"\x1b[m") {
		t.Errorf("ansi = %q, want 5 rows filled with the background", resp.ANSI)
	}
	call(t, dir, Request{Op: OpStop})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
