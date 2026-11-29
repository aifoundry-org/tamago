// AI Foundry ET-SoC-1 ESR register database generator
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

//go:build ignore

// gen.go generates regs_gen.go from the Semifore generated register headers
// of the et-platform etsoc-hal (etsoc-hal/include/hwinc):
//
//	etsoc_neigh_esr.h        neighborhood registers   (BlockNeigh)
//	etsoc_shire_cache_esr.h  shire cache bank         (BlockBank)
//	etsoc_shire_other_esr.h  shire other              (BlockOther)
//	etsoc_mem_shire_esr.h    memshire                 (BlockMem, +0x000)
//	etsoc_ddr_controller.h   memshire DDRC            (BlockMem, +0x200)
//	shire_esr_pp.h           privilege (PP) of each register
//	shire_esr.h              full address map, used as a cross-check
//
// Usage:
//
//	go run gen.go -hwinc <et-platform>/etsoc-hal/include/hwinc -rev <commit>
//
// The generator fails if a register has no PP, if a register address does not
// match the full address map in shire_esr.h, or if the address map holds a
// register the block headers do not describe.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"go/format"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type source struct {
	file   string // header file name
	map_   string // Semifore addressmap name
	block  string // Go block constant
	base   uint64 // offset of the addressmap within the block
	ppKey  string // shire_esr_pp.h group prefix
	mapKey string // shire_esr.h group prefix (after SHIRE_ESR_<P>_)
}

var sources = []source{
	{"etsoc_neigh_esr.h", "etsoc_neigh_esr", "BlockNeigh", 0, "MINSHIRE_NEIGH", "MINSHIRE_NEIGH"},
	{"etsoc_shire_cache_esr.h", "etsoc_shire_cache_esr", "BlockBank", 0, "MINSHIRE_BANK", "MINSHIRE_BANK"},
	{"etsoc_shire_other_esr.h", "etsoc_shire_other_esr", "BlockOther", 0, "MINSHIRE_OTHER", "MINSHIRE_OTHER"},
	{"etsoc_mem_shire_esr.h", "etsoc_mem_shire_esr", "BlockMem", 0, "MEMSHIRE_MEMSHIRE_ESR", "MEMSHIRE_MEMSHIRE_ESR"},
	{"etsoc_ddr_controller.h", "etsoc_ddr_controller_esr", "BlockMem", 0x200, "MEMSHIRE_DDRC_ESR", "MEMSHIRE_DDRC_ESR"},
}

// block base within a shire (or memshire) ESR window, as in shire_esr.h
var blockBase = map[string]uint64{
	"BlockNeigh": 1 << 20,
	"BlockBank":  3 << 20,
	"BlockOther": 3<<20 | 2<<17,
	"BlockMem":   232 << 22,
}

var blockOrder = map[string]int{"BlockNeigh": 1, "BlockBank": 2, "BlockOther": 3, "BlockMem": 4}

var ppLetters = "USDM" // PP 0-3 as spelled in shire_esr_pp.h and shire_esr.h

type field struct {
	name     string
	msb, lsb int
}

type view struct {
	name   string
	fields []field
}

type reg struct {
	name      string // as in the header
	block     string
	off       uint64
	pp        int
	read      bool
	write     bool
	reset     uint64
	resetMask uint64
	writeMask uint64
	fields    []field
	views     []view
	union     bool
}

var defRE = regexp.MustCompile(`^#define\s+([A-Za-z0-9_]+)\s+(0x[0-9a-fA-F]+|[0-9]+)(?:u|ul|ull)?\s*$`)

func readDefines(path string) (map[string]uint64, []string) {
	f, err := os.Open(path)

	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	defs := make(map[string]uint64)
	var comments []string

	s := bufio.NewScanner(f)

	for s.Scan() {
		l := strings.TrimSpace(s.Text())

		if m := defRE.FindStringSubmatch(l); m != nil {
			v, err := strconv.ParseUint(m[2], 0, 64)

			if err != nil {
				log.Fatalf("%s: %s: %v", path, l, err)
			}

			defs[m[1]] = v
		} else if strings.HasPrefix(l, "/*") && strings.HasSuffix(l, "*/") {
			comments = append(comments, strings.TrimSpace(l[2:len(l)-2]))
		}
	}

	if err := s.Err(); err != nil {
		log.Fatal(err)
	}

	return defs, comments
}

func macro(parts ...string) string {
	return strings.ToUpper(strings.Join(parts, "_"))
}

func must(defs map[string]uint64, name string) uint64 {
	v, ok := defs[name]

	if !ok {
		log.Fatalf("missing macro %s", name)
	}

	return v
}

// parse returns the registers of one block header.
func parse(dir string, src source) []*reg {
	defs, comments := readDefines(filepath.Join(dir, src.file))
	prefix := strings.ToUpper(src.map_)

	var regs []*reg
	byName := make(map[string]*reg)

	for _, c := range comments {
		kind, path, ok := strings.Cut(c, " member: ")

		if !ok {
			continue
		}

		path = strings.TrimSpace(path)

		switch {
		case (kind == "Register" || kind == "Union") && strings.HasPrefix(path, src.map_+"."):
			// top-level register or union: <map>.<name>
			name := strings.TrimPrefix(path, src.map_+".")
			m := macro(prefix, name)
			r := &reg{
				name:  name,
				block: src.block,
				off:   src.base + must(defs, m+"_BYTE_OFFSET"),
				read:  must(defs, m+"_READ_ACCESS") != 0,
				write: must(defs, m+"_WRITE_ACCESS") != 0,
				union: kind == "Union",
			}
			r.reset = defs[m+"_RESET_VALUE"]
			r.resetMask = defs[m+"_RESET_MASK"]
			r.writeMask = defs[m+"_WRITE_MASK"]

			if byName[name] != nil {
				log.Fatalf("%s: duplicate register %s", src.file, name)
			}

			byName[name] = r
			regs = append(regs, r)
		case kind == "Register" && strings.HasPrefix(path, src.map_+"::"):
			// union view: <map>::<union>.<view>
			u, v, _ := strings.Cut(strings.TrimPrefix(path, src.map_+"::"), ".")
			r := byName[u]

			if r == nil || !r.union {
				log.Fatalf("%s: view %s of unknown union", src.file, path)
			}

			r.views = append(r.views, view{name: v})
			r.writeMask |= defs[macro(prefix, u, v)+"_WRITE_MASK"]
		case kind == "Field" && strings.HasPrefix(path, src.map_+"::"):
			// <map>::<reg>.<field> or <map>::<union>::<view>.<field>
			owner, fname, _ := strings.Cut(strings.TrimPrefix(path, src.map_+"::"), ".")
			u, v, isView := strings.Cut(owner, "::")
			r := byName[u]

			if r == nil {
				log.Fatalf("%s: field %s of unknown register", src.file, path)
			}

			parts := []string{prefix, u}

			if isView {
				parts = append(parts, v)
			}

			m := macro(append(parts, fname)...)
			f := field{
				name: fname,
				msb:  int(must(defs, m+"_MSB")),
				lsb:  int(must(defs, m+"_LSB")),
			}

			if !isView {
				r.fields = append(r.fields, f)
				break
			}

			found := false

			for i := range r.views {
				if r.views[i].name == v {
					r.views[i].fields = append(r.views[i].fields, f)
					found = true
				}
			}

			if !found {
				log.Fatalf("%s: field %s of unknown view", src.file, path)
			}
		}
	}

	return regs
}

var ppRE = regexp.MustCompile(`^#define\s+SHIRE_ESR_([A-Z0-9_]+)_PP\s+([USDM])\s*$`)

// readPP returns shire_esr_pp.h as a map of key (e.g. MINSHIRE_NEIGH_MPROT)
// to PP letter.
func readPP(dir string) map[string]byte {
	b, err := os.ReadFile(filepath.Join(dir, "shire_esr_pp.h"))

	if err != nil {
		log.Fatal(err)
	}

	pp := make(map[string]byte)

	for _, l := range strings.Split(string(b), "\n") {
		if m := ppRE.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			pp[m[1]] = m[2][0]
		}
	}

	return pp
}

// instances returns one register per PP at which the header register is
// instantiated. A register present at several PPs (UC_Broadcast_*) is named
// with the PP suffix used by shire_esr_pp.h.
func instances(r *reg, src source, pp map[string]byte, used map[string]bool) (out []*reg) {
	key := src.ppKey + "_" + strings.ToUpper(r.name)

	if l, ok := pp[key]; ok {
		used[key] = true
		c := *r
		c.pp = strings.IndexByte(ppLetters, l)
		return []*reg{&c}
	}

	for i := 0; i < len(ppLetters); i++ {
		k := key + "_" + ppLetters[i:i+1]

		if l, ok := pp[k]; ok {
			if l != ppLetters[i] {
				log.Fatalf("%s: PP %c disagrees with suffix", k, l)
			}

			used[k] = true
			c := *r
			c.name = r.name + "_" + ppLetters[i:i+1]
			c.pp = i
			out = append(out, &c)
		}
	}

	if len(out) == 0 {
		log.Fatalf("%s: no PP in shire_esr_pp.h", key)
	}

	return
}

var mapRE = regexp.MustCompile(`^SHIRE_ESR_([USDM])_(MINSHIRE_(?:NEIGH|BANK|OTHER)|MEMSHIRE_(?:MEMSHIRE|DDRC)_ESR)_([A-Z0-9_]+)_BYTE_ADDRESS$`)

// crossCheck verifies the table against the full address map in shire_esr.h.
func crossCheck(dir string, regs []*reg) {
	defs, _ := readDefines(filepath.Join(dir, "shire_esr.h"))
	want := make(map[string]uint64) // "P group NAME" -> address

	for k, v := range defs {
		if m := mapRE.FindStringSubmatch(k); m != nil {
			want[m[1]+" "+m[2]+" "+m[3]] = v
		}
	}

	seen := make(map[string]bool)

	for _, r := range regs {
		group := ""

		for _, s := range sources {
			if s.block == r.block && (r.block != "BlockMem" || (r.off >= 0x200) == (s.base == 0x200)) {
				group = s.mapKey
			}
		}

		k := ppLetters[r.pp:r.pp+1] + " " + group + " " + strings.ToUpper(r.name)
		addr, ok := want[k]

		if !ok {
			log.Fatalf("%s: not in shire_esr.h", k)
		}

		if exp := uint64(r.pp)<<30 | blockBase[r.block] | r.off; addr != exp {
			log.Fatalf("%s: shire_esr.h address %#x, computed %#x", k, addr, exp)
		}

		seen[k] = true

		for _, v := range r.views {
			seen[k+"_"+strings.ToUpper(v.name)] = true
		}
	}

	for k := range want {
		if !seen[k] {
			log.Fatalf("%s: in shire_esr.h but not in the block headers", k)
		}
	}
}

func main() {
	hwinc := flag.String("hwinc", "", "path to etsoc-hal/include/hwinc")
	rev := flag.String("rev", "", "et-platform revision of the headers")
	out := flag.String("o", "regs_gen.go", "output file")
	flag.Parse()

	if *hwinc == "" || *rev == "" {
		flag.Usage()
		os.Exit(2)
	}

	pp := readPP(*hwinc)
	used := make(map[string]bool)
	var regs []*reg

	for _, src := range sources {
		for _, r := range parse(*hwinc, src) {
			if strings.HasPrefix(strings.ToLower(r.name), "dummy") {
				continue
			}

			regs = append(regs, instances(r, src, pp, used)...)
		}
	}

	for k := range pp {
		if strings.HasPrefix(k, "MINSHIRE_") || strings.HasPrefix(k, "MEMSHIRE_") {
			if !used[k] && !strings.Contains(k, "PLACEHOLDER") {
				log.Fatalf("%s: PP of a register the block headers do not describe", k)
			}
		}
	}

	crossCheck(*hwinc, regs)

	sort.Slice(regs, func(i, j int) bool {
		a, b := regs[i], regs[j]

		if a.block != b.block {
			return blockOrder[a.block] < blockOrder[b.block]
		}

		if a.pp != b.pp {
			return a.pp < b.pp
		}

		return a.off < b.off
	})

	names := make(map[string]bool)

	for _, r := range regs {
		n := strings.ToLower(r.name)

		if names[n] {
			log.Fatalf("%s: duplicate name", n)
		}

		names[n] = true
	}

	var b bytes.Buffer

	fmt.Fprintf(&b, `// Code generated by gen.go; DO NOT EDIT.

// This file is derived from the register headers in etsoc-hal/include/hwinc
// of the AI Foundry et-platform repository
// (https://github.com/aifoundry-org/et-platform),
// revision %s,
// which carry the following notice:
//
//	Copyright (c) 2025 Ainekko, Co.
//	SPDX-License-Identifier: Apache-2.0
//
// See the NOTICE file in this directory.

package esr

// regs is sorted by Block, PP and Off.
var regs = [...]Reg{
`, *rev)

	for _, r := range regs {
		fmt.Fprintf(&b, "{Name: %q, Block: %s, Off: %#x, PP: %s, Class: %s",
			strings.ToLower(r.name), r.block, r.off, []string{"U", "S", "Debug", "M"}[r.pp], class(r))

		if r.resetMask != 0 {
			fmt.Fprintf(&b, ", Reset: %#x, ResetMask: %#x", r.reset, r.resetMask)
		}

		if r.writeMask != 0 {
			fmt.Fprintf(&b, ", WriteMask: %#x", r.writeMask)
		}

		if len(r.fields) > 0 {
			fmt.Fprintf(&b, ", Fields: %s", fields(r.fields))
		}

		if len(r.views) > 0 {
			b.WriteString(", Views: []View{")

			for _, v := range r.views {
				fmt.Fprintf(&b, "{%q, %s},\n", strings.ToLower(v.name), fields(v.fields))
			}

			b.WriteString("}")
		}

		b.WriteString("},\n")
	}

	b.WriteString("}\n")

	src, err := format.Source(b.Bytes())

	if err != nil {
		os.Stdout.Write(b.Bytes())
		log.Fatal(err)
	}

	if err := os.WriteFile(*out, src, 0644); err != nil {
		log.Fatal(err)
	}

	log.Printf("%d registers", len(regs))
}

// class returns the access class implied by the header access flags, the
// hand-maintained overrides are applied at package initialization.
func class(r *reg) string {
	switch {
	case r.read && r.write:
		return "RW"
	case r.read:
		return "RO"
	case r.write:
		return "WO"
	}

	log.Fatalf("%s: neither readable nor writable", r.name)
	return ""
}

// fields formats a field list in ascending bit order.
func fields(f []field) string {
	sort.Slice(f, func(i, j int) bool { return f[i].lsb < f[j].lsb })

	var s []string

	for _, f := range f {
		s = append(s, fmt.Sprintf("{%q, %d, %d}", strings.ToLower(f.name), f.msb, f.lsb))
	}

	return "[]Field{" + strings.Join(s, ", ") + "}"
}
