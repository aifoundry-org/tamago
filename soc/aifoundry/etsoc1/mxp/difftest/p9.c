/* Plan 9 port behind the same neutral interface */
#include <string.h>
#include "u.h"
#include "mxp.h"
#include "ep.h"
static Mxp ctx[2];
static Mxpops ops;
void p_setops(EpRd r, EpWr w, EpFn o, EpFn d) { ops.read32 = r; ops.write32 = w; ops.order = o; ops.drain = d; }
int p_attach(int k, void *cookie, int role, unsigned *id) { Mxpid i; memcpy(i.w, id, 16); return mxpattach(&ctx[k], &ops, cookie, role, &i); }
int p_service(int k) { return mxpservice(&ctx[k]); }
int p_send(int k, void *b, unsigned n) { return mxpsend(&ctx[k], b, n); }
int p_recv(int k, void *b, unsigned cap, unsigned *n) { return mxprecv(&ctx[k], b, cap, n); }
unsigned p_ready(int k, unsigned n) { return mxpreadiness(&ctx[k], n); }
int p_shutdown(int k) { return mxpshutdown(&ctx[k]); }
void p_reset(void) { memset(ctx, 0, sizeof ctx); }
unsigned p_crc(void *b, unsigned n) { return mxpcrc32c(b, n); }
void p_status(int k, unsigned s[21], unsigned long long d[8])
{
	Mxpstatus st; Mxpdiag dg;
	mxpgetstatus(&ctx[k], &st); mxpgetdiag(&ctx[k], &dg);
	s[0] = st.localstate; s[1] = st.peerstate; s[2] = st.faultreason; s[3] = st.ready;
	s[4] = st.txfree; s[5] = st.rxused; s[6] = st.txseq; s[7] = st.rxseq;
	memcpy(s + 8, st.fwid.w, 16); memcpy(s + 12, st.hostnonce.w, 16); memcpy(s + 16, st.guestid.w, 16);
	d[0] = dg.txpackets; d[1] = dg.rxpackets; d[2] = dg.txbytes; d[3] = dg.rxbytes;
	d[4] = dg.txfull; d[5] = dg.rxempty; d[6] = dg.rxshort; d[7] = dg.faults; s[20] = dg.faultreason;
}
