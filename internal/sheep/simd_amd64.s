//go:build amd64 && !purego

#include "textflag.h"

// Each kernel works in blocks of four 24-byte cells (96 bytes), compared as
// three 32-byte vectors. The byte masks from VPCMPEQB/VPMOVMSKB are folded into
// one bit per cell: a cell is equal only when all 24 of its bytes are equal.

// func boundsBlocksAVX2(a, b unsafe.Pointer, blocks int) (first, last int)
TEXT ·boundsBlocksAVX2(SB), NOSPLIT, $0-40
	MOVQ	a+0(FP), SI
	MOVQ	b+8(FP), DI
	MOVQ	blocks+16(FP), CX
	MOVQ	$-1, R8
	MOVQ	$-1, R9
	XORQ	R10, R10
	TESTQ	CX, CX
	JZ	boundsDone
boundsLoop:
	VMOVDQU	(SI), Y0
	VMOVDQU	(DI), Y1
	VPCMPEQB Y0, Y1, Y2
	VPMOVMSKB Y2, AX
	VMOVDQU	32(SI), Y3
	VMOVDQU	32(DI), Y4
	VPCMPEQB Y3, Y4, Y5
	VPMOVMSKB Y5, BX
	VMOVDQU	64(SI), Y6
	VMOVDQU	64(DI), Y7
	VPCMPEQB Y6, Y7, Y8
	VPMOVMSKB Y8, DX
	XORQ	R11, R11
	MOVQ	AX, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	boundsC0EQ
	ORQ	$1, R11
boundsC0EQ:
	MOVQ	AX, R12
	SHRQ	$24, R12
	MOVQ	BX, R13
	SHLQ	$8, R13
	ORQ	R13, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	boundsC1EQ
	ORQ	$2, R11
boundsC1EQ:
	MOVQ	BX, R12
	SHRQ	$16, R12
	MOVQ	DX, R13
	SHLQ	$16, R13
	ORQ	R13, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	boundsC2EQ
	ORQ	$4, R11
boundsC2EQ:
	MOVQ	DX, R12
	SHRQ	$8, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	boundsC3EQ
	ORQ	$8, R11
boundsC3EQ:
	TESTQ	R11, R11
	JZ	boundsNext
	TESTQ	R8, R8
	JNS	boundsHaveFirst
	BSFQ	R11, R12
	ADDQ	R10, R12
	MOVQ	R12, R8
boundsHaveFirst:
	BSRQ	R11, R12
	ADDQ	R10, R12
	MOVQ	R12, R9
boundsNext:
	ADDQ	$96, SI
	ADDQ	$96, DI
	ADDQ	$4, R10
	DECQ	CX
	JNZ	boundsLoop
boundsDone:
	MOVQ	R8, first+24(FP)
	MOVQ	R9, last+32(FP)
	VZEROUPPER
	RET

// func extentBlocksAVX2(cells unsafe.Pointer, blocks int, v0, v1, v2 uint64) (extent int)
// The scan starts at the last block and returns the index after the last cell
// that differs from the blank value (v0, v1, v2).
TEXT ·extentBlocksAVX2(SB), NOSPLIT, $96-48
	MOVQ	cells+0(FP), SI
	MOVQ	blocks+8(FP), CX
	MOVQ	v0+16(FP), AX
	MOVQ	AX, 0(SP)
	MOVQ	AX, 24(SP)
	MOVQ	AX, 48(SP)
	MOVQ	AX, 72(SP)
	MOVQ	v1+24(FP), AX
	MOVQ	AX, 8(SP)
	MOVQ	AX, 32(SP)
	MOVQ	AX, 56(SP)
	MOVQ	AX, 80(SP)
	MOVQ	v2+32(FP), AX
	MOVQ	AX, 16(SP)
	MOVQ	AX, 40(SP)
	MOVQ	AX, 64(SP)
	MOVQ	AX, 88(SP)
	VMOVDQU	0(SP), Y9
	VMOVDQU	32(SP), Y10
	VMOVDQU	64(SP), Y11
	MOVQ	CX, AX
	SHLQ	$5, AX
	LEAQ	(AX)(AX*2), AX
	ADDQ	AX, SI
	SUBQ	$96, SI
	MOVQ	CX, R10
	SHLQ	$2, R10
	SUBQ	$4, R10
	TESTQ	CX, CX
	JZ	extentNone
extentLoop:
	VMOVDQU	(SI), Y0
	VMOVDQU	32(SI), Y1
	VMOVDQU	64(SI), Y2
	VPCMPEQB Y0, Y9, Y3
	VPMOVMSKB Y3, AX
	VPCMPEQB Y1, Y10, Y4
	VPMOVMSKB Y4, BX
	VPCMPEQB Y2, Y11, Y5
	VPMOVMSKB Y5, DX
	XORQ	R11, R11
	MOVQ	AX, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	extentC0EQ
	ORQ	$1, R11
extentC0EQ:
	MOVQ	AX, R12
	SHRQ	$24, R12
	MOVQ	BX, R13
	SHLQ	$8, R13
	ORQ	R13, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	extentC1EQ
	ORQ	$2, R11
extentC1EQ:
	MOVQ	BX, R12
	SHRQ	$16, R12
	MOVQ	DX, R13
	SHLQ	$16, R13
	ORQ	R13, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	extentC2EQ
	ORQ	$4, R11
extentC2EQ:
	MOVQ	DX, R12
	SHRQ	$8, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	extentC3EQ
	ORQ	$8, R11
extentC3EQ:
	TESTQ	R11, R11
	JZ	extentNext
	BSRQ	R11, R12
	ADDQ	R10, R12
	INCQ	R12
	MOVQ	R12, extent+40(FP)
	VZEROUPPER
	RET
extentNext:
	SUBQ	$96, SI
	SUBQ	$4, R10
	DECQ	CX
	JNZ	extentLoop
extentNone:
	XORQ	AX, AX
	MOVQ	AX, extent+40(FP)
	VZEROUPPER
	RET

// func diffBlocksAVX2(cells unsafe.Pointer, blocks int, v0, v1, v2 uint64) int
// Returns 1 as soon as any byte of any block differs from the repeated value,
// 0 when every block matches.
TEXT ·diffBlocksAVX2(SB), NOSPLIT, $96-48
	MOVQ	cells+0(FP), SI
	MOVQ	blocks+8(FP), CX
	MOVQ	v0+16(FP), AX
	MOVQ	AX, 0(SP)
	MOVQ	AX, 24(SP)
	MOVQ	AX, 48(SP)
	MOVQ	AX, 72(SP)
	MOVQ	v1+24(FP), AX
	MOVQ	AX, 8(SP)
	MOVQ	AX, 32(SP)
	MOVQ	AX, 56(SP)
	MOVQ	AX, 80(SP)
	MOVQ	v2+32(FP), AX
	MOVQ	AX, 16(SP)
	MOVQ	AX, 40(SP)
	MOVQ	AX, 64(SP)
	MOVQ	AX, 88(SP)
	VMOVDQU	0(SP), Y9
	VMOVDQU	32(SP), Y10
	VMOVDQU	64(SP), Y11
	TESTQ	CX, CX
	JZ	diffNone
diffLoop:
	VMOVDQU	(SI), Y0
	VMOVDQU	32(SI), Y1
	VMOVDQU	64(SI), Y2
	VPCMPEQB Y0, Y9, Y3
	VPCMPEQB Y1, Y10, Y4
	VPCMPEQB Y2, Y11, Y5
	VPAND	Y3, Y4, Y6
	VPAND	Y6, Y5, Y6
	VPMOVMSKB Y6, AX
	CMPL	AX, $-1
	JNE	diffFound
	ADDQ	$96, SI
	DECQ	CX
	JNZ	diffLoop
diffNone:
	XORQ	AX, AX
	MOVQ	AX, ret+40(FP)
	VZEROUPPER
	RET
diffFound:
	MOVQ	$1, AX
	MOVQ	AX, ret+40(FP)
	VZEROUPPER
	RET

// func fillBlocksAVX2(dst unsafe.Pointer, blocks int, v0, v1, v2 uint64)
TEXT ·fillBlocksAVX2(SB), NOSPLIT, $96-40
	MOVQ	dst+0(FP), SI
	MOVQ	blocks+8(FP), CX
	MOVQ	v0+16(FP), AX
	MOVQ	AX, 0(SP)
	MOVQ	AX, 24(SP)
	MOVQ	AX, 48(SP)
	MOVQ	AX, 72(SP)
	MOVQ	v1+24(FP), AX
	MOVQ	AX, 8(SP)
	MOVQ	AX, 32(SP)
	MOVQ	AX, 56(SP)
	MOVQ	AX, 80(SP)
	MOVQ	v2+32(FP), AX
	MOVQ	AX, 16(SP)
	MOVQ	AX, 40(SP)
	MOVQ	AX, 64(SP)
	MOVQ	AX, 88(SP)
	VMOVDQU	0(SP), Y0
	VMOVDQU	32(SP), Y1
	VMOVDQU	64(SP), Y2
	TESTQ	CX, CX
	JZ	fillDone
fillLoop:
	VMOVDQU	Y0, 0(SI)
	VMOVDQU	Y1, 32(SI)
	VMOVDQU	Y2, 64(SI)
	ADDQ	$96, SI
	DECQ	CX
	JNZ	fillLoop
fillDone:
	VZEROUPPER
	RET

// func maskBlocksAVX2(cells unsafe.Pointer, blocks int, v0, v1, v2 uint64) (mask uint64)
// The blocks are compared from last to first, shifting the accumulated mask by
// four bits per block so cell 0 ends up in bit 0.
TEXT ·maskBlocksAVX2(SB), NOSPLIT, $96-48
	MOVQ	cells+0(FP), SI
	MOVQ	blocks+8(FP), CX
	MOVQ	v0+16(FP), AX
	MOVQ	AX, 0(SP)
	MOVQ	AX, 24(SP)
	MOVQ	AX, 48(SP)
	MOVQ	AX, 72(SP)
	MOVQ	v1+24(FP), AX
	MOVQ	AX, 8(SP)
	MOVQ	AX, 32(SP)
	MOVQ	AX, 56(SP)
	MOVQ	AX, 80(SP)
	MOVQ	v2+32(FP), AX
	MOVQ	AX, 16(SP)
	MOVQ	AX, 40(SP)
	MOVQ	AX, 64(SP)
	MOVQ	AX, 88(SP)
	VMOVDQU	0(SP), Y9
	VMOVDQU	32(SP), Y10
	VMOVDQU	64(SP), Y11
	MOVQ	CX, AX
	SHLQ	$5, AX
	LEAQ	(AX)(AX*2), AX
	ADDQ	AX, SI
	SUBQ	$96, SI
	XORQ	R8, R8
	TESTQ	CX, CX
	JZ	maskDone
maskLoop:
	VMOVDQU	(SI), Y0
	VMOVDQU	32(SI), Y1
	VMOVDQU	64(SI), Y2
	VPCMPEQB Y0, Y9, Y3
	VPMOVMSKB Y3, AX
	VPCMPEQB Y1, Y10, Y4
	VPMOVMSKB Y4, BX
	VPCMPEQB Y2, Y11, Y5
	VPMOVMSKB Y5, DX
	XORQ	R11, R11
	MOVQ	AX, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	maskC0EQ
	ORQ	$1, R11
maskC0EQ:
	MOVQ	AX, R12
	SHRQ	$24, R12
	MOVQ	BX, R13
	SHLQ	$8, R13
	ORQ	R13, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	maskC1EQ
	ORQ	$2, R11
maskC1EQ:
	MOVQ	BX, R12
	SHRQ	$16, R12
	MOVQ	DX, R13
	SHLQ	$16, R13
	ORQ	R13, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	maskC2EQ
	ORQ	$4, R11
maskC2EQ:
	MOVQ	DX, R12
	SHRQ	$8, R12
	ANDQ	$0xFFFFFF, R12
	CMPQ	R12, $0xFFFFFF
	JEQ	maskC3EQ
	ORQ	$8, R11
maskC3EQ:
	SHLQ	$4, R8
	ORQ	R11, R8
	SUBQ	$96, SI
	DECQ	CX
	JNZ	maskLoop
maskDone:
	MOVQ	R8, mask+40(FP)
	VZEROUPPER
	RET
