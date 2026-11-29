/*
 * Differential test: canonical et-platform mxpacket core.h versus the
 * Plan 9 port (mxpcore.c) versus the TamaGo Go port (package mxp, built
 * as a c-archive, see gocore/).  Every scenario runs with all nine
 * host/guest implementation pairings; the complete event log (each MMIO
 * access with offset and value, barriers, every return code, status
 * snapshot and received payload) must be byte-identical to the
 * canonical/canonical reference.
 *
 * Extended from 9front-riscv64-lab evidence/maxion/net-mxp/tests/diff.c:
 * the scenario generator, page model and log format are unchanged, only
 * the endpoint dispatch (two implementations -> three) and the pairing
 * loop differ.  Usage: diff [nseeds [firstseed]].
 */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "ep.h"

static uint8_t page[4096];
static uint8_t *logb;
static size_t logn, logcap;
static uint64_t rng;
static unsigned long nreads, mutateat;
static uint32_t mutateoff, mutateval;

static uint64_t rnd(void) { rng ^= rng << 13; rng ^= rng >> 7; rng ^= rng << 17; return rng; }
static void logput(const void *v, size_t n)
{
	if (logn + n > logcap) { logcap = (logn + n) * 2 + 4096; logb = realloc(logb, logcap); }
	memcpy(logb + logn, v, n); logn += n;
}
static void logw(uint32_t a, uint32_t b, uint32_t c) { uint32_t w[3] = {a, b, c}; logput(w, sizeof w); }
static uint32_t get(uint32_t off) { return page[off] | page[off+1] << 8 | page[off+2] << 16 | (uint32_t)page[off+3] << 24; }
static void put(uint32_t off, uint32_t v) { page[off] = v; page[off+1] = v >> 8; page[off+2] = v >> 16; page[off+3] = v >> 24; }

/* cookie is the endpoint tag: 'H' or 'G' */
static uint32_t r32(void *c, uint32_t off)
{
	uint32_t v;
	if (off >= 4096 || off & 3) { fprintf(stderr, "bad read %#x\n", off); abort(); }
	if (++nreads == mutateat) put(mutateoff, mutateval);	/* racing peer/firmware */
	v = get(off); logw(*(char *)c, 'r' << 16 | off, v); return v;
}
static void w32(void *c, uint32_t off, uint32_t v)
{
	if (off >= 4096 || off & 3) { fprintf(stderr, "bad write %#x\n", off); abort(); }
	put(off, v); logw(*(char *)c, 'w' << 16 | off, v);
}
static void ord(void *c) { logw(*(char *)c, 'o' << 16, 0); }
static void drn(void *c) { logw(*(char *)c, 'd' << 16, 0); }
/* implementations: 0 canonical core.h, 1 Plan 9 mxpcore.c, 2 Go mxp */
typedef struct {
	const char *name;
	void (*setops)(EpRd, EpWr, EpFn, EpFn); int (*attach)(int, void *, int, unsigned *);
	int (*service)(int); int (*send)(int, void *, unsigned); int (*recv)(int, void *, unsigned, unsigned *);
	unsigned (*ready)(int, unsigned); int (*shutdown)(int); unsigned (*crc)(void *, unsigned); void (*reset)(void);
	void (*status)(int, unsigned *, unsigned long long *);
} Impl;
#define IMPL(x, n) { n, x##_setops, x##_attach, x##_service, x##_send, x##_recv, x##_ready, x##_shutdown, x##_crc, x##_reset, x##_status }
static const Impl impls[3] = { IMPL(c, "canon"), IMPL(p, "plan9"), IMPL(g, "go") };
#define NIMPL 3
typedef struct { int impl; char tag; int k; } Ep;
#define CALL(e, f, ...) (impls[(e)->impl].f((e)->k, __VA_ARGS__))
static int e_attach(Ep *e, int role, uint32_t *id) { return CALL(e, attach, &e->tag, role, id); }
static int e_service(Ep *e) { return impls[e->impl].service(e->k); }
static int e_send(Ep *e, void *b, uint32_t n) { return CALL(e, send, b, n); }
static int e_recv(Ep *e, void *b, uint32_t cap, uint32_t *n) { return CALL(e, recv, b, cap, n); }
static uint32_t e_ready(Ep *e, uint32_t n) { return CALL(e, ready, n); }
static int e_shutdown(Ep *e) { return impls[e->impl].shutdown(e->k); }
static void e_status(Ep *e)
{
	unsigned s[21]; unsigned long long d[8];
	CALL(e, status, s, d);
	logw(e->tag, 'S' << 16, 0); logput(s, sizeof s); logput(d, sizeof d);
}

static uint64_t stats[8];	/* ok, again, short, notup, invalid, faulted, delivered, mutations */
static void res(Ep *e, int what, int r) { logw(e->tag, what << 16 | 'R', r); if (r >= 0 && r < 6) stats[r]++; }

/* FIFO checking of delivered payloads, per direction */
static uint8_t fifo[2][64][1500]; static uint32_t flen[2][64]; static int fh[2], ft[2];
static int corrupt, clean;
static uint64_t reasons[16];

static void scenario(uint64_t seed, int himpl, int gimpl, int steps)
{
	static Ep h, g; Ep *e; uint32_t id[4], n, cap, i; int r, a, dir, k;
	uint8_t buf[1600];
	rng = seed * 2654435761u + 1; clean = seed % 4 == 0; logn = 0; nreads = 0; mutateat = 0; corrupt = 0;
	memset(fh, 0, sizeof fh); memset(ft, 0, sizeof ft);
	memset(&h, 0, sizeof h); memset(&g, 0, sizeof g);
	h.impl = himpl; h.tag = 'H'; h.k = 0; g.impl = gimpl; g.tag = 'G'; g.k = 1;
	memset(page, 0, sizeof page);
	{ static const uint32_t w[16] = {0x3150584d, 1, 4096, 512, 1792, 32, 1500, 1, 0, 0, 0, 0, 512, 2304, 4, 0};
	  for (i = 0; i < 16; i++) put(i * 4, w[i]);
	  for (i = 8; i < 12; i++) put(i * 4, (uint32_t)rnd() | 1);
	  put(0x40, 1); }
	if (!clean && rnd() % 8 == 0) mutateat = 1 + rnd() % 4000, mutateoff = (rnd() % 1024) * 4, mutateval = rnd() % 3 ? (uint32_t)rnd() % 6 : (uint32_t)rnd();
	/* attach order: host first usually; sometimes guest first */
	for (k = 0; k < NIMPL; k++) impls[k].reset();
	dir = (rnd() & 3) == 0;
	for (a = 0; a < 2; a++) {
		e = dir ^ a ? &g : &h;
		id[0] = rnd(); id[1] = rnd(); id[2] = rnd(); id[3] = rnd();
		if (rnd() % 64 == 0) memset(id, 0, 16);
		do r = e_attach(e, e == &h ? 0 : 1, id), res(e, 'A', r); while (r == 1 && nreads < 100000);
	}
	for (i = 0; i < (uint32_t)steps; i++) {
		e = rnd() & 1 ? &h : &g; dir = e == &h ? 0 : 1;
		a = rnd() % 100;
		if (a < 25) res(e, 'v', e_service(e));
		else if (a < 55) {
			n = rnd() % 4 ? 1 + rnd() % 1500 : 1 + rnd() % 64;
			if (rnd() % 200 == 0) n = rnd() % 4 ? 0 : 1501;
			for (cap = 0; cap < n && cap < 1600; cap++) buf[cap] = rnd();
			r = e_send(e, buf, n); res(e, 's', r);
			if (r == 0 && (fh[dir] - ft[dir]) < 64) { memcpy(fifo[dir][fh[dir] % 64], buf, n); flen[dir][fh[dir] % 64] = n; fh[dir]++; }
		} else if (a < 85) {
			cap = rnd() % 10 ? 1500 : rnd() % 1500;
			n = 0; r = e_recv(e, buf, cap, &n); res(e, 'r', r); logw(e->tag, 'n', n);
			if (r == 0) {
				logput(buf, n); stats[6]++;
				dir ^= 1;
				if (!corrupt && (ft[dir] == fh[dir] || flen[dir][ft[dir] % 64] != n || memcmp(fifo[dir][ft[dir] % 64], buf, n)))
					{ fprintf(stderr, "payload mismatch seed %llu\n", (unsigned long long)seed); exit(1); }
				ft[dir]++;
			}
		} else if (a < 93) res(e, 'y', e_ready(e, rnd() % 1600));
		else if (a < 98) e_status(e);
		else if (clean) continue;
		else if (rnd() % 8 == 0) res(e, 'q', e_shutdown(e));
		else if (rnd() % 4 == 0) {	/* corrupt any word in the page */
			uint32_t off = (rnd() % 1024) * 4, v = get(off) ^ (1u << rnd() % 32);
			put(off, v); logw('X', off, v); corrupt = 1; stats[7]++;
		}
		if (getenv("MXPSTAT")) { e_status(&h); e_status(&g); }
	}
	e_status(&h); e_status(&g);
	if (!himpl && !gimpl) {
		unsigned st[21]; unsigned long long d[8];
		c_status(0, st, d); reasons[st[20] & 15]++; c_status(1, st, d); reasons[st[20] & 15]++;
	}
	logput(page, sizeof page);
}

int main(int argc, char **argv)
{
	uint64_t seed, nseeds = argc > 1 ? strtoull(argv[1], 0, 0) : 20000, first = argc > 2 ? strtoull(argv[2], 0, 0) : 1;
	uint8_t *ref; size_t refn; int combo, k, m;
	static const char *msg = "123456789";
	static uint8_t crcbuf[2048];
	for (k = 0; k < NIMPL; k++) {
		impls[k].setops(r32, w32, ord, drn);
		if (impls[k].crc((void *)msg, 9) != 0xe3069283u) { fprintf(stderr, "crc check %s\n", impls[k].name); return 1; }
	}
	for (k = 0; k < 256; k++) { uint8_t b = k; for (m = 1; m < NIMPL; m++) if (impls[m].crc(&b, 1) != c_crc(&b, 1)) { fprintf(stderr, "crc table %d %s\n", k, impls[m].name); return 1; } }
	rng = 88172645463325252ull;
	for (k = 0; k < (int)sizeof crcbuf; k++) crcbuf[k] = rnd();
	for (k = 0; k <= (int)sizeof crcbuf; k++) for (m = 1; m < NIMPL; m++)
		if (impls[m].crc(crcbuf, k) != c_crc(crcbuf, k)) { fprintf(stderr, "crc length %d %s\n", k, impls[m].name); return 1; }
	for (seed = first; seed < first + nseeds; seed++) {
		int steps = 50 + seed % 3000;
		scenario(seed, 0, 0, steps);
		ref = malloc(logn); memcpy(ref, logb, logn); refn = logn;
		for (combo = 1; combo < NIMPL * NIMPL; combo++) {
			scenario(seed, combo % NIMPL, combo / NIMPL, steps);
			if (logn != refn || memcmp(ref, logb, logn)) {
				size_t j = 0; while (j < logn && j < refn && ref[j] == logb[j]) j++;
				{ FILE *f = fopen("ref.bin", "wb"); fwrite(ref, 1, refn, f); fclose(f); f = fopen("got.bin", "wb"); fwrite(logb, 1, logn, f); fclose(f); }
				fprintf(stderr, "DIVERGE seed %llu combo %d (host %s, guest %s) at byte %zu (ref %zu, got %zu)\n", (unsigned long long)seed, combo,
					impls[combo % NIMPL].name, impls[combo / NIMPL].name, j, refn, logn);
				return 1;
			}
		}
		free(ref);
	}
	printf("MXP-DIFF-PASS seeds=%llu ok=%llu again=%llu short=%llu notup=%llu invalid=%llu faulted=%llu delivered=%llu corruptions=%llu pairings=%d\n",
		(unsigned long long)nseeds, (unsigned long long)stats[0], (unsigned long long)stats[1], (unsigned long long)stats[2], (unsigned long long)stats[3],
		(unsigned long long)stats[4], (unsigned long long)stats[5], (unsigned long long)stats[6], (unsigned long long)stats[7], NIMPL * NIMPL);
	printf("final fault reasons (none..firmware):");
	for (k = 0; k <= 10; k++) printf(" %llu", (unsigned long long)reasons[k]);
	printf("\n");
	return 0;
}
