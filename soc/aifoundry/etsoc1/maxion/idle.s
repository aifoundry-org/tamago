// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

#include "textflag.h"

// func idle_until(mtimecmp uint64, deadline uint64)
TEXT ·idle_until(SB),NOSPLIT,$0-16
	MOV	mtimecmp+0(FP), T0
	MOV	deadline+8(FP), T1

	// mask global interrupts, keep the previous state in T2
	MOV	$(1<<3), T3
	CSRRC	T3, MSTATUS, T2

	// arm the timer and enable it as a wake up source
	FENCE
	MOV	T1, (T0)
	FENCE
	MOV	$(1<<7), T3		// mie.MTIE
	CSRRS	T3, MIE, ZERO

	WORD	$0x10500073		// wfi

	// disarm
	CSRRC	T3, MIE, ZERO
	MOV	$-1, T1
	MOV	T1, (T0)
	FENCE

	// restore mstatus.MIE
	AND	$(1<<3), T2, T2
	CSRRS	T2, MSTATUS, ZERO
	RET

// func disarm(mtimecmp uint64)
TEXT ·disarm(SB),NOSPLIT,$0-8
	MOV	mtimecmp+0(FP), T0
	MOV	$-1, T1
	MOV	T1, (T0)
	FENCE
	RET
