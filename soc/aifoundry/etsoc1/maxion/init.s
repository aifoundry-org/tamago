// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build linkcpuinit

#include "textflag.h"

// cpuinit is entered from the SP boot stub in M-mode on every hart in the
// START hartmask, with a0 = mhartid, a1 = DTB, a2 = stub parameter block.
//
// Secondary harts park before touching memory (hart 0 is concurrently
// clearing BSS); hart 0 clears BSS (raw images carry no zeroed .bss) and
// starts the runtime.
TEXT cpuinit(SB),NOSPLIT|NOFRAME,$0
	CSRRS	ZERO, MHARTID, T0
	BNE	T0, ZERO, park

	// firmware trap layer first (the stub vector must not see Go traps)
	MOV	$·fwTrap(SB), T1
	CSRRW	T1, MTVEC, ZERO
	MOV	$·fwFrame(SB), T1	// hart 0 frame (in BSS: zeroing it is harmless)
	CSRRW	T1, SSCRATCH, ZERO

	// progress marker: entered (32-bit store, mailbox SRAM)
	MOV	$0x300000f0, T1
	MOV	$0x7a6d0001, T2
	MOVW	T2, (T1)

	MOV	$runtime·bss(SB), T0
	MOV	$runtime·enoptrbss(SB), T1
clear:
	BGEU	T0, T1, done
	MOV	ZERO, (T0)
	ADD	$8, T0
	JMP	clear
done:
	JMP	github·com∕usbarmory∕tamago∕riscv64·Init(SB)
park:
	// secondary harts: firmware trap layer with their own frame, then
	// wait for msip, clear it and count the wake (parkCount[hart], read
	// coherently by hart 0); no memory is written before a wake, while
	// hart 0 may still be clearing BSS; mie.MSIE (with mstatus.MIE
	// clear) lets wfi wake on msip without taking the interrupt
	MOV	$0x8, T1
	CSRRW	T1, MIE, ZERO
	// this hart interrupt stack (mscratch), in case a trap ever chains to
	// tamago/riscv64 (clobbers T0, T1, writes no memory)
	CALL	github·com∕usbarmory∕tamago∕riscv64·setIRQStack(SB)
	CSRRS	ZERO, MHARTID, T0
	MOV	$·fwTrap(SB), T1
	CSRRW	T1, MTVEC, ZERO
	MOV	$280, T1		// fwFrameSlots * 8
	MUL	T0, T1, T1
	MOV	$·fwFrame(SB), T2
	ADD	T1, T2, T2
	CSRRW	T2, SSCRATCH, ZERO
	SLL	$2, T0, T1
	MOV	$0x02000000, T2		// CLINT msip[hart]
	ADD	T1, T2, T2
	SLL	$3, T0, T1
	MOV	$·parkCount(SB), T3
	ADD	T1, T3, T3
	SLL	$6, T0, T5
	MOV	$·parkTask(SB), T6
	ADD	T5, T6, T6		// T6 = &parkTask[hart]
wait:
	WORD	$0x10500073	// wfi
	MOVW	(T2), T4
	BEQ	T4, ZERO, wait
	MOVW	ZERO, (T2)
	MOV	(T3), T4
	ADD	$1, T4, T4
	MOV	T4, (T3)
	// run a posted task (see smp.go): A0-A2 in, A0 out, it may
	// clobber A0-A7 only (or never return, see smpStart)
	FENCE
	MOV	0(T6), T5
	BEQ	T5, ZERO, wait
	MOV	8(T6), A0
	MOV	16(T6), A1
	MOV	40(T6), A2
	JALR	RA, 0(T5)
	MOV	A0, 24(T6)
	MOV	ZERO, 0(T6)
	FENCE
	MOV	32(T6), T5
	ADD	$1, T5, T5
	MOV	T5, 32(T6)		// done sequence
	FENCE
	JMP	wait
