// AI Foundry ET-SoC-1 ESR address map and register database
// https://github.com/usbarmory/tamago
//
// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package esr

import (
	"strings"
	"testing"
)

// worked examples of the minionfs design, Appendix A
func TestEncoders(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  uint64
		want uint64
	}{
		{"ABSCMD", Hart(Debug, 0, 0, 0, HartABSCMD), 0x1_8000_07c0},
		{"hactrl", Neigh(Debug, 0, 0, 0xff80), 0x1_8010_ff80},
		{"minion_boot", Neigh(M, 0, 0, 0x18), 0x1_c010_0018},
		{"sc_l3_shire_swizzle_ctl", Bank(M, 0, 0, 0), 0x1_c030_0000},
		{"sc_l2_cache_ctl", Bank(M, 3, 2, 0x18), 0x1_c0f0_4018},
		{"shire_config", Other(M, 3, 0x8), 0x1_c0f4_0008},
		{"and_or_treel1", Other(Debug, 0, 0x1ff80), 0x1_8035_ff80},
		{"fcc_credinc_0", Other(U, 0, 0xc0), 0x1_0034_00c0},
		{"ipi_trigger", Other(M, 0, 0x90), 0x1_c034_0090},
		{"uc_broadcast_data_u", Other(U, ShireLocal, 0x1fff0), 0x1_3ff5_fff0},
		{"ms_mem_ctl 0", Mem(0, 0), 0x1_ba00_0000},
		{"ms_mem_ctl 7", Mem(7, 0), 0x1_bbc0_0000},
		{"ddrc_scratch 0", MemPP(M, 0, 0x270), 0x1_fa00_0270},
		{"SCP", SCP(ShireMaster, 0x7740), 0x9000_7740},
		{"sc_perfmon_ctl_status U", Bank(U, 0, 0, 0xb8), 0x1_0030_00b8},
		{"shire_coop_mode", Other(S, 0, 0x290), 0x1_4034_0290},
		{"neigh broadcast", Neigh(M, 1, Broadcast, 0x20), 0x1_c05f_0020},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: got %#x, want %#x", tc.name, tc.got, tc.want)
		}
	}
}

func mustPanic(t *testing.T, name string, f func()) {
	t.Helper()

	defer func() {
		if recover() == nil {
			t.Errorf("%s: no panic", name)
		}
	}()

	f()
}

func TestEncoderPanics(t *testing.T) {
	mustPanic(t, "pp", func() { Other(PP(4), 0, 0) })
	mustPanic(t, "shire", func() { Other(M, 256, 0) })
	mustPanic(t, "minion", func() { Hart(M, 0, 32, 0, 0) })
	mustPanic(t, "thread", func() { Hart(M, 0, 0, 2, 0) })
	mustPanic(t, "hart reg", func() { Hart(M, 0, 0, 0, 0x200) })
	mustPanic(t, "neigh", func() { Neigh(M, 0, 4, 0) })
	mustPanic(t, "neigh off", func() { Neigh(M, 0, 0, 1<<16) })
	mustPanic(t, "bank", func() { Bank(M, 0, 14, 0) })
	mustPanic(t, "bank off", func() { Bank(M, 0, 0, 1<<13) })
	mustPanic(t, "other off", func() { Other(M, 0, 1<<17) })
	mustPanic(t, "misaligned", func() { Other(M, 0, 4) })
	mustPanic(t, "memshire", func() { Mem(8, 0) })
	mustPanic(t, "scp", func() { SCP(0, 1<<23) })
}

// HARTID = shire*64 + minion*2 + thread, Appendix A
func TestHartID(t *testing.T) {
	for _, tc := range []struct {
		shire, minion, thread, want int
	}{
		{32, 0, 0, 2048},
		{3, 12, 1, 217},
	} {
		l, ok := Decode(Hart(M, tc.shire, tc.minion, tc.thread, 0))

		if !ok {
			t.Fatalf("decode failed")
		}

		if id := l.Shire*64 + l.Minion*2 + l.Thread; id != tc.want {
			t.Errorf("hartid %d, want %d", id, tc.want)
		}
	}
}

func TestDecode(t *testing.T) {
	locs := []Loc{
		{PP: Debug, Shire: 0, Block: BlockHart, Minion: 0, Thread: 0, Off: HartABSCMD << 3},
		{PP: M, Shire: 33, Block: BlockHart, Minion: 31, Thread: 1, Off: 0xff8},
		{PP: M, Shire: 3, Block: BlockNeigh, Neigh: 2, Off: 0x20},
		{PP: U, Shire: ShireLocal, Block: BlockNeigh, Neigh: Broadcast, Off: 0x40},
		{PP: M, Shire: 3, Block: BlockBank, Bank: 2, Off: 0x18},
		{PP: S, Shire: ShireIO, Block: BlockBank, Bank: Broadcast, Off: 0x1ff8},
		{PP: M, Shire: 3, Block: BlockOther, Off: 0x8},
		{PP: Debug, Shire: 0, Block: BlockOther, Off: 0x1fff8},
		{PP: Debug, Shire: ShireMem, Block: BlockMem, Off: 0},
		{PP: M, Shire: ShireMem + 7, Block: BlockMem, Off: 0x3ffff8},
	}

	for _, l := range locs {
		got, ok := Decode(l.Addr())

		if !ok || got != l {
			t.Errorf("%v: decoded %v %v", l, got, ok)
		}
	}

	for _, addr := range []uint64{
		0,
		Base - 8,
		Base + 1<<32,
		Base + 4,             // misaligned
		Base | 2<<20,         // region 2
		Base | 3<<20 | 1<<17, // shire sub-region 1
		Base | 3<<20 | 4<<17, // shire sub-region 4
		Base | 1<<20 | 4<<16, // neighborhood 4
		Base | 3<<20 | 5<<13, // bank 5
		Base | 32<<13,        // minion 32
	} {
		if l, ok := Decode(addr); ok {
			t.Errorf("%#x: decoded %v", addr, l)
		}
	}
}

func TestTable(t *testing.T) {
	for i := range regs {
		r := &regs[i]

		if i > 0 && !less(&regs[i-1], r.Block, r.PP, r.Off) {
			t.Errorf("%s: duplicate or unsorted", r.Name)
		}

		if r.Name != strings.ToLower(r.Name) || strings.HasPrefix(r.Name, "dummy") {
			t.Errorf("%s: invalid name", r.Name)
		}

		if Lookup(r.Name) != r {
			t.Errorf("%s: duplicate name", r.Name)
		}

		if Find(r.Block, r.PP, r.Off) != r {
			t.Errorf("%s: not found", r.Name)
		}

		if r.Off&7 != 0 || r.Block == BlockHart {
			t.Errorf("%s: invalid location", r.Name)
		}

		if r.PP == Debug && r.Class != Dbg || r.PP != Debug && r.Class == Dbg {
			t.Errorf("%s: invalid class %s", r.Name, r.Class)
		}

		if len(r.Fields) == 0 && len(r.Views) == 0 {
			t.Errorf("%s: no fields", r.Name)
		}

		checkFields(t, r.Name, r.Fields)

		for _, v := range r.Views {
			checkFields(t, r.Name+"."+v.Name, v.Fields)
		}

		shire := 0

		if r.Block == BlockMem {
			shire = ShireMem
		}

		if l, ok := Decode(r.Addr(shire, 0)); !ok || l.Reg() != r {
			t.Errorf("%s: address does not decode", r.Name)
		}
	}
}

func checkFields(t *testing.T, name string, fields []Field) {
	var used uint64

	for _, f := range fields {
		if f.MSB > 63 || f.LSB > f.MSB {
			t.Errorf("%s.%s: invalid bits %d:%d", name, f.Name, f.MSB, f.LSB)
			continue
		}

		if used&f.Mask() != 0 {
			t.Errorf("%s.%s: overlapping field", name, f.Name)
		}

		used |= f.Mask()
	}
}

func TestSpotChecks(t *testing.T) {
	for _, tc := range []struct {
		name  string
		block Block
		pp    PP
		off   uint64
		class Class
	}{
		{"minion_feature", BlockOther, M, 0x0, FW},
		{"shire_config", BlockOther, M, 0x8, FW},
		{"thread1_disable", BlockOther, M, 0x10, FW},
		{"shire_cache_build_config", BlockOther, M, 0x18, RO},
		{"shire_cache_revision_id", BlockOther, M, 0x20, RO},
		{"ipi_trigger", BlockOther, M, 0x90, Cmd},
		{"thread0_disable", BlockOther, M, 0x240, FW},
		{"shire_coop_mode", BlockOther, S, 0x290, FW},
		{"fcc_credinc_0", BlockOther, U, 0xc0, Cmd},
		{"ipi_redirect_mask", BlockOther, U, 0x80, WO},
		{"and_or_treel1", BlockOther, Debug, 0x1ff80, Dbg},
		{"minion_boot", BlockNeigh, M, 0x18, FW},
		{"mprot", BlockNeigh, M, 0x20, FW},
		{"hactrl", BlockNeigh, Debug, 0xff80, Dbg},
		{"sc_l3_shire_swizzle_ctl", BlockBank, M, 0x0, FW},
		{"sc_l2_cache_ctl", BlockBank, M, 0x18, FW},
		{"sc_l3_cache_ctl", BlockBank, M, 0x20, FW},
		{"sc_scp_cache_ctl", BlockBank, M, 0x28, FW},
		{"sc_idx_cop_sm_ctl", BlockBank, M, 0x30, Cmd},
		{"sc_perfmon_ctl_status", BlockBank, M, 0xb8, FW},
		{"ms_mem_ctl", BlockMem, Debug, 0x0, Dbg},
		{"ddrc_scratch", BlockMem, M, 0x270, RW},
	} {
		r := Lookup(tc.name)

		if r == nil {
			t.Errorf("%s: not found", tc.name)
			continue
		}

		if r.Block != tc.block || r.PP != tc.pp || r.Off != tc.off || r.Class != tc.class {
			t.Errorf("%s: got %s pp=%s %#x %s", tc.name, r.Block, r.PP, r.Off, r.Class)
		}

		if Find(tc.block, tc.pp, tc.off) != r {
			t.Errorf("%s: Find mismatch", tc.name)
		}
	}

	r := Lookup("MINION_BOOT")

	if r == nil || r.Reset != 0x80_0000_1000 {
		t.Errorf("minion_boot reset value")
	}

	// the ESR region is not mirrored across privilege levels
	if Find(BlockBank, U, 0xb8) != nil {
		t.Errorf("sc_perfmon_ctl_status found at U")
	}

	if r := Lookup("sc_perfmon_ctl_status"); r.Addr(0, 0) != 0x1_c030_00b8 {
		t.Errorf("sc_perfmon_ctl_status address %#x", r.Addr(0, 0))
	}

	if r := Lookup("shire_coop_mode"); r.Addr(0, 0) != 0x1_4034_0290 {
		t.Errorf("shire_coop_mode address %#x", r.Addr(0, 0))
	}

	if r := Lookup("ms_mem_ctl"); r.Addr(ShireMem+7, 0) != 0x1_bbc0_0000 {
		t.Errorf("ms_mem_ctl address %#x", r.Addr(ShireMem+7, 0))
	}
}

func TestClasses(t *testing.T) {
	for _, o := range overrides {
		if o.reason == "" {
			t.Errorf("%v: no reason", o.names)
		}
	}

	for _, name := range []string{"ipi_redirect_mask", "hactrl", "ms_mem_ctl"} {
		if Lookup(name).Readable() {
			t.Errorf("%s: readable", name)
		}
	}

	for _, name := range []string{"shire_config", "fast_local_barrier0", "sc_err_log_info"} {
		if !Lookup(name).Readable() {
			t.Errorf("%s: not readable", name)
		}
	}

	for _, name := range []string{"fast_local_barrier31", "ipi_trigger", "shire_pll_read_data", "sc_reqq_debug3"} {
		if !Lookup(name).Unverified {
			t.Errorf("%s: not unverified", name)
		}
	}

	if Lookup("shire_config").Unverified {
		t.Errorf("shire_config: unverified")
	}

	for i := range regs {
		if regs[i].Class == RC {
			t.Errorf("%s: undocumented RC", regs[i].Name)
		}
	}
}

func TestInShire(t *testing.T) {
	neigh := Lookup("mprot")
	other := Lookup("shire_config")
	mem := Lookup("ms_mem_ctl")

	for _, tc := range []struct {
		r     *Reg
		shire int
		want  bool
	}{
		{neigh, 0, true},
		{neigh, ShireSpare, true},
		{neigh, 34, false},
		{neigh, ShireIO, false},
		{neigh, ShireLocal, true},
		{other, ShireIO, true},
		{other, ShirePCIe, false},
		{other, ShireMem, false},
		{mem, ShireMem, true},
		{mem, ShireMem + 8, false},
		{mem, 0, false},
	} {
		if got := tc.r.InShire(tc.shire); got != tc.want {
			t.Errorf("%s in %d: got %v", tc.r.Name, tc.shire, got)
		}
	}

	mustPanic(t, "Addr", func() { neigh.Addr(ShireIO, 0) })
}

func TestFields(t *testing.T) {
	f := Field{"f", 11, 4}

	if f.Width() != 8 || f.Mask() != 0xff0 || f.Get(0x1234) != 0x23 || f.Set(0x1234, 0x1ab) != 0x1ab4 {
		t.Errorf("field arithmetic")
	}

	if f := (Field{"f", 63, 0}); f.Mask() != ^uint64(0) || f.Get(^uint64(0)) != ^uint64(0) {
		t.Errorf("full width field")
	}

	r := Lookup("sc_idx_cop_sm_data0")

	if len(r.Views) == 0 {
		t.Fatalf("sc_idx_cop_sm_data0: no views")
	}

	v := r.Views[0]

	if _, ok := r.Field(v.Name + "." + v.Fields[0].Name); !ok {
		t.Errorf("view field not found")
	}

	if _, ok := Lookup("mprot").Field("SECURE_MEMORY"); !ok {
		t.Errorf("field not found")
	}
}

func TestFormat(t *testing.T) {
	r := Lookup("mprot")

	want := "mprot 0x1c0100020 pp=3 class=fw 0x0000000000000043\n" +
		"\tio_access_mode 0x3\n" +
		"\tdisable_pcie_access 0x0\n" +
		"\tdisable_osbox_access 0x0\n" +
		"\tdram_size 0x0\n" +
		"\tsecure_memory 0x1\n"

	if got := r.Format(r.Addr(0, 0), 0x43); got != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

func TestStrings(t *testing.T) {
	if U.String() != "U" || Debug.String() != "D" || M.String() != "M" || PP(4).String() != "PP(4)" {
		t.Errorf("PP strings")
	}

	if BlockBank.String() != "bank" || BlockMem.String() != "mem" {
		t.Errorf("Block strings")
	}

	if FW.String() != "fw" || Dbg.String() != "dbg" || WO.String() != "wo" {
		t.Errorf("Class strings")
	}

	l, _ := Decode(0x1_c0f0_4018)

	if s := l.String(); s != "pp=3 shire=3 bank=2 off=0x18" {
		t.Errorf("Loc string %q", s)
	}
}
