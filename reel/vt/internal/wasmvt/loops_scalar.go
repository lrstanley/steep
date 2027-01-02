// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build (!amd64 && !arm64) || purego

package wasmvt

// vector is false, as there is no assembly here to call the functions below.
const vector = false

func textRun(*byte, int) int { return 0 }

func storeCellsVector[T byte | uint32]([]uint64, []T, uint64) {}

func replaceCellsVector[T byte | uint32]([]uint64, []T, uint64, uint64, uint64) int { return 0 }
