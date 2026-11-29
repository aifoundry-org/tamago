// AI Foundry ET-SoC-1 ESR address map and register database
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package esr

import (
	"fmt"
	"sort"
	"strings"
)

// Class represents the access class of a register, which states who may
// access it and how (see also the minionfs design, §5.12).
type Class uint8

// Register classes.
const (
	// RO registers hold status or build configuration, they are never
	// written.
	RO Class = iota
	// RW registers are controls which affect only resources owned by
	// whoever writes them.
	RW
	// FW registers hold configuration owned by the firmware (BL2,
	// MachineMinion): they are readable but must be written only by an
	// agent which has taken ownership of the shire.
	FW
	// Cmd registers start an operation when written (index state
	// machine, IPIs, credits, prefetches, broadcasts), they must be
	// written only by code implementing that operation.
	Cmd
	// RC registers have read side effects, they must never be read.
	RC
	// Dbg registers are PP=2 registers, reachable by the debug hardware
	// (the service processor), whether another agent can access them is
	// implementation specific.
	Dbg
	// WO registers are write-only (a read is an error), writes start an
	// operation as for Cmd.
	WO
)

var classNames = [...]string{"ro", "rw", "fw", "cmd", "rc", "dbg", "wo"}

// String returns the class name (ro, rw, fw, cmd, rc, dbg, wo).
func (c Class) String() string {
	if int(c) >= len(classNames) {
		return fmt.Sprintf("Class(%d)", uint8(c))
	}

	return classNames[c]
}

// Field represents a register bit field.
type Field struct {
	Name     string
	MSB, LSB uint8
}

// Width returns the field width in bits.
func (f Field) Width() int {
	return int(f.MSB) - int(f.LSB) + 1
}

// Mask returns the mask of the field bits within the register.
func (f Field) Mask() uint64 {
	return (^uint64(0) >> (64 - f.Width())) << f.LSB
}

// Get returns the field value from register value v.
func (f Field) Get(v uint64) uint64 {
	return (v & f.Mask()) >> f.LSB
}

// Set returns register value v with the field set to x (truncated to the
// field width).
func (f Field) Set(v, x uint64) uint64 {
	return v&^f.Mask() | x<<f.LSB&f.Mask()
}

// View represents one of the alternative field layouts of a union register.
type View struct {
	Name   string
	Fields []Field
}

// Reg represents a register.
type Reg struct {
	// Name is the lower case register name.
	Name  string
	Block Block
	// Off is the byte offset within the block instance.
	Off   uint64
	PP    PP
	Class Class

	// Reset is the reset value of the bits in ResetMask, other bits have
	// no documented reset value.
	Reset     uint64
	ResetMask uint64
	// WriteMask is the mask of writable bits.
	WriteMask uint64

	// Fields is the register layout in ascending bit order, it is empty
	// for union registers.
	Fields []Field
	// Views are the alternative layouts of a union register (for
	// instance the RAM views of sc_idx_cop_sm_data0).
	Views []View

	// Unverified is set for registers whose read semantics are not
	// documented, see [Unverified].
	Unverified bool
}

// Regs returns all registers in the table, sorted by block, privilege and
// offset. The returned slice must not be modified.
func Regs() []Reg {
	return regs[:]
}

// Lookup returns the register by name (case insensitive), or nil.
func Lookup(name string) *Reg {
	for i := range regs {
		if strings.EqualFold(regs[i].Name, name) {
			return &regs[i]
		}
	}

	return nil
}

func less(a *Reg, b Block, pp PP, off uint64) bool {
	if a.Block != b {
		return a.Block < b
	}

	if a.PP != pp {
		return a.PP < pp
	}

	return a.Off < off
}

// Find returns the register at offset off of block b and privilege level pp,
// or nil. A register exists only at the address of its own privilege level,
// therefore matches are exact.
func Find(b Block, pp PP, off uint64) *Reg {
	i := sort.Search(len(regs), func(i int) bool {
		return !less(&regs[i], b, pp, off)
	})

	if i < len(regs) && regs[i].Block == b && regs[i].PP == pp && regs[i].Off == off {
		return &regs[i]
	}

	return nil
}

// InShire returns whether the register is instantiated in a shire (an ESR
// shire id): neighborhood registers exist in minion shires 0-33, bank and
// other registers also in the I/O shire, memshire registers in shires
// 232-239. The minion-local alias (ShireLocal) is reported as well, though it
// is meaningful only to minions.
//
// The result reflects the address map, not whether the shire is present on
// a given part.
func (r *Reg) InShire(shire int) bool {
	switch r.Block {
	case BlockNeigh:
		return shire >= 0 && shire <= ShireSpare || shire == ShireLocal
	case BlockBank, BlockOther:
		return shire >= 0 && shire <= ShireSpare || shire == ShireIO || shire == ShireLocal
	case BlockMem:
		return shire >= ShireMem && shire < ShireMem+Memshires
	}

	return false
}

// Addr returns the register address in a shire (an ESR shire id, ShireMem +
// n for memshire n). The index selects the neighborhood (BlockNeigh) or bank
// (BlockBank) and is ignored otherwise.
//
// Addr panics if the register is not instantiated in the shire (see
// [Reg.InShire]) or the index is out of range.
func (r *Reg) Addr(shire, idx int) uint64 {
	if !r.InShire(shire) {
		panic(fmt.Sprintf("esr: %s not in shire %d", r.Name, shire))
	}

	switch r.Block {
	case BlockNeigh:
		return Neigh(r.PP, shire, idx, r.Off)
	case BlockBank:
		return Bank(r.PP, shire, idx, r.Off)
	case BlockOther:
		return Other(r.PP, shire, r.Off)
	case BlockMem:
		return MemPP(r.PP, shire-ShireMem, r.Off)
	}

	panic("esr: invalid block")
}

// Readable returns whether the register may be read by a general purpose
// agent: it is false for RC (read side effects), WO and Dbg registers (the
// latter are readable by a debug engine, at PP=2).
//
// Unverified registers are readable, see [Reg.Unverified].
func (r *Reg) Readable() bool {
	switch r.Class {
	case RC, WO, Dbg:
		return false
	}

	return true
}

// Field returns the register field by name (case insensitive), for union
// registers the name is "view.field".
func (r *Reg) Field(name string) (Field, bool) {
	view, fname, isView := strings.Cut(name, ".")

	fields := r.Fields

	if isView {
		fields = nil

		for _, v := range r.Views {
			if strings.EqualFold(v.Name, view) {
				fields = v.Fields
			}
		}
	} else {
		fname = name
	}

	for _, f := range fields {
		if strings.EqualFold(f.Name, fname) {
			return f, true
		}
	}

	return Field{}, false
}

// Format returns register value v decoded, as a header line followed by one
// line per field:
//
//	sc_l2_cache_ctl 0x1c0f04018 pp=3 class=fw 0x0280008003ff0fff
//		esr_sc_l2_tag_mask 0xfff
//		...
//
// The address is omitted when addr is 0, union fields are prefixed by their
// view name.
func (r *Reg) Format(addr, v uint64) string {
	var b strings.Builder

	b.WriteString(r.Name)

	if addr != 0 {
		fmt.Fprintf(&b, " %#x", addr)
	}

	fmt.Fprintf(&b, " pp=%d class=%s 0x%016x\n", r.PP, r.Class, v)

	for _, f := range r.Fields {
		fmt.Fprintf(&b, "\t%s %#x\n", f.Name, f.Get(v))
	}

	for _, w := range r.Views {
		for _, f := range w.Fields {
			fmt.Fprintf(&b, "\t%s.%s %#x\n", w.Name, f.Name, f.Get(v))
		}
	}

	return b.String()
}
