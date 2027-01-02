// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package wasmvt

import (
	"encoding/binary"
	"math"
	"math/bits"
	"unsafe"
)

// The inner loops of writing to a terminal, which the module imports rather
// than has: vt/build/host-loops.patch declares them in src/simd/host.zig, and
// wasm2go calls the methods here in their place. Translated from wasm, they
// would load and check one byte or cell at a time. Each does what the Zig
// loop it stands in for does, and decides nothing about the terminal, other
// than what the common SGR attributes do to a style, and how many cells have
// each style after some are replaced.
//
// As with the module's own loads and stores, an address that is not in memory
// panics.

const (
	// eachByte times a byte is a word with that byte in every position.
	eachByte = 0x0101010101010101
	// highBits is the top bit of every byte of a word.
	highBits = 0x80 * eachByte
)

// How long a run has to be for the assembly, where there is any. It is in
// loops_amd64.s and loops_arm64.s, and only used when vector is true.
const (
	vectorText  = 64
	vectorStore = 8
	// replaceRun is also how many cells are replaced one at a time before
	// looking for a run again.
	replaceRun = 16
)

const (
	// replacementChar is what invalid UTF-8 decodes to.
	replacementChar = 0xfffd
	// asciiRun is how much ASCII after other text is worth a loop that only
	// takes ASCII.
	asciiRun = 16
)

// span is n elements of size bytes at ptr.
func (m *Module) span(ptr, n int32, size uint64) []byte {
	lo := uint64(uint32(ptr))         //nolint:gosec // a wasm address is unsigned
	hi := lo + uint64(uint32(n))*size //nolint:gosec // so is a length
	return m.memory[lo:hi:hi]
}

// words is b as the little-endian words it holds, which [littleEndian]
// converts. Ghostty aligns what it points at, and memory starts aligned.
func words[T uint16 | uint32 | uint64](b []byte) []T {
	var w T
	//nolint:gosec // the words are those of b, and hold no pointers
	return unsafe.Slice((*T)(unsafe.Pointer(unsafe.SliceData(b))), len(b)/int(unsafe.Sizeof(w)))
}

// littleEndian converts a word between its value and how wasm stores it.
func littleEndian(w uint64) uint64 {
	if big {
		return bits.ReverseBytes64(w)
	}
	return w
}

func littleEndian16(w uint16) uint16 {
	if big {
		return bits.ReverseBytes16(w)
	}
	return w
}

// _host_text_run is how many of the n bytes at ptr come before the first that
// is not printable ASCII, 0x20 to 0x7F.
//
//nolint:revive,staticcheck // wasm2go names it after the import
func (m *Module) _host_text_run(ptr, n int32) int32 {
	b := m.span(ptr, n, 1)
	i := 0
	for ; len(b)-i >= 8; i += 8 {
		if vector && i == 16 && len(b)-i >= vectorText {
			// It is likely a long one.
			if i += textRun(&b[i], len(b)-i); len(b)-i < 8 {
				break
			}
		}
		w := binary.LittleEndian.Uint64(b[i:])
		// The lowest byte that is out of range has its top bit set. One over
		// it may too, when the subtraction borrows.
		if stop := ((w - 0x20*eachByte) | w) & highBits; stop != 0 {
			return Int32(i + bits.TrailingZeros64(stop)/8)
		}
	}
	for ; i < len(b); i++ {
		if b[i]-0x20 >= 0x60 {
			break
		}
	}
	return Int32(i)
}

// _host_store_cells8 stores a cell for each of the n bytes at cps: template,
// with the byte above its two lowest bits.
//
//nolint:revive,staticcheck // wasm2go names it after the import
func (m *Module) _host_store_cells8(cells, cps, n int32, template int64) {
	storeCells(words[uint64](m.span(cells, n, 8)), m.span(cps, n, 1), uint64(template)) //nolint:gosec // these are bits
}

// _host_store_cells32 is [Module._host_store_cells8] for codepoints.
//
//nolint:revive,staticcheck // wasm2go names it after the import
func (m *Module) _host_store_cells32(cells, cps, n int32, template int64) {
	storeCells(words[uint64](m.span(cells, n, 8)), words[uint32](m.span(cps, n, 4)), uint64(template)) //nolint:gosec // these are bits
}

func storeCells[T byte | uint32](dst []uint64, src []T, template uint64) {
	dst = dst[:len(src)]
	if vector && len(src) >= vectorStore {
		storeCellsVector(dst, src, template)
		return
	}
	template = littleEndian(template)
	for i, c := range src {
		dst[i] = template | littleEndian(codepoint(c)<<2)
	}
}

// The parts of a Ghostty Cell, and of the items of a page's style set, as
// host.zig checks.
const (
	cellStyleShift = 26
	cellStyle      = 0xffff << cellStyleShift
	// cellOther is what is zero in a cell that only has a codepoint and a
	// style: its content tag, its width, and whether it has a hyperlink.
	cellOther = 3 | 3<<42 | 1<<45

	// styleCountShift is for how far apart the reference counts of styles
	// are: 32 bytes, which is 16 counts.
	styleCountShift = 4
)

// _host_replace_cells8 is [Module._host_store_cells8] for cells that are in
// use. It stops at the first that isn't just a codepoint with a style, or a
// background, and returns how many it stored. Each one it replaces is one reference less to the
// style it had and one more to the template's. refs is the reference count of
// style 0, which isn't used, and living that of how many styles have any.
//
//nolint:revive,staticcheck // wasm2go names it after the import
func (m *Module) _host_replace_cells8(cells, cps, n int32, template int64, refs, living int32) int32 {
	return replaceCells(m, words[uint64](m.span(cells, n, 8)), m.span(cps, n, 1), uint64(template), refs, living) //nolint:gosec // these are bits
}

// _host_replace_cells32 is [Module._host_replace_cells8] for codepoints.
//
//nolint:revive,staticcheck // wasm2go names it after the import
func (m *Module) _host_replace_cells32(cells, cps, n int32, template int64, refs, living int32) int32 {
	return replaceCells(m, words[uint64](m.span(cells, n, 8)), words[uint32](m.span(cps, n, 4)), uint64(template), refs, living) //nolint:gosec // these are bits
}

func replaceCells[T byte | uint32](m *Module, dst []uint64, src []T, template uint64, refs, living int32) int32 {
	dst = dst[:len(src)]
	t := littleEndian(template)
	counts := styleCounts(m, refs)
	unused := counts[0]
	var died uint32
	done := 0
cells:
	for {
		next := len(src)
		// A long row is often in one style, or a few.
		if len(src)-done >= replaceRun {
			var d uint32
			done, d = replaceRuns(dst, src, done, template, counts)
			died += d
			next = min(done+replaceRun, len(src))
		}
		// Style 0 has no count. This one doesn't reach zero.
		counts[0] = math.MaxUint16
		// Where one style ends and another starts is hard to predict, so
		// nothing here depends on that.
		for ; done < next; done++ {
			old := littleEndian(dst[done])
			if old&cellOther != 0 && !onlyBackground(old) {
				break cells
			}
			count := &counts[old>>(cellStyleShift-styleCountShift)&(0xffff<<styleCountShift)]
			left := uint32(littleEndian16(*count)) - 1
			*count = littleEndian16(uint16(left)) //nolint:gosec // it is at least 0
			died += (left - 1) >> 31
			dst[done] = t | littleEndian(codepoint(src[done])<<2)
		}
		if done == len(src) {
			break
		}
	}
	// The cursor has a reference to the style too, so it didn't die above.
	release(counts, template>>cellStyleShift&0xffff, -done)
	counts[0] = unused
	at := uint64(uint32(living)) //nolint:gosec // a wasm address is unsigned
	store32(m.memory, at, load32(m.memory, at)-died)
	return Int32(done)
}

// replaceRuns is the part of replaceCells for cells from done on that start
// with a run of one style, and then maybe another. It returns what done is after
// them, and how many styles have no references left.
//
//go:noinline
func replaceRuns[T byte | uint32](dst []uint64, src []T, done int, template uint64, counts []uint16) (after int, died uint32) {
	for len(src)-done >= replaceRun {
		old := littleEndian(dst[done]) & (cellOther | cellStyle)
		if old&cellOther != 0 && !onlyBackground(old) {
			break
		}
		var size int
		if vector {
			size = replaceCellsVector(dst[done:], src[done:], template, cellOther|cellStyle, old)
		} else {
			size = replaceCellsScalar(dst[done:], src[done:], template, cellOther|cellStyle, old)
		}
		if size == 0 {
			break
		}
		done += size
		if style := old & cellStyle >> cellStyleShift; style != 0 {
			died += release(counts, style, size)
		}
	}
	return done, died
}

// onlyBackground is whether a cell has a background color in place of a
// codepoint, which erasing leaves, and nothing else. Its style is 0.
func onlyBackground(cell uint64) bool {
	return cell&2 != 0 && cell&(cellOther&^3) == 0
}

// styleCounts is memory from the reference count at refs on. That of a style
// is at its ID shifted by [styleCountShift].
func styleCounts(m *Module, refs int32) []uint16 {
	return words[uint16](m.memory[uint32(refs):]) //nolint:gosec // a wasm address is unsigned
}

// release takes n references from a style, and returns 1 if it has none left.
func release(counts []uint16, style uint64, n int) uint32 {
	count := &counts[style<<styleCountShift]
	left := littleEndian16(*count) - uint16(n) //nolint:gosec // as in Ghostty
	*count = littleEndian16(left)
	return (uint32(left) - 1) >> 31
}

// replaceCellsScalar is what the assembly for replaceCells does: it stores
// eight cells at a time, as long as all eight were expected under mask, and
// returns how many.
func replaceCellsScalar[T byte | uint32](dst []uint64, src []T, template, mask, expected uint64) int {
	template, mask, expected = littleEndian(template), littleEndian(mask), littleEndian(expected)
	i := 0
	for ; len(src)-i >= 8; i += 8 {
		d, s := (*[8]uint64)(dst[i:]), (*[8]T)(src[i:])
		var differs uint64
		for _, old := range d {
			differs |= old ^ expected
		}
		if differs&mask != 0 {
			break
		}
		for k, c := range s {
			d[k] = template | littleEndian(codepoint(c)<<2)
		}
	}
	return i
}

// codepoint is c, one that [Module._host_decode_utf8] stored when it isn't a
// byte.
func codepoint[T byte | uint32](c T) uint64 {
	if big && unsafe.Sizeof(c) == 4 {
		return uint64(bits.ReverseBytes32(uint32(c)))
	}
	return uint64(c)
}

// _host_decode_utf8 decodes the n bytes at ptr to the codepoints at out, which
// has room for n, and stores how many there are at decoded. Each maximal
// invalid part is one U+FFFD, as in Ghostty. It returns how many bytes it
// took, which is all of them unless it stops before an escape, a sequence the
// end cuts off, or ASCII that [Module._host_text_run] is faster for.
//
//nolint:revive,staticcheck // wasm2go names it after the import
func (m *Module) _host_decode_utf8(ptr, n, out, decoded int32) int32 {
	src := m.span(ptr, n, 1)
	dst := words[uint32](m.span(out, n, 4))
	i, k := 0, 0
decode:
	for i < len(src) {
		cp, size := uint32(src[i]), 1
		switch rest := src[i:]; {
		case cp < 0x80:
			if cp == 0x1b || i > 0 && startsASCII(rest) {
				break decode
			}
		case cp-0xc2 < 0xe0-0xc2 && len(rest) >= 2 && rest[1]&0xc0 == 0x80:
			cp, size = cp&0x1f<<6|uint32(rest[1]&0x3f), 2
		case cp-0xe1 < 0xed-0xe1 && len(rest) >= 3 && rest[1]&0xc0 == 0x80 && rest[2]&0xc0 == 0x80:
			cp, size = cp&0xf<<12|uint32(rest[1]&0x3f)<<6|uint32(rest[2]&0x3f), 3
		default:
			if cp, size = decodeRune(rest); size == 0 {
				break decode
			}
		}
		if big {
			cp = bits.ReverseBytes32(cp)
		}
		dst[k] = cp
		k++
		i += size
	}
	store32(m.memory, uint64(uint32(decoded)), uint32(k)) //nolint:gosec // it is at most n
	return Int32(i)
}

// startsASCII reports whether b starts with [asciiRun] ASCII bytes.
func startsASCII(b []byte) bool {
	return len(b) >= asciiRun &&
		(binary.LittleEndian.Uint64(b)|binary.LittleEndian.Uint64(b[8:]))&highBits == 0
}

// decodeRune decodes the sequence b starts with, whose first byte is not
// ASCII. The size is of its longest valid part when it is invalid, unlike
// [utf8.DecodeRune]'s, and zero when the end of b cuts it off.
func decodeRune(b []byte) (cp uint32, size int) {
	// The range of the second byte depends on the first, which rules out
	// overlong sequences, surrogates, and what is past U+10FFFF.
	want, lo, hi := 2, byte(0x80), byte(0xbf)
	switch lead := b[0]; {
	case lead < 0xc2 || lead > 0xf4:
		return replacementChar, 1
	case lead < 0xe0:
	case lead < 0xf0:
		want = 3
		switch lead {
		case 0xe0:
			lo = 0xa0
		case 0xed:
			hi = 0x9f
		}
	default:
		want = 4
		switch lead {
		case 0xf0:
			lo = 0x90
		case 0xf4:
			hi = 0x8f
		}
	}
	cp = uint32(b[0]) & (0x7f >> want)
	for size = 1; size < want; size++ {
		if size >= len(b) {
			return 0, 0
		}
		c := b[size]
		if c < lo || c > hi {
			return replacementChar, size
		}
		lo, hi = 0x80, 0xbf
		cp = cp<<6 | uint32(c&0x3f)
	}
	return cp, size
}

const (
	// maxParams is how many parameters Ghostty keeps of a sequence.
	maxParams = 24
	// csiMoved is the bit for a cursor move with two parameters.
	csiMoved = 1 << 39
)

// _host_csi parses the CSI sequences the n bytes at ptr start with. It applies
// SGR sequences to the style at style, as long as [Module.applySGR] can. The
// one after those goes to params, which has room for [maxParams]: ESC [, one of
// < = > ? or nothing, parameters, and a final byte.
//
// The result has that one's length, and from bit 16 that of the sequences
// before it, from bit 32 how many parameters it has, and from bit 40 a bit for
// each that a colon follows. When it is a cursor move with two parameters,
// [csiMoved] is set, and SGR sequences that follow it are applied as well, as
// part of its length.
//
// Its length is zero, for Ghostty to parse it instead, when it has another
// byte in it, such as an intermediate or a control, or doesn't end in those n
// bytes, and in the cases Ghostty ignores one: [maxParams] parameters or more,
// or a colon in one that isn't SGR.
//
//nolint:revive,staticcheck,gocognit // wasm2go names it after the import, and calls in its loop would slow it down
func (m *Module) _host_csi(ptr, n, style, params int32) int64 {
	n = min(n, math.MaxUint16)
	first := int(uint32(ptr)) //nolint:gosec // a wasm address is unsigned
	end := first + len(m.span(ptr, n, 1))
	mem := m.memory
	var p [maxParams]uint16
	// window is the 32 bytes from block, and the 4 before them. stops has a
	// bit for each of the 32 that isn't a digit and hasn't been read.
	var window *[36]byte
	var stops uint32
	block := first - 32
	// taken is the result for the sequences before start. The length of one
	// that is applied goes in it times unit, which is 1 after a move.
	var taken int64
	unit := int64(1 << 16)
	for start := first; ; {
		if end-start < 3 || mem[start] != 0x1b || mem[start+1] != '[' || mem[start+2] == ':' {
			return taken
		}
		// A reset ends most styled text, and needs no parsing.
		if size := resetLen(mem[start+2 : end]); size != 0 {
			clear(m.span(style, styleSize, 1))
			taken += int64(2+size) * unit
			start += 2 + size
			continue
		}
		at := start + 2 // where the parameter being read starts
		marked := mem[at]-'<' < 4
		if marked {
			at++
		}
		if at-block < 32 {
			stops &= math.MaxUint32 << (at - block)
		} else {
			block, stops = at-32, 0
		}
		var count, colons uint
		for {
			for stops == 0 {
				// A block may reach past end. At the very end of memory there
				// is no whole block, so Ghostty takes over.
				block += 32
				if block >= end || block+32 > len(mem) {
					return taken
				}
				window = (*[36]byte)(mem[block-4:])
				stops = nonDigits(window[4:])
				if end-block < 32 {
					stops &= 1<<(end-block) - 1
				}
			}
			bit := bits.TrailingZeros32(stops) & 31
			stops &= stops - 1
			pos := block + bit
			c := window[bit+4]
			final := c-'@' < 0x3f
			// A final byte right after a separator, or the start, has no
			// parameter before it.
			if size := pos - at; size != 0 || !final {
				if !final && c != ';' && c != ':' || count >= maxParams {
					return taken
				}
				if size <= 3 {
					p[count] = param(window[bit:bit+4], size)
				} else {
					p[count] = longParam(mem[at:pos])
				}
				if c == ':' {
					colons |= 1 << count
				}
				count++
			}
			at = pos + 1
			if !final {
				continue
			}
			if count >= maxParams {
				return taken
			}
			if c == 'm' && !marked && colons == 0 && m.applySGR(style, p[:count]) {
				taken += int64(at-start) * unit
				start = at
				break
			}
			if taken&csiMoved != 0 || colons != 0 && c != 'm' {
				return taken
			}
			out := m.span(params, maxParams, 2)
			for i, v := range p[:count] {
				binary.LittleEndian.PutUint16(out[2*i:], v)
			}
			if c == 'H' && count == 2 && !marked {
				// Text often has its style set after the move to it.
				taken |= int64(at-start) | 2<<32 | csiMoved
				unit = 1
				start = at
				break
			}
			return int64(at-start) | taken | int64(count)<<32 | int64(colons)<<40 //nolint:gosec // each fits
		}
	}
}

// resetLen is how much of b, which is what comes after ESC [, is the rest of an
// SGR sequence that only resets the style, or zero when it isn't one.
func resetLen(b []byte) int {
	switch {
	case b[0] == 'm':
		return 1
	case b[0] == '0' && len(b) > 1 && b[1] == 'm':
		return 2
	}
	return 0
}

// The parts of a Ghostty Style, as host.zig checks: the foreground, the
// background, and the underline color, and the flags. A color is its kind in
// the lowest byte, with the palette index or the red, green, and blue above it.
const (
	styleSize = 16

	colorPalette = 1
	colorRGB     = 2

	flagBold    = 1 << 0
	flagItalic  = 1 << 1
	flagFaint   = 1 << 2
	flagInverse = 1 << 4
)

// applySGR applies the attributes in params to the style at style, as
// Ghostty's Style.withAttribute does. It returns false, having done nothing,
// when there is one it doesn't know, which are those that are less common.
func (m *Module) applySGR(style int32, params []uint16) bool {
	s := m.span(style, styleSize, 1)
	fg, bg := binary.LittleEndian.Uint32(s), binary.LittleEndian.Uint32(s[4:])
	underline, flags := binary.LittleEndian.Uint32(s[8:]), binary.LittleEndian.Uint32(s[12:])
	if len(params) == 0 {
		fg, bg, underline, flags = 0, 0, 0, 0
	}
	for len(params) > 0 {
		v := uint32(params[0])
		size := 1
		switch {
		case v == 38 || v == 48:
			var c uint32
			switch {
			case len(params) >= 5 && params[1] == 2:
				c = colorRGB | uint32(params[2]&0xff)<<8 | uint32(params[3]&0xff)<<16 | uint32(params[4])<<24
				size = 5
			case len(params) >= 3 && params[1] == 5:
				c = colorPalette | uint32(params[2]&0xff)<<8
				size = 3
			default:
				return false
			}
			if v == 38 {
				fg = c
			} else {
				bg = c
			}
		case v == 0:
			fg, bg, underline, flags = 0, 0, 0, 0
		case v == 1:
			flags |= flagBold
		case v == 2:
			flags |= flagFaint
		case v == 3:
			flags |= flagItalic
		case v == 7:
			flags |= flagInverse
		case v == 22:
			flags &^= flagBold | flagFaint
		case v == 23:
			flags &^= flagItalic
		case v == 27:
			flags &^= flagInverse
		case v-30 < 8:
			fg = colorPalette | (v-30)<<8
		case v == 39:
			fg = 0
		case v-40 < 8:
			bg = colorPalette | (v-40)<<8
		case v == 49:
			bg = 0
		case v-90 < 8:
			fg = colorPalette | (v-90+8)<<8
		case v-100 < 8:
			bg = colorPalette | (v-100+8)<<8
		default:
			return false
		}
		params = params[size:]
	}
	binary.LittleEndian.PutUint32(s, fg)
	binary.LittleEndian.PutUint32(s[4:], bg)
	binary.LittleEndian.PutUint32(s[8:], underline)
	binary.LittleEndian.PutUint32(s[12:], flags)
	return true
}

// nonDigits is a bit for each of the 32 bytes of b that isn't an ASCII digit.
func nonDigits(b []byte) uint32 {
	_ = b[31]
	return nonDigits8(binary.LittleEndian.Uint64(b)) |
		nonDigits8(binary.LittleEndian.Uint64(b[8:]))<<8 |
		nonDigits8(binary.LittleEndian.Uint64(b[16:]))<<16 |
		nonDigits8(binary.LittleEndian.Uint64(b[24:]))<<24
}

func nonDigits8(w uint64) uint32 {
	w ^= '0' * eachByte
	// The top bit of each byte that is now over 9.
	w = ((w&^highBits + 0x76*eachByte) | w) & highBits
	// The multiplication gathers them in the top byte.
	return uint32(w >> 7 * 0x0102040810204080 >> 56) //nolint:gosec // it is 8 bits
}

// lastDigits keeps that many of the last bytes of a 4-byte word.
var lastDigits = [4]uint32{0, 0xff000000, 0xffff0000, 0xffffff00}

// param is the number that the last size digits of b spell, for up to three.
func param(b []byte, size int) uint16 {
	d := (binary.LittleEndian.Uint32(b) ^ '0'*(eachByte&math.MaxUint32)) & lastDigits[size&3]
	return uint16(d>>24 + d>>16&0xff*10 + d>>8&0xff*100) //nolint:gosec // it is under 1000
}

// longParam is the number the digits of b spell, or the largest that fits.
func longParam(b []byte) uint16 {
	var v uint32
	for _, c := range b {
		v = min(v*10+uint32(c-'0'), math.MaxUint16)
	}
	return uint16(v) //nolint:gosec // it is at most math.MaxUint16
}
