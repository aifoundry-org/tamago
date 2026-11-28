// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package maxion provides support for the ET-Maxion (rv64gc) cores of the AI
// Foundry ET-SoC-1, running in M-mode directly from the SP boot stub
// (a0 = hartid, a1 = DTB), without OpenSBI.
package maxion

import (
	"github.com/usbarmory/tamago/internal/reg"
	"github.com/usbarmory/tamago/riscv64"
	"github.com/usbarmory/tamago/soc/sifive/clint"
)

const (
	// Maxion CLINT (msip[4] @ +0, mtimecmp @ +0x4000, mtime @ +0xbff8)
	CLINT_BASE = 0x0200_0000
	// nominal CLINT timebase (uncore / 100), see maxion-common.dtsi
	RTCCLK = 9_330_000

	// Maxion -> SP mailbox SRAM (32-bit accesses only), the boot stub
	// leaves 0xf0..0xff to the next stage for progress markers.
	MBOX_BASE      = 0x3000_0000
	MBOX_NEXT_MARK = MBOX_BASE + 0xf0

	// End of the bottom 128 MiB of card DRAM (low, cached alias) owned by
	// firmware (see mem.go), the Maxion RAM starts here.
	FirmwareEnd = 0x80_0800_0000
)

var (
	// RISC-V core
	RV64 = &riscv64.CPU{
		Counter:         Counter,
		TimerMultiplier: 1,
		// required before Init()
		TimerOffset: 1,
	}

	// Core-Local Interruptor
	CLINT = &clint.CLINT{
		Base:   CLINT_BASE,
		RTCCLK: RTCCLK,
	}
)

// Mark writes a progress marker readable by the SP (et-maxion status).
func Mark(v uint32) {
	reg.Write(MBOX_NEXT_MARK, v)
}

// Model returns the processor model name.
func Model() string {
	return "ET-SoC-1 Maxion Core"
}
