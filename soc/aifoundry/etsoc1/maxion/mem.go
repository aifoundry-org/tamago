// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build !linkramstart

package maxion

import (
	_ "unsafe"
)

// 9front/Linux guest window [0x86_0000_0000, 0x86_4000_0000), NOT reserved
// from the host allocator: exclusive card ownership is required.
//
//go:linkname ramStart runtime/goos.RamStart
var ramStart uint64 = 0x86_0000_0000
