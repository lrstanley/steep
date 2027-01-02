// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build !purego

package wasmvt

import "golang.org/x/sys/cpu"

// vector is whether the CPU can run the assembly, which needs AVX2.
var vector = cpu.X86.HasAVX2
