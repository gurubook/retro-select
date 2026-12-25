BIN := bin/retro-select
CROSS_BIN := bin/retro-select-armv7

# Cross C compiler for the ARMv7 build. The fbdev and core-probe packages
# use cgo, so cross-compiling requires CGO_ENABLED=1 and a matching
# cross-toolchain: apt install gcc-arm-linux-gnueabihf
CROSS_CC ?= arm-linux-gnueabihf-gcc

.PHONY: build build-sdl cross-arm cross-image cross-arm-docker test test-sdl vet fmt clean run check

build:
	go build -o $(BIN) ./cmd/retro-select

# Desktop development build with the SDL2 window backend.
build-sdl:
	go build -tags sdl -o $(BIN) ./cmd/retro-select

# Device build: ARMv7 hard-float, no SDL (fbdev display + evdev
# keyboard input). CGO_ENABLED=1 is
# required: Go disables cgo by default when cross-compiling, and the
# fbdev/core-probe packages are cgo-only.
# Override the toolchain with, e.g., make cross-arm CROSS_CC=clang.
# NOTE: the target handheld runs musl libc; a glibc-linked binary segfaults
# on it. Use cross-arm-docker (musl toolchain) for that device.
cross-arm:
	CGO_ENABLED=1 GOOS=linux GOARCH=arm GOARM=7 CC=$(CROSS_CC) go build -buildvcs=false -o $(CROSS_BIN) ./cmd/retro-select

# Docker-based cross-build for hosts without the ARM toolchain. Builds the
# builder image (Dockerfile.cross) once, then compiles inside it against
# the device's musl libc (see Dockerfile.cross for why); the Go module and
# build caches live in named volumes so repeat builds are fast. The
# container runs as root, so the output binary is chowned back to the
# invoking user.
CROSS_IMAGE := retro-select-cross

cross-image:
	docker build -f Dockerfile.cross -t $(CROSS_IMAGE) .

cross-arm-docker: cross-image
	docker run --rm \
		-v "$(PWD):/src" \
		-v retro-select-gomod:/go/pkg/mod \
		-v retro-select-gobuild:/root/.cache/go-build \
		-e HOST_UID=$$(id -u) -e HOST_GID=$$(id -g) \
		$(CROSS_IMAGE) \
		sh -c 'make cross-arm && chown $$HOST_UID:$$HOST_GID $(CROSS_BIN)'

test:
	go test ./...

test-sdl:
	go test -tags sdl ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

check: build
	./$(BIN) check

clean:
	rm -rf bin

run: build
	./$(BIN) run