// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package maxion

import (
	_ "unsafe"
)

// Counter returns the CLINT mtime counter scaled to nanoseconds.
func Counter() uint64 {
	return uint64(CLINT.Nanotime())
}

//go:linkname nanotime runtime/goos.Nanotime
func nanotime() int64 {
	return RV64.GetTime()
}
