typedef unsigned (*EpRd)(void *, unsigned);
typedef void (*EpWr)(void *, unsigned, unsigned);
typedef void (*EpFn)(void *);
#define EPDECL(x) \
void x##_setops(EpRd, EpWr, EpFn, EpFn); int x##_attach(int, void *, int, unsigned *); \
int x##_service(int); int x##_send(int, void *, unsigned); int x##_recv(int, void *, unsigned, unsigned *); \
unsigned x##_ready(int, unsigned); int x##_shutdown(int); unsigned x##_crc(void *, unsigned); void x##_reset(void); \
void x##_status(int, unsigned *, unsigned long long *);
EPDECL(c)
EPDECL(p)
EPDECL(g)
