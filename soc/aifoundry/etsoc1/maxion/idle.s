// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

#include "textflag.h"

// func idle_until(mtimecmp uint64, deadline uint64)
// func idle_until(mtimecmp uint64, deadline uint64, flags uint64)
//
// flags points to this hart {idling, wakeReq} uint32 pair (see Wake): the
// timer is armed before idling is published, then wakeReq is checked, so
// that a concurrent Wake either is seen here or sees idling and pokes the
// (already armed) mtimecmp.
TEXT ·idle_until(SB),NOSPLIT,$0-24
	MOV	mtimecmp+0(FP), T0
	MOV	deadline+8(FP), T1
	MOV	flags+16(FP), T5

	// mask global interrupts, keep the previous state in T2
	MOV	$(1<<3), T3
	CSRRC	T3, MSTATUS, T2

	// arm the timer
	FENCE
	MOV	T1, (T0)
	FENCE

	// publish idling, then check for a pending wake request
	MOV	$1, T1
	MOVW	T1, 0(T5)
	FENCE
	MOVW	4(T5), T1
	BNE	T1, ZERO, woken

	// timer as the only wake up source, keep the previous mie in T4
	MOV	$(1<<7), T3		// mie.MTIE
	CSRRS	T3, MIE, T4

	WORD	$0x10500073		// wfi

	CSRRW	T4, MIE, ZERO
woken:
	// clear idling and the request (the caller re-checks its condition)
	MOVW	ZERO, 0(T5)
	MOVW	ZERO, 4(T5)
	FENCE

	// disarm
	MOV	$-1, T1
	MOV	T1, (T0)
	FENCE

	// restore mstatus.MIE
	AND	$(1<<3), T2, T2
	CSRRS	T2, MSTATUS, ZERO
	RET

// func wake_hart(mtimecmp uint64, flags uint64)
TEXT ·wake_hart(SB),NOSPLIT,$0-16
	MOV	mtimecmp+0(FP), T0
	MOV	flags+8(FP), T5

	// request, then poke the timer only if the hart is idling
	FENCE
	MOV	$1, T1
	MOVW	T1, 4(T5)
	FENCE
	MOVW	0(T5), T1
	BEQ	T1, ZERO, done
	MOV	ZERO, (T0)
	FENCE
done:
	RET

TEXT ·disarm(SB),NOSPLIT,$0-8
	MOV	mtimecmp+0(FP), T0
	MOV	$-1, T1
	MOV	T1, (T0)
	FENCE
	RET
