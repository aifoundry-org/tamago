// AI Foundry ET-SoC-1 Maxion PC<->MX packet mailbox (MXP) endpoint core
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.
//
// Port of et-platform et-common-libs/include/transports/mxpacket/abi.h
// (GPL-2.0-only OR BSD-2-Clause), used under the BSD-2-Clause terms.

package mxp

// ABI v1 page geometry (abi.h).
const (
	ABI_VERSION    = 1
	PAGE_MAGIC     = 0x3150584d // serialized bytes "MXP1"
	RECORD_MAGIC   = 0x3152584d // serialized bytes "MXR1"
	PAGE_BYTES     = 4096
	META_BYTES     = 512
	RING_BYTES     = 1792
	RING_WORDS     = 448
	HEADER_BYTES   = 32
	MIN_PAYLOAD    = 1
	MAX_PAYLOAD    = 1500
	GAP_BYTES      = 4
	MAX_USED       = 1788
	MAX_RECORD     = 1532
	H2G_BASE       = 0x200
	G2H_BASE       = 0x900
	FEATURE_CRC32C = 0x00000001
	V1_FEATURES    = FEATURE_CRC32C
)

// Firmware-owned metadata words (byte offsets in the page).
const (
	M_MAGIC        = 0x000
	M_ABI          = 0x004
	M_PAGE_BYTES   = 0x008
	M_META_BYTES   = 0x00c
	M_RING_BYTES   = 0x010
	M_HEADER_BYTES = 0x014
	M_MAX_PAYLOAD  = 0x018
	M_FEATURES     = 0x01c
	M_FW_ID        = 0x020 // four words, little word first
	M_H2G_BASE     = 0x030
	M_G2H_BASE     = 0x034
	M_GAP_BYTES    = 0x038
	M_RESERVED     = 0x03c // zero
	M_PAGE_FLAGS   = 0x040 // firmware, one-shot publish
	M_HOST_MAP     = 0x044 // host, one-shot publish
	M_FW_FAULT     = 0x048 // firmware: zero -> terminal nonzero

	PAGE_INITIALIZED   = 1
	HOST_MAPPING_READY = 1
)

// Endpoint-owned words (byte offsets in the page).
const (
	H_STATE     = 0x080
	H_NONCE     = 0x084 // four words
	H_GUEST_ACK = 0x094 // four guest boot-ID words
	H_TX_HEAD   = 0x0a4 // H2G producer
	H_RX_TAIL   = 0x0a8 // G2H consumer
	H_FAULT     = 0x0ac
	G_STATE     = 0x0c0
	G_BOOT_ID   = 0x0c4 // four words
	G_HOST_ACK  = 0x0d4 // four host nonce words
	G_TX_HEAD   = 0x0e4 // G2H producer
	G_RX_TAIL   = 0x0e8 // H2G consumer
	G_FAULT     = 0x0ec
)

// Endpoint states.
const (
	STATE_DOWN      = 0
	STATE_OFFER     = 1 // host only
	STATE_ACCEPT    = 2 // guest only
	STATE_UP        = 3
	STATE_QUIESCING = 4 // terminal; requires cold recovery
	STATE_FAULT     = 5 // terminal; requires cold recovery
)

// Fault reasons.
const (
	FAULT_NONE     = 0
	FAULT_METADATA = 1
	FAULT_STATE    = 2
	FAULT_IDENTITY = 3
	FAULT_OFFSET   = 4
	FAULT_HEADER   = 5
	FAULT_CRC      = 6
	FAULT_SEQUENCE = 7
	FAULT_PEER     = 8
	FAULT_INITIAL  = 9
	FAULT_FIRMWARE = 10
)

// Record header offsets, relative to the ring cursor (all wrap modulo
// RING_BYTES).
const (
	R_MAGIC    = 0
	R_FORMAT   = 4 // bits 0..15 length, 16..23 type, 24..31 version
	R_SEQUENCE = 8
	R_CRC      = 12
	R_SESSION  = 16 // four host nonce words

	RECORD_VERSION       = 1
	TYPE_PACKET          = 1
	FORMAT_LENGTH_MASK   = 0x0000ffff
	FORMAT_TYPE_SHIFT    = 16
	FORMAT_VERSION_SHIFT = 24

	CRC32C_POLY    = 0x82f63b78 // reflected Castagnoli
	CRC32C_INITIAL = 0xffffffff
	CRC32C_XOROUT  = 0xffffffff
	CRC32C_CHECK   = 0xe3069283 // ASCII "123456789"
)

var stateNames = [...]string{
	STATE_DOWN:      "down",
	STATE_OFFER:     "offer",
	STATE_ACCEPT:    "accept",
	STATE_UP:        "up",
	STATE_QUIESCING: "quiescing",
	STATE_FAULT:     "fault",
}

var faultNames = [...]string{
	FAULT_NONE:     "none",
	FAULT_METADATA: "metadata",
	FAULT_STATE:    "state",
	FAULT_IDENTITY: "identity",
	FAULT_OFFSET:   "offset",
	FAULT_HEADER:   "header",
	FAULT_CRC:      "crc",
	FAULT_SEQUENCE: "sequence",
	FAULT_PEER:     "peer",
	FAULT_INITIAL:  "initial",
	FAULT_FIRMWARE: "firmware",
}

// StateName returns the name of an endpoint state value ("?" if unknown).
func StateName(s uint32) string {
	if s < uint32(len(stateNames)) {
		return stateNames[s]
	}
	return "?"
}

// FaultName returns the name of a fault reason value ("?" if unknown).
func FaultName(f uint32) string {
	if f < uint32(len(faultNames)) {
		return faultNames[f]
	}
	return "?"
}
