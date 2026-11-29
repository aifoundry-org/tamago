// AI Foundry ET-SoC-1 Maxion PC<->MX packet mailbox (MXP) endpoint core
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package mxp_test

import (
	"time"

	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1/mxp"
)

// A guest endpoint driven by one polling goroutine (on Maxion the Ops would
// be &mxp.MMIO{Base: mxp.MAXION_PAGE_BASE}). The page must be verified as
// initialized for this boot (DT bootstrap) before it is touched.
func ExampleEndpoint() {
	var page mxp.Ops  // e.g. &mxp.MMIO{Base: mxp.MAXION_PAGE_BASE}
	var bootID mxp.ID // fresh, nonzero, from the RNG
	var bootstrapFirmwareID mxp.ID
	var tx <-chan []byte
	var rx chan<- []byte

	if page == nil {
		return
	}

	ep := &mxp.Endpoint{}
	r := ep.Attach(page, mxp.GUEST, bootID)
	for i := 0; r == mxp.AGAIN && i < 1000; i++ {
		time.Sleep(time.Millisecond)
		r = ep.Attach(page, mxp.GUEST, bootID)
	}
	if r != mxp.OK {
		return // terminal: cold reset required
	}
	// as devmxp, the page must be the generation the bootstrap described,
	// otherwise stop without writing to it
	if ep.Status().FirmwareID != bootstrapFirmwareID {
		return
	}

	var pending []byte
	buf := make([]byte, mxp.MAX_PAYLOAD)

	for {
		switch r = ep.Service(); r {
		case mxp.OK:
		case mxp.AGAIN, mxp.NOT_UP:
			if ep.Status().LocalState == mxp.STATE_QUIESCING {
				return
			}
			time.Sleep(time.Millisecond)
			continue
		default:
			return // FAULTED: see ep.Status().FaultReason
		}

		if ep.Status().RxUsed != 0 {
			if n, r := ep.Recv(buf); r == mxp.OK {
				rx <- append([]byte(nil), buf[:n]...)
			} else if r != mxp.AGAIN {
				return
			}
		}

		if pending == nil {
			select {
			case pending = <-tx:
			default:
			}
		}
		if pending != nil {
			switch r = ep.Send(pending); r {
			case mxp.OK:
				pending = nil
			case mxp.AGAIN: // ring full, keep servicing RX
			default:
				return
			}
		}

		time.Sleep(time.Millisecond)
	}
}
