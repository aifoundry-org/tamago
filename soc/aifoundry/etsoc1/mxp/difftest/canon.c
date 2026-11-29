/* canonical endpoint behind a neutral interface */
#include <string.h>
#include "transports/mxpacket/core.h"
#include "ep.h"
static struct mxp ctx[2];
static struct mxp_ops ops;
void c_setops(EpRd r, EpWr w, EpFn o, EpFn d) { ops.read32 = r; ops.write32 = w; ops.order = o; ops.drain = d; }
int c_attach(int k, void *cookie, int role, unsigned *id) { struct mxp_id i; memcpy(i.word, id, 16); return mxp_attach(&ctx[k], &ops, cookie, role, &i); }
int c_service(int k) { return mxp_service(&ctx[k]); }
int c_send(int k, void *b, unsigned n) { return mxp_send(&ctx[k], b, n); }
int c_recv(int k, void *b, unsigned cap, unsigned *n) { return mxp_recv(&ctx[k], b, cap, n); }
unsigned c_ready(int k, unsigned n) { return mxp_readiness(&ctx[k], n); }
int c_shutdown(int k) { return mxp_shutdown(&ctx[k]); }
void c_reset(void) { memset(ctx, 0, sizeof ctx); }
unsigned c_crc(void *b, unsigned n) { return mxp_crc32c(b, n); }
void c_status(int k, unsigned s[21], unsigned long long d[8])
{
	struct mxp_status st; struct mxp_diag dg;
	mxp_get_status(&ctx[k], &st); mxp_get_diag(&ctx[k], &dg);
	s[0] = st.local_state; s[1] = st.peer_state; s[2] = st.fault_reason; s[3] = st.ready;
	s[4] = st.tx_free; s[5] = st.rx_used; s[6] = st.tx_sequence; s[7] = st.rx_sequence;
	memcpy(s + 8, st.firmware_id.word, 16); memcpy(s + 12, st.host_nonce.word, 16); memcpy(s + 16, st.guest_boot_id.word, 16);
	d[0] = dg.tx_packets; d[1] = dg.rx_packets; d[2] = dg.tx_bytes; d[3] = dg.rx_bytes;
	d[4] = dg.tx_full; d[5] = dg.rx_empty; d[6] = dg.rx_short; d[7] = dg.faults; s[20] = dg.fault_reason;
}
