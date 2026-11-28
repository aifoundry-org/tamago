// AI Foundry ET-SoC-1 Maxion support for tamago/riscv64 (bring-up spike)
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.
//go:build !maxion_qemu

package maxion

import (
	"time"

	"github.com/usbarmory/tamago/internal/reg"
	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1"
	"github.com/usbarmory/tamago/soc/aifoundry/uart"
)

// ConsolePoll is the console input polling interval: a Read finding no input
// sleeps (rather than yielding), so an idle shell lets the CPU wait for
// interrupts in the idle governor (soc/aifoundry/etsoc1/maxion.Idle). The RX
// FIFO, enabled by initConsole, holds the input arriving meanwhile
// (115200 baud: ~12 bytes/ms).
var ConsolePoll = 1 * time.Millisecond

type pollUART struct {
	*uart.Synopsys
}

func (hw *pollUART) Read(buf []byte) (n int, _ error) {
	for n < len(buf) {
		c, valid := hw.Rx()

		if !valid {
			break
		}

		buf[n] = c
		n++
	}

	if n == 0 {
		time.Sleep(ConsolePoll)
	}

	return
}

// Console is the application console, set during package initialization:
// Hwinit1 and printk run before it and must only use statically initialized
// variables (etsoc1.UART1), as on the Maxion a nil dereference reads the
// MMIO hole at address 0 and hangs rather than faults.
var Console console = &pollUART{UART1}

func initConsole() {
	etsoc1.UART1.Attach()

	// FCR (write only): FIFO enable, RX trigger 1 byte, the divisor
	// programmed by the SP is left untouched
	reg.Write(etsoc1.UART1.Base+uart.IIR_FCR, 1<<uart.FCR_FIFOE)
}

func consoleTx(c byte) {
	etsoc1.UART1.Tx(c)
}
