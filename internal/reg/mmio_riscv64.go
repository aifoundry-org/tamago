// MMIO register support
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package reg

// On riscv64 sync/atomic loads and stores are LR and AMOSWAP instructions,
// whose support on I/O regions is an optional physical memory attribute
// (e.g. the ET-SoC-1 Maxion raises access faults), therefore registers are
// accessed with plain loads and stores ordered by full I/O fences, as Linux
// readl()/writel() do.

func load32(p *uint32) uint32
func store32(p *uint32, v uint32)
func load64(p *uint64) uint64
func store64(p *uint64, v uint64)
