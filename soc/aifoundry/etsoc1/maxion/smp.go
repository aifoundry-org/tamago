// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package maxion

import (
	"errors"
	"runtime"
	"runtime/goos"
	"sync/atomic"
	"time"
	"unsafe"
)

// defined in smp.s
func smpStartPC() uintptr
func smpNopPC() uintptr

// harts running Go scheduler threads (M's), hart 0 included
var smpHarts uint32 = 1

// task is a parked secondary hart work slot (one cache line each), see
// park in init.s.
type task struct {
	pc     uint64
	a0     uint64
	a1     uint64
	result uint64
	done   uint64
	a2     uint64
	_      [2]uint64
}

var parkTask [fwHarts]task

// PostTask runs a raw assembly routine on a parked secondary hart, the
// routine is called with A0 = a0, A1 = a1, must return its result in A0 and
// may clobber A0-A7 only, it runs with no stack and no Go runtime support.
//
// It returns the done sequence to be passed to [WaitTask].
func PostTask(hart int, pc uintptr, a0 uint64, a1 uint64) (seq uint64, err error) {
	if hart <= 0 || hart >= fwHarts {
		return 0, errors.New("invalid hart")
	}

	t := &parkTask[hart]

	if atomic.LoadUint64(&t.pc) != 0 {
		return 0, errors.New("hart busy")
	}

	seq = atomic.LoadUint64(&t.done)
	t.a0 = a0
	t.a1 = a1
	t.a2 = 0
	t.result = 0
	atomic.StoreUint64(&t.pc, uint64(pc))

	CLINT.IPI(hart)

	return
}

// WaitTask waits for a posted task completion and returns its result.
func WaitTask(hart int, seq uint64, timeout time.Duration) (result uint64, err error) {
	t := &parkTask[hart]
	start := time.Now()

	for atomic.LoadUint64(&t.done) == seq {
		if time.Since(start) > timeout {
			return 0, errors.New("timeout")
		}
	}

	return atomic.LoadUint64(&t.result), nil
}

// TaskSlot returns the address of a hart work slot (diagnostics).
func TaskSlot(hart int) uintptr {
	return uintptr(unsafe.Pointer(&parkTask[hart]))
}

// ProcID returns the calling hart identifier, it is the [goos.ProcID]
// implementation once SMP is enabled.
func ProcID() uint64 {
	return RV64.ID()
}

// Task starts a Go scheduler thread (M) on the next parked hart, it is the
// [goos.Task] implementation once SMP is enabled.
//
// On `GOOS=tamago` M's are never dropped, the runtime therefore invokes it
// once per additional P (GOMAXPROCS-1 times). It runs with no P and must not
// allocate: the hart is started with SP = sp, g = gp and jumps to fn
// (runtime·mstart), see smpStart.
func Task(sp, _, gp, fn unsafe.Pointer) {
	if sp == nil || gp == nil {
		return
	}

	hart := int(atomic.AddUint32(&smpNext, 1))

	if hart >= int(atomic.LoadUint32(&smpReady)) {
		print("maxion: no parked hart for M ", hart, "\n")
		return
	}

	t := &parkTask[hart]
	t.a0 = uint64(uintptr(sp))
	t.a1 = uint64(uintptr(gp))
	t.a2 = uint64(uintptr(fn))
	atomic.StoreUint64(&t.pc, uint64(smpStartPC()))
	atomic.AddUint32(&smpHarts, 1)

	CLINT.IPI(hart)
}

// Wake wakes up a hart running an M, it is the [goos.Wake] implementation
// once SMP is enabled. It does not use msip (left to applications), it
// sets the hart wake request and, if the hart is waiting in [Idle], pokes
// its CLINT timer (mtimecmp = 0) so that wfi returns.
func Wake(procid uint64) {
	if procid < fwHarts {
		wake_hart(CLINT_BASE+MTIMECMP+8*procid, uint64(uintptr(unsafe.Pointer(&idleFlag[procid]))))
		atomic.AddUint64(&wakes[procid], 1)
	}
}

var wakes [fwHarts]uint64

// Wakes returns the number of [Wake] requests sent to a hart.
func Wakes(hart int) uint64 {
	return atomic.LoadUint64(&wakes[hart])
}

var (
	// last hart given to an M
	smpNext uint32
	// 1 + highest consecutive parked hart that answered the probe
	smpReady uint32
)

// InitSMP enables symmetric multiprocessing: it probes the parked secondary
// harts (each must run a no-op task within 100 ms) and sets n Go processors
// (GOMAXPROCS) over hart 0 and the first n-1 responding harts. A negative n
// uses all of them; 0 or 1 leaves SMP disabled.
//
// It returns the resulting GOMAXPROCS. SMP can be enabled only once, as M's
// are never dropped (a lower GOMAXPROCS later leaves the extra harts idle in
// wfi).
func InitSMP(n int) int {
	if goos.Task != nil {
		return runtime.GOMAXPROCS(n)
	}

	if n == 0 || n == 1 {
		return runtime.GOMAXPROCS(1)
	}

	ready := 1

	for hart := 1; hart < fwHarts; hart++ {
		seq, err := PostTask(hart, smpNopPC(), 0, 0)

		if err != nil {
			break
		}

		if _, err = WaitTask(hart, seq, 100*time.Millisecond); err != nil {
			// leave the slot posted: the hart cannot run it
			break
		}

		ready++
	}

	if n < 0 || n > ready {
		n = ready
	}

	if n <= 1 {
		return runtime.GOMAXPROCS(1)
	}

	atomic.StoreUint32(&smpReady, uint32(n))

	goos.ProcID = ProcID
	goos.Wake = Wake
	goos.Task = Task

	return runtime.GOMAXPROCS(n)
}

// SMPHarts returns the number of harts running Go scheduler threads.
func SMPHarts() int {
	return int(atomic.LoadUint32(&smpHarts))
}
