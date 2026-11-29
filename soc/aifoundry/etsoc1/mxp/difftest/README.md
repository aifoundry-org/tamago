# MXP differential test: canonical C vs Plan 9 C vs Go

This proves that the Go endpoint core in `..` (package
`github.com/usbarmory/tamago/soc/aifoundry/etsoc1/mxp`) is access-for-access
identical to the two C implementations of the Maxion packet mailbox ABI v1:

* canonical: et-platform `et-common-libs/include/transports/mxpacket/core.h`
  (the core of the Linux host and guest drivers), via `canon.c`;
* Plan 9: the 9front port `mxpcore.c`/`mxp.h`, via `p9.c` and `shim/u.h`;
* Go: this package, built as a C archive by `gocore/` (cgo, build tag
  `mxpdifftest`, test tooling only: the `mxp` package itself is pure Go).

`canon.c`, `p9.c` and `shim/u.h` are copied unchanged from
9front-riscv64-lab `evidence/maxion/net-mxp/tests/`; `ep.h` adds the `g_*`
entry points and `diff.c` is that harness extended from two implementations
to three. The scenario generator, page model and log format are unchanged:
each seed runs a random scenario (attach orders, zero identities, sends of
0..1501 bytes, receives with short buffers, readiness, status snapshots,
shutdowns, bit flips anywhere in the page, a racing write at a random read
count) with all nine host/guest pairings of {canon, plan9, go}. The complete
event log (every Read32/Write32 with offset and value, every Order and
Drain, every result code, all status and diagnostic snapshots, every
received payload and the final page) must be byte-identical to the
canonical/canonical log. The CRC32C of all three is also compared on the
check vector, all 256 single bytes and 0..2048 byte random buffers.

The harness checks the core at the `Ops` interface; the Maxion MMIO backend
(`../mmio_riscv64.s`: plain `lw`/`sw`, `fence iorw,iorw`, fenced MAGIC
readback for Drain) is checked by disassembly, not by this test.

## Run

Requirements: gcc (or cc), a Go toolchain with cgo for the build host, the
canonical headers and the Plan 9 sources:

    export GOTOOLCHAIN=local GOPATH=... GOCACHE=...   # as for the tamago build
    make GO=/path/to/go \
        ET=/path/to/et-platform/et-common-libs/include \
        P9=/path/to/dir/with/mxpcore.c+mxp.h
    ./diff 20000            # nseeds [firstseed]

The defaults are `ET=$(ROOT)/../et-platform/et-common-libs/include` (an et-platform checkout next to tamago),
`P9=/tmp/mxp9` and `GO=go`. `libgocore.a` is always built for the build host
(`GOOS`/`GOARCH` are cleared). The output must start with `MXP-DIFF-PASS`;
on a divergence the program prints `DIVERGE seed S combo C (host X, guest
Y) at byte B`, leaves the two logs in `ref.bin` and `got.bin` and exits 1.
Seed ranges are independent, so long runs can be split across processes
with the second argument (e.g. `./diff 20000 20001`).

A seed takes on average ~0.06 s for the nine pairings, `./diff 20000` takes
about 19 minutes on one core.

## Sources compared (sha256)

    466205f4bb18ea907ce35371ab23de019c698793b873878ee15403653ab66dda  abi.h
    6b3c434910aa778b728a96787f83c27011cb70c5eb5556776451413640fbf86b  api.h
    bee03ef03b71ef0b01448a73f0abda2212ec85a8423667106b19a48815ec0bdc  core.h  (et-platform 857b6cc)
    abd3b9c592e0e3babf8911823fe977546bd8e9980f2e8386698644c86aa2b895  mxp.h
    584df99c2716800e3b0ed01e27f88e05325530942930c07d841b0389c8a51fbc  mxpcore.c

## Results

Run on 2026-11-29 (linux/amd64, gcc, go1.27.4 tamago toolchain), package at
commit 1a826dd:

    $ ./diff 20000
    MXP-DIFF-PASS seeds=20000 ok=64702278 again=16598520 short=1821789 notup=87172551 invalid=3915504 faulted=63998802 delivered=19596690 corruptions=887004 pairings=9
    final fault reasons (none..firmware): 27869 3150 103 543 77 63 3820 37 4288 1 49
    real 18m33s

The canonical/canonical fault-reason histogram is identical to the original
two-implementation harness log (9front-riscv64-lab
`evidence/maxion/net-mxp/diff-20000.log`), and every counter is exactly 9/4
of that run's (nine pairings instead of four), so the scenarios are the
same ones. Eight further disjoint ranges, `./diff 20000 F` for
F = 20001, 40001, ..., 160001 (seeds 1..180000 in total), all printed
MXP-DIFF-PASS.

Sensitivity check: each of these single changes to the Go core made the
run DIVERGE within 50 seeds: swapping the H_STATE/G_STATE reads in Attach,
dropping the Order before the RX tail publication, counting RxShort twice.
