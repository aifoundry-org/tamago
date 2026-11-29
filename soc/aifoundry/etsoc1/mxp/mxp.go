// AI Foundry ET-SoC-1 Maxion PC<->MX packet mailbox (MXP) endpoint core
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package mxp implements the endpoint core of the AI Foundry ET-SoC-1
// Maxion PC<->MX packet mailbox ("MXP", ABI v1), a single 4096-byte page of
// service processor mailbox SRAM shared between the PCIe host and the Maxion
// guest, carrying one opaque packet (1..1500 bytes) per record in two SPSC
// byte rings.
//
// The core is a statement-for-statement port of the canonical et-platform
// et-common-libs/include/transports/mxpacket/core.h (GPL-2.0-only OR
// BSD-2-Clause, used under the BSD-2-Clause terms), whose adjacent
// protocol.md is the contract, and of its Plan 9 port (mxpcore.c): it
// performs the same checks and issues the same word accesses and ordering
// callbacks in the same order, so that its MMIO trace is identical to the
// Linux host endpoint (see the difftest directory).
//
// The core knows only byte offsets inside the page: every access is an
// aligned 32-bit word through Ops, never a structure overlay, a peer atomic
// or a sub-word access. It allocates no memory, never blocks or sleeps and
// holds no locks: the caller serializes every call on one Endpoint (e.g. a
// single polling goroutine) and drives progress by calling Service, Send or
// Recv, which return AGAIN or NOT_UP rather than waiting.
//
// QUIESCING and FAULT are terminal for the page generation: recovery is an
// externally coordinated cold card reset, never a second Attach.
//
// This package is only meant to be used with `GOOS=tamago GOARCH=riscv64`
// as supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago, the portable core also builds (and is
// tested) on hosted targets.
package mxp

// Ops is the page backend. Read32 and Write32 move host-order values of the
// little-endian wire word at byte offset off (aligned, within [0,4096)).
// Order is a full device-I/O and local memory barrier. Drain completes every
// earlier mailbox write at the peer-visible SRAM (barrier, safe same-page
// readback, barrier) and orders subsequent accesses. None can fail.
type Ops interface {
	Read32(off uint32) uint32
	Write32(off uint32, v uint32)
	Order()
	Drain()
}

// ID is a 128-bit identity (firmware ID, host nonce or guest boot ID) as four
// numeric words, serialized in ascending word order.
type ID [4]uint32

// IsZero reports whether all identity words are zero.
func (id ID) IsZero() bool {
	return id[0]|id[1]|id[2]|id[3] == 0
}

// Role selects the endpoint side.
type Role int

// Endpoint roles (api.h values).
const (
	HOST  Role = 0
	GUEST Role = 1
)

// Result is a portable core result code (api.h values).
type Result int

// Core result codes.
const (
	OK      Result = 0 // success; for Service both ends are UP
	AGAIN   Result = 1 // retry: inconsistent snapshot, ring full or empty
	SHORT   Result = 2 // receive buffer too small, nothing consumed
	NOT_UP  Result = 3 // negotiating, or quiesced
	INVALID Result = 4 // argument or context misuse, no state change
	FAULTED Result = 5 // terminal fault latched
)

var resultNames = [...]string{
	OK:      "ok",
	AGAIN:   "again",
	SHORT:   "short",
	NOT_UP:  "not up",
	INVALID: "invalid",
	FAULTED: "faulted",
}

func (r Result) String() string {
	if r >= 0 && int(r) < len(resultNames) {
		return resultNames[r]
	}
	return "?"
}

// Readiness flags.
const (
	READY_READ  = 1
	READY_WRITE = 2
	READY_ERROR = 4
	READY_HUP   = 8
)

// Diag holds local endpoint counters (no shared page words).
type Diag struct {
	TxPackets   uint64
	RxPackets   uint64
	TxBytes     uint64
	RxBytes     uint64
	TxFull      uint64
	RxEmpty     uint64
	RxShort     uint64
	Faults      uint64
	FaultReason uint32
}

// Status is a local snapshot of the endpoint (as of the last core call).
type Status struct {
	LocalState  uint32
	PeerState   uint32
	FaultReason uint32
	Ready       uint32
	TxFree      uint32
	RxUsed      uint32
	TxSequence  uint32
	RxSequence  uint32
	FirmwareID  ID
	HostNonce   ID
	GuestBootID ID
}

// Endpoint is one externally serialized endpoint context (struct mxp); treat
// it as opaque. The zero value is unattached.
type Endpoint struct {
	ops        Ops
	role       Role
	attached   uint32
	localState uint32
	peerState  uint32
	ready      uint32
	fwID       ID
	hostNonce  ID
	guestID    ID
	localID    ID
	txHead     uint32
	rxTail     uint32
	peerHead   uint32
	peerTail   uint32
	txFree     uint32
	rxUsed     uint32
	txSeq      uint32
	rxSeq      uint32
	diag       Diag
	scratch    [MAX_RECORD]byte
}

// RecordBytes returns the ring bytes taken by a record with a payload of
// length bytes.
func RecordBytes(length uint32) uint32 {
	return HEADER_BYTES + ((length + 3) &^ 3)
}
