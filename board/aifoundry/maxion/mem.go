// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build !linkramsize

package maxion

import (
	_ "unsafe"
)

//go:linkname ramSize runtime/goos.RamSize
var ramSize uint64 = 0x4000_0000 // 1GB
