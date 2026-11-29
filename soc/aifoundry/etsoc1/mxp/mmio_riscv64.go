// AI Foundry ET-SoC-1 Maxion PC<->MX packet mailbox (MXP) endpoint core
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package mxp

// MAXION_PAGE_BASE is the Maxion view of the packet mailbox page in the SP
// mailbox SRAM (uncached, 32-bit accesses only).
const MAXION_PAGE_BASE = 0x3000_1000

// MMIO is the Maxion Ops backend for a mailbox page mapped at Base (normally
// MAXION_PAGE_BASE), with the same accessors as the Plan 9 devmxp driver:
//
//   - Read32/Write32 are single plain lw/sw instructions on Base+off (never
//     LR/SC or AMOs, which fault on Maxion I/O regions, and never sub-word
//     accesses); offsets outside the page or misaligned read as ^0 and
//     discard writes, the core never issues them;
//   - Order is fence iorw,iorw;
//   - Drain is fence iorw,iorw, a readback of the immutable page MAGIC word,
//     fence iorw,iorw.
//
// All ordering required by the protocol is explicit through Order and Drain
// in the core, accesses themselves carry no fences.
type MMIO struct {
	// Base is the page physical (identity mapped) address.
	Base uint64

	// drain readback sink
	sink uint32
}

// defined in mmio_riscv64.s
func read32(addr uint64) uint32
func write32(addr uint64, val uint32)
func fence()
func drain(addr uint64) uint32

// Read32 implements Ops.
func (m *MMIO) Read32(off uint32) uint32 {
	if off >= PAGE_BYTES || off&3 != 0 {
		return ^uint32(0)
	}

	return read32(m.Base + uint64(off))
}

// Write32 implements Ops.
func (m *MMIO) Write32(off uint32, val uint32) {
	if off >= PAGE_BYTES || off&3 != 0 {
		return
	}

	write32(m.Base+uint64(off), val)
}

// Order implements Ops.
func (m *MMIO) Order() {
	fence()
}

// Drain implements Ops.
func (m *MMIO) Drain() {
	m.sink = drain(m.Base + M_MAGIC)
}
