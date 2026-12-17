// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package maxion

import (
	"sync/atomic"
	"unsafe"
)

// Machine-mode firmware trap layer, standing in for the OpenSBI services the
// Maxion would otherwise rely on.
//
// fwTrap is the machine trap vector from the first cpuinit instruction on.
// It saves the integer registers in the per-hart fwFrame, whose address is
// kept in sscratch (tamago/riscv64 M-mode handlers use mscratch as a stash
// for T0 and leave it clobbered, while nothing runs in S-mode), emulates
// what the core lacks (rdtime: the time CSR is not implemented) and returns
// with mret.  Any other trap either goes to the tamago/riscv64 trap handler
// (once fwChain is set by Init) or, before that, is recorded in the stub
// mailbox "next" fields (marker 0x7a6d00ee) and parks the hart: the SP boot
// stub vector must never see a trap from Go code, as it mistakes a non-zero
// s11 (the Go g register) for its own self-test context.

const (
	fwHarts = 4
	// frame slots: 0 rdtime count, 1..31 x1..x31, 32 emulation guard,
	// 33 misaligned access count, 34 contained probe faults
	fwFrameSlots = 35
)

var (
	fwFrame [fwHarts][fwFrameSlots]uint64
	fwChain uint64

	// msip wakes of each parked secondary hart
	parkCount [fwHarts]uint64
)

// Parked returns the number of msip wakes seen by a parked secondary hart.
func Parked(hart int) uint64 {
	return atomic.LoadUint64(&parkCount[hart])
}

// defined in fw.s
func fwTrap()
func fwVector() uint64
func set_mtvec(addr uint64)
func read_mtvec() uint64
func read_sscratch() uint64

// RestoreTrap reinstalls the firmware trap layer on the calling hart: it sets
// mscratch to the hart tamago/riscv64 interrupt stack, sscratch to the hart
// trap frame and then mtvec to fwTrap, which chains to the tamago/riscv64
// trap handler recorded by Init.
//
// It is meant for machine mode code that reuses these registers, such as a
// monitor running supervisor mode guests (e.g. GoTEE, which points mtvec to
// the tamago/riscv64 default exception handler and leaves guest values in
// mscratch and sscratch after each guest switch), so that the trap layer is
// back in place before code which relies on it (e.g. rdtime or misaligned
// accesses) runs again.
//
// It must not be called from an interrupt handler.
func RestoreTrap()

// ReadTime executes rdtime, which the firmware trap layer emulates on cores
// lacking the time CSR.
func ReadTime() uint64

// Emulated returns the number of instructions emulated by the firmware trap
// layer on hart 0.
func Emulated() uint64 {
	return fwFrame[0][0]
}

// Misaligned returns the number of misaligned loads and stores emulated by
// the firmware trap layer on hart 0.
func Misaligned() uint64 {
	return fwFrame[0][33]
}

// TrapLayer returns the current machine trap vector, the firmware trap
// layer vector and the address it chains to.
func TrapLayer() (mtvec uint64, fw uint64, chain uint64) {
	return read_mtvec(), fwVector(), fwChain
}

// initTrap installs the firmware trap layer in front of the tamago/riscv64
// machine trap handler (which riscv64.CPU.Init() has just installed).
func initTrap() {
	fwChain = RV64.GetExceptionHandlerAddress()
	RestoreTrap()
}

// TrapStats returns the current sscratch, the hart frame addresses and the
// per-hart rdtime and misaligned emulation counts (bring-up diagnostics).
func TrapStats() (mscratch uint64, frames [fwHarts]uint64, rdtime [fwHarts]uint64, misaligned [fwHarts]uint64) {
	mscratch = read_sscratch()
	for h := range fwFrame {
		frames[h] = uint64(uintptr(unsafe.Pointer(&fwFrame[h])))
		rdtime[h] = atomic.LoadUint64(&fwFrame[h][0])
		misaligned[h] = atomic.LoadUint64(&fwFrame[h][33])
	}
	return
}
