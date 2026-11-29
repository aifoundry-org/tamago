# MXP differential test: canonical C core vs Plan 9 C core vs Go core.
# See README.md.  Override the source locations on the command line:
#
#	make ET=.../et-common-libs/include P9=.../plan9/mxp/sources GO=.../bin/go
#
ET ?= /var/lib/shelley/work/et-platform/et-common-libs/include
P9 ?= /tmp/mxp9
GO ?= go
CC ?= cc
CFLAGS = -O2 -g -Wall -Wno-unused-function -Wno-array-parameter

# tamago module root (this is soc/aifoundry/etsoc1/mxp/difftest)
ROOT := $(abspath ../../../../..)
GOSRC := $(wildcard ../*.go gocore/*.go)

diff: diff.o canon.o p9.o mxpcore.o libgocore.a
	$(CC) -o $@ $^ -lpthread

canon.o: canon.c ep.h $(ET)/transports/mxpacket/core.h
	$(CC) $(CFLAGS) -I $(ET) -c canon.c

p9.o: p9.c ep.h $(P9)/mxp.h
	$(CC) $(CFLAGS) -I shim -I $(P9) -c p9.c

mxpcore.o: $(P9)/mxpcore.c $(P9)/mxp.h
	$(CC) $(CFLAGS) -I shim -I $(P9) -c $(P9)/mxpcore.c

diff.o: diff.c ep.h
	$(CC) $(CFLAGS) -c diff.c

# the Go core for the build host, whatever GOOS/GOARCH the environment sets
libgocore.a: $(GOSRC)
	cd $(ROOT) && env -u GOOS -u GOARCH CGO_ENABLED=1 CC=$(CC) $(GO) build \
		-tags mxpdifftest -buildmode=c-archive -o $(CURDIR)/libgocore.a \
		./soc/aifoundry/etsoc1/mxp/difftest/gocore

clean:
	rm -f diff *.o libgocore.a libgocore.h ref.bin got.bin

.PHONY: clean
