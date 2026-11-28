//go:build maxion_debug

package maxion

import (
	"github.com/usbarmory/tamago/internal/reg"
	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1"
)

// bring-up only: byte counter and LSR in mailbox +0xf4 for every console byte
type traceConsole struct{ console }

var txCount uint32

func (c traceConsole) Tx(b byte) {
	txCount++
	reg.Write(0x300000f4, txCount<<8|reg.Read(etsoc1.UART1_BASE+0x14)&0xff)
	c.console.Tx(b)
}

func (c traceConsole) Write(buf []byte) (int, error) {
	for _, b := range buf {
		c.Tx(b)
	}
	return len(buf), nil
}

func init() {
	Console = traceConsole{UART1}
}
