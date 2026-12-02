// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package reel

import (
	"fmt"
	"image/color"
	"path/filepath"
	"strings"
	"testing"

	"getsteep.dev/steep/reel/render"
)

// benchmarkTimeline is a timeline of a 60x16 terminal that types out lines
// of text for about 3s, with resizes when sizes is set: to each of them in
// turn, spread over the timeline, and back to the start at the end.
func benchmarkTimeline(sizes ...[2]int) *Timeline {
	const cols, rows, lines = 60, 16, 120
	events := make([]Event, 0, lines+len(sizes)+2)
	per := 0
	if len(sizes) > 0 {
		per = lines / (len(sizes) + 1)
	}
	next := 0
	for i := range lines {
		if per > 0 && next < len(sizes) && i == (next+1)*per {
			events = append(events, Resize{event: at(i*25 + 1), Cols: sizes[next][0], Rows: sizes[next][1]})
			next++
		}
		line := fmt.Sprintf("\x1b[1;3%dm%3d\x1b[0m %s\r\n", i%7+1, i, strings.Repeat("lorem ipsum ", 1+i%4))
		events = append(events, outAt(i*25, line))
	}
	if len(sizes) > 0 {
		events = append(events, Resize{event: at(lines*25 + 1), Cols: cols, Rows: rows})
	}
	events = append(events, Exit{event: at(lines*25 + 100)})
	return buildTimeline(Header{Cols: cols, Rows: rows}, events...)
}

// benchmarkFramed is a framed look: a window bar, margin, rounded corners,
// and a shadow over a gradient backdrop.
var benchmarkFramed = []render.Option{
	render.WithWindowChrome(true),
	render.WithPadding(12),
	render.WithMargin(30),
	render.WithBorderRadius(8),
	render.WithBackdrop(render.LinearGradient(135, color.NRGBA{R: 0x20, G: 0x24, B: 0x40, A: 0xff}, color.NRGBA{R: 0x10, G: 0x12, B: 0x28, A: 0xff})),
	render.WithShadow(0, 6, 16, nil),
}

func benchmarkExport(b *testing.B, tl *Timeline, opts []render.Option) {
	b.Helper()
	dir := b.TempDir()
	p := Profile{Outputs: MustFiles(filepath.Join(dir, "out.png")), Render: opts}
	// The pipeline runs for every frame of a PNG, which keeps the last.
	if err := Export(b.Context(), tl, p); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := Export(b.Context(), tl, p); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkExport draws and writes every frame of a timeline that never
// resizes.
func BenchmarkExport(b *testing.B) {
	b.Run("default", func(b *testing.B) { benchmarkExport(b, benchmarkTimeline(), nil) })
	b.Run("framed", func(b *testing.B) { benchmarkExport(b, benchmarkTimeline(), benchmarkFramed) })
}

// BenchmarkExportResize is [BenchmarkExport] with a timeline that resizes
// smaller, then larger than it starts, then back.
func BenchmarkExportResize(b *testing.B) {
	sizes := [][2]int{{40, 10}, {80, 20}}
	b.Run("default", func(b *testing.B) { benchmarkExport(b, benchmarkTimeline(sizes...), nil) })
	b.Run("framed", func(b *testing.B) { benchmarkExport(b, benchmarkTimeline(sizes...), benchmarkFramed) })
}
