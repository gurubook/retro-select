# Building retro-select

This document covers build requirements, the Makefile targets, ARM
cross-compilation for the handheld target, deployment, and troubleshooting.
For usage and configuration see [README.md](README.md).

## Requirements

| Tool | Needed for | Notes |
|------|-----------|-------|
| Go ≥ 1.27 | everything | `go.mod` declares `go 1.27.5` |
| C toolchain (gcc/clang) | every Linux build | the `cores`, `fbdev` and `input` (sdl tag) packages use cgo |
| SDL2 development headers | `build-sdl` / `-tags sdl` only | e.g. `libsdl2-dev` (Debian/Ubuntu), `SDL2-devel` (Fedora) |
| ARM cross-toolchain | `cross-arm` only | e.g. `apt install gcc-arm-linux-gnueabihf`, plus SDL2 dev files for the target arch — `cross-arm-docker` provides both |
| Docker | `cross-arm-docker` only | builds the ARM binary without a local toolchain |

The target platform is Linux: the display path uses the Linux framebuffer
and the keyboard path uses SDL2's input-only evdev video driver (SDL ≥ 2.24).
Go module dependencies (toml, go-sdl2, golang.org/x/image) are fetched
automatically by `go build`.

## Native builds

```sh
make build       # bin/retro-select — plain build (fbdev + null backends)
make build-sdl   # bin/retro-select — desktop build with the SDL2 window
```

Use `build-sdl` on a desktop: without the `sdl` build tag the SDL backend is
not compiled in (`internal/present/sdl_stub.go`) and the SDL2 keyboard source
is a no-op stub (`internal/input/sdlkb_stub.go`), so `backend = "auto"` falls
back to the null backend unless a matching framebuffer device exists, and
fbdev/null runs without keyboard input.

## Tests and checks

```sh
make test        # go test ./...
make test-sdl    # go test -tags sdl ./... (exercises the SDL backend code)
make vet         # go vet ./...
make fmt         # gofmt -w .
make check       # build, then run ./bin/retro-select check on this machine
make run         # build with SDL and start the selector
make clean       # remove bin/
```

`check` is the fastest way to validate an installation: it reports the config
file in use, the display settings, every core found (with probe errors), the
ROM directory and ROM count per core, and the expanded launch template.

## Makefile targets

| Target | Output | Description |
|--------|--------|-------------|
| `build` | `bin/retro-select` | Native build |
| `build-sdl` | `bin/retro-select` | Native build with `-tags sdl` |
| `cross-arm` | `bin/retro-select-armv7` | ARMv7 hard-float cross-build (`-tags sdl`, cgo enabled) |
| `cross-image` | docker image `retro-select-cross` | Builder image from `Dockerfile.cross` |
| `cross-arm-docker` | `bin/retro-select-armv7` | `cross-arm` inside the musl builder image |
| `test` / `test-sdl` | — | Run tests |
| `vet` / `fmt` | — | Static checks / formatting |
| `check` | — | Build + `retro-select check` |
| `run` | — | Build + `retro-select run` |
| `clean` | — | Remove `bin/` |

## Handheld device build (ARMv7)

The target handheld is **ARMv7 hard-float, musl libc**. Two routes:

### 1. Local cross-toolchain (`make cross-arm`)

```sh
sudo apt install gcc-arm-linux-gnueabihf
make cross-arm            # or: make cross-arm CROSS_CC=clang
```

The target runs `CGO_ENABLED=1 GOOS=linux GOARCH=arm GOARM=7` with
`CC=$CROSS_CC` (default `arm-linux-gnueabihf-gcc`, override with
`CROSS_CC=...`). `CGO_ENABLED=1` must be set explicitly: Go disables cgo by
default when cross-compiling, and the fbdev/core-probe/sdl packages are
cgo-only. The build uses `-tags sdl`, so the toolchain also needs SDL2
development files **for the target architecture** (go-sdl2 finds them via
`pkg-config sdl2`); route 2 below builds a minimal ARM SDL2 into the image —
a local route 1 needs an equivalent ARM SDL2 sysroot and `PKG_CONFIG_PATH`.

> **Warning:** a stock `gcc-arm-linux-gnueabihf` toolchain links against
> **glibc**. The device runs **musl** and ships only a musl-built
> `ld-linux-armhf.so.3` stub (no `libc.so.6`), so a glibc-dynamic binary
> segfaults at startup there. For the actual device use route 2 below; route 1
> is fine for glibc-based ARMv7 targets or smoke-testing.

### 2. Docker musl cross-build (`make cross-arm-docker`)

```sh
make cross-arm-docker     # builds the image once, then compiles
```

What it does:

- `cross-image` builds `retro-select-cross` from [`Dockerfile.cross`](Dockerfile.cross):
  `golang:1.27-bookworm` plus the prebuilt [musl.cc](https://musl.cc/)
  `arm-linux-musleabihf` cross-toolchain (gcc 11.2.1, musl 1.2.2+50). That
  musl is *older* than the device's (1.2.6), so its exported symbols are a
  safe subset.
- The image also builds a **minimal SDL2** (2.30.12, compiled from source
  with the same toolchain) into `/opt/sdl2`: dummy video driver only (its
  "evdev" variant is the input-only keyboard path), no audio, no window
  system, no libudev. It only supplies headers and link-time symbols — at
  runtime the device's own `libSDL2-2.0.so.0` is loaded, and every SDL API
  retro-select uses is 2.0.0-era, so the two stay compatible.
- The container runs `make cross-arm` (the Dockerfile sets
  `CROSS_CC=/opt/bin/arm-linux-musleabihf-gcc` and `PKG_CONFIG_PATH` at the
  SDL2 install) with the source tree mounted at `/src`.
- The Go module and build caches live in named volumes
  (`retro-select-gomod`, `retro-select-gobuild`) so repeat builds are fast.
- The container runs as root, so the output binary is `chown`ed back to the
  invoking user via `HOST_UID`/`HOST_GID`.

Result: `bin/retro-select-armv7`, dynamically linked against the device's
musl runtime and its `libSDL2-2.0.so.0`.

## Deployment

Copy the binary, a config file and ROMs to the device:

```sh
scp bin/retro-select-armv7 device:/usr/local/bin/retro-select
scp config.toml device:~/.config/retro-select/config.toml
rsync -a ~/roms/ device:~/roms/
```

On the device:

- **Framebuffer**: the user needs read/write access to `/dev/fb0`
  (the fbdev backend opens it `O_RDWR`).
- **Keyboard**: SDL2 reads the kernel input devices itself, so read access
  to the devices under `/dev/input/` is required — typically
  `sudo usermod -aG input $USER`. SDL picks the keyboards (skipping
  mice/touchscreens/gamepads) on its own; `input.device = "off"` disables
  keyboard input. The device's SDL2 must be ≥ 2.24 (it ships the
  `SDL_VIDEODRIVER=evdev` input-only driver). If the device's SDL2 was
  built **without** libudev it does not scan `/dev/input` automatically —
  export `SDL_EVDEV_DEVICES` with an explicit device list in that case
  (see troubleshooting).
- **Cores**: `*_libretro.so` files in the configured `cores.dirs`
  (default `/usr/lib/libretro`).
- **ROMs**: under `~/roms/<core name>` by default (see the
  [rom_dirs](README.md#rom-directories) fallback chain in the README).
- **Emulator**: the `launch.template` command (e.g. `retrorun-sdl2-picocalc`
  on the Picocalc-based handheld, or `retroarch -L {core} {rom}`) must be
  installed and on `PATH`.

Verify on the device with `retro-select check` before relying on it.

## Troubleshooting

| Symptom | Cause / fix |
|---------|-------------|
| `sdl backend not compiled in (build with -tags sdl)` | Built without the SDL tag — use `make build-sdl` |
| `sdl window: ...` / SDL init failure | No display available; install/start a display server or use the fbdev/null backend |
| Binary segfaults immediately on the handheld | It was linked against glibc — rebuild with `make cross-arm-docker` (musl) |
| `cross-arm` fails with cgo errors | Cross-compiling disables cgo by default; the Makefile sets `CGO_ENABLED=1` — don't drop it, and make sure `CC` points at a working ARM toolchain |
| `warning: no display backend available, using null` | No framebuffer match and no SDL backend compiled in — build with `-tags sdl` or fix `display.fb`/`width`/`height` |
| `fbdev: ... device is WxH, config wants WxH` | The framebuffer resolution does not match `display.width`/`height`; `auto` then refuses it on purpose |
| `warning: keyboard input disabled: ...` | SDL2 keyboard failed to start: no read permission on `/dev/input/event*` (join the `input` group), or the device's SDL2 is older than 2.24 / built without udev (see next row) |
| No key responds on the device | The device's SDL2 was built without libudev, so it never scans `/dev/input` — export `SDL_EVDEV_DEVICES="2:/dev/input/event0,2:/dev/input/event1"` (class `2` = keyboard) listing the keyboard nodes, or use an SDL2 built with udev |
| `broken core ...: not a libretro core` | The `.so` is not a libretro core or is built for a different architecture; `check` lists it but the UI shows it dimmed as unavailable |
| `launch template: unknown placeholder ...` | Fix the placeholders in `launch.template` (`{core}`, `{core_name}`, `{rom}`, `{rom_dir}` are the only valid ones) |
