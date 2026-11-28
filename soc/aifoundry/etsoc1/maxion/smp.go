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
	"sync/atomic"
	"time"
	"unsafe"
)

// task is a parked secondary hart work slot (one cache line each), see
// park in init.s.
type task struct {
	pc     uint64
	a0     uint64
	a1     uint64
	result uint64
	done   uint64
	_      [3]uint64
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
