//go:build sdl

package input

import (
	"errors"
	"fmt"
	"os"
	"strings"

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

// Poll returns the navigation actions triggered by pending SDL key
// events. It never blocks.
func (k *Keyboard) Poll() []Action {
	var out []Action
	for {
		ev := sdl.PollEvent()
		if ev == nil {
			break
		}
		e, ok := ev.(*sdl.KeyboardEvent)
		if !ok || e.Type != sdl.KEYDOWN {
			continue
		}
		act, ok := KeyAction(e.Keysym.Sym)
		if !ok {
			continue
		}
		// Allow key repeat only for movement; never for
		// select/launch or quit.
		if e.Repeat > 0 && act != ActionUp && act != ActionDown {
			continue
		}
		out = append(out, act)
	}
	return out
}

// KeyAction maps SDL2 key symbols to navigation actions. It is the
// single source of truth for the key map, shared with the SDL display
// backend (internal/present).
func KeyAction(sym sdl.Keycode) (Action, bool) {
	switch sym {
	case sdl.K_UP, sdl.K_k, sdl.K_w:
		return ActionUp, true
	case sdl.K_DOWN, sdl.K_j, sdl.K_s:
		return ActionDown, true
	case sdl.K_RETURN, sdl.K_KP_ENTER, sdl.K_SPACE, sdl.K_z:
		return ActionSelect, true
	case sdl.K_ESCAPE, sdl.K_x, sdl.K_BACKSPACE:
		return ActionBack, true
	case sdl.K_q:
		return ActionQuit, true
	}
	return ActionNone, false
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
