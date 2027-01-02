// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package wasmvt

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// loopMemory is a module of only size bytes of memory, with in at ptr.
func loopMemory(size int, ptr int32, in []byte) *Module {
	m := &Module{memory: bytes.Repeat([]byte{'7'}, size)}
	copy(m.memory[ptr:], in)
	return m
}

func TestTextRun(t *testing.T) {
	t.Parallel()
	for size := range 40 {
		for stop := range 256 {
			for at := range size {
				in := bytes.Repeat([]byte{' ', '~', 0x7f, 'a'}, 10)[:size]
				in[at] = byte(stop)
				want := size
				if stop < 0x20 || stop > 0x7f {
					want = at
				}
				// A control after it must not hide it.
				if at+1 < size {
					in[at+1] = 0x1f
					want = min(want, at+1)
				}
				m := loopMemory(size+8, 8, in)
				if got := m._host_text_run(8, Int32(size)); int(got) != want {
					t.Fatalf("_host_text_run(%q) = %d, want %d", in, got, want)
				}
			}
		}
	}
}

func TestLongTextRun(t *testing.T) {
	t.Parallel()
	for size := range 200 {
		text := bytes.Repeat([]byte{' ', '~', 0x7f, 'a'}, 50)[:size]
		for at := range size + 1 {
			for _, stop := range []byte{0x00, 0x1f, 0x80, 0xff} {
				in := slices.Clone(text)
				if at < size {
					in[at] = stop
				}
				m := loopMemory(size+8, 8, in)
				if got := m._host_text_run(8, Int32(size)); int(got) != at {
					t.Fatalf("_host_text_run of %d bytes with %#x at %d = %d", size, stop, at, got)
				}
			}
		}
	}
}

// cellTest is a memory with the same codepoints as bytes at cps8 and as words
// at cps32, cells at cells, and the styles of those with a count at refs.
type cellTest struct {
	*Module

	text                             []byte
	cps8, cps32, cells, refs, living int32
}

const testStyles = 5

func newCellTest(r *rand.Rand, n int) cellTest {
	c := cellTest{cps8: 8, living: 4}
	for range n {
		c.text = append(c.text, byte(0x20+r.IntN(0x60)))
	}
	c.cps32 = c.cps8 + Int32(n+7)&^7
	c.cells = c.cps32 + Int32(4*n+7)&^7
	c.refs = c.cells + Int32(8*n) + 20
	// Nothing comes after the count of the last style.
	c.Module = loopMemory(int(c.refs)+32*(testStyles-1)+2, c.cps8, c.text)
	for i, b := range c.text {
		store32(c.memory, uint64(c.cps32)+uint64(4*i), c.wide(b))
	}
	store32(c.memory, uint64(c.living), testStyles-1)
	return c
}

func (c cellTest) wide(b byte) uint32 { return uint32(b) | 0x1f600 }

func TestStoreCells(t *testing.T) {
	t.Parallel()
	const template = 0x0123<<cellStyleShift | 1<<44
	r := rand.New(rand.NewPCG(1, 2))
	for n := range 100 {
		for _, wide := range []bool{false, true} {
			c := newCellTest(r, n)
			want := slices.Clone(c.memory)
			for i, b := range c.text {
				cp := uint32(b)
				if wide {
					cp = c.wide(b)
				}
				store64(want, uint64(c.cells)+uint64(8*i), template|uint64(cp)<<2)
			}
			if wide {
				c._host_store_cells32(c.cells, c.cps32, Int32(n), template)
			} else {
				c._host_store_cells8(c.cells, c.cps8, Int32(n), template)
			}
			if !bytes.Equal(c.memory, want) {
				t.Fatalf("after storing %d cells (wide %t), memory is not as expected", n, wide)
			}
		}
	}
}

func TestReplaceCells(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewPCG(1, 2))
	for i := range 100_000 {
		n := 1 + r.IntN(80)
		c := newCellTest(r, n)
		style := uint64(r.IntN(testStyles))
		template := style<<cellStyleShift | uint64(r.IntN(4))<<46
		run := 1 + r.IntN(30)
		var counts [testStyles]int
		old, want, background := uint64(0), n, false
		for x := range n {
			if r.IntN(run) == 0 {
				old, background = uint64(r.IntN(testStyles)), r.IntN(2) == 0
			}
			counts[old]++
			// Everything else a cell that can be replaced has.
			cell := old<<cellStyleShift | uint64(r.IntN(1<<24))<<2 | uint64(r.IntN(2))<<44 | uint64(r.IntN(1<<18))<<46
			if old == 0 && background {
				cell |= 2 | uint64(r.IntN(2))
			}
			if want == n && r.IntN(200) == 0 {
				want = x
				cell = cell&^3 | []uint64{1, 1 << 42, 1 << 43, 1 << 45, 2 | 1<<42, 3 | 1<<45}[r.IntN(6)]
			}
			store64(c.memory, uint64(c.cells)+uint64(8*x), cell)
		}
		// The cursor's, and sometimes that of cells elsewhere.
		counts[style]++
		for id := 1; id < testStyles; id++ {
			counts[id] += r.IntN(2)
			store16(c.memory, uint64(c.refs)+uint64(32*id), uint16(counts[id]))
		}

		expected := slices.Clone(c.memory)
		wide := i%2 == 0
		living := testStyles - 1
		for x, b := range c.text[:want] {
			cp := uint32(b)
			if wide {
				cp = c.wide(b)
			}
			at := uint64(c.cells) + uint64(8*x)
			if id := load64(expected, at) >> cellStyleShift & 0xffff; id != 0 {
				counts[id]--
				if counts[id] == 0 {
					living--
				}
			}
			store64(expected, at, template|uint64(cp)<<2)
		}
		if style != 0 {
			counts[style] += want
		}
		for id := 1; id < testStyles; id++ {
			store16(expected, uint64(c.refs)+uint64(32*id), uint16(counts[id]))
		}
		store32(expected, uint64(c.living), uint32(living))

		var got int32
		if wide {
			got = c._host_replace_cells32(c.cells, c.cps32, Int32(n), int64(template), c.refs, c.living)
		} else {
			got = c._host_replace_cells8(c.cells, c.cps8, Int32(n), int64(template), c.refs, c.living)
		}
		if int(got) != want {
			t.Fatalf("replaced %d of %d cells (wide %t), want %d", got, n, wide, want)
		}
		if !bytes.Equal(c.memory, expected) {
			t.Fatalf("after replacing %d of %d cells (wide %t), memory is not as expected", want, n, wide)
		}
	}
}

// TestReplaceCellsVector checks the assembly against the Go it stands in for.
func TestReplaceCellsVector(t *testing.T) {
	t.Parallel()
	if !vector {
		t.Skip("there is no assembly for this CPU")
	}
	const template, mask, expected = 5 << cellStyleShift, cellOther | cellStyle, 3 << cellStyleShift
	for n := 8; n < 50; n++ {
		for differs := range n + 1 {
			cells := make([]uint64, n+1)
			for i := range cells {
				cells[i] = expected | uint64(i)<<2
			}
			cells[differs] |= 1 << (differs % 2 * 45)
			cps8, cps32 := make([]byte, n), make([]uint32, n)
			for i := range n {
				cps8[i], cps32[i] = byte(0x80+i), uint32(0x1fff00+i)
			}
			for _, wide := range []bool{false, true} {
				got, want := slices.Clone(cells), slices.Clone(cells)
				var size, wantSize int
				if wide {
					size = replaceCellsVector(got[:n], cps32, template, mask, expected)
					wantSize = replaceCellsScalar(want[:n], cps32, template, mask, expected)
				} else {
					size = replaceCellsVector(got[:n], cps8, template, mask, expected)
					wantSize = replaceCellsScalar(want[:n], cps8, template, mask, expected)
				}
				if size != wantSize || !slices.Equal(got, want) {
					t.Fatalf("with cell %d of %d different (wide %t), the assembly replaced %d:\n%x\nand Go %d:\n%x", differs, n, wide, size, got, wantSize, want)
				}
			}
		}
	}
}

// decodeReference decodes b as [Module._host_decode_utf8] has to: with
// [utf8.DecodeRune], which finds the same sequences invalid but takes one
// byte of each.
func decodeReference(b []byte) (cps []rune, taken int) {
	for taken < len(b) && b[taken] != 0x1b {
		rest := b[taken:]
		r, size := utf8.DecodeRune(rest)
		if r == utf8.RuneError && size == 1 {
			// The longest start of some valid sequence.
			for n := 2; n <= min(3, len(rest)) && !utf8.FullRune(rest[:n-1]); n++ {
				if !utf8.FullRune(rest[:n]) || utf8.Valid(rest[:n]) {
					size = n
				}
			}
			if !utf8.FullRune(rest) {
				return cps, taken
			}
		}
		cps = append(cps, r)
		taken += size
	}
	return cps, taken
}

func checkDecode(t *testing.T, in []byte) {
	t.Helper()
	const ptr, decoded, out = 16, 8, 1024
	m := loopMemory(out+4*len(in), ptr, in)
	var cps []rune
	taken := 0
	for {
		n := Int32(len(in) - taken)
		got := int(m._host_decode_utf8(ptr+Int32(taken), n, out, decoded))
		for i := range load32(m.memory, uint64(decoded)) {
			cps = append(cps, rune(load32(m.memory, uint64(out+4*i))))
		}
		taken += got
		// It may stop before ASCII, to be called again.
		if rest := in[taken:]; got == 0 || !startsASCII(rest) || rest[0] == 0x1b {
			break
		}
	}
	want, wantTaken := decodeReference(in)
	if taken != wantTaken || !slices.Equal(cps, want) {
		t.Fatalf("_host_decode_utf8(%q) = %q, %d bytes, want %q, %d bytes", in, cps, taken, want, wantTaken)
	}
}

func TestDecodeUTF8(t *testing.T) {
	t.Parallel()
	// The first of each range that is decoded differently, and its end.
	edges := []byte{
		0x00, 0x1b, 'a', 0x7f, 0x80, 0x8f, 0x90, 0x9f, 0xa0, 0xbf, 0xc0, 0xc1, 0xc2, 0xdf,
		0xe0, 0xe1, 0xec, 0xed, 0xee, 0xef, 0xf0, 0xf1, 0xf3, 0xf4, 0xf5, 0xff,
	}
	for _, a := range edges {
		checkDecode(t, []byte{a})
		for _, b := range edges {
			checkDecode(t, []byte{a, b})
			for _, c := range edges {
				checkDecode(t, []byte{a, b, c})
				for _, d := range edges {
					checkDecode(t, []byte{a, b, c, d})
					checkDecode(t, []byte{a, b, c, d, 'z'})
				}
			}
		}
	}
	checkDecode(t, []byte("日本語, and then enough ASCII to stop for, and é again\x1b[m"))
}

func FuzzDecodeUTF8(f *testing.F) {
	f.Add([]byte("héllo 日本語 👍🏽\xf0\x9f\x91"))
	f.Add([]byte("\xe6\x97ascii text that is long\xff\xed\xa0\x80"))
	f.Fuzz(func(t *testing.T, in []byte) {
		if len(in) < 1000 {
			checkDecode(t, in)
		}
	})
}

// csiReference parses b one byte at a time, as Ghostty's parser does.
func csiReference(b []byte, maxParams int) (size int, params []uint16, colons uint32) {
	rest, ok := bytes.CutPrefix(b, []byte("\x1b["))
	if !ok || len(rest) == 0 || rest[0] == ':' {
		return 0, nil, 0
	}
	if strings.IndexByte("<=>?", rest[0]) >= 0 {
		rest = rest[1:]
	}
	v, digits := 0, false
	for i, c := range rest {
		switch {
		case c >= '0' && c <= '9':
			v, digits = min(v*10+int(c-'0'), math.MaxUint16), true
			continue
		case c == ':' || c == ';':
			if len(params) == maxParams {
				return 0, nil, 0
			}
			if c == ':' {
				colons |= 1 << len(params)
			}
			params = append(params, uint16(v))
			v, digits = 0, false
			continue
		case c < 0x40 || c > 0x7e:
			return 0, nil, 0
		}
		if digits {
			params = append(params, uint16(v))
		}
		size = len(b) - len(rest) + i + 1
		if len(params) >= maxParams || colons != 0 && c != 'm' || size > math.MaxUint16 {
			return 0, nil, 0
		}
		return size, params, colons
	}
	return 0, nil, 0
}

// sgrReference applies an SGR sequence's parameters to style, and reports
// whether all of them are ones that [Module.applySGR] should know.
func sgrReference(style [4]uint32, params []uint16) ([4]uint32, bool) {
	const fg, bg, flags = 0, 1, 3
	set := map[uint16]uint32{1: 1, 3: 2, 2: 4, 7: 16}
	unset := map[uint16]uint32{22: 1 | 4, 23: 2, 27: 16}
	if len(params) == 0 {
		params = []uint16{0}
	}
	for i := 0; i < len(params); i++ {
		v := params[i]
		ground := fg
		if v/10 == 4 || v/10 == 10 {
			ground = bg
		}
		switch {
		case v == 0:
			style = [4]uint32{}
		case set[v] != 0:
			style[flags] |= set[v]
		case unset[v] != 0:
			style[flags] &^= unset[v]
		case v == 39 || v == 49:
			style[ground] = 0
		case v == 38 || v == 48:
			rest := params[i+1:]
			switch {
			case len(rest) >= 2 && rest[0] == 5:
				style[ground] = binary.LittleEndian.Uint32([]byte{1, byte(rest[1]), 0, 0})
				i += 2
			case len(rest) >= 4 && rest[0] == 2:
				style[ground] = binary.LittleEndian.Uint32([]byte{2, byte(rest[1]), byte(rest[2]), byte(rest[3])})
				i += 4
			default:
				return style, false
			}
		case v >= 30 && v <= 47:
			style[ground] = 1 | uint32(v%10)<<8
		case v >= 90 && v <= 107 && v%10 < 8:
			style[ground] = 1 | uint32(v%10+8)<<8
		default:
			return style, false
		}
	}
	return style, true
}

func checkCSI(t *testing.T, in []byte) {
	t.Helper()
	const params, style, ptr, maxParams = 8, 64, 96, 24
	// What is past the input in memory would change the result if it were
	// read.
	m := loopMemory(ptr+len(in)+64, ptr, in)
	// Every bit that a sequence should leave alone is set somewhere.
	wantStyle := [4]uint32{0x04030202, 0x0901, 0x07060502, 0xffffffff}
	for i, v := range wantStyle {
		store32(m.memory, uint64(style+4*i), v)
	}
	before := slices.Clone(m.memory)
	got := uint64(m._host_csi(ptr, Int32(len(in)), style, params))

	// applied is how much of b is SGR sequences that should be applied.
	applied := func(b []byte) (taken int) {
		for {
			n, p, c := csiReference(b[taken:], maxParams)
			if n == 0 || b[taken+n-1] != 'm' || c != 0 || b[taken+2] >= '<' && b[taken+2] <= '?' {
				return taken
			}
			style, ok := sgrReference(wantStyle, p)
			if !ok {
				return taken
			}
			wantStyle = style
			taken += n
		}
	}
	rest := in[:min(len(in), math.MaxUint16)]
	sgr := applied(rest)
	rest = rest[sgr:]
	size, want, colons := csiReference(rest, maxParams)
	var moved uint64
	if size != 0 && rest[size-1] == 'H' && len(want) == 2 && rest[2] < '<' {
		size += applied(rest[size:])
		moved = csiMoved
	}
	wanted := uint64(size) | uint64(sgr)<<16 | uint64(len(want))<<32 | uint64(colons)<<40 | moved
	if got != wanted {
		t.Fatalf("_host_csi(%q) = %#x, want %#x", in, got, wanted)
	}
	for i, v := range want {
		binary.LittleEndian.PutUint16(before[params+2*i:], v)
	}
	for i, v := range wantStyle {
		if s := load32(m.memory, uint64(style+4*i)); s != v {
			t.Fatalf("_host_csi(%q) word %d of the style = %#x, want %#x", in, i, s, v)
		}
		store32(before, uint64(style+4*i), v)
	}
	if !bytes.Equal(m.memory, before) {
		t.Fatalf("_host_csi(%q) stored %v, want %v, or changed something else", in, m.memory[params:style], before[params:style])
	}
}

func TestCSI(t *testing.T) {
	t.Parallel()
	for _, in := range []string{
		"", "\x1b", "\x1b[", "\x1b]0m", "\x1b[m", "\x1b[0m", "\x1b[;m", "\x1b[;;5m", "\x1b[1;2H", "\x1b[H",
		"\x1b[?25h", "\x1b[>4;2m", "\x1b[?m", "\x1b[?0m", "\x1b[??1h", "\x1b[1?h", "\x1b[38;2;255;128;7m", "\x1b[4:3m", "\x1b[:3m",
		"\x1b[?4:3m", "\x1b[4:3H", "\x1b[38:2::1:2:3m", "\x1b[12", "\x1b[12;", "\x1b[1 q", "\x1b[1!p", "\x1b[1\r2H",
		"\x1b[1\x1b[2m", "\x1b[1\x7fm", "\x1b[1\x80m", "\x1b[65535m", "\x1b[65536m", "\x1b[99999999999999999999999m",
		"\x1b[0000000000000000000000000000000000000000012m", "\x1b[007;0008m", "\x1b[1~", "\x1b[1@", "\x1b[5mtext",
		"\x1b[" + strings.Repeat("1;", 21) + "1m", "\x1b[" + strings.Repeat("1;", 22) + "1m",
		"\x1b[" + strings.Repeat("1;", 23) + "1m", "\x1b[" + strings.Repeat("1;", 24) + "1m",
		"\x1b[" + strings.Repeat("1:", 22) + "1m", "\x1b[" + strings.Repeat(";", 40) + "m",
		"\x1b[" + strings.Repeat("0", math.MaxUint16-3) + "m", "\x1b[" + strings.Repeat("0", math.MaxUint16-2) + "m",
		// SGR sequences that are applied, and what ends them.
		"\x1b[0m\x1b[1;32m\x1b[3;4H", "\x1b[31m\x1b[4m\x1b[32m", "\x1b[31m\x1b[m\x1b[44mtext", "\x1b[m\x1b[0", "\x1b[m\x1b[", "\x1b[m\x1b",
		"\x1b[1m\x1b[4:3m", "\x1b[1m\x1b[?1m\x1b[2m", "\x1b[1m\x1b[2:1H", "\x1b[1;4m", "\x1b[31;58;5;1m", "\x1b[38;2;257;258;259m",
		"\x1b[38m", "\x1b[38;5m", "\x1b[38;2;1;2m", "\x1b[48;3;1;2;3m", "\x1b[38;5;1;48;2;1;2;3;1m", "\x1b[38;5;300m",
		strings.Repeat("\x1b[38;2;1;2;3m\x1b[48;5;7m", 20) + "\x1b[5;6H",
		strings.Repeat("\x1b[m", math.MaxUint16/3+10),
		// Moves, and the SGR sequences after them.
		"\x1b[m\x1b[3;4H\x1b[1;38;5;9mtext", "\x1b[3;4H\x1b[m\x1b[7m\x1b[5;6H\x1b[1m", "\x1b[3;4H\x1b[4m", "\x1b[3;4H\x1b[1m\x1b[4m",
		"\x1b[3H\x1b[1m", "\x1b[;4H\x1b[1m", "\x1b[?3;4H\x1b[1m", "\x1b[3:4H\x1b[1m", "\x1b[3;4f\x1b[1m", "\x1b[3;4H\x1b[?1m", "\x1b[3;4H\x1b[1",
		"\x1b[3;4H" + strings.Repeat("\x1b[1m", math.MaxUint16/4),
	} {
		checkCSI(t, []byte(in))
	}
	for v := range 300 {
		checkCSI(t, fmt.Appendf(nil, "\x1b[%dm", v))
		checkCSI(t, fmt.Appendf(nil, "\x1b[38;5;%d;%dm", v, v))
	}
	r := rand.New(rand.NewPCG(1, 2))
	const parts = "0123456789;;;:?mHh \x1b"
	for range 200_000 {
		in := []byte("\x1b[")
		for range r.IntN(50) {
			in = append(in, parts[r.IntN(len(parts))])
		}
		checkCSI(t, append(in, 'm'))
	}
	tokens := []string{"0", "1", "2", "3", "7", "22", "23", "27", "4", "31", "39", "45", "49", "97", "107", "38;5;9", "48;5;200", "38;2;1;22;255", "48;2;4;5;6"}
	for range 100_000 {
		var in []byte
		for range r.IntN(12) {
			in = append(in, "\x1b["...)
			for i := range r.IntN(4) {
				if i > 0 {
					in = append(in, ';')
				}
				in = append(in, tokens[r.IntN(len(tokens))]...)
			}
			in = append(in, "mmmmmmHH"[r.IntN(8)])
		}
		checkCSI(t, in)
	}
}

// TestCSIAtEndOfMemory checks that the parser doesn't read past the end of
// memory, and leaves a sequence there to Ghostty.
func TestCSIAtEndOfMemory(t *testing.T) {
	t.Parallel()
	in := []byte("\x1b[m\x1b[1;2H")
	for after := range 40 {
		m := loopMemory(96+len(in)+after, 96, in)
		got := m._host_csi(96, Int32(len(in)), 64, 8)
		if want := int64(6 | 3<<16 | 2<<32 | csiMoved); got != 3<<16 && got != want {
			t.Fatalf("with %d bytes after it, _host_csi = %#x, want %#x or 0x30000", after, got, want)
		}
	}
}

func FuzzCSI(f *testing.F) {
	f.Add([]byte("38;2;1;2;3m"))
	f.Add([]byte("?2026h"))
	f.Add([]byte("4:3;58:2::1:2:3m"))
	f.Add([]byte("m\x1b[1;31m\x1b[0m\x1b[4;5H"))
	f.Fuzz(func(t *testing.T, in []byte) { checkCSI(t, append([]byte("\x1b["), in...)) })
}
