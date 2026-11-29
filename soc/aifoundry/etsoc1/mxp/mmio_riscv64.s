// AI Foundry ET-SoC-1 Maxion PC<->MX packet mailbox (MXP) endpoint core
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

#include "textflag.h"

// A bare FENCE assembles to fence iorw,iorw (0x0ff0000f).

// func read32(addr uint64) uint32
TEXT ·read32(SB),NOSPLIT,$0-12
	MOV	addr+0(FP), T0
	MOVWU	(T0), T1
	MOVW	T1, ret+8(FP)
	RET

// func write32(addr uint64, val uint32)
TEXT ·write32(SB),NOSPLIT,$0-12
	MOV	addr+0(FP), T0
	MOVWU	val+8(FP), T1
	MOVW	T1, (T0)
	RET

// func fence()
TEXT ·fence(SB),NOSPLIT,$0-0
	FENCE
	RET

// func drain(addr uint64) uint32
TEXT ·drain(SB),NOSPLIT,$0-12
	MOV	addr+0(FP), T0
	FENCE
	MOVWU	(T0), T1
	FENCE
	MOVW	T1, ret+8(FP)
	RET
