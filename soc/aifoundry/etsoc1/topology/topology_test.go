// Copyright (c) The TamaGo Authors. All Rights Reserved.
//
// Use of this source code is governed by the license
// that can be found in the LICENSE file.

package topology

import "testing"

func TestCounts(t *testing.T) {
	if Shires != 34 || Neighs != 136 || Quads != 272 || Minions != 1088 || Harts != 2176 || MeshStops != 44 {
		t.Fatalf("counts %d %d %d %d %d %d", Shires, Neighs, Quads, Minions, Harts, MeshStops)
	}

	if PartitionBytes(DefaultSCPSets) != 2560<<10 || PartitionBytes(DefaultL2Sets) != 512<<10 ||
		PartitionBytes(DefaultL3Sets) != 1<<20 ||
		PartitionBytes(BankSets) != ShireCacheSize {
		t.Fatal("partition sizes")
	}
}

func TestHartID(t *testing.T) {
	for _, c := range []struct{ s, m, th, id int }{
		{0, 0, 0, 0}, {32, 0, 0, 2048}, {3, 12, 1, 217}, {33, 31, 1, 2175},
	} {
		if id := HartID(c.s, c.m, c.th); id != c.id {
			t.Errorf("HartID(%d,%d,%d) = %d", c.s, c.m, c.th, id)
		}
	}

	l := Locate(217)

	if l != (Loc{Shire: 3, Neigh: 1, Quad: 1, Minion: 12, Thread: 1}) {
		t.Fatalf("Locate(217) = %+v", l)
	}

	if p := l.Path(); p != "shire/3/neigh/1/minion/12/hart/1" {
		t.Fatal(p)
	}

	for h := 0; h < Harts; h++ {
		if l := Locate(h); !l.Valid() || l.Hart() != h {
			t.Fatalf("hart %d: %+v", h, l)
		}
	}
}

func TestRoles(t *testing.T) {
	n := map[Role]int{}

	for h := 0; h < Harts; h++ {
		n[HartRole(h)]++
	}

	if n[Master] != 32 || n[Spare] != 64 || n[Compute] != 2080 {
		t.Fatalf("roles %v", n)
	}

	if MasterThread(2048) != "dispatcher" || MasterThread(2055) != "" {
		t.Fatal("master threads")
	}

	if ShireRole(32) != Master || ShireRole(33) != Spare || ShireRole(0) != Compute {
		t.Fatal("shire roles")
	}
}

func TestMasks(t *testing.T) {
	if ShireHartMask(12, 1) != 1<<25 || NeighHartMask(12, 1) != 1<<9 {
		t.Fatal("masks")
	}
}
