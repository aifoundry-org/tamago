// AI Foundry ET-SoC-1 compute minion executive (Maxion side)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package cm lets a TamaGo program on the ET-SoC-1 Maxion take over one
// compute shire from the Esperanto firmware and run Go workloads on its
// ET-Minion harts, in the style of [minion.TaskWorkload].
//
// The takeover follows the firmware's own compute minion reset: all threads
// are disabled and the four neighborhoods are disabled and re-enabled,
// which resets the minions and the neighborhood ESRs (they do not answer
// while disabled). Then minion_boot is pointed at a small executive in this
// program's text (minion.s), mprot is restored without secure mode, and the
// selected threads are enabled. The executive's code is fetched from DRAM written by the
// host loader, which the minions see. Commands and results go through the
// shire scratchpad: the Maxion accesses it uncached, the minions with
// global atomics, so neither side depends on DRAM coherence (Maxion
// writes to DRAM are not reliably visible to minions).
//
// Workloads are Go functions of type [Workload] compiled for the Maxion
// but executed on minions, so they must:
//   - be marked go:nosplit or tolerate a zero stack guard (they run with a
//     4 KiB scratchpad stack and a zeroed fake g);
//   - not allocate, panic, take locks, or use goroutines, channels, maps;
//   - not use float64 (minions lack the D extension), float division or
//     64-bit float conversions (trapped for firmware emulation);
//   - not depend on DRAM data written by the Maxion at run time (read-only
//     data and code loaded with the image are fine);
//   - return their result rather than storing it in memory.
//
// A trap in a workload is recorded (cause, epc, tval) and the hart returns
// to its command loop. The shire stays outside firmware control until
// [Shire.Release] or a card reset.
package cm

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"github.com/usbarmory/tamago/internal/reg"
	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1/esr"
	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1/maxion"
)

// Scratchpad layout, relative to the shire scratchpad base (minion.s).
const (
	RegionOffset = 0x20_0000

	ctlMagic = 0x00
	ctlGen   = 0x08
	ctlMtvec = 0x10
	ctlMode  = 0x18

	slotBase = 0x1000
	slotSize = 128
	gBase    = 0x4000
	gSize    = 64
	stkBase  = 0x10000
	stkSize  = 0x1000
	regionSz = stkBase + 64*stkSize

	slState  = 0
	slSeq    = 8
	slAck    = 16
	slPC     = 24
	slArg    = 32
	slResult = 40
	slCause  = 48
	slEPC    = 56
	slTval   = 64
	slHartID = 72
	slRuns   = 80
	slTraps  = 88

	Magic = 0x4d43_6f47_616d_6154 // "TamaGoCM"
)

// Hart states as reported by the executive.
const (
	StateOff     = 0
	StateReady   = 1
	StateRunning = 2
	StateFault   = 4
)

// Register offsets (etsoc1 HAL).
const (
	shireConfig    = 0x008
	thread1Disable = 0x010
	thread0Disable = 0x240
	ipiTrigger     = 0x090
	minionBoot     = 0x018
	mprot          = 0x020

	neighEnMask      = 0xf << 9
	mprotSecure      = 1 << 6
	FirmwareBootAddr = 0x80_0000_1000
)

// Workload is a function executed on a minion hart.
type Workload func(arg uint64) uint64

func (fn Workload) pc() uint64 {
	return **((**uint64)(unsafe.Pointer(&fn)))
}

// Fault describes a trap taken by a workload.
type Fault struct {
	Cause, EPC, Tval uint64
}

func (f *Fault) Error() string {
	return fmt.Sprintf("minion trap mcause %#x mepc %#x mtval %#x", f.Cause, f.EPC, f.Tval)
}

// Slot is a snapshot of a hart's executive state.
type Slot struct {
	State  uint64
	Seq    uint64
	Ack    uint64
	Result uint64
	HartID uint64
	Runs   uint64
	Traps  uint64
	Fault  Fault
}

// Shire represents a compute shire under TamaGo control.
type Shire struct {
	ID    int
	Harts uint64 // shire-local harts enabled (bit 2*minion+thread)
	IPI   bool

	base  uint64
	entry uint64
	trap  uint64
	seq   [64]uint64

	saved struct {
		config, t0, t1 uint64
		boot, mprot    [4]uint64
	}
}

func entryAddr() uint64
func trapAddr() uint64

// HartID returns the mhartid of the calling hart (usable in workloads).
func HartID() uint64

func align4k(a uint64) uint64 { return (a + 0xfff) &^ 0xfff }

// Errors.
var (
	ErrBusy    = errors.New("hart busy")
	ErrHart    = errors.New("hart not enabled")
	ErrTimeout = errors.New("timeout")
)

// Retries absorb the asynchronous Maxion bus errors caused by unrelated
// mailbox traffic, which a careful access window can catch (LOG.md 11).
const retries = 4

func rd(a uint64) (v uint64, err error) {
	for i := 0; i < retries; i++ {
		if v, err = maxion.CarefulRead(a); !errors.Is(err, maxion.ErrBusError) {
			return
		}
	}

	return
}

func wr(a, v uint64) (err error) {
	for i := 0; i < retries; i++ {
		if err = maxion.CarefulWrite(a, v); errors.Is(err, maxion.ErrBusError) {
			continue
		}

		if err != nil {
			return
		}

		_, err = rd(a)
		return
	}

	return
}

func (s *Shire) other(off uint64) uint64 { return esr.Other(esr.M, s.ID, off) }
func (s *Shire) neigh(n int, off uint64) uint64 { return esr.Neigh(esr.M, s.ID, n, off) }
func (s *Shire) slot(h int) uint64      { return s.base + slotBase + uint64(h)*slotSize }

// Takeover stops the firmware on compute shire id and starts the executive
// on the shire-local harts in mask (bit 2*minion+thread). With ipi set idle
// harts sleep in wfi and are woken by IPIs, otherwise they poll.
func Takeover(id int, mask uint64, ipi bool) (s *Shire, err error) {
	if id < 0 || id > 31 {
		return nil, fmt.Errorf("shire %d is not a compute shire", id)
	}

	if mask == 0 {
		return nil, ErrHart
	}

	if maxion.BEUBase == 0 {
		return nil, errors.New("no minions on this machine (emulated Maxion)")
	}

	s = &Shire{ID: id, Harts: mask, IPI: ipi}
	s.base = esr.SCP(id, 0) + RegionOffset
	s.entry = align4k(entryAddr())
	s.trap = align4k(trapAddr())

	if s.entry >= entryAddr()+4352 || s.trap >= trapAddr()+4352 {
		return nil, errors.New("executive sled misaligned")
	}

	if err = s.save(); err != nil {
		return nil, err
	}

	// scratchpad region: zero control, slots and fake g
	if err = wr(s.base, 0); err != nil {
		return nil, fmt.Errorf("scratchpad: %v", err)
	}

	// from here on the shire is modified: return s so it can be released

	for off := uint64(0); off < stkBase; off += 8 {
		reg.Write64(s.base+off, 0)
	}

	mode := uint64(0)

	if ipi {
		mode = 1
	}

	reg.Write64(s.base+ctlGen, uint64(time.Now().UnixNano()))
	reg.Write64(s.base+ctlMtvec, s.trap)
	reg.Write64(s.base+ctlMode, mode)
	reg.Write64(s.base+ctlMagic, Magic)

	if v := reg.Read64(s.base + ctlMagic); v != Magic {
		return nil, fmt.Errorf("scratchpad readback %#x", v)
	}

	sv := &s.saved

	// stop all threads and reset the neighborhoods (a disable/enable
	// cycle resets the minions and the neighborhood ESRs, so these are
	// programmed afterwards, as the service processor does)
	if err = s.reset(); err != nil {
		return
	}

	for n := 0; n < 4; n++ {
		if err = wr(s.neigh(n, minionBoot), s.entry); err != nil {
			return
		}

		if err = wr(s.neigh(n, mprot), sv.mprot[n]&^mprotSecure); err != nil {
			return
		}
	}

	var t0, t1 uint64

	for m := 0; m < 32; m++ {
		t0 |= (mask >> (2 * m) & 1) << m
		t1 |= (mask >> (2*m + 1) & 1) << m
	}

	if err = wr(s.other(thread0Disable), ^t0&0xffffffff); err != nil {
		return
	}

	if err = wr(s.other(thread1Disable), ^t1&0xffffffff); err != nil {
		return
	}

	deadline := time.Now().Add(200 * time.Millisecond)

	for {
		missing := uint64(0)

		for h := 0; h < 64; h++ {
			if mask>>h&1 == 1 && reg.Read64(s.slot(h)+slState) == StateOff {
				missing |= 1 << h
			}
		}

		if missing == 0 {
			return s, nil
		}

		if time.Now().After(deadline) {
			return s, fmt.Errorf("harts %#x did not start", missing)
		}

		time.Sleep(time.Millisecond)
	}
}

func (s *Shire) save() (err error) {
	sv := &s.saved

	if sv.config, err = rd(s.other(shireConfig)); err != nil {
		return
	}

	if sv.config>>9&0xf != 0xf {
		return fmt.Errorf("shire %d neighborhoods not all enabled (shire_config %#x)", s.ID, sv.config)
	}

	if sv.t0, err = rd(s.other(thread0Disable)); err != nil {
		return
	}

	if sv.t1, err = rd(s.other(thread1Disable)); err != nil {
		return
	}

	for n := 0; n < 4; n++ {
		if sv.boot[n], err = rd(s.neigh(n, minionBoot)); err != nil {
			return
		}

		if sv.boot[n] != FirmwareBootAddr {
			return fmt.Errorf("shire %d neigh %d minion_boot %#x, not firmware", s.ID, n, sv.boot[n])
		}

		if sv.mprot[n], err = rd(s.neigh(n, mprot)); err != nil {
			return
		}
	}

	return
}

// reset disables all threads and cycles the neighborhood enables.
func (s *Shire) reset() (err error) {
	if err = wr(s.other(thread0Disable), 0xffffffff); err != nil {
		return
	}

	if err = wr(s.other(thread1Disable), 0xffffffff); err != nil {
		return
	}

	// neighborhood ESRs do not answer while disabled
	if err = wr(s.other(shireConfig), s.saved.config&^neighEnMask); err != nil {
		return
	}

	return wr(s.other(shireConfig), s.saved.config|neighEnMask)
}

// Release stops the executive and restarts the firmware on the shire
// (MachineMinion from its reset vector, as a firmware compute minion reset
// does). The firmware's master minion is not told; kernels launched on the
// shire before a card reset are not guaranteed to work.
func (s *Shire) Release() (err error) {
	if err = s.reset(); err != nil {
		return
	}

	for n := 0; n < 4; n++ {
		if err = wr(s.neigh(n, minionBoot), s.saved.boot[n]); err != nil {
			return
		}

		if err = wr(s.neigh(n, mprot), s.saved.mprot[n]); err != nil {
			return
		}
	}

	if err = wr(s.other(thread0Disable), s.saved.t0); err != nil {
		return
	}

	return wr(s.other(thread1Disable), s.saved.t1)
}

// Slot returns the executive state of shire-local hart h.
func (s *Shire) Slot(h int) (sl Slot) {
	a := s.slot(h)
	sl.State = reg.Read64(a + slState)
	sl.Seq = reg.Read64(a + slSeq)
	sl.Ack = reg.Read64(a + slAck)
	sl.Result = reg.Read64(a + slResult)
	sl.HartID = reg.Read64(a + slHartID)
	sl.Runs = reg.Read64(a + slRuns)
	sl.Traps = reg.Read64(a + slTraps)
	sl.Fault = Fault{reg.Read64(a + slCause), reg.Read64(a + slEPC), reg.Read64(a + slTval)}
	return
}

// Busy reports whether hart h has an outstanding command.
func (s *Shire) Busy(h int) bool {
	return reg.Read64(s.slot(h)+slAck) != s.seq[h]
}

// Start sends fn(arg) to shire-local hart h without waiting.
func (s *Shire) Start(h int, fn Workload, arg uint64) error {
	if h < 0 || h > 63 || s.Harts>>h&1 == 0 {
		return ErrHart
	}

	if s.Busy(h) {
		return ErrBusy
	}

	a := s.slot(h)
	reg.Write64(a+slPC, fn.pc())
	reg.Write64(a+slArg, arg)
	reg.Read64(a + slArg) // order the stores before the doorbell
	s.seq[h]++
	reg.Write64(a+slSeq, s.seq[h])

	if s.IPI {
		reg.Write64(s.other(ipiTrigger), 1<<h)
	}

	return nil
}

// Result returns the result of the last command of hart h, if completed.
func (s *Shire) Result(h int) (res uint64, done bool, err error) {
	a := s.slot(h)

	if reg.Read64(a+slAck) != s.seq[h] {
		return 0, false, nil
	}

	if reg.Read64(a+slState) == StateFault {
		f := s.Slot(h).Fault
		reg.Write64(a+slState, StateReady)
		return 0, true, &f
	}

	return reg.Read64(a + slResult), true, nil
}

// Wait waits for the command of hart h to complete.
func (s *Shire) Wait(h int, timeout time.Duration) (uint64, error) {
	deadline := time.Now().Add(timeout)

	for {
		if res, done, err := s.Result(h); done {
			return res, err
		}

		if time.Now().After(deadline) {
			return 0, ErrTimeout
		}

		time.Sleep(1)
	}
}

// Run executes fn(arg) on hart h and waits for its result.
func (s *Shire) Run(h int, fn Workload, arg uint64, timeout time.Duration) (uint64, error) {
	if err := s.Start(h, fn, arg); err != nil {
		return 0, err
	}

	return s.Wait(h, timeout)
}

// Entry returns the executive reset and trap vectors.
func (s *Shire) Entry() (entry, trap uint64) {
	return s.entry, s.trap
}
