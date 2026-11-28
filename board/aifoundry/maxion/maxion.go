// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package maxion provides hardware initialization, automatically on import,
// for a single ET-Maxion core of the AI Foundry ET-SoC-1 PCIe card, booted
// in M-mode by the SP boot stub without OpenSBI.
package maxion

import (
	"io"
	_ "unsafe"

	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1"
	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1/maxion"
)

// Peripheral instances
var (
	// PU UART1, already programmed by SP BL2 at 115200 8N1 (fractional
	// divisor): it must not be reset or re-clocked.
	UART1 = etsoc1.UART1
)

type console interface {
	io.ReadWriter
	Tx(byte)
}

//go:linkname Init runtime/goos.Hwinit1
func Init() {
	maxion.Init()
	initConsole()
	maxion.Mark(0x7a6d0003) // console attached
}
