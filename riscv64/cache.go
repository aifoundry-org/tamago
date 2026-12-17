// RISC-V 64-bit processor support
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package riscv64

// defined in cache.s
func fence_i()

// FlushInstructionCache synchronizes the instruction fetches of the calling
// hart with its prior stores (FENCE.I, Zifencei extension), it must be called
// after writing instructions to memory (e.g. loading an executable image) and
// before executing them.
//
// Other harts are not synchronized, each must execute its own FENCE.I before
// running the new instructions.
func (cpu *CPU) FlushInstructionCache() {
	fence_i()
}
