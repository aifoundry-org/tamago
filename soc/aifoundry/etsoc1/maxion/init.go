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

	"github.com/usbarmory/tamago/riscv64"
)

//go:linkname ramStackOffset runtime/goos.RamStackOffset
var ramStackOffset uint64 = 0x100

// Init takes care of the lower level SoC initialization triggered early in
// runtime setup (e.g. runtime/goos.Hwinit1).
func Init() {
	RV64.Init()
	initTrap()
	initIdle()

	// a nil dereference must fault, not hang (verified on silicon:
	// load/store access fault with mtval = offset, warm reset unlocks)
	if err := GuardNull(); err != nil {
		print("maxion: nil guard: ", err.Error(), "\n")
	}

	riscv64.IPI = CLINT.IPI
	riscv64.ClearIPI = CLINT.ClearIPI

	Mark(0x7a6d0002) // "Go runtime up"
}
