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

// The generated table carries the classes derived from the header access
// flags (RO, RW, WO), they are refined here.
//
// References:
//
//	BL2  et-platform device-bootloaders/src/ServiceProcessorBL2/driver
//	MM   et-platform device-minion-runtime/src/MachineMinion/src/main.c
//	WM   et-platform device-minion-runtime/src/WorkerMinion/src/kernel.c
//	HAL  et-platform etsoc-hal/src
//	PMU  et-platform et-common-libs/src/etsoc/drivers/pmu/pmu.c
//	RM   ETSOC1RM, ET-SoC-1 reference manual
var overrides = []struct {
	class  Class
	reason string
	names  []string
}{
	// firmware owned configuration
	{FW, "reset vector, set by BL2 before thread enable", []string{"minion_boot"}},
	{FW, "memory protection, BL2 minion_configuration.c:199-234", []string{"mprot"}},
	{FW, "VM page size, M-mode configuration", []string{"vmspagesize"}},
	{FW, "neighborhood PMU clock, M-mode PMU configuration", []string{"pmu_ctrl"}},
	{FW, "cache bypass chicken bits", []string{"neigh_chicken"}},
	{FW, "error reporting setup, BL2 bl2_cache_control.c:96-100,339-343", []string{"icache_err_log_ctl", "sc_err_log_ctl"}},
	{FW, "L3 address interleaving, BL2 noc_configuration.c:336-341", []string{"sc_l3_shire_swizzle_ctl"}},
	{FW, "L3 yield priority, BL2 minion_configuration.c:775-780", []string{"sc_reqq_ctl"}},
	{FW, "shire cache pipeline configuration", []string{"sc_pipe_ctl", "sc_eco_ctl", "shire_channel_eco_ctl"}},
	{FW, "shire cache partition, BL2 Initialize_Minions", []string{"sc_l2_cache_ctl", "sc_l3_cache_ctl", "sc_scp_cache_ctl"}},
	{FW, "shire cache PMU, configured by M-mode firmware (PMU)", []string{
		"sc_perfmon_ctl_status", "sc_perfmon_cyc_cntr", "sc_perfmon_p0_cntr", "sc_perfmon_p1_cntr",
		"sc_perfmon_p0_qual", "sc_perfmon_p1_qual",
	}},
	{FW, "memshire PMU, configure_ms_pmcs (PMU)", []string{
		"ddrc_perfmon_ctl_status", "ddrc_perfmon_cyc_cntr", "ddrc_perfmon_p0_cntr", "ddrc_perfmon_p1_cntr",
		"ddrc_perfmon_p0_qual", "ddrc_perfmon_p1_qual", "ddrc_perfmon_p0_qual2", "ddrc_perfmon_p1_qual2",
	}},
	{FW, "minion feature enables", []string{"minion_feature"}},
	{FW, "shire id, cache and neighborhood enables, BL2 minion_configuration.c:186-191", []string{"shire_config"}},
	{FW, "thread enables, BL2 minion_configuration.c:784-822", []string{"thread0_disable", "thread1_disable"}},
	{FW, "IPI redirect filter, MM main.c:155", []string{"ipi_redirect_filter"}},
	{FW, "local timer interrupt target", []string{"mtime_local_target"}},
	{FW, "power and isolation, firmware power management", []string{
		"shire_power_ctrl", "power_ctrl_neigh_nsleepin", "power_ctrl_neigh_isolation",
	}},
	{FW, "shire LVDPLL/DLL, programmed by the SP (HAL sp_minion_shire_pll_dll_config.c)", []string{
		"shire_pll_auto_config", "shire_pll_config_data_0", "shire_pll_config_data_1",
		"shire_pll_config_data_2", "shire_pll_config_data_3", "shire_ctrl_clockmux",
		"shire_dll_auto_config", "shire_dll_config_data_0", "shire_dll_config_data_1",
		"esr_clk_dly_ctl",
	}},
	{FW, "cache RAM timing configuration", []string{
		"shire_cache_ram_cfg1", "shire_cache_ram_cfg2", "shire_cache_ram_cfg3", "shire_cache_ram_cfg4",
	}},
	{FW, "clock gating", []string{"clk_gate_ctrl"}},
	{FW, "S-mode microcode configuration", []string{"uc_config"}},
	{FW, "cooperative tensor loads/stores, WM kernel.c:543-546", []string{"shire_coop_mode"}},

	// operation starting writes
	{Cmd, "index cache operation state machine, MM main.c:41", []string{"sc_idx_cop_sm_ctl", "sc_idx_cop_sm_ctl_user"}},
	{Cmd, "sends or clears IPIs", []string{"ipi_trigger", "ipi_trigger_clear"}},
	{Cmd, "increments FCC credit counters of the target harts", []string{
		"fcc_credinc_0", "fcc_credinc_1", "fcc_credinc_2", "fcc_credinc_3",
	}},
	{Cmd, "starts an instruction cache prefetch", []string{"icache_uprefetch", "icache_sprefetch", "icache_mprefetch"}},
	{Cmd, "starts a DLL delay estimation", []string{"esr_dll_dly_est_ctl"}},
	{Cmd, "starts a broadcast write (RTLMIN-2887, RTLMIN-6408)", []string{
		"uc_broadcast_data_u", "uc_broadcast_ctrl_u", "uc_broadcast_data_s", "uc_broadcast_ctrl_s",
		"uc_broadcast_data_m", "uc_broadcast_ctrl_m",
	}},

	// ipi_redirect_mask (IPI redirect trigger) is left WO.

	// RC: no read side effect is documented for any register in the
	// table (error logs are cleared by writing their valid bit, BL2
	// bl2_cache_control.c:300).
}

// unverified lists the registers whose read semantics are not documented.
var unverified = []struct {
	reason string
	names  []string
}{
	{"barrier counters, read semantics of the FLB unit undocumented", flbNames()},
	{"IPI and credit command registers", []string{
		"ipi_trigger", "ipi_trigger_clear", "fcc_credinc_0", "fcc_credinc_1", "fcc_credinc_2", "fcc_credinc_3",
	}},
	{"error logs and ECC counts", []string{
		"shire_error_log", "shire_noc_interrupt_status", "sc_err_log_info", "sc_err_log_address",
		"sc_sbe_dbe_counts", "icache_err_log_info", "icache_err_log_address", "icache_sbe_dbe_counts",
	}},
	{"indirect PLL/DLL read back, valid only after an SP request", []string{
		"shire_pll_read_data", "shire_dll_read_data",
	}},
	{"request queue debug views", []string{
		"sc_reqq_debug0", "sc_reqq_debug1", "sc_reqq_debug2", "sc_reqq_debug3",
	}},
}

func flbNames() (names []string) {
	for i := 0; i < 32; i++ {
		names = append(names, fmt.Sprintf("fast_local_barrier%d", i))
	}

	return
}

func mustLookup(name string) *Reg {
	r := Lookup(name)

	if r == nil {
		panic("esr: unknown register " + name)
	}

	return r
}

func init() {
	for _, o := range overrides {
		for _, name := range o.names {
			mustLookup(name).Class = o.class
		}
	}

	// PP=2 registers are reachable only by debug hardware.
	for i := range regs {
		if regs[i].PP == Debug {
			regs[i].Class = Dbg
		}
	}

	for _, u := range unverified {
		for _, name := range u.names {
			mustLookup(name).Unverified = true
		}
	}
}
