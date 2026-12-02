// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package reel

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"getsteep.dev/steep/reel/render"
	"getsteep.dev/steep/reel/sink"
)

// resizeTimeline is a 20x4 terminal resized smaller, then larger, then back,
// with a mark after each resize.
func resizeTimeline() *Timeline {
	return buildTimeline(Header{Cols: 20, Rows: 4},
		outAt(0, "start"),
		Resize{event: at(100), Cols: 10, Rows: 2},
		outAt(110, "\r\nsmall"),
		Mark{event: at(150), Label: "small"},
		Resize{event: at(200), Cols: 30, Rows: 6},
		outAt(210, "\r\nlarge"),
		Mark{event: at(250), Label: "large"},
		Resize{event: at(300), Cols: 20, Rows: 4},
		outAt(310, "\r\nback"),
		Exit{event: at(400)},
	)
}

// TestExportResizeCanvas checks that every frame of a recording is the size
// of its first, the terminal's starting size, through resizes, with the
// smaller and larger terminals placed on it, while a still is the size of
// the terminal when it is taken.
func TestExportResizeCanvas(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	back := color.NRGBA{R: 0x20, G: 0x40, B: 0x80, A: 0xff}
	opts := []render.Option{render.WithMargin(10), render.WithBackdrop(render.Solid(back))}
	rend := render.MustNew(opts...)
	defer rend.Close()
	canvas := rend.Layout(20, 4).Image.Size()

	var frames []Frame
	p := Profile{
		Outputs: []File{
			{Path: filepath.Join(dir, "out.gif")},
			{Path: filepath.Join(dir, "{mark}.png"), Marks: []string{"small", "large"}},
		},
		Render:  opts,
		Effects: []Effect{recordFrames(&frames)},
	}
	videos := []sink.Format{sink.FormatMP4, sink.FormatWebM, sink.FormatWebP}
	var encoded []sink.Format
	for _, format := range videos {
		if sink.CheckVideo(format) == nil {
			p.Outputs = append(p.Outputs, File{Path: filepath.Join(dir, "out."+string(format))})
			encoded = append(encoded, format)
		}
	}
	if err := Export(t.Context(), resizeTimeline(), p); err != nil {
		t.Fatal(err)
	}

	// Effects see each frame at the canvas's size, with the window where
	// the rasterizer's layout says.
	sizes := map[image.Point]bool{}
	for _, f := range frames {
		if f.Image.Rect.Size() != canvas {
			t.Errorf("frame at %v is %v, want the canvas %v", f.At, f.Image.Rect.Size(), canvas)
		}
		sizes[f.Cells.Screen.Bounds().Size()] = true
		if got := f.Image.NRGBAAt(0, 0); got != back {
			t.Errorf("frame at %v: corner = %v, want the backdrop %v", f.At, got, back)
		}
	}
	for _, want := range []image.Point{{20, 4}, {10, 2}, {30, 6}} {
		if !sizes[want] {
			t.Errorf("no frame of a %v terminal; have %v", want, sizes)
		}
	}

	g := readGIF(t, filepath.Join(dir, "out.gif"))
	if got := image.Pt(g.Config.Width, g.Config.Height); got != canvas {
		t.Errorf("gif is %v, want %v", got, canvas)
	}
	for i, img := range g.Image {
		if !img.Rect.In(image.Rectangle{Max: canvas}) {
			t.Errorf("gif frame %d at %v is outside the canvas %v", i, img.Rect, canvas)
		}
	}
	for _, format := range encoded {
		if got := videoFrameSizes(t, filepath.Join(dir, "out."+string(format))); len(got) != 1 || !got[evenSize(canvas, format)] {
			t.Errorf("%s frame sizes = %v, want only %v", format, got, evenSize(canvas, format))
		}
	}

	for label, size := range map[string]image.Point{"small": {10, 2}, "large": {30, 6}} {
		f, err := os.Open(filepath.Join(dir, label+".png"))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if got, want := image.Pt(cfg.Width, cfg.Height), rend.Layout(size.X, size.Y).Image.Size(); got != want {
			t.Errorf("still %q is %v, want the %v terminal's own %v", label, got, size, want)
		}
	}
}

// evenSize is size as format stores it: H.264 and VP9 frames are padded to
// even sizes.
func evenSize(size image.Point, format sink.Format) image.Point {
	if format == sink.FormatWebP {
		return size
	}
	return image.Pt(size.X+size.X%2, size.Y+size.Y%2)
}

// videoFrameSizes returns the sizes of the frames of the video at path, as
// ffprobe reports them.
func videoFrameSizes(t *testing.T, path string) map[image.Point]bool {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-select_streams", "v",
		"-show_entries", "frame=width,height", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Skipf("ffprobe: %v", err)
	}
	sizes := map[image.Point]bool{}
	for line := range strings.Lines(string(out)) {
		w, h, ok := strings.Cut(strings.Trim(strings.TrimSpace(line), ","), ",")
		if !ok {
			continue
		}
		x, _ := strconv.Atoi(w)
		y, _ := strconv.Atoi(h)
		sizes[image.Pt(x, y)] = true
	}
	return sizes
}
