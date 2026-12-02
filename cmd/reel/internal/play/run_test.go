// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package play

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/color"
	"image/gif"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"getsteep.dev/steep/cmd/reel/internal/look"
	syntax "getsteep.dev/steep/cmd/reel/internal/tape"
	"getsteep.dev/steep/cmd/reel/internal/themes"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/render"
)

// echo is an in-process program with a "> " prompt that echoes what it
// reads, starting a new prompt on enter.
func echo(_ context.Context, s *reel.Session) error {
	if _, err := s.Write([]byte("> ")); err != nil {
		return err
	}
	buf := make([]byte, 256)
	for {
		n, err := s.Read(buf)
		if err != nil {
			return nil //nolint:nilerr // The session closed.
		}
		if _, err = s.Write(bytes.ReplaceAll(buf[:n], []byte("\r"), []byte("\r\n> "))); err != nil {
			return nil //nolint:nilerr // The session closed.
		}
	}
}

// runTape parses src, with %s replaced by dir, and runs it with opts.
func runTape(t *testing.T, src string, opts ...RunOption) (*Result, string, error) {
	t.Helper()
	return runCompiled(t, src, nil, opts...)
}

// runCompiled is runTape, compiling src with copts.
func runCompiled(t *testing.T, src string, copts []CompileOption, opts ...RunOption) (*Result, string, error) {
	t.Helper()
	dir := t.TempDir()
	tp, err := parseString(strings.ReplaceAll(src, "%s", filepath.ToSlash(dir)), copts...)
	if err != nil {
		t.Fatal(err)
	}
	res, err := tp.Run(t.Context(), opts...)
	return res, dir, err
}

func labels(tl *reel.Timeline) []string {
	var out []string
	for m := range tl.Marks() {
		out = append(out, m.Label)
	}
	return out
}

// TestRunProgram runs a tape against an in-process program.
func TestRunProgram(t *testing.T) {
	res, dir, err := runTape(t, `
Output "%s/out.snap"
Output "%s/out.cast"
Set Columns 40
Set Rows 6
Set TypingSpeed 0
Type "hello"
Enter
Wait /^>$/
Type@5ms "wor" "ld"
Backspace 2
Type "ld"
Copy "pasted"
Paste
Mark "step:1"
Screenshot "%s/shot.png"
Sleep 50ms
`, WithProgram(echo))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := os.ReadFile(filepath.Join(dir, "out.snap"))
	if err != nil {
		t.Fatal(err)
	}
	// echo writes back the DEL that Backspace sends.
	if !strings.Contains(string(snap), "> hello") || !strings.Contains(string(snap), "> wor ld\x7f\x7fldpasted") {
		t.Errorf("snap:\n%s", snap)
	}
	if fi, serr := os.Stat(filepath.Join(dir, "shot.png")); serr != nil || fi.Size() == 0 {
		t.Errorf("screenshot: %v", serr)
	}
	if h := res.Timeline.Header(); h.Cols != 40 || h.Rows != 6 {
		t.Errorf("screen = %dx%d, want 40x6", h.Cols, h.Rows)
	}
	if got, want := labels(res.Timeline), []string{"step:1", "shot", endMark}; !slices.Equal(got, want) {
		t.Errorf("marks = %q, want %q", got, want)
	}
	var paste bool
	for in := range res.Timeline.Inputs() {
		paste = paste || strings.Contains(string(in.Data), "pasted")
	}
	if !paste {
		t.Error("Paste sent no input holding the copied text")
	}
}

// TestRunShell runs a tape in a real shell. Each command is typed once the
// prompt is back: bash drops what is typed while a command runs when
// readline takes the terminal for the next prompt.
func TestRunShell(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs bash on a pseudo-terminal")
	}
	res, dir, err := runTape(t, `
Output "%s/out.snap"
Require bash
Env GREETING "hello from env"
Set Shell bash
Set Rows 10
Set TypingSpeed 0
Type "echo $GREETING" Enter
Wait+Screen /hello from env\n>/
Type "seq 1 40" Enter
Wait+Screen /\n40\n>/
ScrollUp 3
`)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := os.ReadFile(filepath.Join(dir, "out.snap"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(snap), "37") {
		t.Errorf("snap:\n%s", snap)
	}
	var scrolled bool
	for ev := range res.Timeline.Events() {
		if s, ok := ev.(reel.Scroll); ok && s.Offset == 3 {
			scrolled = true
		}
	}
	if !scrolled {
		t.Error("ScrollUp 3 did not scroll the viewport 3 rows")
	}
	var out strings.Builder
	for ev := range res.Timeline.Events() {
		if o, ok := ev.(reel.Output); ok {
			out.Write(o.Data)
		}
	}
	if !strings.Contains(out.String(), "hello from env") {
		t.Errorf("the shell did not get Env's variable:\n%q", out.String())
	}
}

// TestRunShellSlowStart checks that keys aren't typed until the shell's
// line editor is reading them, even when its startup prints something and
// then pauses for longer than output alone would be waited for.
func TestRunShellSlowStart(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs bash on a pseudo-terminal")
	}
	_, dir, err := runTape(t, `
Output "%s/out.snap"
Set Shell bash
Set TypingSpeed 0
Env PROMPT_COMMAND "echo loading; sleep 0.3; PROMPT_COMMAND="
Type "echo hi" Enter
Wait+Screen /\nhi\n>/
`)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := os.ReadFile(filepath.Join(dir, "out.snap"))
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Fields(string(snap)); !slices.Equal(lines[:5], []string{"loading", ">", "echo", "hi", "hi"}) {
		t.Errorf("the keys were typed before the prompt:\n%s", snap)
	}
}

// TestWaitShell checks how long waitShell waits for shells with and without
// a line editor.
func TestWaitShell(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("needs a pseudo-terminal")
	}
	for _, tc := range []struct {
		name     string
		args     []string
		min, max time.Duration
	}{
		// bash's line editor reads the keys once it has drawn its prompt.
		{"bash", []string{"bash", "--norc", "--noprofile"}, 0, shellQuiet},
		// So does it after a pause, without output to wait for.
		{"bash slow", []string{"bash", "--norc", "--noprofile", "-c", "sleep 0.3; PS1='> ' exec bash --norc --noprofile -i"}, 300 * time.Millisecond, 300*time.Millisecond + shellQuiet},
		// Without one, the prompt going quiet is all there is.
		{"bash noediting", []string{"bash", "--norc", "--noprofile", "--noediting"}, canonicalQuiet, canonicalQuiet + shellQuiet},
		{"dash", []string{"dash", "-i"}, canonicalQuiet, canonicalQuiet + shellQuiet},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := exec.LookPath(tc.args[0]); err != nil {
				t.Skipf("no %s", tc.args[0])
			}
			s, err := reel.Open(t.Context(), 40, 4)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			cmd := exec.CommandContext(t.Context(), tc.args[0], tc.args[1:]...)
			cmd.Env = append(reel.Environ(""), "PS1=> ")
			since := s.Terminal().OutputSeq()
			start := time.Now()
			p, err := reel.Exec(t.Context(), s, cmd)
			if err != nil {
				t.Fatal(err)
			}
			if err = waitShell(t.Context(), s, p, since, 10*time.Second); err != nil {
				t.Fatal(err)
			}
			took := time.Since(start)
			if took < tc.min || took > tc.max {
				t.Errorf("waited %v, want %v to %v", took, tc.min, tc.max)
			}
			if text := strings.TrimSpace(s.Terminal().Text()); !strings.HasSuffix(text, ">") {
				t.Errorf("screen after the wait = %q, want the prompt", text)
			}
		})
	}
}

// TestRunCommand runs a command of WithCommand.
func TestRunCommand(t *testing.T) {
	shout := WithCommand("Shout", func(cmd syntax.Command) (Step, error) {
		text := strings.ToUpper(cmd.Args[0].Text)
		return func(_ context.Context, s *reel.Session) error { return s.Type(text) }, nil
	})
	_, dir, err := runCompiled(t, `
Output "%s/out.snap"
Set Columns 20
Set Rows 3
Shout "hi"
Enter
Wait
`, []CompileOption{shout}, WithProgram(echo))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := os.ReadFile(filepath.Join(dir, "out.snap"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(snap), "> HI") {
		t.Errorf("snap:\n%s", snap)
	}
}

// TestRunResize checks that Resize resizes the terminal as the tape runs,
// with a Resize event in the timeline, and fails over the cells limit at
// its position.
func TestRunResize(t *testing.T) {
	res, _, err := runTape(t, `
Set Columns 20
Set Rows 3
Type "hi"
Resize 30 4
Type "there"
`, WithProgram(echo), WithoutRecording())
	if err != nil {
		t.Fatal(err)
	}
	var sizes []string
	for ev := range res.Timeline.Events() {
		if r, ok := ev.(reel.Resize); ok {
			sizes = append(sizes, fmt.Sprintf("%dx%d", r.Cols, r.Rows))
		}
	}
	if !slices.Equal(sizes, []string{"30x4"}) {
		t.Errorf("resizes = %q, want 30x4", sizes)
	}

	_, _, err = runTape(t, "Set Columns 20\nSet Rows 3\nResize 100 100\n", WithProgram(echo), WithoutRecording(),
		WithProfile(reel.Profile{Limits: reel.Limits{Cells: 1000}}))
	var le *reel.LimitError
	if !errors.As(err, &le) || !strings.Contains(err.Error(), "3:1:") {
		t.Errorf("err = %v, want a cells limit error at 3:1", err)
	}
}

// TestRunHide checks that what Hide hides is cut out of playback.
func TestRunHide(t *testing.T) {
	res, dir, err := runTape(t, `
Output "%s/out.gif"
Set Columns 20
Set Rows 3
Set FontSize 8
Set Padding 0
Set TypingSpeed 0
Type "shown"
Sleep 300ms
Hide
Type "hidden"
Sleep 1s
Show
Type "!"
Sleep 300ms
`, WithProgram(echo))
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(dir, "out.gif"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	var played time.Duration
	for _, d := range g.Delay {
		played += time.Duration(d) * 10 * time.Millisecond
	}
	recorded := res.Timeline.Duration()
	if recorded < 1500*time.Millisecond || played > recorded-800*time.Millisecond {
		t.Errorf("played %v of %v recorded, want the hidden second cut", played, recorded)
	}
}

// TestRunWaitTimeout checks that a Wait that times out reports where, and
// the screen it last saw.
func TestRunWaitTimeout(t *testing.T) {
	_, _, err := runTape(t, `
Output "%s/out.snap"
Set Columns 30
Set Rows 3
Set TypingSpeed 0
Type "ready"
Wait+Screen@200ms /never/
`, WithProgram(echo))
	var terr *syntax.Error
	var werr *reel.WaitError
	if !errors.As(err, &terr) || !errors.As(err, &werr) {
		t.Fatalf("error = %v, want a *syntax.Error wrapping a *reel.WaitError", err)
	}
	if terr.Pos.Line != 7 || !strings.Contains(err.Error(), "wait for /never/ on the screen timed out after 200ms") ||
		!strings.Contains(err.Error(), "> ready") {
		t.Errorf("error = %v, want one at line 7 with the screen", err)
	}
}

// TestRunWaitExit checks that a Wait ends when the shell exits, rather than
// at its timeout, and reports the exit status and the screen.
func TestRunWaitExit(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs bash on a pseudo-terminal")
	}
	start := time.Now()
	_, _, err := runTape(t, `
Output "%s/out.snap"
Set Shell bash
Set TypingSpeed 0
Type "echo bye; exit 3" Enter
Wait+Screen@1m /never/
`)
	var terr *syntax.Error
	var exit *reel.ExitError
	if !errors.As(err, &terr) || !errors.As(err, &exit) || exit.Status != 3 {
		t.Fatalf("error = %v, want a *syntax.Error wrapping a *reel.ExitError with status 3", err)
	}
	if terr.Pos.Line != 6 || !strings.Contains(err.Error(), "wait for /never/ on the screen failed: the program exited with status 3") ||
		!strings.Contains(err.Error(), "bye") {
		t.Errorf("error = %v, want one at line 6 with the screen", err)
	}
	if elapsed := time.Since(start); elapsed > 30*time.Second {
		t.Errorf("Run took %v, want the Wait to end at the exit", elapsed)
	}
}

// TestRunRejects checks the errors Run returns before running anything.
func TestRunRejects(t *testing.T) {
	tests := []struct {
		src  string
		opts []RunOption
		err  string
	}{
		{src: "Output out.gif\nEnv A b\nType x", opts: []RunOption{WithProgram(echo)}, err: "2:1: Env needs a shell, and the target is a program"},
		{src: "Output out.gif\nSet Shell bash", opts: []RunOption{WithProgram(echo)}, err: "2:5: Shell needs a shell"},
		{src: "Output out.gif\nRequire definitely-not-a-program-tape", err: "2:1: unmet Require:"},
		{src: "Output a.cast\nType a\nHide\nType b\nShow", opts: []RunOption{WithProgram(echo)}, err: "3:1: an asciicast output (a.cast) holds the recording uncut"},
		{src: "Type x", opts: []RunOption{WithProgram(echo)}, err: "no outputs"},
		{src: "Output out.gif\nSet Width 50\nSet Height 50", opts: []RunOption{WithProgram(echo)}, err: "has no room for text"},
	}
	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			tp, err := parseString(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			res, err := tp.Run(t.Context(), tt.opts...)
			if err == nil || !strings.Contains(err.Error(), tt.err) {
				t.Fatalf("error = %v, want one containing %q", err, tt.err)
			}
			if res.Timeline != nil && res.Timeline.Len() > 0 {
				t.Errorf("the tape ran %d events before failing", res.Timeline.Len())
			}
		})
	}
}

// TestRunThemes checks that a theme name is looked up in the catalog, and
// becomes the terminal's default colors.
func TestRunThemes(t *testing.T) {
	res, _, err := runTape(t, "Output \"%s/out.snap\"\nSet Columns 10\nSet Rows 2\nSet Theme \"Dracula\"\nSleep 10ms",
		WithProgram(echo))
	if err != nil {
		t.Fatal(err)
	}
	var got color.Color
	for ev := range res.Timeline.Events() {
		if th, ok := ev.(reel.Theme); ok {
			got = th.Colors.Bg
		}
	}
	want := themes.Lookup("Dracula").Bg
	if r, g, b, _ := got.RGBA(); r>>8 != uint32(want.R) || g>>8 != uint32(want.G) || b>>8 != uint32(want.B) {
		t.Errorf("terminal background = %v, want %v", got, want.Hex())
	}
}

// TestPlanLook checks that a named look goes under the tape's settings and
// the flags, whichever came first, and VHS's padding under the look.
func TestPlanLook(t *testing.T) {
	// At FontSize 10, framed's padding is 10 and its margin 25.
	const head = "Set FontSize 10\nSet Columns 10\nSet Rows 2\n"
	for _, tt := range []struct {
		tape  string
		flags look.Look
		want  int // The grid's left edge: the margin and padding.
	}{
		{tape: "", want: 60},
		{tape: "Set Look default", want: 60},
		{tape: "Set Look framed", want: 35},
		{tape: "Set Padding 4\nSet Look framed", want: 29},
		{tape: "Set Look framed\nSet Padding 4", want: 29},
		{tape: "Set Look framed", flags: look.Look{Margin: new(0)}, want: 10},
		{tape: "Set Look framed\nSet Padding 4", flags: look.Look{Base: new("bare")}, want: 4},
		{tape: "Set Look bare", want: 0},
	} {
		tape, err := parseString(head + tt.tape)
		if err != nil {
			t.Fatal(err)
		}
		st := tape.settings
		st.Look = st.Merge(tt.flags)
		var warnings []string
		pl, err := tape.plan(st, runConfig{look: tt.flags, noRecord: true}, &warnings)
		if err != nil {
			t.Fatal(err)
		}
		r, err := render.New(pl.profile.Render...)
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Layout(pl.cols, pl.rows).Grid.Min.X; got != tt.want {
			t.Errorf("%q with flags %+v: grid starts at x %d, want %d", tt.tape, tt.flags, got, tt.want)
		}
		_ = r.Close()
	}
}

// TestRunProgramFails checks that a program that fails ends the run.
func TestRunProgramFails(t *testing.T) {
	boom := errors.New("boom")
	_, _, err := runTape(t, "Output \"%s/out.snap\"\nSet Columns 10\nSet Rows 2\nSleep 5s", WithProgram(func(context.Context, *reel.Session) error {
		return boom
	}))
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "4:1: program: boom") {
		t.Errorf("error = %v, want boom at the Sleep", err)
	}
}

// TestRunProgramFailsLate checks that a program that fails during the last
// command fails the run, and ends the pause between typed keys.
func TestRunProgramFailsLate(t *testing.T) {
	boom := errors.New("boom")
	for _, last := range []string{`Type@1s "abc"`, `Enter@1s 3`, `Enter@0 1000000000`} {
		start := time.Now()
		_, _, err := runTape(t, "Output \"%s/out.snap\"\nSet Columns 10\nSet Rows 2\n"+last, WithProgram(func(context.Context, *reel.Session) error {
			time.Sleep(50 * time.Millisecond)
			return boom
		}))
		if !errors.Is(err, boom) {
			t.Errorf("%s: error = %v, want boom", last, err)
		}
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Errorf("%s: took %v, want the failure to end the pause", last, elapsed)
		}
	}
}

// TestRunOverrides checks that a look and profile given to Run replace the
// tape's settings and Output commands, but not its Screenshots.
func TestRunOverrides(t *testing.T) {
	title := "flag"
	res, dir, err := runTape(t, "Output \"%s/tape.snap\"\nSet Title tape\nSet Columns 10\nSet Rows 2\nScreenshot \"%s/shot.png\"",
		WithProgram(echo), WithLook(look.Look{Title: &title}),
		WithProfile(reel.Profile{Outputs: reel.MustFiles(filepath.Join(t.TempDir(), "flag.snap"))}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Profile.Title != "flag" {
		t.Errorf("title = %q, want the look's", res.Profile.Title)
	}
	var paths []string
	for _, f := range res.Profile.Outputs {
		paths = append(paths, filepath.Base(f.Path))
	}
	if !slices.Equal(paths, []string{"flag.snap", "{mark}.png"}) {
		t.Errorf("outputs = %v, want the profile's and the screenshot's", paths)
	}
	if _, err = os.Stat(filepath.Join(dir, "tape.snap")); !os.IsNotExist(err) {
		t.Errorf("the tape's Output was written: %v", err)
	}
	if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[len(res.Warnings)-1], "replace the tape's 1 Output") {
		t.Errorf("warnings = %q, want one about the replaced Output", res.Warnings)
	}
}

// TestPacer checks that a long Type keeps to its schedule: its pauses are
// timed from when each key was due, not from when the one before was sent.
func TestPacer(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		p := newPacer(50 * time.Millisecond)
		var at []time.Duration
		for range 4 {
			at = append(at, time.Since(start))
			time.Sleep(20 * time.Millisecond) // Sending takes a while.
			if err := p.pause(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		want := []time.Duration{0, 50 * time.Millisecond, 100 * time.Millisecond, 150 * time.Millisecond}
		if !slices.Equal(at, want) {
			t.Errorf("steps at %v, want %v", at, want)
		}

		// A step more than maxLag late starts the schedule over.
		time.Sleep(time.Second)
		before := time.Now()
		if err := p.pause(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := time.Since(before); got != 50*time.Millisecond {
			t.Errorf("pause after a stall = %v, want 50ms", got)
		}
	})
}
