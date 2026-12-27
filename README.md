# retro-select

A graphical ROM selector for [libretro](https://www.libretro.com/) cores, designed
for small (320×320) framebuffer displays on Linux handhelds like [clockwworkpi Picocalc](https://www.clockworkpi.com/picocalc) with Luckfox Lyra board, the main target.

retro-select scans configured directories for `*_libretro.so` core shared
objects, probes each one for its metadata (name, version, valid extensions),
lists the ROMs it finds, and launches your emulator of choice when you pick a
game. It is meant to run bare-metal on a handheld — drawing directly on the
Linux framebuffer while reading the keyboard through SDL2 — while remaining
pleasant to develop against on a desktop via an SDL2 window.

## Features

- **Core discovery**: finds libretro cores by glob pattern and reads their
  metadata by `dlopen`-ing them and calling only the metadata entry points
  (`retro_api_version`, `retro_get_system_info`). Probing never calls
  `retro_init` and is side-effect free.
- **Two-screen UI**: a paginated core list, then a paginated ROM list per
  core, drawn into an in-memory canvas with an embedded retro font.
- **Type-ahead search**: typing any printable character on either list
  filters it to the entries whose name contains the query (case-insensitive
  substring); arrows and Enter keep navigating the matches.
- **Multiple display backends**: Linux framebuffer (`fbdev`) for the device,
  SDL2 window for desktop development, and a null backend for headless use.
- **Keyboard input everywhere**: every backend gets its keys from SDL2. The
  SDL2 window backend delivers them itself; on the fbdev/null backends SDL2
  runs in its input-only "evdev" video-driver mode (SDL ≥ 2.24), reading
  `/dev/input/event*` for key events with no window and no display context.
- **Configurable launch**: a shell-like command template with
  `{core}`, `{core_name}`, `{rom}` and `{rom_dir}` placeholders, run through a
  small tokenizer that honors quoting.
- **Headless rendering**: `render-frame` draws any UI screen to a PNG, so the
  UI can be developed and tested without a display.
- **No runtime dependencies**: the font (VT323, OFL 1.1) is embedded in the
  binary; configuration is plain TOML.

## Quick start

Desktop development build (SDL2 window):

```sh
make build-sdl        # requires libsdl2 development headers
./bin/retro-select run
```

Device build (ARMv7 handheld, fbdev + SDL2 keyboard) — see [BUILD.md](BUILD.md):

```sh
make cross-arm-docker # musl-linked ARMv7 binary in bin/
```

Validate everything on the target machine first:

```sh
./bin/retro-select check
```

## Commands

```
retro-select [command] [flags]

  run                     start the selector UI (default)
  list-cores              probe and list libretro cores
  list-roms <core|path>   list the ROMs of one core
  check                   validate config, cores, rom dirs, launch template
  render-frame <screen>   render a UI screen to a PNG (headless testing)
```

`-config PATH` (or `--config PATH`, `-config=PATH`) is accepted by every
command, in any position.

Examples:

```sh
retro-select list-cores                        # NAME VERSION API EXTENSIONS STATUS PATH
retro-select list-roms snes9x                  # by core name
retro-select list-roms /usr/lib/libretro/snes9x_libretro.so
retro-select check                             # config + cores + roms + launch template
retro-select render-frame cores                # -> frame.png
retro-select render-frame -out roms.png -core snes9x roms
retro-select render-frame -out search.png -query zeld -core snes9x roms
```

Exit codes: `0` success, `1` runtime error, `2` unknown command.

## Configuration

Configuration is TOML. Search order:

1. `-config` / `--config` flag
2. `$RETRO_SELECT_CONFIG`
3. `~/.config/retro-select/config.toml`
4. `./config.toml`
5. built-in defaults (when no file exists anywhere)

Relative paths inside the file are resolved against the config file's
directory, and `~` expands to the user's home directory. A commented example
lives in [`config.toml`](config.toml).

```toml
# retro-select configuration
#
# Search order: --config flag, $RETRO_SELECT_CONFIG,
# ~/.config/retro-select/config.toml, ./config.toml, built-in defaults.

[display]
backend = "auto" # auto | fbdev | sdl | null
width = 320
height = 320
fb = "/dev/fb0"
format = "auto" # auto | rgb565 | xrgb8888 (panel pixel format)

[input]
# Keyboard source for backends that don't provide input themselves
# (fbdev, null): SDL2 reads the kernel input devices directly in
# input-only mode. "auto" enables it; "off" disables keyboard input.
# Ignored when the SDL2 backend is active (its window delivers
# keyboard input itself).
device = "auto"

[cores]
dirs = ["/usr/lib/libretro"]
pattern = "*_libretro.so"

[rom_dirs]
# Per-core directories live under the default root: default/<core name>.
default = "~/roms"
# Per-core overrides:
# gambatte = "~/roms/gb"
# snes9x = "~/roms/snes"

[ui]
# font = "/path/to/font.ttf" # default: embedded VT323 (OFL, see internal/font/OFL.txt)
# font_size = 20             # pixel size of the embedded font

[launch]
# Placeholders: {core} {core_name} {rom} {rom_dir}
template = "retrorun-sdl2-picocalc \"{core}\" \"{rom}\""
exit_after_launch = false
```

### ROM directories

Each core's ROM directory is resolved by this fallback chain:

1. the per-core `[rom_dirs]` entry (e.g. `snes9x = "..."`)
2. the `default` entry joined with the core name (`~/roms/snes9x`)
3. `~/roms/<core name>`

ROMs are matched case-insensitively against the extensions the core reports
(an empty entry in the extension list matches every file); directories and
dot-files are skipped. A file without any extension is listed for every
core — ROMs are not always named with one — and names may contain spaces.

### Launch template

Placeholders: `{core}` (path to the shared object), `{core_name}`, `{rom}`,
`{rom_dir}`. Unknown placeholders are a configuration error. The template is
tokenized first — single quotes are fully literal, double quotes honor `\"`
and `\\` escapes — and placeholders are substituted inside the resulting
tokens afterwards, so each placeholder becomes exactly one argument even
when the path contains spaces or quote characters, whether or not the
template quotes it.

`exit_after_launch` controls the handoff:

- `true` (built-in default): the emulator is started and retro-select exits —
  the emulator owns the screen.
- `false`: retro-select waits for the emulator to exit and then returns to the
  selector UI (handy when the emulator does not take over the console).

## Controls

Every backend maps the same keys (SDL2 key symbols):

| Action          | Keys                                          |
|-----------------|-----------------------------------------------|
| Up / down       | `↑` `↓`                                       |
| Select / launch | `Enter`, keypad `Enter`                       |
| Back            | `Esc`                                         |
| Delete char     | `Backspace` (search query)                    |
| Search          | any printable key — letters, digits, space, … |

Letter keys are not navigation keys: every printable character feeds the
type-ahead search (below). `Backspace` deletes the last query character
while searching, and acts like `Back` otherwise. There is no dedicated quit
key — `Back` on the core list (the root screen) quits, and closing the SDL
window quits on desktop.

Key auto-repeat is honored for movement and typed text only — never for
select, back, delete or quit — so a held key cannot fire off launches.

### Search

Typing any printable character on the core list or the ROM list narrows it
to the entries whose name contains the query (case-insensitive substring
match). The query is shown in the header (`> query` with a block cursor),
the footer position counts within the matches, and the cursor jumps to the
first match. While searching:

- `↑` / `↓` move within the matches (wrapping);
- `Enter` selects/launches the highlighted match;
- `Backspace` deletes the last character (an empty query matches
  everything);
- `Esc` exits search and restores the full list.

Search state belongs to one screen: opening a core or going back clears it.

## Display backends

| Backend | Use                                          | Keyboard           |
|---------|----------------------------------------------|--------------------|
| `fbdev` | Linux framebuffer (`/dev/fb0`), the device   | SDL2 keyboard (input-only mode) |
| `sdl`   | SDL2 window, desktop development (`-tags sdl`) | provided by the SDL2 window |
| `null`  | headless (frames discarded)                  | SDL2 keyboard (input-only mode) |

With `backend = "auto"`, fbdev is used when the configured framebuffer device
exists **and** its resolution matches the configured display size (so an
unrelated panel is never scribbled on); otherwise SDL if compiled in;
otherwise null with a warning. Pixel format (`rgb565` / `xrgb8888`) is
sanity-checked against the device's bpp and warned on mismatch.

The fbdev backend needs read/write access to the framebuffer device. The
SDL2 keyboard reads the kernel input devices itself, so read access to
`/dev/input/event*` is required (typically by joining the `input` group).

## Project layout

```
cmd/retro-select/     entry point: subcommands, main loop, render-frame
internal/config/      TOML loading, validation, path expansion
internal/cores/       core discovery + dlopen metadata probe (cgo)
internal/roms/        ROM listing by extension
internal/ui/          screen state machine + drawing
internal/present/     canvas, fbdev (cgo), SDL2 (build tag), null backends
internal/input/       action vocabulary + SDL2 keyboard reader (cgo, -tags sdl)
internal/launch/      template expansion, tokenizing, process launch
internal/font/        embedded VT323 font (OFL 1.1) + custom TTF loading
third_party/          vendored libretro.h (API header only)
```

Design notes:

- The UI is a pure state machine: `Handle` consumes `input.Event` values
  (navigation actions and typed characters), `Draw` renders into a
  `present.Canvas`, and selecting a ROM produces a `LaunchRequest` the
  caller executes. No I/O inside `internal/ui`.
- The core prober intentionally never closes `dlopen` handles — `dlclose` on
  a libretro core can crash the process.
- The key map and the character mapping live in one place (`input.KeyAction`
  / `input.KeyChar`, combined by `input.KeyDownEvent`) and are shared by the
  SDL2 window backend and the input-only keyboard source; SDL's evdev driver
  does the kernel-event decoding (and device detection) for us. Characters
  come from the key symbols themselves (ASCII-valued by SDL design), never
  from `SDL_TEXTINPUT` events, so the device and the desktop behave the same.

## Building

See [BUILD.md](BUILD.md) for requirements, the Makefile targets, ARM
cross-compilation (including the musl Docker cross-build used for the
handheld) and deployment notes.

## Licenses

retro-select itself is released under the [MIT license](LICENSE). Third-party
components keep their own licenses:

- The embedded font **VT323** is © The VT323 Project Authors, licensed under
  the SIL Open Font License 1.1 (`internal/font/OFL.txt`).
- `third_party/libretro.h` is the libretro API header, © The RetroArch team,
  distributed under its permissive MIT-style license.
