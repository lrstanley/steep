// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

//go:build !purego

#include "textflag.h"

// CELLS makes the 8 cells of the codepoints from index AX on in Y0 and Y1, from
// the template in Y4.
#define CELLS(widen, scale) \
	widen (SI)(AX*scale), Y0;          \
	widen (4*scale)(SI)(AX*scale), Y1; \
	VPSLLQ $2, Y0, Y0;                 \
	VPSLLQ $2, Y1, Y1;                 \
	VPOR   Y4, Y0, Y0;                 \
	VPOR   Y4, Y1, Y1

// The last 8 cells are stored as such, some of them again unless the number of
// cells is a multiple of 8.
#define STORE(widen, scale) \
	MOVQ dst+0(FP), DI;         \
	MOVQ src+8(FP), SI;         \
	MOVQ n+16(FP), CX;          \
	VPBROADCASTQ template+24(FP), Y4; \
	XORQ AX, AX;                \
	SUBQ $8, CX;                \
loop:                           \
	CELLS(widen, scale);        \
	VMOVDQU Y0, (DI)(AX*8);     \
	VMOVDQU Y1, 32(DI)(AX*8);   \
	ADDQ $8, AX;                \
	CMPQ AX, CX;                \
	JLT  loop;                  \
	MOVQ CX, AX;                \
	CELLS(widen, scale);        \
	VMOVDQU Y0, (DI)(AX*8);     \
	VMOVDQU Y1, 32(DI)(AX*8);   \
	VZEROUPPER;                 \
	RET

#define REPLACE(widen, scale) \
	MOVQ dst+0(FP), DI;         \
	MOVQ src+8(FP), SI;         \
	MOVQ n+16(FP), CX;          \
	VPBROADCASTQ template+24(FP), Y4; \
	VPBROADCASTQ mask+32(FP), Y5;     \
	VPBROADCASTQ expected+40(FP), Y6; \
	XORQ AX, AX;                \
	SUBQ $8, CX;                \
loop:                           \
	VPXOR (DI)(AX*8), Y6, Y2;   \
	VPXOR 32(DI)(AX*8), Y6, Y3; \
	VPOR  Y2, Y3, Y2;           \
	VPTEST Y5, Y2;              \
	JNZ  done;                  \
	CELLS(widen, scale);        \
	VMOVDQU Y0, (DI)(AX*8);     \
	VMOVDQU Y1, 32(DI)(AX*8);   \
	ADDQ $8, AX;                \
	CMPQ AX, CX;                \
	JLE  loop;                  \
done:                           \
	VZEROUPPER;                 \
	MOVQ AX, ret+48(FP);        \
	RET

// func textRun(p *byte, n int) int
TEXT ·textRun(SB), NOSPLIT, $0-24
	MOVQ p+0(FP), SI
	MOVQ n+8(FP), CX
	XORQ AX, AX
	MOVL $0x1f1f1f1f, DX
	MOVQ DX, X1
	VPBROADCASTD X1, Y1
	SUBQ $32, CX

text:
	// As signed bytes, those over 0x1F are 0x20 to 0x7F.
	VMOVDQU (SI)(AX*1), Y0
	VPCMPGTB Y1, Y0, Y0
	VPMOVMSKB Y0, DX
	NOTL DX
	TESTL DX, DX
	JNZ  found
	ADDQ $32, AX
	CMPQ AX, CX
	JLE  text
	VZEROUPPER
	MOVQ AX, ret+16(FP)
	RET

found:
	BSFL DX, DX
	ADDQ DX, AX
	VZEROUPPER
	MOVQ AX, ret+16(FP)
	RET

// func storeCells8(dst *uint64, src *byte, n int, template uint64)
TEXT ·storeCells8(SB), NOSPLIT, $0-32
	STORE(VPMOVZXBQ, 1)

// func storeCells32(dst *uint64, src *uint32, n int, template uint64)
TEXT ·storeCells32(SB), NOSPLIT, $0-32
	STORE(VPMOVZXDQ, 4)

// func replaceCells8(dst *uint64, src *byte, n int, template, mask, expected uint64) int
TEXT ·replaceCells8(SB), NOSPLIT, $0-56
	REPLACE(VPMOVZXBQ, 1)

// func replaceCells32(dst *uint64, src *uint32, n int, template, mask, expected uint64) int
TEXT ·replaceCells32(SB), NOSPLIT, $0-56
	REPLACE(VPMOVZXDQ, 4)
