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
)

// PP represents the privilege level of an ESR, encoded in bits 31:30 of its
// address.
type PP uint8

// Privilege levels.
const (
	U     PP = 0 // user
	S     PP = 1 // supervisor
	Debug PP = 2 // debug hardware (service processor)
	M     PP = 3 // machine
)

// String returns the privilege level as spelled by the et-platform headers
// (U, S, D, M).
func (p PP) String() string {
	if p > M {
		return fmt.Sprintf("PP(%d)", uint8(p))
	}

	return "USDM"[p : p+1]
}

// Region base addresses.
const (
	// Base is the ESR region base address (size 4 GiB).
	Base = 0x1_0000_0000
	// SCPBase is the shire scratchpad (SCP) window base address, 8 MiB
	// per shire.
	SCPBase = 0x8000_0000
)

// Special shire ids, firmware conventions (master and spare) and ESR
// identifiers of the non-minion shires.
const (
	ShireMaster = 32  // default master shire (OTP)
	ShireSpare  = 33  // spare shire
	ShireMem    = 232 // memshires 232-239
	ShirePCIe   = 253 // PCIe shire
	ShireIO     = 254 // I/O shire
	ShireLocal  = 255 // minion-local alias, meaningless outside a minion

	// Memshires is the number of memory shires.
	Memshires = 8
)

// Broadcast is the neighborhood or bank index which addresses all of them.
// Broadcast addresses are write-only (a read is an error) and broadcast
// writes can lose their response under concurrent traffic (ET-SoC-1 errata
// RTLMIN-2887, RTLMIN-6408), unicast should be preferred.
const Broadcast = 0xf

// Hart region debug register indices, for use with [Hart] at PP [Debug]
// (ETSOC1RM Table 15-73, et-platform debug_accessor.h). They are not in the
// register table: writes to the AX* registers and ABSCMD execute the program
// buffer on the (halted) hart.
const (
	HartNXDATA0    = 0xf0
	HartNXDATA1    = 0xf1
	HartAXDATA0    = 0xf2
	HartAXDATA1    = 0xf3
	HartAXPROGBUF0 = 0xf4
	HartAXPROGBUF1 = 0xf5
	HartNXPROGBUF0 = 0xf6
	HartNXPROGBUF1 = 0xf7
	HartABSCMD     = 0xf8
)

// Region selectors (address bits 21:20) and shire sub-regions (bits 19:17).
const (
	regionHart  = 0
	regionNeigh = 1
	regionShire = 3
	subBank     = 0
	subOther    = 2
)

func check(what string, v, max int) {
	if v < 0 || v > max {
		panic(fmt.Sprintf("esr: invalid %s %d", what, v))
	}
}

func checkOff(off, size uint64) {
	if off >= size || off&7 != 0 {
		panic(fmt.Sprintf("esr: invalid offset %#x", off))
	}
}

func checkIndex(what string, v int) {
	if (v < 0 || v > 3) && v != Broadcast {
		panic(fmt.Sprintf("esr: invalid %s %d", what, v))
	}
}

func shireBase(pp PP, shire int) uint64 {
	check("pp", int(pp), int(M))
	check("shire", shire, 0xff)

	return Base | uint64(pp)<<30 | uint64(shire)<<22
}

// Hart returns the address of hart register reg (an index, the byte offset
// is reg<<3) of a hart, identified by its shire, minion (0-31 within the
// shire) and thread.
//
// Like all encoders it panics on out of range arguments.
func Hart(pp PP, shire, minion, thread int, reg uint64) uint64 {
	check("minion", minion, 31)
	check("thread", thread, 1)

	if reg > 0x1ff {
		panic(fmt.Sprintf("esr: invalid hart register %#x", reg))
	}

	return shireBase(pp, shire) | regionHart<<20 | uint64(minion)<<13 | uint64(thread)<<12 | reg<<3
}

// Neigh returns the address of a neighborhood register at byte offset off.
// The neighborhood index is 0-3 or [Broadcast].
func Neigh(pp PP, shire, neigh int, off uint64) uint64 {
	checkIndex("neighborhood", neigh)
	checkOff(off, 1<<16)

	return shireBase(pp, shire) | regionNeigh<<20 | uint64(neigh)<<16 | off
}

// Bank returns the address of a shire cache bank register at byte offset off.
// The bank index is 0-3 or [Broadcast].
func Bank(pp PP, shire, bank int, off uint64) uint64 {
	checkIndex("bank", bank)
	checkOff(off, 1<<13)

	return shireBase(pp, shire) | regionShire<<20 | subBank<<17 | uint64(bank)<<13 | off
}

// Other returns the address of a shire other register at byte offset off.
func Other(pp PP, shire int, off uint64) uint64 {
	checkOff(off, 1<<17)

	return shireBase(pp, shire) | regionShire<<20 | subOther<<17 | off
}

// Mem returns the address of a memshire (0-7) register at byte offset off
// through the [Debug] privilege slice, which holds most memshire registers.
func Mem(memshire int, off uint64) uint64 {
	return MemPP(Debug, memshire, off)
}

// MemPP returns the address of a memshire (0-7) register at byte offset off
// and privilege level pp (the DDRC scratch and performance monitor registers
// are M registers).
func MemPP(pp PP, memshire int, off uint64) uint64 {
	check("memshire", memshire, Memshires-1)
	checkOff(off, 1<<22)

	return shireBase(pp, ShireMem+memshire) | off
}

// SCP returns the address of byte offset off of the scratchpad window of a
// shire. The window is 8 MiB, only the part covered by the shire cache SCP
// partition (sc_scp_cache_ctl) is backed.
func SCP(shire int, off uint64) uint64 {
	check("shire", shire, 0xff)

	if off >= 1<<23 {
		panic(fmt.Sprintf("esr: invalid SCP offset %#x", off))
	}

	return SCPBase | uint64(shire)<<23 | off
}

// Block represents an ESR block type.
type Block uint8

// ESR blocks.
const (
	BlockHart  Block = iota // per hart
	BlockNeigh              // per neighborhood
	BlockBank               // per shire cache bank
	BlockOther              // per shire
	BlockMem                // per memshire
)

var blockNames = [...]string{"hart", "neigh", "bank", "other", "mem"}

// String returns the block name (hart, neigh, bank, other, mem).
func (b Block) String() string {
	if int(b) >= len(blockNames) {
		return fmt.Sprintf("Block(%d)", uint8(b))
	}

	return blockNames[b]
}

// Loc represents a decoded ESR address.
type Loc struct {
	PP    PP
	Shire int // ESR shire id (memshires: ShireMem + memshire)
	Block Block

	Neigh  int // BlockNeigh: neighborhood (0-3 or Broadcast)
	Bank   int // BlockBank: bank (0-3 or Broadcast)
	Minion int // BlockHart: minion within the shire (0-31)
	Thread int // BlockHart: thread (0-1)

	// Off is the byte offset within the block instance (for BlockHart
	// the register index is Off>>3).
	Off uint64
}

// Decode decodes an ESR address, it returns false if the address is not
// 8-byte aligned, is outside the ESR region or falls in an undefined part of
// it.
func Decode(addr uint64) (l Loc, ok bool) {
	if addr < Base || addr-Base >= 1<<32 || addr&7 != 0 {
		return
	}

	l.PP = PP(addr >> 30 & 3)
	l.Shire = int(addr >> 22 & 0xff)

	if l.Shire >= ShireMem && l.Shire < ShireMem+Memshires {
		l.Block = BlockMem
		l.Off = addr & (1<<22 - 1)
		return l, true
	}

	switch addr >> 20 & 3 {
	case regionHart:
		m := int(addr >> 13 & 0x7f)

		if m > 31 {
			return Loc{}, false
		}

		l.Block = BlockHart
		l.Minion = m
		l.Thread = int(addr >> 12 & 1)
		l.Off = addr & 0xfff
	case regionNeigh:
		l.Block = BlockNeigh
		l.Neigh = int(addr >> 16 & 0xf)
		l.Off = addr & 0xffff

		if l.Neigh > 3 && l.Neigh != Broadcast {
			return Loc{}, false
		}
	case regionShire:
		switch addr >> 17 & 7 {
		case subBank:
			l.Block = BlockBank
			l.Bank = int(addr >> 13 & 0xf)
			l.Off = addr & 0x1fff

			if l.Bank > 3 && l.Bank != Broadcast {
				return Loc{}, false
			}
		case subOther:
			l.Block = BlockOther
			l.Off = addr & 0x1ffff
		default:
			return Loc{}, false
		}
	default:
		return Loc{}, false
	}

	return l, true
}

// Addr encodes a location back into its ESR address.
func (l Loc) Addr() uint64 {
	switch l.Block {
	case BlockHart:
		return Hart(l.PP, l.Shire, l.Minion, l.Thread, l.Off>>3)
	case BlockNeigh:
		return Neigh(l.PP, l.Shire, l.Neigh, l.Off)
	case BlockBank:
		return Bank(l.PP, l.Shire, l.Bank, l.Off)
	case BlockOther:
		return Other(l.PP, l.Shire, l.Off)
	case BlockMem:
		return MemPP(l.PP, l.Shire-ShireMem, l.Off)
	}

	panic("esr: invalid block")
}

// Reg returns the register at the location, or nil if the table has none
// (see [Find]).
func (l Loc) Reg() *Reg {
	return Find(l.Block, l.PP, l.Off)
}

// String returns the location in the form
// "pp=3 shire=3 bank=2 off=0x18".
func (l Loc) String() string {
	s := fmt.Sprintf("pp=%d shire=%d ", l.PP, l.Shire)

	switch l.Block {
	case BlockHart:
		s += fmt.Sprintf("minion=%d thread=%d reg=%#x", l.Minion, l.Thread, l.Off>>3)
		return s
	case BlockNeigh:
		s += fmt.Sprintf("neigh=%d ", l.Neigh)
	case BlockBank:
		s += fmt.Sprintf("bank=%d ", l.Bank)
	case BlockOther:
		s += "other "
	case BlockMem:
		s += "mem "
	}

	return s + fmt.Sprintf("off=%#x", l.Off)
}
