// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.
//go:build !maxion_qemu

package maxion

// Console is the serial console used by printk and applications.
import (
	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1"
)

// Console is the application console, set during package initialization:
// Hwinit1 and printk run before it and must only use statically initialized
// variables (etsoc1.UART1), as on the Maxion a nil dereference reads the
// MMIO hole at address 0 and hangs rather than faults.
var Console console = UART1

func initConsole() {
	etsoc1.UART1.Attach()
}

func consoleTx(c byte) {
	etsoc1.UART1.Tx(c)
}
