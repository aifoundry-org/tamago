// AI Foundry ET-SoC-1 Maxion PC<->MX packet mailbox (MXP) endpoint core
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build cgo && mxpdifftest

// Command gocore is differential test tooling only: built with
// -buildmode=c-archive it exposes the Go mxp core behind the neutral EPDECL
// interface of ../ep.h (g_* entry points), so that ../diff.c can pair it
// with the canonical and Plan 9 C cores. Every page access goes back to the
// harness callbacks, which log it.
package main

/*
typedef unsigned (*EpRd)(void *, unsigned);
typedef void (*EpWr)(void *, unsigned, unsigned);
typedef void (*EpFn)(void *);

static unsigned call_rd(EpRd f, void *c, unsigned off) { return f(c, off); }
static void call_wr(EpWr f, void *c, unsigned off, unsigned v) { f(c, off, v); }
static void call_fn(EpFn f, void *c) { f(c); }
*/
import "C"

import (
	"unsafe"

	"github.com/usbarmory/tamago/soc/aifoundry/etsoc1/mxp"
)

var (
	rd     C.EpRd
	wr     C.EpWr
	order  C.EpFn
	drain  C.EpFn
	ctx    [2]mxp.Endpoint
	cookie [2]ops
)

// ops forwards each access to the harness with the endpoint cookie (a C
// pointer to the endpoint tag).
type ops struct {
	cookie unsafe.Pointer
}

func (o *ops) Read32(off uint32) uint32 {
	return uint32(C.call_rd(rd, o.cookie, C.unsigned(off)))
}

func (o *ops) Write32(off uint32, v uint32) {
	C.call_wr(wr, o.cookie, C.unsigned(off), C.unsigned(v))
}

func (o *ops) Order() {
	C.call_fn(order, o.cookie)
}

func (o *ops) Drain() {
	C.call_fn(drain, o.cookie)
}

func bytes(b unsafe.Pointer, n C.unsigned) []byte {
	if b == nil {
		return nil
	}
	return unsafe.Slice((*byte)(b), int(n))
}

//export g_setops
func g_setops(r C.EpRd, w C.EpWr, o C.EpFn, d C.EpFn) {
	rd, wr, order, drain = r, w, o, d
}

//export g_attach
func g_attach(k C.int, c unsafe.Pointer, role C.int, id *C.unsigned) C.int {
	w := unsafe.Slice(id, 4)
	cookie[k] = ops{c}
	return C.int(ctx[k].Attach(&cookie[k], mxp.Role(role),
		mxp.ID{uint32(w[0]), uint32(w[1]), uint32(w[2]), uint32(w[3])}))
}

//export g_service
func g_service(k C.int) C.int {
	return C.int(ctx[k].Service())
}

//export g_send
func g_send(k C.int, b unsafe.Pointer, n C.unsigned) C.int {
	return C.int(ctx[k].Send(bytes(b, n)))
}

//export g_recv
func g_recv(k C.int, b unsafe.Pointer, capacity C.unsigned, n *C.unsigned) C.int {
	l, r := ctx[k].Recv(bytes(b, capacity))
	*n = C.unsigned(l)
	return C.int(r)
}

//export g_ready
func g_ready(k C.int, n C.unsigned) C.unsigned {
	return C.unsigned(ctx[k].Readiness(int(n)))
}

//export g_shutdown
func g_shutdown(k C.int) C.int {
	return C.int(ctx[k].Shutdown())
}

//export g_crc
func g_crc(b unsafe.Pointer, n C.unsigned) C.unsigned {
	return C.unsigned(mxp.CRC32C(bytes(b, n)))
}

//export g_reset
func g_reset() {
	ctx = [2]mxp.Endpoint{}
	cookie = [2]ops{}
}

//export g_status
func g_status(k C.int, sp *C.unsigned, dp *C.ulonglong) {
	st := ctx[k].Status()
	dg := ctx[k].Diag()
	s := unsafe.Slice(sp, 21)
	d := unsafe.Slice(dp, 8)

	for i, v := range []uint32{st.LocalState, st.PeerState, st.FaultReason, st.Ready,
		st.TxFree, st.RxUsed, st.TxSequence, st.RxSequence} {
		s[i] = C.unsigned(v)
	}
	for i := 0; i < 4; i++ {
		s[8+i] = C.unsigned(st.FirmwareID[i])
		s[12+i] = C.unsigned(st.HostNonce[i])
		s[16+i] = C.unsigned(st.GuestBootID[i])
	}
	s[20] = C.unsigned(dg.FaultReason)
	for i, v := range []uint64{dg.TxPackets, dg.RxPackets, dg.TxBytes, dg.RxBytes,
		dg.TxFull, dg.RxEmpty, dg.RxShort, dg.Faults} {
		d[i] = C.ulonglong(v)
	}
}

func main() {}
