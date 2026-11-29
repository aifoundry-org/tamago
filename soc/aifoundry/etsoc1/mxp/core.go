// AI Foundry ET-SoC-1 Maxion PC<->MX packet mailbox (MXP) endpoint core
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.
//
// Port of et-platform et-common-libs/include/transports/mxpacket/core.h
// (GPL-2.0-only OR BSD-2-Clause), used under the BSD-2-Clause terms.
//
// Keep this file statement-for-statement with core.h (and the Plan 9
// mxpcore.c): the differential test requires the exact same sequence of
// word accesses, barriers and results.

package mxp

import (
	"math"
)

func (p *Endpoint) rd(off uint32) uint32 {
	return p.ops.Read32(off)
}

func (p *Endpoint) wr(off uint32, v uint32) {
	p.ops.Write32(off, v)
}

func (p *Endpoint) order() {
	p.ops.Order()
}

func (p *Endpoint) drain() {
	p.ops.Drain()
}

func (p *Endpoint) readID(off uint32) (id ID) {
	for i := uint32(0); i < 4; i++ {
		id[i] = p.rd(off + i*4)
	}
	return
}

func (p *Endpoint) writeID(off uint32, id ID) {
	for i := uint32(0); i < 4; i++ {
		p.wr(off+i*4, id[i])
	}
}

func (p *Endpoint) ownStateOff() uint32 {
	if p.role == HOST {
		return H_STATE
	}
	return G_STATE
}

// sel returns h for the host role, g for the guest role.
func (p *Endpoint) sel(h, g uint32) uint32 {
	if p.role == HOST {
		return h
	}
	return g
}

func distance(head, tail uint32) uint32 {
	return (head + RING_BYTES - tail) % RING_BYTES
}

func offsetValid(off uint32) bool {
	return off < RING_BYTES && (off&3) == 0
}

func putLE32(d []byte, w uint32) {
	d[0] = byte(w)
	d[1] = byte(w >> 8)
	d[2] = byte(w >> 16)
	d[3] = byte(w >> 24)
}

func getLE32(s []byte) uint32 {
	return uint32(s[0]) | uint32(s[1])<<8 | uint32(s[2])<<16 | uint32(s[3])<<24
}

var metaExpect = [16]uint32{
	PAGE_MAGIC, ABI_VERSION, PAGE_BYTES, META_BYTES,
	RING_BYTES, HEADER_BYTES, MAX_PAYLOAD, V1_FEATURES,
	0, 0, 0, 0, H2G_BASE, G2H_BASE, GAP_BYTES, 0,
}

// metadataFault checks the immutable header, firmware identity,
// PAGE_FLAGS, FW_FAULT and the reserved words, twice across ordering.
// Nonzero is a fault reason; no caller may then write into what may be a
// new page generation.
func (p *Endpoint) metadataFault() uint32 {
	var v uint32

	if p.rd(M_FW_FAULT) != 0 {
		return FAULT_FIRMWARE
	}
	if p.rd(M_PAGE_FLAGS) != PAGE_INITIALIZED {
		return FAULT_METADATA
	}
	p.order()
	for i := uint32(0); i < 16; i++ {
		if i >= 8 && i < 12 {
			v = p.fwID[i-8]
		} else {
			v = metaExpect[i]
		}
		if p.rd(i*4) != v {
			return FAULT_METADATA
		}
	}
	for i := uint32(0x04c); i < 0x080; i += 4 {
		if p.rd(i) != 0 {
			return FAULT_METADATA
		}
	}
	for i := uint32(0x0b0); i < 0x0c0; i += 4 {
		if p.rd(i) != 0 {
			return FAULT_METADATA
		}
	}
	for i := uint32(0x0f0); i < META_BYTES; i += 4 {
		if p.rd(i) != 0 {
			return FAULT_METADATA
		}
	}
	p.order()
	if p.rd(M_FW_FAULT) != 0 {
		return FAULT_FIRMWARE
	}
	if p.rd(M_PAGE_FLAGS) != PAGE_INITIALIZED {
		return FAULT_METADATA
	}
	return 0
}

func (p *Endpoint) publishState(state uint32) {
	p.drain()
	p.wr(p.ownStateOff(), state)
	p.drain()
	p.localState = state
}

// fail latches a terminal local fault, publishing it only into a proven
// page.
func (p *Endpoint) fail(reason uint32, publish bool) Result {
	if p.localState != STATE_FAULT {
		if publish && p.attached != 0 && p.metadataFault() == 0 {
			p.wr(p.sel(H_FAULT, G_FAULT), reason)
			p.publishState(STATE_FAULT)
		}
		p.localState = STATE_FAULT
		p.diag.FaultReason = reason
		p.diag.Faults++
	}
	p.txFree = 0
	p.rxUsed = 0
	p.ready = READY_ERROR | READY_HUP
	return FAULTED
}

// Ring helpers take validated cursors and word-rounded bounded lengths.

func (p *Endpoint) ringWord(base, start, off uint32) uint32 {
	return p.rd(base + (start+off)%RING_BYTES)
}

func (p *Endpoint) ringRead(base, start uint32, d []byte, n uint32) {
	for i := uint32(0); i < n; i += 4 {
		putLE32(d[i:], p.ringWord(base, start, i))
	}
}

func (p *Endpoint) ringWrite(base, start uint32, s []byte, n uint32) {
	for i := uint32(0); i < n; i += 4 {
		p.wr(base+(start+i)%RING_BYTES, getLE32(s[i:]))
	}
}

// peek validates the next record header only: readiness never asserts
// payload integrity.
func (p *Endpoint) peek() (length uint32, bytes uint32, r Result) {
	var h [8]uint32

	base := p.sel(G2H_BASE, H2G_BASE)
	if p.rxUsed == 0 {
		return 0, 0, AGAIN
	}
	if p.rxUsed < HEADER_BYTES {
		return 0, 0, p.fail(FAULT_HEADER, true)
	}
	for i := uint32(0); i < 8; i++ {
		h[i] = p.ringWord(base, p.rxTail, i*4)
	}
	format := h[1]
	length = format & FORMAT_LENGTH_MASK
	if h[0] != RECORD_MAGIC || length < MIN_PAYLOAD ||
		length > MAX_PAYLOAD ||
		(format>>FORMAT_TYPE_SHIFT&255) != TYPE_PACKET ||
		(format>>FORMAT_VERSION_SHIFT) != RECORD_VERSION {
		return 0, 0, p.fail(FAULT_HEADER, true)
	}
	bytes = RecordBytes(length)
	if bytes > p.rxUsed {
		return 0, 0, p.fail(FAULT_HEADER, true)
	}
	for i := 0; i < 4; i++ {
		if h[i+4] != p.hostNonce[i] {
			return 0, 0, p.fail(FAULT_IDENTITY, true)
		}
	}
	if h[2] != p.rxSeq {
		return 0, 0, p.fail(FAULT_SEQUENCE, true)
	}
	return length, bytes, OK
}

// Attach performs a read-only preflight of a fresh page and then, for the
// host role only, publishes OFFER. The localID must be nonzero: the host
// nonce (fresh CSPRNG output) or the guest boot identity.
//
// OK means the context was accepted, not that the session is up: drive
// Service until it returns OK. AGAIN reports a racing peer publication
// (retry Attach). Any other failure is terminal. The caller guarantees an
// exclusive first attachment of the page generation: reattaching is never
// a recovery path.
func (p *Endpoint) Attach(ops Ops, role Role, localID ID) Result {
	var id, zero ID

	if p == nil || ops == nil || localID.IsZero() ||
		(role != HOST && role != GUEST) {
		return INVALID
	}
	*p = Endpoint{}
	p.ops = ops
	p.role = role
	p.localID = localID
	p.fwID = p.readID(M_FW_ID)
	reason := p.metadataFault()
	if reason != 0 || p.fwID.IsZero() {
		if reason == 0 {
			reason = FAULT_METADATA
		}
		return p.fail(reason, false)
	}
	hs := p.rd(H_STATE)
	gs := p.rd(G_STATE)
	p.order()
	mapped := p.rd(M_HOST_MAP)
	if p.rd(H_TX_HEAD) != 0 || p.rd(H_RX_TAIL) != 0 ||
		p.rd(G_TX_HEAD) != 0 || p.rd(G_RX_TAIL) != 0 ||
		p.rd(H_FAULT) != 0 || p.rd(G_FAULT) != 0 {
		return p.fail(FAULT_INITIAL, false)
	}
	if id = p.readID(G_BOOT_ID); id != zero {
		return p.fail(FAULT_INITIAL, false)
	}
	if id = p.readID(G_HOST_ACK); id != zero {
		return p.fail(FAULT_INITIAL, false)
	}
	if id = p.readID(H_GUEST_ACK); id != zero {
		return p.fail(FAULT_INITIAL, false)
	}
	id = p.readID(H_NONCE)
	p.order()
	// a racing publication: retry before interpreting staged fields
	if hs != p.rd(H_STATE) || gs != p.rd(G_STATE) {
		return AGAIN
	}
	if gs != STATE_DOWN ||
		(role == HOST && (hs != STATE_DOWN || mapped != 0 || !id.IsZero())) ||
		(role == GUEST && (mapped > 1 ||
			(hs != STATE_DOWN && hs != STATE_OFFER) ||
			(hs == STATE_OFFER && (mapped == 0 || id.IsZero())))) {
		return p.fail(FAULT_INITIAL, false)
	}
	if reason = p.metadataFault(); reason != 0 {
		return p.fail(reason, false)
	}
	p.attached = 1
	if role == HOST {
		p.peerState = gs
	} else {
		p.peerState = hs
	}
	if role == HOST {
		p.hostNonce = localID
		p.wr(M_HOST_MAP, HOST_MAPPING_READY)
		p.drain()
		p.writeID(H_NONCE, p.hostNonce)
		p.publishState(STATE_OFFER)
	} else if hs == STATE_OFFER {
		p.hostNonce = id
	}
	return OK
}

// Shutdown is a one-way local stop: it drains and publishes QUIESCING (if
// the page generation is still proven), it never waits for the peer and
// never clears SRAM. It is terminal and idempotent.
func (p *Endpoint) Shutdown() Result {
	if p == nil {
		return INVALID
	}
	if p.localState == STATE_FAULT {
		return FAULTED
	}
	if p.attached == 0 {
		return INVALID
	}
	if p.localState == STATE_QUIESCING {
		return OK
	}
	if reason := p.metadataFault(); reason != 0 {
		return p.fail(reason, false)
	}
	p.order()
	p.publishState(STATE_QUIESCING)
	p.ready = READY_HUP
	p.txFree = 0
	p.rxUsed = 0
	return OK
}

// Service performs one bounded handshake/validation step: OK when both ends
// are UP, NOT_UP while negotiating or after quiesce, AGAIN for an
// inconsistent concurrent snapshot, FAULTED once a fault has latched.
func (p *Endpoint) Service() Result {
	var id, ack, expect, zero ID

	if p == nil {
		return INVALID
	}
	if p.localState == STATE_FAULT {
		return FAULTED
	}
	if p.attached == 0 {
		return INVALID
	}
	if p.localState == STATE_QUIESCING {
		return NOT_UP
	}
	if reason := p.metadataFault(); reason != 0 {
		return p.fail(reason, false)
	}
	if p.rd(p.ownStateOff()) != p.localState ||
		p.rd(p.sel(H_FAULT, G_FAULT)) != 0 {
		return p.fail(FAULT_STATE, true)
	}
	mapped := p.rd(M_HOST_MAP)
	if mapped > 1 || (p.role == HOST && mapped != 1) {
		return p.fail(FAULT_STATE, true)
	}
	ownIDOff := p.sel(H_NONCE, G_BOOT_ID)
	ownAckOff := p.sel(H_GUEST_ACK, G_HOST_ACK)
	if p.localState == STATE_DOWN {
		expect = zero
	} else {
		expect = p.localID
	}
	if id = p.readID(ownIDOff); id != expect {
		return p.fail(FAULT_IDENTITY, true)
	}
	if p.role == HOST {
		if p.localState == STATE_UP {
			expect = p.guestID
		} else {
			expect = zero
		}
	} else {
		if p.localState == STATE_DOWN {
			expect = zero
		} else {
			expect = p.hostNonce
		}
	}
	if ack = p.readID(ownAckOff); ack != expect {
		return p.fail(FAULT_IDENTITY, true)
	}
	if p.rd(p.sel(H_TX_HEAD, G_TX_HEAD)) != p.txHead ||
		p.rd(p.sel(H_RX_TAIL, G_RX_TAIL)) != p.rxTail {
		return p.fail(FAULT_OFFSET, true)
	}
	peerStateOff := p.sel(G_STATE, H_STATE)
	peerIDOff := p.sel(G_BOOT_ID, H_NONCE)
	peerAckOff := p.sel(G_HOST_ACK, H_GUEST_ACK)
	ps := p.rd(peerStateOff)
	p.order()
	id = p.readID(peerIDOff)
	ack = p.readID(peerAckOff)
	pf := p.rd(p.sel(G_FAULT, H_FAULT))
	p.order()
	if ps != p.rd(peerStateOff) {
		p.ready = 0
		return AGAIN
	}
	ph := p.rd(p.sel(G_TX_HEAD, H_TX_HEAD))
	p.order()
	pt := p.rd(p.sel(G_RX_TAIL, H_RX_TAIL))
	// The peer can go ACCEPT->UP and enqueue between the identity
	// snapshot and the cursor reads: widen the snapshot first.
	p.order()
	if ps != p.rd(peerStateOff) {
		p.ready = 0
		return AGAIN
	}
	if ps > STATE_FAULT || ps < p.peerState ||
		(p.role == HOST && ps == STATE_OFFER) ||
		(p.role == GUEST && ps == STATE_ACCEPT) {
		return p.fail(FAULT_STATE, true)
	}
	p.peerState = ps
	if ps == STATE_FAULT || pf != 0 {
		return p.fail(FAULT_PEER, true)
	}
	if ps == STATE_QUIESCING {
		if stopped := p.Shutdown(); stopped == FAULTED {
			return stopped
		}
		return NOT_UP
	}
	// HOST_MAP may have been sampled before the host's OFFER
	if p.role == GUEST {
		mapped = p.rd(M_HOST_MAP)
	}
	if p.role == HOST {
		if (p.localState == STATE_UP && ps == STATE_DOWN) ||
			(p.localState == STATE_OFFER && ps == STATE_UP) {
			return p.fail(FAULT_STATE, true)
		}
		if ps == STATE_ACCEPT || ps == STATE_UP {
			if id.IsZero() || ack != p.hostNonce ||
				(!p.guestID.IsZero() && id != p.guestID) {
				return p.fail(FAULT_IDENTITY, true)
			}
			p.guestID = id
		}
	} else {
		if (p.localState != STATE_DOWN && ps == STATE_DOWN) ||
			(p.localState == STATE_DOWN && ps == STATE_UP) {
			return p.fail(FAULT_STATE, true)
		}
		if ps == STATE_OFFER || ps == STATE_UP {
			if mapped != 1 || id.IsZero() ||
				(!p.hostNonce.IsZero() && id != p.hostNonce) ||
				(ps == STATE_UP && ack != p.localID) {
				return p.fail(FAULT_IDENTITY, true)
			}
			p.hostNonce = id
		}
	}
	if !offsetValid(ph) || !offsetValid(pt) ||
		(ps != STATE_UP && (ph != 0 || pt != 0)) {
		return p.fail(FAULT_OFFSET, true)
	}
	// head/credit cannot move further than the peer was entitled to
	oldUsed := distance(p.peerHead, p.rxTail)
	if oldUsed > MAX_USED ||
		distance(ph, p.peerHead) > MAX_USED-oldUsed ||
		distance(pt, p.peerTail) > distance(p.txHead, p.peerTail) {
		return p.fail(FAULT_OFFSET, true)
	}
	used := distance(p.txHead, pt)
	p.rxUsed = distance(ph, p.rxTail)
	if used > MAX_USED || p.rxUsed > MAX_USED {
		return p.fail(FAULT_OFFSET, true)
	}
	p.peerHead = ph
	p.peerTail = pt
	p.txFree = MAX_USED - used
	if reason := p.metadataFault(); reason != 0 {
		return p.fail(reason, false)
	}
	if p.role == HOST && p.localState == STATE_OFFER && ps == STATE_ACCEPT {
		p.writeID(H_GUEST_ACK, p.guestID)
		p.publishState(STATE_UP)
	} else if p.role == GUEST && p.localState == STATE_DOWN && ps == STATE_OFFER {
		p.guestID = p.localID
		p.writeID(G_BOOT_ID, p.guestID)
		p.writeID(G_HOST_ACK, p.hostNonce)
		p.publishState(STATE_ACCEPT)
	} else if p.role == GUEST && p.localState == STATE_ACCEPT && ps == STATE_UP {
		p.publishState(STATE_UP)
	}
	p.ready = 0
	if p.localState != STATE_UP || ps != STATE_UP {
		return NOT_UP
	}
	if p.rxUsed != 0 {
		if _, _, r := p.peek(); r != OK {
			return FAULTED
		}
		p.ready |= READY_READ
	}
	if p.txFree >= RecordBytes(MIN_PAYLOAD) {
		p.ready |= READY_WRITE
	}
	return OK
}

// Send enqueues exactly one packet of 1..MAX_PAYLOAD bytes (INVALID
// otherwise), or returns AGAIN with no writes when the ring lacks space
// for it. It services the context first and requires both ends UP.
func (p *Endpoint) Send(payload []byte) Result {
	if p == nil || len(payload) < MIN_PAYLOAD || len(payload) > MAX_PAYLOAD {
		return INVALID
	}
	length := uint32(len(payload))
	if r := p.Service(); r != OK {
		return r
	}
	bytes := RecordBytes(length)
	if p.txFree < bytes {
		p.diag.TxFull++
		return AGAIN
	}
	s := p.scratch[:bytes]
	for i := range s {
		s[i] = 0
	}
	putLE32(s[R_MAGIC:], RECORD_MAGIC)
	putLE32(s[R_FORMAT:], length|
		TYPE_PACKET<<FORMAT_TYPE_SHIFT|
		RECORD_VERSION<<FORMAT_VERSION_SHIFT)
	putLE32(s[R_SEQUENCE:], p.txSeq)
	for i := 0; i < 4; i++ {
		putLE32(s[R_SESSION+i*4:], p.hostNonce[i])
	}
	copy(s[HEADER_BYTES:], payload)
	putLE32(s[R_CRC:], recordCRC(s))
	base := p.sel(H2G_BASE, G2H_BASE)
	p.ringWrite(base, p.txHead, s, bytes)
	p.drain()
	// a failure here leaves only unpublished data in free space
	if r := p.Service(); r != OK {
		return r
	}
	head := (p.txHead + bytes) % RING_BYTES
	p.wr(p.sel(H_TX_HEAD, G_TX_HEAD), head)
	p.drain()
	p.txHead = head
	p.txFree -= bytes
	p.txSeq++
	p.diag.TxPackets++
	p.diag.TxBytes += uint64(length)
	if p.txFree < RecordBytes(MIN_PAYLOAD) {
		p.ready &^= READY_WRITE
	}
	return OK
}

// Recv copies and verifies one record into buf before returning its credit,
// it returns the payload length and OK, AGAIN when the ring is empty, or the
// required length and SHORT (nothing consumed) when buf is smaller than the
// payload; any other result has length 0. A nil buf queries the next
// length via SHORT. Integrity and state faults discard the scratch copy,
// never the credit, and never expose partial payload in buf.
func (p *Endpoint) Recv(buf []byte) (int, Result) {
	if p == nil {
		return 0, INVALID
	}
	capacity := uint32(math.MaxUint32)
	if uint64(len(buf)) < math.MaxUint32 {
		capacity = uint32(len(buf))
	}
	if r := p.Service(); r != OK {
		return 0, r
	}
	length, bytes, r := p.peek()
	if r == AGAIN {
		p.diag.RxEmpty++
		return 0, r
	}
	if r != OK {
		return 0, r
	}
	if capacity < length {
		p.diag.RxShort++
		return int(length), SHORT
	}
	base := p.sel(G2H_BASE, H2G_BASE)
	s := p.scratch[:bytes]
	p.ringRead(base, p.rxTail, s, bytes)
	if getLE32(s[R_MAGIC:]) != RECORD_MAGIC ||
		getLE32(s[R_FORMAT:]) != (length|
			TYPE_PACKET<<FORMAT_TYPE_SHIFT|
			RECORD_VERSION<<FORMAT_VERSION_SHIFT) {
		return 0, p.fail(FAULT_HEADER, true)
	}
	if getLE32(s[R_SEQUENCE:]) != p.rxSeq {
		return 0, p.fail(FAULT_SEQUENCE, true)
	}
	for i := 0; i < 4; i++ {
		if getLE32(s[R_SESSION+i*4:]) != p.hostNonce[i] {
			return 0, p.fail(FAULT_IDENTITY, true)
		}
	}
	if getLE32(s[R_CRC:]) != recordCRC(s) {
		return 0, p.fail(FAULT_CRC, true)
	}
	for _, c := range s[HEADER_BYTES+length:] {
		if c != 0 {
			return 0, p.fail(FAULT_HEADER, true)
		}
	}
	if r := p.Service(); r != OK {
		return 0, r
	}
	copy(buf, s[HEADER_BYTES:HEADER_BYTES+length])
	p.order()
	tail := (p.rxTail + bytes) % RING_BYTES
	p.wr(p.sel(H_RX_TAIL, G_RX_TAIL), tail)
	p.drain()
	p.rxTail = tail
	p.rxUsed -= bytes
	p.rxSeq++
	p.diag.RxPackets++
	p.diag.RxBytes += uint64(length)
	if p.rxUsed == 0 {
		p.ready &^= READY_READ
	}
	return int(length), OK
}

// Readiness services the context and returns the READY_* mask: READ for a
// complete structurally valid next record (CRC is checked by Recv only),
// WRITE if a next payload of length next fits and both ends are UP,
// ERROR|HUP on fault, HUP on quiesce, otherwise zero. Use next = 1 for
// "some packet fits".
func (p *Endpoint) Readiness(next int) uint32 {
	r := p.Service()
	if p == nil {
		return READY_ERROR | READY_HUP
	}
	if r != OK {
		return p.ready
	}
	p.ready &^= READY_WRITE
	if next >= MIN_PAYLOAD && next <= MAX_PAYLOAD &&
		p.txFree >= RecordBytes(uint32(next)) {
		p.ready |= READY_WRITE
	}
	return p.ready
}

// Status returns a local snapshot (no mailbox access), call Service first
// for a fresh view.
func (p *Endpoint) Status() (s Status) {
	if p == nil {
		return
	}
	s.LocalState = p.localState
	s.PeerState = p.peerState
	s.FaultReason = p.diag.FaultReason
	s.Ready = p.ready
	s.TxFree = p.txFree
	s.RxUsed = p.rxUsed
	s.TxSequence = p.txSeq
	s.RxSequence = p.rxSeq
	s.FirmwareID = p.fwID
	s.HostNonce = p.hostNonce
	s.GuestBootID = p.guestID
	return
}

// Diag returns the local counters (no mailbox access).
func (p *Endpoint) Diag() (d Diag) {
	if p != nil {
		d = p.diag
	}
	return
}
