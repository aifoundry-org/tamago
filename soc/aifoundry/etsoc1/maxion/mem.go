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

// The Maxion RAM starts right above the bottom 128 MiB of the card DRAM low
// (cached) alias, [0x80_0000_0000, 0x80_0800_0000), which holds the Minion
// firmware, the PCIe DMA lists, the SP scratch (traces, statistics, U-mode
// stacks, the OpenSBI area) and must never be touched.
//
// Everything above it, up to the installed DRAM size (see the board package),
// is free for the Maxion when the card is owned exclusively. It is NOT
// reserved from the host SDK allocator: no SDK or Minion workload may run
// while TamaGo owns the card (the same contract as the 9front Maxion port,
// which mapped and filled the same [0x80_0800_0000, 0x88_0000_0000) range).
//
// The executable must be linked at the bottom of this region (the heap grows
// upwards from the end of its BSS, the initial stack sits at the top).
//
//go:linkname ramStart runtime/goos.RamStart
var ramStart uint64 = FirmwareEnd
