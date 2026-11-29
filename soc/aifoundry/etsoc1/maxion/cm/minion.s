// AI Foundry ET-SoC-1 compute minion executive (minion side)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// This code runs on ET-Minion harts (rv64imfc, M-mode), not on the Maxion.
// It must only use RV64IMFC and ET global atomics: no A, no D extension.
// Go has no callee-saved registers, so every state is re-derived from
// mhartid and the scratchpad after each call.
//
// Scratchpad region (see cm.go), shire S, hart L (shire-local):
//   R = 0x8000_0000 + S<<23 + 0x20_0000
//   R+0x0000 control: magic, gen, mtvec, mode
//   R+0x1000 slot L (128 B): state, seq, ack, pc, arg, result, mcause,
//            mepc, mtval, hartid, runs, traps
//   R+0x4000 fake g L (64 B, zero)
//   R+0x10000 stack L (4 KiB)

#include "textflag.h"

// amoorg.d x14, x0, (x12): coherent 64-bit read at the scratchpad home bank
#define LOADG WORD $0x4206373B
// amoswapg.d x0, x13, (x12): coherent 64-bit write
#define STOREG WORD $0x0AD6303B
// amoaddg.d x0, x13, (x12)
#define ADDG WORD $0x02D6303B
#define WFI WORD $0x10500073

#define NOP4 WORD $0x00000013; WORD $0x00000013; WORD $0x00000013; WORD $0x00000013
#define SLED16 NOP4; NOP4; NOP4; NOP4

// X19 = region, X20 = slot, X8 = mhartid, X9 = shire, X18 = local hart
#define SELF \
	CSRRS	ZERO, MHARTID, X8 \
	SRL	$6, X8, X9 \
	AND	$63, X8, X18 \
	SLL	$23, X9, X19 \
	MOV	$0x80200000, X5 \
	ADD	X5, X19, X19 \
	SLL	$7, X18, X20 \
	ADD	X19, X20, X20 \
	ADD	$0x1000, X20, X20


// minionEntry is the reset vector: minion_boot points at the first 4 KiB
// aligned address inside the sled.
TEXT ·minionEntry(SB),NOSPLIT|NOFRAME,$0
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	// FS = dirty, no translation
	MOV	$0x6000, X5
	CSRRS	X5, MSTATUS, ZERO
	CSRRW	ZERO, SATP, ZERO
	SELF
	// mtvec from control +16
	ADD	$16, X19, X12
	LOADG
	CSRRW	X14, MTVEC, ZERO
	// machine software interrupt enable (wakes wfi, never traps: MIE=0)
	MOV	$8, X5
	CSRRS	X5, MIE, ZERO
	// hartid, then state = 1 (ready)
	ADD	$72, X20, X12
	MOV	X8, X13
	STOREG
	MOV	X20, X12
	MOV	$1, X13
	STOREG
	JMP	·minionLoop(SB)

TEXT ·minionLoop(SB),NOSPLIT|NOFRAME,$0
top:
	SELF
	// seq != ack: run
	ADD	$8, X20, X12
	LOADG
	MOV	X14, X21
	ADD	$16, X20, X12
	LOADG
	BNE	X14, X21, run
	// mode (control +24): 0 poll, 1 wfi
	ADD	$24, X19, X12
	LOADG
	BEQ	X14, ZERO, delay
	WFI
	// clear own IPI: IPI_TRIGGER_CLEAR of this shire
	MOV	$0x1C0340098, X12
	SLL	$22, X9, X5
	ADD	X5, X12, X12
	MOV	$1, X13
	SLL	X18, X13, X13
	MOV	X13, (X12)
	JMP	top
delay:
	MOV	$200, X5
spin:
	ADD	$-1, X5, X5
	BNE	X5, ZERO, spin
	JMP	top
run:
	// state = 2 (running)
	MOV	X20, X12
	MOV	$2, X13
	STOREG
	ADD	$24, X20, X12
	LOADG
	MOV	X14, X22
	ADD	$32, X20, X12
	LOADG
	MOV	X14, X10
	// sp = stack top, g = zeroed fake g (stackguard0 = 0)
	ADD	$1, X18, X5
	SLL	$12, X5, X5
	ADD	X19, X5, X5
	MOV	$0x10000, X6
	ADD	X6, X5, X5
	ADD	$-16, X5, X2
	SLL	$6, X18, X5
	ADD	X19, X5, X5
	ADD	$0x4000, X5, g
	JALR	X1, (X22)
	// publish result (a0), runs++, ack = seq, state = 1
	MOV	X10, X23
	SELF
	ADD	$40, X20, X12
	MOV	X23, X13
	STOREG
	ADD	$80, X20, X12
	MOV	$1, X13
	ADDG
	ADD	$8, X20, X12
	LOADG
	ADD	$16, X20, X12
	MOV	X14, X13
	STOREG
	MOV	X20, X12
	MOV	$1, X13
	STOREG
	JMP	top

// minionTrap is the M-mode trap vector (mtvec, 4 KiB aligned in the sled):
// record mcause, mepc, mtval, mark the slot faulted (state 4), complete the
// command (ack = seq) and return to the loop.
TEXT ·minionTrap(SB),NOSPLIT|NOFRAME,$0
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SLED16
	SELF
	CSRRS	ZERO, MCAUSE, X13
	ADD	$48, X20, X12
	STOREG
	CSRRS	ZERO, MEPC, X13
	ADD	$56, X20, X12
	STOREG
	CSRRS	ZERO, MTVAL, X13
	ADD	$64, X20, X12
	STOREG
	ADD	$88, X20, X12
	MOV	$1, X13
	ADDG
	MOV	X20, X12
	MOV	$4, X13
	STOREG
	ADD	$8, X20, X12
	LOADG
	ADD	$16, X20, X12
	MOV	X14, X13
	STOREG
	JMP	·minionLoop(SB)

// func entryAddr() uint64
TEXT ·entryAddr(SB),NOSPLIT,$0-8
	MOV	$·minionEntry(SB), X5
	MOV	X5, ret+0(FP)
	RET

// func trapAddr() uint64
TEXT ·trapAddr(SB),NOSPLIT,$0-8
	MOV	$·minionTrap(SB), X5
	MOV	X5, ret+0(FP)
	RET

// func HartID() uint64
TEXT ·HartID(SB),NOSPLIT,$0-8
	CSRRS	ZERO, MHARTID, X5
	MOV	X5, ret+0(FP)
	RET
