// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sink

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"io"
	"os"
	"testing"
	"time"

	"getsteep.dev/steep/reel/sink/internal/gifopt"
	"getsteep.dev/steep/reel/sink/internal/palette"
	"getsteep.dev/steep/reel/sink/internal/testutil"
)

const (
	gifAddFrameBudget = 5500 * time.Microsecond // 5.5ms
)

// assertBenchmarkBudget fails b when average elapsed/op exceeds budget unless
// -short is set.
func assertBenchmarkBudget(b *testing.B, budget time.Duration) {
	b.Helper()
	if testing.Short() {
		return
	}
	perOp := b.Elapsed() / time.Duration(b.N)
	if perOp > budget {
		b.Fatalf("elapsed/op %v exceeds budget %v (total %v for %d ops)", perOp, budget, b.Elapsed(), b.N)
	}
}

func BenchmarkGIFAddFrame(b *testing.B) {
	frameA := testutil.TerminalFrame(0)
	frameB := testutil.TerminalFrame(1)
	rec := &gifRecording{loopCount: 0}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; b.Loop(); i++ {
		frame := frameA
		if i&1 == 1 {
			frame = frameB
		}
		if err := appendRecordingFrame(rec, OptimizeFrames, nil, false, frame, time.Millisecond); err != nil {
			b.Fatal(err)
		}
	}

	b.StopTimer()
	assertBenchmarkBudget(b, gifAddFrameBudget)
}

func BenchmarkGIFAddFrameSteadyState(b *testing.B) {
	frameA := testutil.TerminalFrame(0)
	frameB := testutil.TerminalFrame(1)
	rec := &gifRecording{loopCount: 0}

	for i := range 16 {
		frame := frameA
		if i&1 == 1 {
			frame = frameB
		}
		if err := appendRecordingFrame(rec, OptimizeFrames, nil, false, frame, time.Millisecond); err != nil {
			b.Fatal(err)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; b.Loop(); i++ {
		frame := frameA
		if i&1 == 1 {
			frame = frameB
		}
		if err := appendRecordingFrame(rec, OptimizeFrames, nil, false, frame, time.Millisecond); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkGIFAddFrameAdaptive is BenchmarkGIFAddFrame with the default
// adaptive palette, after its colors are cached.
func BenchmarkGIFAddFrameAdaptive(b *testing.B) {
	frameA := testutil.TerminalFrame(0)
	frameB := testutil.TerminalFrame(1)
	rec := &gifRecording{adaptive: palette.NewAdaptive(true, false)}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; b.Loop(); i++ {
		frame := frameA
		if i&1 == 1 {
			frame = frameB
		}
		if err := appendRecordingFrame(rec, OptimizeFrames, nil, false, frame, time.Millisecond); err != nil {
			b.Fatal(err)
		}
	}

	b.StopTimer()
	assertBenchmarkBudget(b, gifAddFrameBudget)
}

func BenchmarkOptimizeDisposals(b *testing.B) {
	const w, h = testutil.TerminalWidth, testutil.TerminalHeight
	pal := testutil.GrayPalette()
	base := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	for i := range base.Pix {
		base.Pix[i] = 16
	}
	blink := gifopt.Clone(base)
	for y := 400; y < 416; y++ {
		for x := 600; x < 616; x++ {
			blink.SetColorIndex(x, y, 196)
		}
	}
	frames := [8]*image.Paletted{}
	for i := range frames {
		if i%2 == 0 {
			frames[i] = base
		} else {
			frames[i] = blink
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		rec := &gifRecording{
			size:   image.Pt(w, h),
			images: make([]*image.Paletted, len(frames)),
			delays: make([]time.Duration, len(frames)),
		}
		for i, frame := range frames {
			rec.images[i] = gifopt.Clone(frame)
			rec.delays[i] = 50 * time.Millisecond
		}
		_ = optimizeDisposals(b.Context(), rec)
	}
}

// benchmarkSources returns the terminal benchmark frame as each image type a
// caller may send, opaque and with a translucent background.
func benchmarkSources() []struct {
	name string
	img  image.Image
} {
	opaque := testutil.TerminalFrame(0)
	translucent := testutil.TerminalFrame(0)
	for i := 3; i < len(translucent.Pix); i += 4 {
		translucent.Pix[i] = 0x99
	}
	return []struct {
		name string
		img  image.Image
	}{
		{"NRGBA", opaque},
		{"RGBA", testutil.ToRGBA(opaque)},
		{"NRGBA-translucent", translucent},
		{"RGBA-translucent", testutil.ToRGBA(translucent)},
	}
}

// BenchmarkGIFAddFrameSource is the per-frame encoder cost for each source
// image type, against the frame budget at [MaxFrameRate].
func BenchmarkGIFAddFrameSource(b *testing.B) {
	for _, src := range benchmarkSources() {
		b.Run(src.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				rec := &gifRecording{}
				if err := appendRecordingFrame(rec, OptimizeFrames, nil, false, src.img, time.Millisecond); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(b.Elapsed())/float64(b.N)/float64(time.Second/time.Duration(MaxFrameRate(FormatGIF)))*100, "%budget")
		})
	}
}

// BenchmarkGIFAddFrameLimited is steady-state delta capture of a terminal that
// changes a small block per frame, without a limit and with each kind, so the
// cost of dropping the oldest frame on every append shows.
func BenchmarkGIFAddFrameLimited(b *testing.B) {
	const variants = 64
	frames := make([]*image.NRGBA, variants)
	for i := range frames {
		f := testutil.TerminalFrame(0)
		draw.Draw(f, image.Rect(100+i*8, 100, 108+i*8, 140), image.NewUniform(color.NRGBA{R: uint8(i * 3), G: 0x20, B: 0xc0, A: 0xff}), image.Point{}, draw.Src) //nolint:gosec // bounded.
		frames[i] = f
	}
	cases := []struct {
		name     string
		maxFrame int
		maxBytes int64
	}{
		{"unlimited", 0, 0},
		{"frames", 100, 0},
		{"bytes", 0, 4 << 20},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			rec := &gifRecording{adaptive: palette.NewAdaptive(true, false), maxFrames: tc.maxFrame, maxBytes: tc.maxBytes}
			add := func(i int) {
				if err := appendRecordingFrame(rec, OptimizeFrames|OptimizeDirtyRects, nil, false, frames[i%variants], time.Millisecond); err != nil {
					b.Fatal(err)
				}
			}
			for i := range 300 { // Reach the limit before timing.
				add(i)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 300; b.Loop(); i++ {
				add(i)
			}
			b.ReportMetric(float64(len(rec.images)), "kept")
		})
	}
}

// BenchmarkGIFAddFrameDense is BenchmarkGIFAddFrameAdaptive with a frame of
// short text-like runs instead of nearly flat fills.
func BenchmarkGIFAddFrameDense(b *testing.B) {
	frameA := testutil.SpanFrame(1, testutil.TerminalWidth, testutil.TerminalHeight, false, "text")
	frameB := testutil.SpanFrame(2, testutil.TerminalWidth, testutil.TerminalHeight, false, "text")
	rec := &gifRecording{adaptive: palette.NewAdaptive(true, false)}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; b.Loop(); i++ {
		frame := frameA
		if i&1 == 1 {
			frame = frameB
		}
		if err := appendRecordingFrame(rec, OptimizeFrames, nil, false, frame, time.Millisecond); err != nil {
			b.Fatal(err)
		}
	}
}

// discardDriver is a [Driver] that encodes nothing, so a benchmark times
// only what [VideoEncoder] does with each frame.
type discardDriver struct{}

func (discardDriver) Check(Format, VideoConfig) error { return nil }

func (discardDriver) Start(context.Context, *os.File, Format, image.Point, VideoConfig) (Job, error) {
	return discardJob{}, nil
}

type discardJob struct{}

func (discardJob) WriteFrame(*image.NRGBA, time.Duration) error { return nil }
func (discardJob) Close() error                                 { return nil }
func (discardJob) Abort()                                       {}

// benchmarkWriteFrames writes frames to s in turn, each for a frame of 30
// FPS.
func benchmarkWriteFrames(b *testing.B, s Sink, frames ...image.Image) {
	b.Helper()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		if err := s.WriteFrame(Frame{Image: frames[i%len(frames)], Delay: time.Second / 30}); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	if err := s.Discard(); err != nil {
		b.Fatal(err)
	}
}

// resizedFrames are terminal frames of the size of [testutil.TerminalFrame],
// then smaller, then larger.
func resizedFrames() []image.Image {
	full := testutil.TerminalFrame(0)
	size := full.Rect.Size()
	small := testutil.ToNRGBA(full.SubImage(image.Rect(0, 0, size.X*2/3, size.Y*2/3)))
	large := image.NewNRGBA(image.Rect(0, 0, size.X*5/4, size.Y*5/4))
	draw.Draw(large, full.Rect, testutil.TerminalFrame(1), image.Point{}, draw.Src)
	return []image.Image{full, small, large}
}

func BenchmarkVideoWriteFrame(b *testing.B) {
	for _, tc := range []struct {
		name   string
		format Format
	}{{"mp4", FormatMP4}, {"webp", FormatWebP}} {
		b.Run(tc.name, func(b *testing.B) {
			s, err := NewVideo(io.Discard, tc.format, WithDrivers(discardDriver{}))
			if err != nil {
				b.Fatal(err)
			}
			benchmarkWriteFrames(b, s, testutil.TerminalFrame(0), testutil.TerminalFrame(1))
		})
	}
}

// BenchmarkVideoWriteFrameResize is [BenchmarkVideoWriteFrame] with frames
// of three sizes, so two of every three are not the canvas's.
func BenchmarkVideoWriteFrameResize(b *testing.B) {
	s, err := NewVideo(io.Discard, FormatMP4, WithDrivers(discardDriver{}))
	if err != nil {
		b.Fatal(err)
	}
	benchmarkWriteFrames(b, s, resizedFrames()...)
}

func BenchmarkGIFWriteFrame(b *testing.B) {
	s, err := NewGIF(io.Discard)
	if err != nil {
		b.Fatal(err)
	}
	benchmarkWriteFrames(b, s, testutil.TerminalFrame(0), testutil.TerminalFrame(1))
}

// BenchmarkGIFWriteFrameResize is [BenchmarkGIFWriteFrame] with frames of
// three sizes.
func BenchmarkGIFWriteFrameResize(b *testing.B) {
	s, err := NewGIF(io.Discard)
	if err != nil {
		b.Fatal(err)
	}
	benchmarkWriteFrames(b, s, resizedFrames()...)
}
