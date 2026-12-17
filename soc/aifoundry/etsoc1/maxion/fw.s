// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

#include "go_asm.h"
#include "textflag.h"

#define MBOX	0x30000000
#define MTIME	0x0200bff8

// func set_mtvec(addr uint64)
TEXT ·set_mtvec(SB),NOSPLIT,$0-8
	MOV	addr+0(FP), T0
	CSRRW	T0, MTVEC, ZERO
	RET

// func fwVector() uint64
TEXT ·fwVector(SB),NOSPLIT,$0-8
	MOV	$·fwTrap(SB), T0
	MOV	T0, ret+0(FP)
	RET

// 32-bit mailbox store of a 64-bit register (low, high)
#define ST64(r, off) \
	MOVW	r, off(T1); \
	SRL	$32, r, T2; \
	MOVW	T2, (off+4)(T1)

TEXT ·fwTrap(SB),NOSPLIT|NOFRAME,$0
	CSRRW	T0, SSCRATCH, T0	// T0 = frame, sscratch = x5
	MOV	X1, 8(T0)
	MOV	X2, 16(T0)
	MOV	X3, 24(T0)
	MOV	TP, 32(T0)
	MOV	X6, 48(T0)
	MOV	X7, 56(T0)
	MOV	X8, 64(T0)
	MOV	X9, 72(T0)
	MOV	X10, 80(T0)
	MOV	X11, 88(T0)
	MOV	X12, 96(T0)
	MOV	X13, 104(T0)
	MOV	X14, 112(T0)
	MOV	X15, 120(T0)
	MOV	X16, 128(T0)
	MOV	X17, 136(T0)
	MOV	X18, 144(T0)
	MOV	X19, 152(T0)
	MOV	X20, 160(T0)
	MOV	X21, 168(T0)
	MOV	X22, 176(T0)
	MOV	X23, 184(T0)
	MOV	X24, 192(T0)
	MOV	X25, 200(T0)
	MOV	X26, 208(T0)
	MOV	g, 216(T0)
	MOV	X28, 224(T0)
	MOV	X29, 232(T0)
	MOV	X30, 240(T0)
	MOV	X31, 248(T0)
	CSRRS	ZERO, SSCRATCH, T1
	MOV	T1, 40(T0)
	CSRRW	T0, SSCRATCH, ZERO	// sscratch = frame again

	CSRRS	ZERO, MCAUSE, T1
	MOV	$4, T2
	BEQ	T1, T2, misaligned
	MOV	$6, T2
	BEQ	T1, T2, misaligned
	// illegal instruction?
	MOV	$2, T2
	BNE	T1, T2, other

	// fetch the instruction as two halfwords (mepc may be 2-aligned)
	CSRRS	ZERO, MEPC, T1
	MOVHU	0(T1), T2
	MOVHU	2(T1), T3
	SLL	$16, T3, T3
	OR	T3, T2, T2

	// csrrs rd, time, x0 (rdtime rd)
	MOV	$0xfffff07f, T3
	AND	T2, T3, T4
	MOV	$0xc0102073, T3
	BNE	T4, T3, other

	MOV	$MTIME, T3
	MOV	(T3), T3
	SRL	$7, T2, T4
	AND	$31, T4, T4
	BEQ	T4, ZERO, emulated
	SLL	$3, T4, T4
	ADD	T0, T4, T4
	MOV	T3, (T4)
emulated:
	MOV	0(T0), T3
	ADD	$1, T3, T3
	MOV	T3, 0(T0)
	ADD	$4, T1, T1
	CSRRW	T1, MEPC, ZERO
resume:
	MOV	8(T0), X1
	MOV	16(T0), X2
	MOV	24(T0), X3
	MOV	32(T0), TP
	MOV	48(T0), X6
	MOV	56(T0), X7
	MOV	64(T0), X8
	MOV	72(T0), X9
	MOV	80(T0), X10
	MOV	88(T0), X11
	MOV	96(T0), X12
	MOV	104(T0), X13
	MOV	112(T0), X14
	MOV	120(T0), X15
	MOV	128(T0), X16
	MOV	136(T0), X17
	MOV	144(T0), X18
	MOV	152(T0), X19
	MOV	160(T0), X20
	MOV	168(T0), X21
	MOV	176(T0), X22
	MOV	184(T0), X23
	MOV	192(T0), X24
	MOV	200(T0), X25
	MOV	208(T0), X26
	MOV	216(T0), g
	MOV	224(T0), X28
	MOV	232(T0), X29
	MOV	240(T0), X30
	MOV	248(T0), X31
	MOV	40(T0), T0
	WORD	$0x30200073	// mret

misaligned:
	// integer loads/stores (RV64I and RVC), address from mtval; a fault
	// while emulating (guard set) is recorded and parks the hart
	MOV	256(T0), T2
	BNE	T2, ZERO, record
	MOV	$1, T2
	MOV	T2, 256(T0)

	CSRRS	ZERO, MEPC, T1
	MOVHU	0(T1), T2
	MOV	$0, A3			// A3: 1 = store
	MOV	$0, A2			// A2: 1 = sign extend
	AND	$3, T2, T3
	MOV	$3, T4
	BNE	T3, T4, rvc

	MOVHU	2(T1), T3
	SLL	$16, T3, T3
	OR	T3, T2, T2
	MOV	$4, A0			// A0: instruction length
	SRL	$12, T2, T3
	AND	$7, T3, T3		// funct3
	AND	$3, T3, T4
	MOV	$1, A1
	SLL	T4, A1, A1		// A1: width
	AND	$0x7f, T2, T4		// opcode
	MOV	$0x03, T5
	BEQ	T4, T5, load32
	MOV	$0x23, T5
	BNE	T4, T5, unhandled
	// store: funct3 0..3, rs2
	MOV	$4, T5
	BGEU	T3, T5, unhandled
	MOV	$1, A3
	SRL	$20, T2, A4
	AND	$31, A4, A4
	JMP	access
load32:
	MOV	$7, T5
	BEQ	T3, T5, unhandled
	MOV	$4, T5
	BGEU	T3, T5, l32u
	MOV	$1, A2
l32u:
	SRL	$7, T2, A4
	AND	$31, A4, A4
	JMP	access

rvc:
	MOV	$2, A0
	SRL	$13, T2, T3
	AND	$7, T3, T3		// funct3
	MOV	$4, A1
	AND	$1, T3, T4		// funct3 odd: 64-bit
	BEQ	T4, ZERO, rvcw
	MOV	$8, A1
rvcw:
	AND	$3, T3, T4
	MOV	$2, T5
	BLTU	T4, T5, unhandled	// only funct3 2, 3, 6, 7
	SRL	$2, T3, T4
	BEQ	T4, ZERO, rvcl
	MOV	$1, A3			// funct3 6, 7: store
	JMP	rvcq
rvcl:
	MOV	$4, T5
	BNE	A1, T5, rvcq
	MOV	$1, A2			// c.lw/c.lwsp sign extend
rvcq:
	AND	$3, T2, T4		// quadrant
	BNE	T4, ZERO, rvcq2
	// quadrant 0: rd'/rs2' in bits 4:2
	SRL	$2, T2, A4
	AND	$7, A4, A4
	ADD	$8, A4, A4
	JMP	access
rvcq2:
	MOV	$2, T5
	BNE	T4, T5, unhandled
	BEQ	A3, ZERO, rvcsp
	SRL	$2, T2, A4		// c.swsp/c.sdsp rs2
	AND	$31, A4, A4
	JMP	access
rvcsp:
	SRL	$7, T2, A4		// c.lwsp/c.ldsp rd
	AND	$31, A4, A4
	BEQ	A4, ZERO, unhandled	// reserved

access:
	CSRRS	ZERO, MTVAL, A5
	BNE	A3, ZERO, store
	// load bytes, most significant first
	MOV	$0, T3
	ADD	A1, A5, T4
lbyte:
	ADD	$-1, T4, T4
	MOVBU	(T4), T5
	SLL	$8, T3, T3
	OR	T5, T3, T3
	BNE	T4, A5, lbyte
	BEQ	A2, ZERO, lput
	MOV	$8, T4
	SUB	A1, T4, T4
	SLL	$3, T4, T4		// 64 - 8 * width
	SLL	T4, T3, T3
	SRA	T4, T3, T3
lput:
	BEQ	A4, ZERO, done
	SLL	$3, A4, T4
	ADD	T0, T4, T4
	MOV	T3, (T4)
	JMP	done
store:
	MOV	$0, T3
	BEQ	A4, ZERO, sbytes
	SLL	$3, A4, T4
	ADD	T0, T4, T4
	MOV	(T4), T3
sbytes:
	ADD	A1, A5, T4
sbyte:
	MOVB	T3, (A5)
	SRL	$8, T3, T3
	ADD	$1, A5, A5
	BNE	A5, T4, sbyte
done:
	MOV	264(T0), T3
	ADD	$1, T3, T3
	MOV	T3, 264(T0)
	MOV	ZERO, 256(T0)
	CSRRS	ZERO, MEPC, T1
	ADD	A0, T1, T1
	CSRRW	T1, MEPC, ZERO
	JMP	resume
unhandled:
	MOV	ZERO, 256(T0)

other:
	// load/store access fault on a probe instruction (probe.s): return
	// the cause in the trapped T1 and skip the access
	CSRRS	ZERO, MCAUSE, T1
	MOV	$5, T2
	BEQ	T1, T2, probe
	MOV	$7, T2
	BNE	T1, T2, chained
probe:
	CSRRS	ZERO, MEPC, T2
	MOV	$·probeLD(SB), T3
	BEQ	T2, T3, probed
	MOV	$·probeSD(SB), T3
	BNE	T2, T3, chained
probed:
	MOV	T1, 48(T0)		// trapped T1 (x6) = mcause
	MOV	ZERO, 56(T0)		// trapped T2 (x7) = 0
	ADD	$4, T2, T2
	CSRRW	T2, MEPC, ZERO
	MOV	272(T0), T3
	ADD	$1, T3, T3
	MOV	T3, 272(T0)
	JMP	resume
chained:
	MOV	·fwChain(SB), T1
	BEQ	T1, ZERO, record

	// record exceptions (not interrupts) for the SP, keep the marker
	CSRRS	ZERO, MCAUSE, T3
	BLT	T3, ZERO, chain
	MOV	$MBOX, T1
	ST64(T3, 0xf8)
	CSRRS	ZERO, MEPC, T3
	ST64(T3, 0x100)
	CSRRS	ZERO, MTVAL, T3
	ST64(T3, 0x108)
	MOV	8(T0), T3		// ra (low 32 bits)
	MOVW	T3, 0xf4(T1)
chain:
	// hand over to tamago/riscv64 with the trapped register state
	MOV	8(T0), X1
	MOV	16(T0), X2
	MOV	24(T0), X3
	MOV	32(T0), TP
	MOV	48(T0), X6
	MOV	56(T0), X7
	MOV	64(T0), X8
	MOV	72(T0), X9
	MOV	80(T0), X10
	MOV	88(T0), X11
	MOV	96(T0), X12
	MOV	104(T0), X13
	MOV	112(T0), X14
	MOV	120(T0), X15
	MOV	128(T0), X16
	MOV	136(T0), X17
	MOV	144(T0), X18
	MOV	152(T0), X19
	MOV	160(T0), X20
	MOV	168(T0), X21
	MOV	176(T0), X22
	MOV	184(T0), X23
	MOV	192(T0), X24
	MOV	200(T0), X25
	MOV	208(T0), X26
	MOV	216(T0), g
	MOV	224(T0), X28
	MOV	232(T0), X29
	MOV	240(T0), X30
	MOV	248(T0), X31
	MOV	40(T0), T0
	JMP	github·com∕usbarmory∕tamago∕riscv64·trapHandler(SB)

record:
	// before the Go trap handler exists: leave the trap to the SP and park
	MOV	$MBOX, T1
	CSRRS	ZERO, MCAUSE, T3
	ST64(T3, 0xf8)
	CSRRS	ZERO, MEPC, T3
	ST64(T3, 0x100)
	CSRRS	ZERO, MTVAL, T3
	ST64(T3, 0x108)
	MOV	8(T0), T3		// ra (low 32 bits)
	MOVW	T3, 0xf4(T1)
	MOV	$0x7a6d00ee, T3
	MOVW	T3, 0xf0(T1)
park:
	CSRRW	ZERO, MIE, ZERO
	WORD	$0x10500073	// wfi
	JMP	park

// func RestoreTrap()
//
// The scratch registers are written before mtvec, so that the trap layer is
// never entered with stale ones.
TEXT ·RestoreTrap(SB),NOSPLIT|NOFRAME,$0
	MOV	RA, T2
	// mscratch = hart interrupt stack (clobbers T0, T1 only)
	CALL	github·com∕usbarmory∕tamago∕riscv64·setIRQStack(SB)
	MOV	T2, RA
	// sscratch = &fwFrame[mhartid]
	CSRRS	ZERO, MHARTID, T0
	MOV	$(const_fwFrameSlots*8), T1
	MUL	T0, T1, T1
	MOV	$·fwFrame(SB), T0
	ADD	T1, T0, T0
	CSRRW	T0, SSCRATCH, ZERO
	MOV	$·fwTrap(SB), T0
	CSRRW	T0, MTVEC, ZERO
	RET

// func ReadTime() uint64
TEXT ·ReadTime(SB),NOSPLIT,$0-8
	WORD	$0xc0102573	// rdtime a0
	MOV	A0, ret+0(FP)
	RET

// func read_mtvec() uint64
TEXT ·read_mtvec(SB),NOSPLIT,$0-8
	CSRRS	ZERO, MTVEC, T0
	MOV	T0, ret+0(FP)
	RET

// func read_sscratch() uint64
TEXT ·read_sscratch(SB),NOSPLIT,$0-8
	CSRRS	ZERO, SSCRATCH, T0
	MOV	T0, ret+0(FP)
	RET
