// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package maxion

import (
	"math"
	"runtime/goos"
	"sync/atomic"
	"unsafe"
)

const (
	MTIMECMP = 0x4000

	// longest single wfi wait, the runtime re-evaluates its timers
	// after each wake up anyway
	idleMax = 1_000_000_000
)

// defined in idle.s
func idle_until(mtimecmp uint64, deadline uint64, flags uint64)
func wake_hart(mtimecmp uint64, flags uint64)

// per-hart idle handshake with Wake (one cache line each)
type idleFlags struct {
	idling  uint32
	wakeReq uint32
	_       [56]byte
}

var idleFlag [fwHarts]idleFlags
func disarm(mtimecmp uint64)

var (
	idleWakes [fwHarts]uint64
	idleNs    [fwHarts]uint64
)

// Idle is the Maxion CPU idle governor: until the next runtime timer
// deadline the hart waits for interrupts (wfi) with the CLINT machine timer
// armed, instead of busy polling.
//
// The wait is done with mstatus.MIE clear (wfi still wakes on any pending
// enabled interrupt), so the timer interrupt is never taken: on wake up the
// timer is disarmed (mtimecmp = max, mie.MTIE clear) before mstatus.MIE is
// restored, while a pending software interrupt is then taken as usual.
func Idle(pollUntil int64) {
	now := nanotime()

	if pollUntil <= now {
		return
	}

	d := pollUntil - now

	if d > idleMax || pollUntil == math.MaxInt64 {
		d = idleMax
	}

	hart := RV64.ID()
	deadline := CLINT.Mtime() + mulDiv(uint64(d), CLINT.RTCCLK, 1e9) + 1

	if hart >= fwHarts {
		return
	}

	idle_until(CLINT_BASE+MTIMECMP+8*hart, deadline, uint64(uintptr(unsafe.Pointer(&idleFlag[hart]))))

	atomic.AddUint64(&idleWakes[hart], 1)
	atomic.AddUint64(&idleNs[hart], uint64(nanotime()-now))
}

// IdleStats returns the number of idle waits and the total time spent in
// them on hart 0.
func IdleStats() (wakes uint64, ns uint64) {
	return HartIdleStats(0)
}

// HartIdleStats returns a hart idle governor wake ups and time spent idle.
func HartIdleStats(hart int) (wakes uint64, ns uint64) {
	return atomic.LoadUint64(&idleWakes[hart]), atomic.LoadUint64(&idleNs[hart])
}

func mulDiv(x, m, d uint64) uint64 {
	divx := x / d
	modx := x - divx*d
	divm := m / d
	modm := m - divm*d
	return divx*m + modx*divm + modx*modm/d
}

func initIdle() {
	// disarm all harts timers (reset value is undefined)
	for hart := uint64(0); hart < fwHarts; hart++ {
		disarm(CLINT_BASE + MTIMECMP + 8*hart)
	}

	goos.Idle = Idle
}
