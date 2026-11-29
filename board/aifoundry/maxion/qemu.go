// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.
//go:build maxion_qemu

// QEMU rehearsal variant (-M virt, M-mode, -bios none): same SoC/CPU code
// path, but RAM at 0x80000000, ns16550a console at 0x10000000 and a 10 MHz
// CLINT. Build with tags maxion_qemu,linkramstart,linkcpuinit.

package maxion

import (
	"time"
	_ "unsafe"

	"github.com/usbarmory/tamago/internal/reg"
	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1/maxion"
)

//go:linkname ramStart runtime/goos.RamStart
var ramStart uint64 = 0x8000_0000

// 8 GiB (-m 8G): large enough to exercise a multi-GiB heap, small enough to
// be backed by the host in a full fill test.
//
//go:linkname ramSize runtime/goos.RamSize
var ramSize uint64 = 0x2_0000_0000

func init() {
	// QEMU virt has no ET-Maxion bus error units
	maxion.BEUBase = 0
}

type ns16550 struct{ base uint32 }

func (hw *ns16550) Tx(c byte) {
	for reg.Read8(hw.base+5)&0x20 == 0 {
	}
	reg.Write8(hw.base, c)
}

func (hw *ns16550) Write(buf []byte) (int, error) {
	for _, c := range buf {
		hw.Tx(c)
	}
	return len(buf), nil
}

func (hw *ns16550) Read(buf []byte) (n int, _ error) {
	for n < len(buf) && reg.Read8(hw.base+5)&0x01 != 0 {
		buf[n] = reg.Read8(hw.base)
		n++
	}
	if n == 0 {
		time.Sleep(time.Millisecond)
	}
	return
}

func initConsole() {
	maxion.CLINT.RTCCLK = 10_000_000
}

// Console is the serial console used by printk and applications.
var Console console = &ns16550{base: 0x1000_0000}

func consoleTx(c byte) {
	Console.Tx(c)
}
