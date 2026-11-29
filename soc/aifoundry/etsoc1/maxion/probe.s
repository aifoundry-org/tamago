// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

#include "textflag.h"

// The two probe instructions are the first instruction of their own
// symbol, so that fwTrap can recognize an access fault on them by mepc
// alone. Address in T0, data in T2, fault cause returned in T1 (set by
// fwTrap, the caller zeroes it). The instructions are encoded by hand to
// guarantee their 4-byte length.

// ld t2, 0(t0)
TEXT ·probeLD(SB),NOSPLIT|NOFRAME,$0
	WORD	$0x0002b383
	RET

// sd t2, 0(t0)
TEXT ·probeSD(SB),NOSPLIT|NOFRAME,$0
	WORD	$0x0072b023
	RET

// func careful(addr uint64, val uint64, write uint64, out *[11]uint64, beu uint64)
//
// With interrupts masked on the calling hart: snapshot the hart bus error
// unit (current value, cause, accrued), perform one uncached 64-bit access,
// snapshot again.
//
// out: 0 value read, 1 trap cause (0 none), 2 mhartid, 3-6 BEU before
// (current value, cause, accrued, mce counter 1), 7-10 BEU after.
TEXT ·careful(SB),NOSPLIT,$8-40
	MOV	addr+0(FP), A0
	MOV	val+8(FP), A1
	MOV	write+16(FP), A2
	MOV	out+24(FP), A3

	MOV	$(1<<3), T0
	CSRRC	T0, MSTATUS, A4		// A4 = mstatus, MIE cleared

	CSRRS	ZERO, MHARTID, T0
	MOV	T0, 16(A3)
	MOV	beu+32(FP), A5
	BEQ	A5, ZERO, access
	SLL	$12, T0, T0
	ADD	T0, A5, A5

	FENCE
	MOV	0(A5), T0
	MOV	T0, 24(A3)
	MOV	8(A5), T0
	MOV	T0, 32(A3)
	MOV	16(A5), T0
	MOV	T0, 40(A3)
	MOV	72(A5), T0
	MOV	T0, 48(A3)
	FENCE
access:
	MOV	A0, T0
	MOV	A1, T2
	MOV	ZERO, T1
	BNE	A2, ZERO, write
	CALL	·probeLD(SB)
	JMP	done
write:
	CALL	·probeSD(SB)
done:
	FENCE
	MOV	T2, 0(A3)
	MOV	T1, 8(A3)

	BEQ	A5, ZERO, restore
	MOV	0(A5), T0
	MOV	T0, 56(A3)
	MOV	8(A5), T0
	MOV	T0, 64(A3)
	MOV	16(A5), T0
	MOV	T0, 72(A3)
	MOV	72(A5), T0
	MOV	T0, 80(A3)
	FENCE
restore:
	AND	$(1<<3), A4, A4
	CSRRS	A4, MSTATUS, ZERO
	RET
