// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package maxion

import (
	"errors"
	"fmt"
	"sync/atomic"
)

// Maxion bus error units (BEU), one per core.
const (
	BEU_BASE = 0x0020_0000
	BEU_SIZE = 0x1000

	BEU_CURRENT_VALUE   = 0x00
	BEU_CAUSE           = 0x08
	BEU_ACCRUED         = 0x10
	BEU_OVERFLOW        = 0x18
	BEU_ENABLE          = 0x20
	BEU_PLIC_INTERRUPT  = 0x28
	BEU_LOCAL_INTERRUPT = 0x30
	BEU_MCE_COUNTER1    = 0x48
	BEU_MCE_COUNTER2    = 0x50

	// ERR_DEV_BASE is the Maxion error device, a target that answers
	// every access with an error response.
	ERR_DEV_BASE = 0x0000_3000
)

// Errors returned by [Careful].
var (
	ErrAccessFault = errors.New("access fault")
	ErrBusError    = errors.New("bus error")
)

// BEUSnapshot represents the error recording registers of a bus error unit.
type BEUSnapshot struct {
	Value   uint64
	Cause   uint64
	Accrued uint64
	// MCE counts every error, unlike the sticky accrued bits which hide
	// repeated errors of the same kind
	MCE uint64
}

// Access represents the outcome of a [Careful] access.
type Access struct {
	Addr   uint64
	Write  bool
	Value  uint64 // value read (or written)
	Hart   int    // hart that performed the access
	Cause  uint64 // trap cause, 0 if the access did not trap
	Before BEUSnapshot
	After  BEUSnapshot
}

// Err returns an error describing a failed access, or nil.
func (a *Access) Err() error {
	switch {
	case a.Cause != 0:
		return fmt.Errorf("%#x: %w (mcause %d)", a.Addr, ErrAccessFault, a.Cause)
	case a.Before != a.After:
		return fmt.Errorf("%#x: %w (beu%d value %#x cause %d accrued %#x mce %d)",
			a.Addr, ErrBusError, a.Hart, a.After.Value, a.After.Cause, a.After.Accrued, a.After.MCE-a.Before.MCE)
	}

	return nil
}

var carefulCount atomic.Uint64

// BEUBase is the base address of the bus error units used by [Careful], 0
// disables bus error detection (for emulated targets without them).
var BEUBase uint64 = BEU_BASE

// defined in probe.s
func careful(addr uint64, val uint64, write uint64, out *[11]uint64, beu uint64)
func probeLD()
func probeSD()

// Careful performs a single uncached 64-bit load or store with error
// containment: the access runs with interrupts masked, an access fault on it
// is caught by the trap layer instead of being fatal, and the bus error unit
// of the executing hart is compared before and after the access to detect
// error responses (which on the ET-Maxion complete with garbage data rather
// than trapping).
//
// Careful does not make arbitrary addresses safe: on the ET-SoC-1 an access
// to an address hole may hang the bus, therefore callers must restrict
// addresses to known registers and memories (see package etsoc1/esr).
func Careful(addr uint64, write bool, val uint64) (a Access) {
	var out [11]uint64
	var w uint64

	if write {
		w = 1
	}

	carefulCount.Add(1)
	careful(addr, val, w, &out, BEUBase)

	a.Addr = addr
	a.Write = write
	a.Value = out[0]
	a.Cause = out[1]
	a.Hart = int(out[2])
	a.Before = BEUSnapshot{out[3], out[4], out[5], out[6]}
	a.After = BEUSnapshot{out[7], out[8], out[9], out[10]}

	if write {
		a.Value = val
	}

	return
}

// CarefulRead performs a [Careful] load.
func CarefulRead(addr uint64) (uint64, error) {
	a := Careful(addr, false, 0)
	return a.Value, a.Err()
}

// CarefulWrite performs a [Careful] store.
func CarefulWrite(addr uint64, val uint64) error {
	a := Careful(addr, true, val)
	return a.Err()
}

// CarefulStats returns the number of careful accesses performed and the
// number of access faults contained by the trap layer.
func CarefulStats() (accesses uint64, faults uint64) {
	for h := range fwFrame {
		faults += atomic.LoadUint64(&fwFrame[h][34])
	}

	return carefulCount.Load(), faults
}

// BEU represents the registers of a bus error unit.
type BEU struct {
	Unit           int
	Value          uint64
	Cause          uint64
	Accrued        uint64
	Overflow       uint64
	Enable         uint64
	PLICInterrupt  uint64
	LocalInterrupt uint64
	MCECounter1    uint64
	MCECounter2    uint64
}

// ReadBEU reads the registers of a bus error unit (0-3), these registers have
// no read side effects.
func ReadBEU(unit int) (b BEU, err error) {
	if unit < 0 || unit >= fwHarts || BEUBase == 0 {
		return b, errors.New("invalid unit")
	}

	base := BEUBase + uint64(unit*BEU_SIZE)
	regs := []struct {
		off uint64
		v   *uint64
	}{
		{BEU_CURRENT_VALUE, &b.Value},
		{BEU_CAUSE, &b.Cause},
		{BEU_ACCRUED, &b.Accrued},
		{BEU_OVERFLOW, &b.Overflow},
		{BEU_ENABLE, &b.Enable},
		{BEU_PLIC_INTERRUPT, &b.PLICInterrupt},
		{BEU_LOCAL_INTERRUPT, &b.LocalInterrupt},
		{BEU_MCE_COUNTER1, &b.MCECounter1},
		{BEU_MCE_COUNTER2, &b.MCECounter2},
	}

	b.Unit = unit

	for _, r := range regs {
		a := Careful(base+r.off, false, 0)

		if a.Cause != 0 {
			return b, a.Err()
		}

		*r.v = a.Value
	}

	return
}

func (b BEU) String() string {
	return fmt.Sprintf("beu%d value %#x cause %d accrued %#x overflow %#x enable %#x plic %#x local %#x mce %d/%d",
		b.Unit, b.Value, b.Cause, b.Accrued, b.Overflow, b.Enable, b.PLICInterrupt, b.LocalInterrupt, b.MCECounter1, b.MCECounter2)
}
