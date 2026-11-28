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
var Console console = UART1

func initConsole() {
	UART1.Attach()
}
