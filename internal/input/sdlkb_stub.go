//go:build !sdl

package input

import (
	"errors"
	"strings"
)

// Keyboard reads navigation keys through SDL2. Without the sdl build
// tag no keyboard source is compiled in: only "off" is accepted.
type Keyboard struct{}

// OpenKeyboard opens the keyboard source named by device: "" / "off" /
// "none" disable it. Every other value fails — keyboard input requires
// an SDL2 build (-tags sdl).
func OpenKeyboard(device string) (*Keyboard, error) {
	switch strings.ToLower(strings.TrimSpace(device)) {
	case "", "off", "none":
		return nil, nil
	default:
		return nil, errors.New("keyboard input requires an SDL2 build (-tags sdl)")
	}
}

// Poll returns no actions: no keyboard source is compiled in.
func (k *Keyboard) Poll() []Action { return nil }

// Close is a no-op.
func (k *Keyboard) Close() error { return nil }

// String describes the source for logging.
func (k *Keyboard) String() string {
	return "no keyboard source (build with -tags sdl)"
}
