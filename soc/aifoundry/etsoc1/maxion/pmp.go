// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package maxion

import (
	"fmt"

	"github.com/usbarmory/tamago/riscv64"
)

// NullGuardSize is the size of the bottom address range barred by
// [GuardNull], it covers nil pointer dereferences with any realistic offset
// and stays below the SP boot stub (0x10000).
const NullGuardSize = 0x10000

// PMPEntry represents a PMP entry configuration.
type PMPEntry struct {
	Addr    uint64
	R, W, X bool
	A       int
	L       bool
}

func (e PMPEntry) String() string {
	f := func(b bool, c byte) byte {
		if b {
			return c
		}
		return '-'
	}

	return fmt.Sprintf("%#012x %c%c%c%c %s", e.Addr, f(e.L, 'L'), f(e.R, 'r'), f(e.W, 'w'), f(e.X, 'x'),
		[]string{"OFF", "TOR", "NA4", "NAPOT"}[e.A&3])
}

// PMP returns the configuration of PMP entries 0 to 7.
func PMP() (entries [8]PMPEntry) {
	for i := range entries {
		e := &entries[i]
		e.Addr, e.R, e.W, e.X, e.A, e.L, _ = RV64.ReadPMP(i)
	}

	return
}

// PMPGranularity probes the PMP granularity (in bytes) and the number of
// implemented address bits on a disabled, unlocked, entry (7), which is
// restored before returning.
func PMPGranularity() (grain uint64, addr uint64, err error) {
	e := PMP()[7]

	if e.L || e.A != riscv64.PMP_A_OFF {
		return 0, 0, fmt.Errorf("PMP entry 7 in use (%s)", e)
	}

	// Write all ones with A=OFF: the read back value has the
	// implemented bits set, with G-1 low bits cleared when G >= 1.
	if err = RV64.WritePMP(7, ^uint64(0), false, false, false, riscv64.PMP_A_OFF, false); err != nil {
		return
	}

	addr = PMP()[7].Addr
	RV64.WritePMP(7, e.Addr, e.R, e.W, e.X, e.A, e.L)

	// ReadPMP returns pmpaddr << 2
	low := addr >> 2
	g := 0

	for low&1 == 0 && g < 54 {
		low >>= 1
		g++
	}

	return 1 << (g + 2), addr, nil
}

// GuardNull bars any access from any privilege mode (locked PMP entry 0)
// to [0, NullGuardSize), so that nil pointer dereferences fault instead of
// reaching the address map hole at 0, which hangs the Maxion
// (ET-SoC-1 erratum 3.4).
//
// The entry is locked, it can only be cleared by a hart reset.
func GuardNull() error {
	if e := PMP()[0]; e.L {
		return fmt.Errorf("PMP entry 0 already locked (%s)", e)
	}

	// NAPOT: pmpaddr = base>>2 | (size/8 - 1), WritePMP takes the
	// address shifted left by 2
	return RV64.WritePMP(0, (NullGuardSize/8-1)<<2, false, false, false, riscv64.PMP_A_NAPOT, true)
}
