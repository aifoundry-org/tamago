// RISC-V 64-bit processor support
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

#include "textflag.h"

// func fence_i()
TEXT ·fence_i(SB),NOSPLIT,$0
	WORD	$0x0000100f	// fence.i
	RET
