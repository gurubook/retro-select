//go:build sdl

package input

import (
	"os"
	"slices"
	"testing"

	"github.com/veandco/go-sdl2/sdl"
)

func TestKeyAction(t *testing.T) {
	cases := []struct {
		sym  sdl.Keycode
		want Action
	}{
		{sdl.K_UP, ActionUp},
		{sdl.K_k, ActionUp},
		{sdl.K_w, ActionUp},
		{sdl.K_DOWN, ActionDown},
		{sdl.K_j, ActionDown},
		{sdl.K_s, ActionDown},
		{sdl.K_RETURN, ActionSelect},
		{sdl.K_KP_ENTER, ActionSelect},
		{sdl.K_SPACE, ActionSelect},
		{sdl.K_z, ActionSelect},
		{sdl.K_ESCAPE, ActionBack},
		{sdl.K_x, ActionBack},
		{sdl.K_BACKSPACE, ActionBack},
		{sdl.K_q, ActionQuit},
	}
	for _, c := range cases {
		got, ok := KeyAction(c.sym)
		if !ok || got != c.want {
			t.Errorf("KeyAction(%d) = (%v, %v), want (%v, true)", c.sym, got, ok, c.want)
		}
	}
	if _, ok := KeyAction(sdl.K_a); ok {
		t.Error("KeyAction(K_a) must not map")
	}
}

func TestOpenKeyboardDisabled(t *testing.T) {
	for _, d := range []string{"", "off", "OFF", " none "} {
		kb, err := OpenKeyboard(d)
		if kb != nil || err != nil {
			t.Errorf("OpenKeyboard(%q) = (%v, %v), want (nil, nil)", d, kb, err)
		}
	}
}

func TestOpenKeyboardRejectsDevicePath(t *testing.T) {
	if _, err := OpenKeyboard("/dev/input/event0"); err == nil {
		t.Error("OpenKeyboard with an evdev device path must fail")
	}
}

// TestSDLKeyboardPoll drives the keyboard source through SDL's dummy
// video driver with injected key events.
func TestSDLKeyboardPoll(t *testing.T) {
	os.Setenv("SDL_VIDEODRIVER", "dummy")
	defer os.Unsetenv("SDL_VIDEODRIVER")

	kb, err := OpenKeyboard("auto")
	if err != nil {
		t.Skipf("sdl keyboard unavailable: %v", err)
	}
	defer kb.Close()

	push := func(sym sdl.Keycode, repeat uint8) {
		sdl.PushEvent(&sdl.KeyboardEvent{
			Type:   sdl.KEYDOWN,
			State:  sdl.PRESSED,
			Repeat: repeat,
			Keysym: sdl.Keysym{Sym: sym},
		})
	}
	push(sdl.K_DOWN, 0)
	push(sdl.K_RETURN, 0)
	push(sdl.K_RETURN, 1) // repeat: select must be ignored
	push(sdl.K_a, 0)      // unmapped: ignored
	push(sdl.K_DOWN, 1)   // repeat: movement allowed

	got := kb.Poll()
	want := []Action{ActionDown, ActionSelect, ActionDown}
	if !slices.Equal(got, want) {
		t.Errorf("Poll = %v, want %v", got, want)
	}
}
