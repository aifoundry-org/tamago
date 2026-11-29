// AI Foundry ET-SoC-1 Maxion PC<->MX packet mailbox (MXP) endpoint core
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package mxp

import (
	"bytes"
	"hash/crc32"
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// memPage is an in-memory mailbox page, counting accesses.
type memPage struct {
	b      [PAGE_BYTES]byte
	reads  int
	writes int
}

func (m *memPage) get(off uint32) uint32 {
	return getLE32(m.b[off:])
}

func (m *memPage) put(off uint32, v uint32) {
	putLE32(m.b[off:], v)
}

func (m *memPage) Read32(off uint32) uint32 {
	if off >= PAGE_BYTES || off&3 != 0 {
		panic("bad read")
	}
	m.reads++
	return m.get(off)
}

func (m *memPage) Write32(off uint32, v uint32) {
	if off >= PAGE_BYTES || off&3 != 0 {
		panic("bad write")
	}
	m.writes++
	m.put(off, v)
}

func (m *memPage) Order() {}
func (m *memPage) Drain() {}

// firmware initialization of a fresh page
func newPage(fw ID) *memPage {
	m := &memPage{}
	w := [16]uint32{PAGE_MAGIC, ABI_VERSION, PAGE_BYTES, META_BYTES,
		RING_BYTES, HEADER_BYTES, MAX_PAYLOAD, V1_FEATURES,
		fw[0], fw[1], fw[2], fw[3], H2G_BASE, G2H_BASE, GAP_BYTES, 0}
	for i, v := range w {
		m.put(uint32(i*4), v)
	}
	m.put(M_PAGE_FLAGS, PAGE_INITIALIZED)
	return m
}

var (
	fwID      = ID{0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476}
	hostNonce = ID{0x11111111, 0x22222222, 0x33333333, 0x44444444}
	guestID   = ID{0xaaaaaaaa, 0xbbbbbbbb, 0xcccccccc, 0xdddddddd}
)

func TestCRC32C(t *testing.T) {
	if c := CRC32C([]byte("123456789")); c != CRC32C_CHECK {
		t.Fatalf("check vector %#x", c)
	}
	if c := CRC32C(nil); c != 0 {
		t.Fatalf("empty %#x", c)
	}

	tab := crc32.MakeTable(crc32.Castagnoli)
	for i := range crcTable {
		if crcTable[i] != tab[i] {
			t.Fatalf("table[%d] %#x want %#x", i, crcTable[i], tab[i])
		}
	}

	r := rand.New(rand.NewSource(1))
	b := make([]byte, 2048)
	for n := 0; n < len(b); n += 1 + n/7 {
		r.Read(b[:n])
		if CRC32C(b[:n]) != crc32.Checksum(b[:n], tab) {
			t.Fatalf("length %d", n)
		}
	}

	// the record CRC treats the CRC word as zero
	r.Read(b[:64])
	c := recordCRC(b[:64])
	copy(b[R_CRC:R_CRC+4], []byte{0, 0, 0, 0})
	if c != CRC32C(b[:64]) {
		t.Fatal("record CRC")
	}
}

func TestRecordBytes(t *testing.T) {
	for _, v := range [][2]uint32{{0, 32}, {1, 36}, {3, 36}, {4, 36}, {5, 40},
		{1499, 1532}, {MAX_PAYLOAD, MAX_RECORD}} {
		if n := RecordBytes(v[0]); n != v[1] {
			t.Errorf("RecordBytes(%d) = %d, want %d", v[0], n, v[1])
		}
	}
	if MAX_USED != RING_BYTES-GAP_BYTES || RING_WORDS*4 != RING_BYTES ||
		H2G_BASE+RING_BYTES != G2H_BASE || G2H_BASE+RING_BYTES != PAGE_BYTES {
		t.Error("geometry")
	}
}

// up attaches both ends on a fresh page and negotiates the session.
func up(t *testing.T, guestFirst bool) (m *memPage, h, g *Endpoint) {
	m = newPage(fwID)
	h, g = &Endpoint{}, &Endpoint{}

	if guestFirst {
		if r := g.Attach(m, GUEST, guestID); r != OK {
			t.Fatalf("guest attach %v", r)
		}
		if r := g.Service(); r != NOT_UP {
			t.Fatalf("guest service %v", r)
		}
	}
	if r := h.Attach(m, HOST, hostNonce); r != OK {
		t.Fatalf("host attach %v", r)
	}
	if !guestFirst {
		if r := g.Attach(m, GUEST, guestID); r != OK {
			t.Fatalf("guest attach %v", r)
		}
	}
	if s := h.Status(); s.LocalState != STATE_OFFER {
		t.Fatalf("host state %d", s.LocalState)
	}

	// guest ACCEPT, host UP, guest UP, host sees UP
	for i, want := range [][2]Result{{NOT_UP, NOT_UP}, {OK, OK}} {
		if r := g.Service(); r != want[0] {
			t.Fatalf("step %d guest %v", i, r)
		}
		if r := h.Service(); r != want[1] {
			t.Fatalf("step %d host %v", i, r)
		}
	}

	for _, e := range []*Endpoint{h, g} {
		s := e.Status()
		if s.LocalState != STATE_UP || s.PeerState != STATE_UP ||
			s.FirmwareID != fwID || s.HostNonce != hostNonce ||
			s.GuestBootID != guestID || s.TxFree != MAX_USED ||
			s.Ready != READY_WRITE {
			t.Fatalf("status %+v", s)
		}
	}
	return
}

func exchange(t *testing.T, r *rand.Rand, tx, rx *Endpoint, n int) {
	buf := make([]byte, MAX_PAYLOAD)
	var q [][]byte

	for sent, recvd := 0, 0; recvd < n; {
		if sent < n && r.Intn(3) != 0 {
			p := make([]byte, 1+r.Intn(MAX_PAYLOAD))
			r.Read(p)
			switch res := tx.Send(p); res {
			case OK:
				q = append(q, p)
				sent++
			case AGAIN:
				if s := tx.Status(); s.TxFree >= RecordBytes(uint32(len(p))) {
					t.Fatalf("AGAIN with %d free for %d", s.TxFree, len(p))
				}
			default:
				t.Fatalf("send %v", res)
			}
			continue
		}

		l, res := rx.Recv(buf)
		switch res {
		case OK:
			if len(q) == 0 || !bytes.Equal(buf[:l], q[0]) {
				t.Fatalf("payload mismatch at %d", recvd)
			}
			q = q[1:]
			recvd++
		case AGAIN:
			if len(q) != 0 {
				t.Fatal("AGAIN with queued records")
			}
		default:
			t.Fatalf("recv %v", res)
		}
	}
}

func TestLoopback(t *testing.T) {
	for _, guestFirst := range []bool{false, true} {
		_, h, g := up(t, guestFirst)
		r := rand.New(rand.NewSource(2))

		exchange(t, r, h, g, 2000)
		exchange(t, r, g, h, 2000)

		for _, e := range []*Endpoint{h, g} {
			d := e.Diag()
			s := e.Status()
			if d.TxPackets != 2000 || d.RxPackets != 2000 ||
				s.TxSequence != 2000 || s.RxSequence != 2000 ||
				d.Faults != 0 {
				t.Fatalf("diag %+v status %+v", d, s)
			}
		}
	}
}

func TestFullShortReady(t *testing.T) {
	m, h, g := up(t, false)
	p := make([]byte, MAX_PAYLOAD)

	// one full record fits once (1532 of 1788), a second does not
	if r := h.Send(p); r != OK {
		t.Fatal(r)
	}
	w := m.writes
	if r := h.Send(p); r != AGAIN {
		t.Fatal(r)
	}
	if m.writes != w {
		t.Fatal("full ring send wrote the page")
	}
	if rd := h.Readiness(MAX_PAYLOAD); rd != 0 {
		t.Fatalf("readiness %#x", rd)
	}
	if rd := h.Readiness(1); rd != READY_WRITE {
		t.Fatalf("readiness %#x", rd)
	}
	if rd := g.Readiness(1); rd != READY_READ|READY_WRITE {
		t.Fatalf("readiness %#x", rd)
	}

	// length query and short buffer consume nothing
	if l, r := g.Recv(nil); r != SHORT || l != MAX_PAYLOAD {
		t.Fatal(l, r)
	}
	if l, r := g.Recv(make([]byte, 100)); r != SHORT || l != MAX_PAYLOAD {
		t.Fatal(l, r)
	}
	if l, r := g.Recv(make([]byte, MAX_PAYLOAD)); r != OK || l != MAX_PAYLOAD {
		t.Fatal(l, r)
	}
	if l, r := g.Recv(make([]byte, MAX_PAYLOAD)); r != AGAIN || l != 0 {
		t.Fatal(l, r)
	}
	if d := g.Diag(); d.RxShort != 2 || d.RxEmpty != 1 || d.RxPackets != 1 {
		t.Fatalf("%+v", d)
	}
	if r := h.Send(p); r != OK {
		t.Fatal(r)
	}
}

func TestInvalid(t *testing.T) {
	var e Endpoint
	m := newPage(fwID)

	if r := e.Service(); r != INVALID {
		t.Fatal(r)
	}
	if r := e.Shutdown(); r != INVALID {
		t.Fatal(r)
	}
	if r := e.Attach(m, HOST, ID{}); r != INVALID {
		t.Fatal(r)
	}
	if r := e.Attach(nil, HOST, hostNonce); r != INVALID {
		t.Fatal(r)
	}
	if r := e.Attach(m, 2, hostNonce); r != INVALID {
		t.Fatal(r)
	}
	if m.reads != 0 || m.writes != 0 {
		t.Fatal("INVALID attach touched the page")
	}

	_, h, _ := up(t, false)
	if r := h.Send(nil); r != INVALID {
		t.Fatal(r)
	}
	if r := h.Send(make([]byte, MAX_PAYLOAD+1)); r != INVALID {
		t.Fatal(r)
	}

	var p *Endpoint
	if r := p.Readiness(1); r != READY_ERROR|READY_HUP {
		t.Fatal(r)
	}
}

func TestFirmwareFault(t *testing.T) {
	m := newPage(fwID)
	m.put(M_FW_FAULT, 1)

	var e Endpoint
	if r := e.Attach(m, GUEST, guestID); r != FAULTED {
		t.Fatal(r)
	}
	if s := e.Status(); s.FaultReason != FAULT_FIRMWARE || s.Ready != READY_ERROR|READY_HUP {
		t.Fatalf("%+v", s)
	}
	if m.writes != 0 {
		t.Fatal("failed preflight wrote the page")
	}
}

func TestCorruptCRC(t *testing.T) {
	m, h, g := up(t, false)

	if r := h.Send([]byte("hello, world")); r != OK {
		t.Fatal(r)
	}
	m.b[H2G_BASE+HEADER_BYTES] ^= 1

	buf := make([]byte, MAX_PAYLOAD)
	if l, r := g.Recv(buf); r != FAULTED || l != 0 || buf[0] != 0 {
		t.Fatal(l, r)
	}
	if s := g.Status(); s.FaultReason != FAULT_CRC || s.LocalState != STATE_FAULT {
		t.Fatalf("%+v", s)
	}
	if m.get(G_FAULT) != FAULT_CRC || m.get(G_STATE) != STATE_FAULT || m.get(G_RX_TAIL) != 0 {
		t.Fatal("guest fault not published, or credit returned")
	}
	if r := h.Service(); r != FAULTED {
		t.Fatal(r)
	}
	if s := h.Status(); s.FaultReason != FAULT_PEER || m.get(H_FAULT) != FAULT_PEER {
		t.Fatalf("%+v", s)
	}
}

func TestShutdown(t *testing.T) {
	m, h, g := up(t, false)

	if r := h.Shutdown(); r != OK {
		t.Fatal(r)
	}
	if r := h.Shutdown(); r != OK {
		t.Fatal(r)
	}
	if m.get(H_STATE) != STATE_QUIESCING {
		t.Fatal("QUIESCING not published")
	}
	if r := g.Service(); r != NOT_UP {
		t.Fatal(r)
	}
	if rd := g.Readiness(1); rd != READY_HUP {
		t.Fatalf("%#x", rd)
	}
	if s := g.Status(); s.LocalState != STATE_QUIESCING || s.PeerState != STATE_QUIESCING {
		t.Fatalf("%+v", s)
	}
	if r := g.Send([]byte{1}); r != NOT_UP {
		t.Fatal(r)
	}
}

func TestSequenceWrap(t *testing.T) {
	_, h, g := up(t, false)
	h.txSeq, g.rxSeq = 0xfffffffe, 0xfffffffe

	exchange(t, rand.New(rand.NewSource(3)), h, g, 5)
	if s := g.Status(); s.RxSequence != 3 {
		t.Fatalf("%+v", s)
	}
}

// atomicPage is a page shared by two goroutines, one word per access.
type atomicPage struct {
	w *[PAGE_BYTES / 4]uint32
}

func (a atomicPage) Read32(off uint32) uint32     { return atomic.LoadUint32(&a.w[off/4]) }
func (a atomicPage) Write32(off uint32, v uint32) { atomic.StoreUint32(&a.w[off/4], v) }
func (a atomicPage) Order()                       {}
func (a atomicPage) Drain()                       {}

// TestConcurrent runs host and guest on separate goroutines.
func TestConcurrent(t *testing.T) {
	const n = 5000

	m := newPage(fwID)
	page := atomicPage{new([PAGE_BYTES / 4]uint32)}
	for i := range page.w {
		page.w[i] = m.get(uint32(i * 4))
	}

	var wg sync.WaitGroup
	deadline := time.Now().Add(60 * time.Second)
	errs := make(chan string, 2)

	run := func(role Role, id ID, seed int64) {
		defer wg.Done()

		var e Endpoint
		r := rand.New(rand.NewSource(seed))
		peer := rand.New(rand.NewSource(seed ^ 1))
		buf := make([]byte, MAX_PAYLOAD)
		pkt := make([]byte, MAX_PAYLOAD)
		want := make([]byte, MAX_PAYLOAD)
		var res Result

		for res = e.Attach(page, role, id); res == AGAIN; res = e.Attach(page, role, id) {
		}
		if res != OK {
			errs <- "attach " + res.String()
			return
		}

		sent, recvd := 0, 0
		l := 1 + r.Intn(MAX_PAYLOAD)
		r.Read(pkt[:l])
		for sent < n || recvd < n {
			if time.Now().After(deadline) {
				errs <- "timeout"
				return
			}
			if sent < n {
				switch res = e.Send(pkt[:l]); res {
				case OK:
					sent++
					l = 1 + r.Intn(MAX_PAYLOAD)
					r.Read(pkt[:l])
				case AGAIN, NOT_UP:
				default:
					errs <- "send " + res.String()
					return
				}
			}
			k, res := e.Recv(buf)
			switch res {
			case OK:
				wl := 1 + peer.Intn(MAX_PAYLOAD)
				peer.Read(want[:wl])
				if !bytes.Equal(buf[:k], want[:wl]) {
					errs <- "payload mismatch"
					return
				}
				recvd++
			case AGAIN, NOT_UP:
			default:
				errs <- "recv " + res.String()
				return
			}
		}
	}

	// host seed 10, guest seed 11: each verifies the other's stream
	wg.Add(2)
	go run(HOST, hostNonce, 10)
	go run(GUEST, guestID, 11)
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
}
