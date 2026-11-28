// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

#include "textflag.h"

// smpStart is posted by Task to a parked hart (see park in init.s), with
// A0 = stack pointer, A1 = g (m.g0), A2 = runtime·mstart; it never returns.
TEXT ·smpStart(SB),NOSPLIT|NOFRAME,$0
	// global interrupts off, FPU on (Init does the same on hart 0)
	MOV	$0x7fff, T0
	CSRRC	T0, MSTATUS, ZERO
	MOV	$(1<<13), T0
	CSRRS	T0, MSTATUS, ZERO
	CSRRW	ZERO, FCSR, ZERO

	// no interrupt sources: Idle enables the timer around wfi, the
	// scheduler wakes harts through it (see Wake)
	CSRRW	ZERO, MIE, ZERO

	// this hart interrupt stack (mscratch), clobbers T0, T1
	CALL	github·com∕usbarmory∕tamago∕riscv64·setIRQStack(SB)

	MOV	A0, SP
	MOV	A1, g
	MOV	ZERO, RA
	JALR	ZERO, 0(A2)

// no-op task used to probe parked harts
TEXT ·smpNop(SB),NOSPLIT|NOFRAME,$0
	MOV	$1, A0
	RET

// func smpStartPC() uintptr
TEXT ·smpStartPC(SB),NOSPLIT,$0-8
	MOV	$·smpStart(SB), T0
	MOV	T0, ret+0(FP)
	RET

// func smpNopPC() uintptr
TEXT ·smpNopPC(SB),NOSPLIT,$0-8
	MOV	$·smpNop(SB), T0
	MOV	T0, ret+0(FP)
	RET
