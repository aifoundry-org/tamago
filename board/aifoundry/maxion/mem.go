// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build !linkramsize && !maxion_qemu

package maxion

import (
	_ "unsafe"
)

// ramSize covers all the DRAM of a 32 GiB card above the firmware area
// (soc/aifoundry/etsoc1/maxion.FirmwareEnd): [0x80_0800_0000, 0x88_0000_0000),
// 32640 MiB. Cards with less DRAM (16 GiB) must override it with the
// `linkramsize` build tag, the installed size is reported by the SP
// (DM device info) and must be checked by the loader before boot.
//
//go:linkname ramSize runtime/goos.RamSize
var ramSize uint64 = 0x7_f800_0000
