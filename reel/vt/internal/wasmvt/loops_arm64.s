// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build !purego

#include "textflag.h"

// LOAD8 and LOAD32 put the next 8 codepoints, shifted to where they are in a
// cell, in V1 and V2.
#define LOAD8 \
	VLD1.P  8(R1), [V0.B8]; \
	VUXTL   V0.B8, V0.H8;   \
	VSHL    $2, V0.H8, V0.H8; \
	VUXTL   V0.H4, V1.S4;   \
	VUXTL2  V0.H8, V2.S4

#define LOAD32 \
	VLD1.P  32(R1), [V1.S4, V2.S4]; \
	VSHL    $2, V1.S4, V1.S4; \
	VSHL    $2, V2.S4, V2.S4

// STORE8 stores the cells of the codepoints in V1 and V2, from the template in
// V16.
#define STORE8 \
	VUXTL  V1.S2, V3.D2;           \
	VUXTL2 V1.S4, V4.D2;           \
	VUXTL  V2.S2, V5.D2;           \
	VUXTL2 V2.S4, V6.D2;           \
	VORR   V16.B16, V3.B16, V3.B16; \
	VORR   V16.B16, V4.B16, V4.B16; \
	VORR   V16.B16, V5.B16, V5.B16; \
	VORR   V16.B16, V6.B16, V6.B16; \
	VST1.P [V3.D2, V4.D2, V5.D2, V6.D2], 64(R0)

// The last 8 cells are stored as such, some of them again unless the number of
// cells is a multiple of 8.
#define STORE(load, shift) \
	MOVD dst+0(FP), R0;         \
	MOVD src+8(FP), R1;         \
	MOVD n+16(FP), R2;          \
	MOVD template+24(FP), R3;   \
	VDUP R3, V16.D2;            \
	SUB  $8, R2, R2;            \
	ADD  R2<<3, R0, R4;         \
	ADD  R2<<shift, R1, R5;     \
	CMP  R4, R0;                \
	BHS  last;                  \
loop:                           \
	load;                       \
	STORE8;                     \
	CMP  R4, R0;                \
	BLO  loop;                  \
last:                           \
	MOVD R4, R0;                \
	MOVD R5, R1;                \
	load;                       \
	STORE8;                     \
	RET

#define REPLACE(load) \
	MOVD dst+0(FP), R0;         \
	MOVD src+8(FP), R1;         \
	MOVD n+16(FP), R2;          \
	MOVD template+24(FP), R3;   \
	MOVD mask+32(FP), R4;       \
	MOVD expected+40(FP), R5;   \
	VDUP R3, V16.D2;            \
	VDUP R4, V17.D2;            \
	VDUP R5, V18.D2;            \
	MOVD R0, R6;                \
	SUB  $8, R2, R2;            \
loop:                           \
	VLD1 (R0), [V20.D2, V21.D2, V22.D2, V23.D2]; \
	VEOR V18.B16, V20.B16, V20.B16; \
	VEOR V18.B16, V21.B16, V21.B16; \
	VEOR V18.B16, V22.B16, V22.B16; \
	VEOR V18.B16, V23.B16, V23.B16; \
	VORR V20.B16, V21.B16, V20.B16; \
	VORR V22.B16, V23.B16, V22.B16; \
	VORR V20.B16, V22.B16, V20.B16; \
	VAND V17.B16, V20.B16, V20.B16; \
	VMOV V20.D[0], R7;          \
	VMOV V20.D[1], R8;          \
	ORR  R7, R8, R7;            \
	CBNZ R7, done;              \
	load;                       \
	STORE8;                     \
	SUBS $8, R2, R2;            \
	BGE  loop;                  \
done:                           \
	SUB  R6, R0, R0;            \
	LSR  $3, R0, R0;            \
	MOVD R0, ret+48(FP);        \
	RET

// func textRun(p *byte, n int) int
TEXT ·textRun(SB), NOSPLIT, $0-24
	MOVD p+0(FP), R0
	MOVD n+8(FP), R1
	MOVD R0, R2
	MOVD $0xe0, R3
	VDUP R3, V16.B16
	MOVD $0x8080808080808080, R4

text:
	// Adding 0xE0 takes 0x20 away, which leaves the top bit set of a byte that
	// is less. It is set of one over 0x7F already.
	VLD1.P 64(R2), [V0.B16, V1.B16, V2.B16, V3.B16]
	VADD V16.B16, V0.B16, V4.B16
	VADD V16.B16, V1.B16, V5.B16
	VADD V16.B16, V2.B16, V6.B16
	VADD V16.B16, V3.B16, V7.B16
	VORR V0.B16, V4.B16, V4.B16
	VORR V1.B16, V5.B16, V5.B16
	VORR V2.B16, V6.B16, V6.B16
	VORR V3.B16, V7.B16, V7.B16
	VORR V4.B16, V5.B16, V4.B16
	VORR V6.B16, V7.B16, V6.B16
	VORR V4.B16, V6.B16, V4.B16
	VMOV V4.D[0], R5
	VMOV V4.D[1], R6
	ORR  R5, R6, R5
	TST  R4, R5
	BNE  found
	SUB  $64, R1, R1
	CMP  $64, R1
	BGE  text
	SUB  R0, R2, R0
	MOVD R0, ret+16(FP)
	RET

found:
	SUB  $64, R2, R2
	SUB  R0, R2, R0
	MOVD R0, ret+16(FP)
	RET

// func storeCells8(dst *uint64, src *byte, n int, template uint64)
TEXT ·storeCells8(SB), NOSPLIT, $0-32
	STORE(LOAD8, 0)

// func storeCells32(dst *uint64, src *uint32, n int, template uint64)
TEXT ·storeCells32(SB), NOSPLIT, $0-32
	STORE(LOAD32, 2)

// func replaceCells8(dst *uint64, src *byte, n int, template, mask, expected uint64) int
TEXT ·replaceCells8(SB), NOSPLIT, $0-56
	REPLACE(LOAD8)

// func replaceCells32(dst *uint64, src *uint32, n int, template, mask, expected uint64) int
TEXT ·replaceCells32(SB), NOSPLIT, $0-56
	REPLACE(LOAD32)
