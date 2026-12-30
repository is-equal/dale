.PHONY: all build build-linux build-windows vet test test-race
all: build build-linux build-windows vet test test-race
build:
	@/bin/bash ./steps/build.sh
build-linux:
	@/bin/bash ./steps/build-linux.sh
build-windows:
	@/bin/bash ./steps/build-windows.sh
vet:
	@/bin/bash ./steps/vet.sh
test:
	@/bin/bash ./steps/test.sh
test-race:
	@/bin/bash ./steps/test-race.sh
