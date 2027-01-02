// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package vt

import (
	"bytes"
	"context"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// written is what writing something to a terminal led to.
type written struct {
	state   State
	replies string
	// rows are the cells of the scrollback and the screen, and whether each
	// row wraps.
	rows []string
}

// writeSplit writes data to a new terminal, size bytes at a time, or at once
// when size is zero.
func writeSplit(t *testing.T, data []byte, size int) written {
	t.Helper()
	term, err := testRuntime.Open(context.Background(), 21, 6, WithScrollbackLines(50),
		WithClock(func() time.Duration { return 0 }))
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	if size == 0 {
		size = max(1, len(data))
	}
	var w written
	var replies bytes.Buffer
	for len(data) > 0 {
		n := min(size, len(data))
		r, werr := term.WriteReplies(data[:n])
		if werr != nil {
			t.Fatal(werr)
		}
		replies.Write(r)
		data = data[n:]
	}
	w.replies = replies.String()
	w.state = term.State()
	// These count what every terminal of the process did.
	w.state.Generation, w.state.ProgramStatusGeneration = 0, 0
	for offset := w.state.ScrollbackLen; offset >= 0; offset-- {
		if err = term.ScrollTo(offset); err != nil {
			t.Fatal(err)
		}
		screen := term.Screen()
		for y := range screen.Height() {
			if y > 0 && offset > 0 {
				break
			}
			var row strings.Builder
			fmt.Fprint(&row, screen.Wrapped(y))
			for x := range screen.Width() {
				fmt.Fprintf(&row, " %+v", *screen.CellAt(x, y))
			}
			w.rows = append(w.rows, row.String())
		}
	}
	return w
}

// manyStyles is text in n styles, each of which is used, replaced, and used
// again, all over the screen and its scrollback.
func manyStyles(n int) string {
	var b strings.Builder
	for i := range 3 * n {
		fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[38;2;%d;7;%d;1mab\x1b[0m", 1+i%7, 1+i*5%21, i%n/16, i%n%16)
		if i%9 == 0 {
			b.WriteString("\x1b[6;1H\x1b[44m\r\n")
		}
	}
	return b.String()
}

// FuzzWriteSplit checks that a write does the same however it is split. One
// byte at a time goes through Ghostty's own parser and style handling, and a
// whole write through the loops in wasmvt's loops.go, and their batching.
func FuzzWriteSplit(f *testing.F) {
	for _, seed := range []string{
		"plain text that is longer than one row\r\nand\tmore\b\b\x07 of it\x7f\n",
		"héllo wörld 日本語 ✓ e\u0301 👩‍👩‍👧 🇺🇸 a long run of ASCII after them\r\n│ box │ text here\r\n",
		"\xe6\x97ab\xff\xed\xa0\x80\xf0\x9f\x91\x1b[mz\xc2\x9b31m\xc2",
		"\x1b[1;31ma\x1b[0;4:3;58:2::1:2:3mb\x1b[38;5;9;48;2;1;2;3mc\x1b[7;39;49md\x1b[22;97;107me\x1b[38:5:2mf\x1b[38;2;1m\x1b[38;5mg\x1b[mh",
		"\x1b[31m\x1b[1m\x1b[0m\x1b[32m\x1b[44mx\x1b[1m\x1b[m\x1b[?1m\x1b[>4;1my",
		"\x1b[2;3Hone\x1b[H\x1b[;5Htwo\x1b[99999;99999Hx\x1b[3;1fthree\x1b[1;2;3H4\x1b[?1;2H5",
		"\x1b[31;" + strings.Repeat("1;", 21) + "4ma\x1b[m\x1b[31;" + strings.Repeat("1;", 30) + "4mb",
		"\x1b[1:2Ha\x1b[:31mb\x1b[1 qc\x1b[3\r1md\x1b[3\x1b[32me\x1b[3\x18f\x1b[00000000000000000031mg",
		"\x1b[41m\x1b[2J\x1b[2;4r\x1b[4;1H1\n2\n3\n4\x1b[r\x1b[42m\x1b[K\x1b[3@\x1b[2P\x1b[4X\x1b[Lz\x1b[M",
		"\x1b]8;;https://e.x\x1b\\link\x1b[31m red\x1b]8;;\x1b\\ \x1b[1;2Hover\x1b[1\"qprotected\x1b[0\"q\x1b[1;1Hx",
		"\x1b(0lqqk\x1b(B\x0eab\x0f\x1b[4hinsert\x1b[H<<\x1b[4l\x1b[?7lno wrapping past the end\x1b[?7h",
		"\x1b[?1049h\x1b[35malt\x1b[6n\x1b[?1049lmain\x1b[c\x1b7\x1b[5;5H\x1b[1mx\x1b8y\x1bP$qm\x1b\\",
		strings.Repeat("\x1b[32mline\x1b[0m of text, 日本\r\n", 40),
		manyStyles(300),
		"\x1b[44m\x1b[2J\x1b[H" + strings.Repeat("over a background ", 9) + "\x1b[48;2;1;2;3m\x1b[2Jé\x1b[m and more of it",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		// The CAN ends whatever data doesn't.
		data = append(bytes.Clone(data), 0x18)
		want := writeSplit(t, data, 1)
		for _, size := range []int{0, 2, 7, 64} {
			if got := writeSplit(t, data, size); !reflect.DeepEqual(got, want) {
				t.Fatalf("writing %q %d bytes at a time:\n\t%+v\none at a time:\n\t%+v", data, size, got, want)
			}
		}
	})
}

// TestStyleAcrossPages checks the style of text after moves between the two
// pages a screen can be on, with a style set and undone on the way. Where the
// pages meet depends on how much was written before.
func TestStyleAcrossPages(t *testing.T) {
	t.Parallel()
	for _, seq := range []string{
		"\r\x1b[32m\x1b[24;1H\x1b[24;2H\x1b[31mX",
		"\r\x1b[m\x1b[24;1H\x1b[24;2H\x1b[31mX",
		"\r\x1b[32m\x1b[24;1H\x1b[4m\x1b[24m\x1b[31mX",
		"\r\x1b[32m\x1b[24;1H\x1b[1;1H\x1b[33m\x1b[24;2H\x1b[31mX",
		"\x1b[24;1H\r\x1b[32m\x1b[1;1H\x1b[24;2H\x1b[31mX",
	} {
		for lines := 0; lines < 1200; lines += 10 {
			term, err := testRuntime.Open(t.Context(), 80, 24)
			if err != nil {
				t.Fatal(err)
			}
			writeTerm(t, term, strings.Repeat("\r\n", lines)+"\x1b[H\x1b[31m.")
			writeTerm(t, term, seq)
			screen := term.Screen()
			x := slices.IndexFunc([]int{0, 1}, func(x int) bool { return screen.CellAt(x, 23).Content == "X" })
			if x < 0 {
				t.Fatalf("after %d lines, %q drew no X", lines, seq)
			}
			if got := screen.CellAt(x, 23).Style.Fg; got != Indexed(1) {
				t.Errorf("after %d lines, %q drew X in %v, want %v", lines, seq, got, Indexed(1))
			}
			_ = term.Close()
		}
	}
}

// BenchmarkWrite is how fast a terminal takes each kind of output, in the
// 32 KiB writes that output is often read in.
func BenchmarkWrite(b *testing.B) {
	rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // it only has to repeat
	var logs, app, animation strings.Builder
	for i := range 10_000 {
		fmt.Fprintf(&logs, "%09d INFO request handled path=/api/v1/items/%d status=200 dur=%dms\r\n", i, i, i%90)
	}
	for i := range 20_000 {
		fmt.Fprintf(&app, "\x1b[%d;%dH\x1b[1;38;5;%dmupdated %d\x1b[0m", 1+rng.IntN(24), 1+rng.IntN(40), 30+rng.IntN(200), i)
	}
	for range 30 {
		animation.WriteString("\x1b[H")
		for range 80 * 24 {
			fmt.Fprintf(&animation, "\x1b[38;2;%d;%d;7m\x1b[48;2;%d;%d;7m▀", rng.IntN(8)*32, rng.IntN(4)*64, rng.IntN(8)*32, rng.IntN(4)*64)
		}
	}
	for _, bench := range []struct{ name, data string }{
		{"text", strings.Repeat(strings.Repeat("abcdefgh ", 8)+"\r\n", 10_000)},
		{"long line", strings.Repeat("abcdefgh ", 100_000)},
		{"unicode", strings.Repeat("héllo wörld 日本語 ✓ ", 20_000)},
		{"boxes", strings.Repeat("│ ✓ request handled in 24ms, and some more words │\r\n", 10_000)},
		{"colored words", strings.Repeat("hello \x1b[1;32mworld\x1b[0m\n", 20_000)},
		{"logs", logs.String()},
		{"app", app.String()},
		{"animation", animation.String()},
		{"background", strings.Repeat("\x1b[44m\x1b[H\x1b[2J"+strings.Repeat(strings.Repeat("abcdefgh", 10), 23), 300)},
	} {
		b.Run(bench.name, func(b *testing.B) {
			term, err := testRuntime.Open(context.Background(), 80, 24, WithScrollbackLines(10_000), WithScrollbackBytes(16<<20))
			if err != nil {
				b.Fatal(err)
			}
			defer term.Close()
			data := []byte(bench.data)
			b.SetBytes(int64(len(data)))
			b.ReportAllocs()
			for b.Loop() {
				for rest := data; len(rest) > 0; {
					n := min(len(rest), 32<<10)
					if _, err = term.Write(rest[:n]); err != nil {
						b.Fatal(err)
					}
					rest = rest[n:]
				}
			}
		})
	}
}
