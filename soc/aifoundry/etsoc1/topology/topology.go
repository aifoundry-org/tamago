// AI Foundry ET-SoC-1 topology
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

// Package topology describes the static hierarchy of the AI Foundry
// ET-SoC-1: minion shires, neighborhoods, quads, minions and hardware threads
// (harts), the agents outside the minion array and the designed cache
// geometry.
//
// The package performs no hardware access, every value is a design constant
// (ETSOC1RM, the ET-SoC-1 datasheet and the et-platform firmware sources).
// Live configuration (present shires, enabled threads, cache partitions) must
// be read from the hardware, see package etsoc1/esr.
//
// Hierarchy naming follows the shire/neigh/quad/minion/hart convention, with
// shires named by virtual id (the id answered in ESR, SCP and hart-id
// space after the NoC remap performed by the service processor firmware):
//
//	chip
//	`-- shire 0..33        4 neighborhoods, 4 MiB shire cache
//	    `-- neigh 0..3     8 minions, 32 KiB instruction cache
//	        `-- quad 0..1  4 minions, L0 instruction cache
//	            `-- minion 4 KiB L1 data cache
//	                `-- hart 0..1
//
// Minions are numbered within their shire (0-31), so that
// mhartid = 64*shire + 2*minion + thread.
//
// This package is only meant to be used with `GOOS=tamago GOARCH=riscv64` as
// supported by the TamaGo framework for bare metal Go, see
// https://github.com/usbarmory/tamago, though it has no platform
// dependencies.
package topology

import (
	"fmt"
)

// Designed hierarchy counts.
const (
	Shires           = 34
	NeighsPerShire   = 4
	QuadsPerNeigh    = 2
	MinionsPerQuad   = 4
	MinionsPerNeigh  = QuadsPerNeigh * MinionsPerQuad
	MinionsPerShire  = NeighsPerShire * MinionsPerNeigh
	ThreadsPerMinion = 2
	HartsPerShire    = MinionsPerShire * ThreadsPerMinion

	Neighs  = Shires * NeighsPerShire
	Quads   = Neighs * QuadsPerNeigh
	Minions = Shires * MinionsPerShire
	Harts   = Minions * ThreadsPerMinion
)

// Agents outside the minion array.
const (
	// Maxions is the number of ET-Maxion (rv64gc) cores in the I/O shire.
	Maxions = 4
	// Memshires is the number of memory shires (2 LPDDR4X controllers each).
	Memshires = 8
	// MeshStops is the number of NoC mesh stops (34 minion shires, PCIe
	// shire, I/O shire and 8 memshires).
	MeshStops = Shires + 2 + Memshires
)

// Special shire ids, firmware conventions (master and spare) and ESR
// identifiers of the non-minion shires.
const (
	ShireMaster = 32
	ShireSpare  = 33
	ShireMem    = 232 // memshires 232-239
	ShirePCIe   = 253
	ShireIO     = 254
	ShireLocal  = 255 // minion-local alias
)

// Designed cache geometry in bytes.
const (
	L1DSize    = 4 << 10 // per minion: 16 sets x 4 ways x 64 B
	L1DSets    = 16
	L1DWays    = 4
	LineSize   = 64
	ICacheSize = 32 << 10 // per neighborhood

	ShireCacheSize  = 4 << 20 // per shire: 4 banks
	ShireCacheBanks = 4
	SubBanks        = 4
	BankSets        = 1024
	BankWays        = 4

	// Default shire cache partition (sets per bank) as programmed by the
	// service processor firmware: SCP 2.5 MiB, L2 0.5 MiB, L3 1 MiB.
	DefaultSCPSets = 640
	DefaultL2Sets  = 128
	DefaultL3Sets  = 256

	// IOCacheSize is the I/O shire cache size, used entirely as the
	// ET-Maxion L2.
	IOCacheSize = 4 << 20
)

// PartitionBytes returns the shire-wide size of a cache partition of n sets
// per bank.
func PartitionBytes(sets int) int {
	return sets * ShireCacheBanks * SubBanks * BankWays * LineSize
}

// Role represents the stock firmware role of a shire or hart.
type Role int

// Roles assigned by the stock et-platform firmware.
const (
	Compute Role = iota // WorkerMinion compute harts (CM)
	Master              // MasterMinion harts (MM)
	Spare               // parked spare shire
)

func (r Role) String() string {
	switch r {
	case Compute:
		return "compute"
	case Master:
		return "master"
	case Spare:
		return "spare"
	}

	return fmt.Sprintf("role(%d)", int(r))
}

// MasterMinions is the number of master shire minions running the
// MasterMinion firmware (minions 0-15, both threads, harts 2048-2079).
const MasterMinions = 16

// ShireRole returns the stock firmware role of a shire (by virtual id).
func ShireRole(shire int) Role {
	switch shire {
	case ShireMaster:
		return Master
	case ShireSpare:
		return Spare
	}

	return Compute
}

// HartRole returns the stock firmware role of a hart.
func HartRole(hart int) Role {
	l := Locate(hart)

	switch {
	case l.Shire == ShireSpare:
		return Spare
	case l.Shire == ShireMaster && l.Minion < MasterMinions:
		return Master
	}

	return Compute
}

// MasterThread returns the MasterMinion thread name of a hart, or the empty
// string for harts without a dedicated MasterMinion role.
func MasterThread(hart int) string {
	switch hart {
	case 2048:
		return "dispatcher"
	case 2049:
		return "spw"
	case 2050:
		return "sqw0"
	case 2052:
		return "sqw1"
	case 2051:
		return "sqw_hp0"
	case 2053:
		return "sqw_hp1"
	case 2054:
		return "kw0"
	case 2058:
		return "dmaw_read"
	case 2060:
		return "dmaw_write"
	case 2062:
		return "statw"
	}

	return ""
}

// Loc represents the position of a hart in the hierarchy.
type Loc struct {
	Shire  int // virtual shire id
	Neigh  int // neighborhood within the shire
	Quad   int // quad within the neighborhood
	Minion int // minion within the shire (0-31)
	Thread int // hart within the minion
}

// HartID returns the mhartid of a hierarchy position.
func HartID(shire, minion, thread int) int {
	return shire*HartsPerShire + minion*ThreadsPerMinion + thread
}

// Locate returns the hierarchy position of a hart id.
func Locate(hart int) (l Loc) {
	l.Shire = hart / HartsPerShire
	l.Minion = (hart % HartsPerShire) / ThreadsPerMinion
	l.Thread = hart % ThreadsPerMinion
	l.Neigh = l.Minion / MinionsPerNeigh
	l.Quad = (l.Minion % MinionsPerNeigh) / MinionsPerQuad
	return
}

// Hart returns the mhartid of a position.
func (l Loc) Hart() int {
	return HartID(l.Shire, l.Minion, l.Thread)
}

// Valid returns whether the position is within the designed hierarchy.
func (l Loc) Valid() bool {
	return l.Shire >= 0 && l.Shire < Shires &&
		l.Minion >= 0 && l.Minion < MinionsPerShire &&
		l.Thread >= 0 && l.Thread < ThreadsPerMinion &&
		l.Neigh == l.Minion/MinionsPerNeigh &&
		l.Quad == (l.Minion%MinionsPerNeigh)/MinionsPerQuad
}

// Path returns the name space path of a position, relative to the SoC root.
func (l Loc) Path() string {
	return fmt.Sprintf("shire/%d/neigh/%d/minion/%d/hart/%d", l.Shire, l.Neigh, l.Minion, l.Thread)
}

func (l Loc) String() string {
	return fmt.Sprintf("shire %d neigh %d quad %d minion %d thread %d", l.Shire, l.Neigh, l.Quad, l.Minion, l.Thread)
}

// ShireHartMask returns the bit of a hart in a shire hart mask (such as
// IPI_TRIGGER), the hart is identified by its shire-local minion and thread.
func ShireHartMask(minion, thread int) uint64 {
	return 1 << (minion*ThreadsPerMinion + thread)
}

// NeighHartMask returns the bit of a hart in a neighborhood hart mask (such
// as the debug module selections).
func NeighHartMask(minion, thread int) uint16 {
	return 1 << ((minion%MinionsPerNeigh)*ThreadsPerMinion + thread)
}
