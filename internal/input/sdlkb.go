//go:build sdl

package input

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"

	"github.com/veandco/go-sdl2/sdl"
)

// Keyboard reads navigation keys through SDL2. For backends that do not
// deliver input themselves (fbdev, null) it initializes SDL's
// input-only "evdev" video driver (SDL >= 2.24): SDL polls
// /dev/input/event* and delivers key events without a window or a
// display context, so the display path (fbdev on the device) stays
// independent. The process needs read access to the input devices
// (typically: the user belongs to the "input" group).
type Keyboard struct{}

// OpenKeyboard opens the keyboard source named by device: "" / "off" /
// "none" disable it, "auto" and "sdl" open the SDL2 keyboard (SDL picks
// the input devices itself). Explicit evdev device paths are no longer
// supported.
func OpenKeyboard(device string) (*Keyboard, error) {
	switch strings.ToLower(strings.TrimSpace(device)) {
	case "", "off", "none":
		return nil, nil
	case "auto", "sdl":
		return openSDL()
	default:
		return nil, fmt.Errorf("input.device %q: only \"auto\", \"sdl\" and \"off\" are supported (SDL2 selects input devices itself)", device)
	}
}

// openSDL initializes SDL for keyboard input only. The "evdev" video
// driver is forced unless the user already set SDL_VIDEODRIVER: it
// polls evdev keyboards and queues key events without creating windows
// or touching any display.
func openSDL() (*Keyboard, error) {
	if os.Getenv("SDL_VIDEODRIVER") == "" {
		if !sdl.SetHint("SDL_VIDEODRIVER", "evdev") {
			return nil, errors.New("sdl: could not set the SDL_VIDEODRIVER hint")
		}
	}
	if err := sdl.Init(sdl.INIT_VIDEO); err != nil {
		return nil, fmt.Errorf("sdl init: %w (keyboard input needs SDL >= 2.24 and read access to /dev/input/event*)", err)
	}
	return &Keyboard{}, nil
}

// Poll returns the input events triggered by pending SDL key events:
// navigation actions and typed characters (list search). It never
// blocks.
func (k *Keyboard) Poll() []Event {
	var out []Event
	for {
		ev := sdl.PollEvent()
		if ev == nil {
			break
		}
		e, ok := ev.(*sdl.KeyboardEvent)
		if !ok {
			continue
		}
		if evt, ok := KeyDownEvent(e); ok {
			out = append(out, evt)
		}
	}
	return out
}

// KeyAction maps SDL2 key symbols to navigation actions. It is the
// single source of truth for the key map, shared with the SDL display
// backend (internal/present). Letter, digit and space keys are
// deliberately NOT part of the map: they feed the list search (see
// KeyChar). ActionQuit is only produced by window-close events, which
// the display backends deliver themselves.
func KeyAction(sym sdl.Keycode) (Action, bool) {
	switch sym {
	case sdl.K_UP:
		return ActionUp, true
	case sdl.K_DOWN:
		return ActionDown, true
	case sdl.K_RETURN, sdl.K_KP_ENTER:
		return ActionSelect, true
	case sdl.K_ESCAPE:
		return ActionBack, true
	case sdl.K_BACKSPACE:
		return ActionDelete, true
	}
	return ActionNone, false
}

// KeyChar maps a key symbol to the character it types for the list
// search. SDL key codes for printable ASCII are their ASCII values by
// design, so the range check is the (US-layout) mapping itself. It
// never relies on SDL_TEXTINPUT events, which the input-only evdev
// driver does not guarantee, so the SDL window backend and the device
// keyboard source behave identically.
//
// Ctrl/Alt/GUI combinations are shortcuts, not text, and produce no
// character; Shift uppercases letters. (Shifted punctuation and
// CapsLock are not reflected — matching is case-insensitive, and the
// query display only suffers cosmetically.)
func KeyChar(sym sdl.Keycode, mod uint16) (rune, bool) {
	if sym < sdl.K_SPACE || sym > sdl.K_z {
		return 0, false
	}
	if mod&(sdl.KMOD_CTRL|sdl.KMOD_ALT|sdl.KMOD_GUI) != 0 {
		return 0, false
	}
	r := rune(sym)
	if mod&sdl.KMOD_SHIFT != 0 && unicode.IsLetter(r) {
		r = unicode.ToUpper(r)
	}
	return r, true
}

// KeyDownEvent translates one KEYDOWN keyboard event into an Event:
// navigation via KeyAction, printable characters via KeyChar. Key
// repeat is honored for movement and text only — never for select,
// back, delete or quit — so a held key cannot fire off launches. ok is
// false when the event yields nothing.
func KeyDownEvent(e *sdl.KeyboardEvent) (Event, bool) {
	if e == nil || e.Type != sdl.KEYDOWN {
		return Event{}, false
	}
	if act, ok := KeyAction(e.Keysym.Sym); ok {
		if e.Repeat > 0 && act != ActionUp && act != ActionDown {
			return Event{}, false
		}
		return Event{Act: act}, true
	}
	if r, ok := KeyChar(e.Keysym.Sym, e.Keysym.Mod); ok {
		return Event{Rune: r}, true
	}
	return Event{}, false
}

// Close shuts down the SDL2 video subsystem.
func (k *Keyboard) Close() error {
	sdl.Quit()
	return nil
}

// String describes the source for logging: how the keyboard is wired.
func (k *Keyboard) String() string {
	return "SDL2 keyboard (evdev driver)"
}
