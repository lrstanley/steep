// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build (amd64 || arm64) && !purego

package wasmvt

import "unsafe"

// The assembly in loops_amd64.s and loops_arm64.s is for the longer runs of the
// loops in loops.go, which has the same loops for the rest, and for other
// architectures.

// textRun is how many of the n bytes at p, at least [vectorText], come before
// the first that isn't printable ASCII. It can be up to 63 less.
//
//go:noescape
func textRun(p *byte, n int) int

// storeCells8 stores template with each of the n bytes at src, at least
// [vectorStore], above its two lowest bits.
//
//go:noescape
func storeCells8(dst *uint64, src *byte, n int, template uint64)

// storeCells32 is [storeCells8] for codepoints.
//
//go:noescape
func storeCells32(dst *uint64, src *uint32, n int, template uint64)

// replaceCells8 is [storeCells8], eight cells at a time, as long as all eight
// were expected under mask. It returns how many it stored.
//
//go:noescape
func replaceCells8(dst *uint64, src *byte, n int, template, mask, expected uint64) int

// replaceCells32 is [replaceCells8] for codepoints.
//
//go:noescape
func replaceCells32(dst *uint64, src *uint32, n int, template, mask, expected uint64) int

func storeCellsVector[T byte | uint32](dst []uint64, src []T, template uint64) {
	d, s := unsafe.SliceData(dst), unsafe.Pointer(unsafe.SliceData(src)) //nolint:gosec // dst is as long as src
	if unsafe.Sizeof(src[0]) == 1 {
		storeCells8(d, (*byte)(s), len(src), template)
		return
	}
	storeCells32(d, (*uint32)(s), len(src), template)
}

func replaceCellsVector[T byte | uint32](dst []uint64, src []T, template, mask, expected uint64) int {
	d, s := unsafe.SliceData(dst), unsafe.Pointer(unsafe.SliceData(src)) //nolint:gosec // dst is as long as src
	if unsafe.Sizeof(src[0]) == 1 {
		return replaceCells8(d, (*byte)(s), len(src), template, mask, expected)
	}
	return replaceCells32(d, (*uint32)(s), len(src), template, mask, expected)
}
