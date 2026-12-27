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
		{sdl.K_DOWN, ActionDown},
		{sdl.K_RETURN, ActionSelect},
		{sdl.K_KP_ENTER, ActionSelect},
		{sdl.K_ESCAPE, ActionBack},
		{sdl.K_BACKSPACE, ActionDelete},
	}
	for _, c := range cases {
		got, ok := KeyAction(c.sym)
		if !ok || got != c.want {
			t.Errorf("KeyAction(%d) = (%v, %v), want (%v, true)", c.sym, got, ok, c.want)
		}
	}
	// Letter, digit and space keys feed the search, not navigation.
	for _, sym := range []sdl.Keycode{
		sdl.K_a, sdl.K_w, sdl.K_j, sdl.K_k, sdl.K_i, sdl.K_l,
		sdl.K_z, sdl.K_x, sdl.K_q, sdl.K_s, sdl.K_SPACE, sdl.K_1,
	} {
		if _, ok := KeyAction(sym); ok {
			t.Errorf("KeyAction(%d) must not map (text keys feed the search)", sym)
		}
	}
}

func TestKeyChar(t *testing.T) {
	cases := []struct {
		sym  sdl.Keycode
		mod  uint16
		want rune
	}{
		{sdl.K_a, 0, 'a'},
		{sdl.K_z, 0, 'z'},
		{sdl.K_a, sdl.KMOD_SHIFT, 'A'},
		{sdl.K_z, sdl.KMOD_SHIFT, 'Z'},
		{sdl.K_0, 0, '0'},
		{sdl.K_9, 0, '9'},
		{sdl.K_SPACE, 0, ' '},
		{sdl.K_EXCLAIM, 0, '!'},
		{sdl.K_QUOTE, 0, '\''},
		{sdl.K_COMMA, 0, ','},
		{sdl.K_MINUS, 0, '-'},
		{sdl.K_PERIOD, 0, '.'},
		{sdl.K_SLASH, 0, '/'},
		{sdl.K_LEFTBRACKET, 0, '['},
		{sdl.K_BACKSLASH, 0, '\\'},
		{sdl.K_BACKQUOTE, 0, '`'},
	}
	for _, c := range cases {
		got, ok := KeyChar(c.sym, c.mod)
		if !ok || got != c.want {
			t.Errorf("KeyChar(%d, %d) = (%q, %v), want (%q, true)", c.sym, c.mod, got, ok, c.want)
		}
	}
	// Non-text keys produce no character.
	for _, sym := range []sdl.Keycode{
		sdl.K_UNKNOWN, sdl.K_RETURN, sdl.K_KP_ENTER, sdl.K_ESCAPE,
		sdl.K_BACKSPACE, sdl.K_TAB, sdl.K_UP, sdl.K_DOWN, sdl.K_F1,
	} {
		if _, ok := KeyChar(sym, 0); ok {
			t.Errorf("KeyChar(%d) must not produce a character", sym)
		}
	}
	// Shortcut combinations are not text.
	for _, mod := range []uint16{sdl.KMOD_CTRL, sdl.KMOD_ALT, sdl.KMOD_GUI} {
		if _, ok := KeyChar(sdl.K_c, mod); ok {
			t.Errorf("KeyChar(K_c, %d) must not produce a character", mod)
		}
	}
}

func TestKeyDownEventRepeat(t *testing.T) {
	ev := func(sym sdl.Keycode, repeat uint8) *sdl.KeyboardEvent {
		return &sdl.KeyboardEvent{
			Type:   sdl.KEYDOWN,
			State:  sdl.PRESSED,
			Repeat: repeat,
			Keysym: sdl.Keysym{Sym: sym},
		}
	}
	// Movement repeats.
	if got, ok := KeyDownEvent(ev(sdl.K_DOWN, 1)); !ok || got.Act != ActionDown {
		t.Errorf("repeated K_DOWN = (%v, %v), want (down, true)", got, ok)
	}
	// Text repeats.
	if got, ok := KeyDownEvent(ev(sdl.K_a, 1)); !ok || got.Rune != 'a' {
		t.Errorf("repeated K_a = (%v, %v), want (text 'a', true)", got, ok)
	}
	// Select, back, delete and quit never repeat.
	for _, sym := range []sdl.Keycode{sdl.K_RETURN, sdl.K_KP_ENTER, sdl.K_ESCAPE, sdl.K_BACKSPACE} {
		if _, ok := KeyDownEvent(ev(sym, 1)); ok {
			t.Errorf("repeated K_%d must be ignored", sym)
		}
	}
	// Non-KEYDOWN events yield nothing.
	up := ev(sdl.K_UP, 0)
	up.Type = sdl.KEYUP
	if _, ok := KeyDownEvent(up); ok {
		t.Error("KEYUP must be ignored")
	}
	if _, ok := KeyDownEvent(nil); ok {
		t.Error("nil event must be ignored")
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
	push(sdl.K_a, 0)      // text: types 'a'
	push(sdl.K_x, 0)      // text: types 'x' (was: back)
	push(sdl.K_SPACE, 0)  // text: types ' ' (was: select)
	push(sdl.K_DOWN, 1)   // repeat: movement allowed

	got := kb.Poll()
	want := []Event{
		{Act: ActionDown},
		{Act: ActionSelect},
		{Rune: 'a'},
		{Rune: 'x'},
		{Rune: ' '},
		{Act: ActionDown},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Poll = %v, want %v", got, want)
	}
}
