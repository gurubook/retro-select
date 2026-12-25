//go:build sdl

package present

import (
	"os"
	"slices"
	"testing"

	"github.com/gurubook/retro-select/internal/config"
	"github.com/gurubook/retro-select/internal/input"
	"github.com/veandco/go-sdl2/sdl"
)

func TestKeyAction(t *testing.T) {
	cases := []struct {
		sym  sdl.Keycode
		want input.Action
	}{
		{sdl.K_UP, input.ActionUp},
		{sdl.K_k, input.ActionUp},
		{sdl.K_w, input.ActionUp},
		{sdl.K_DOWN, input.ActionDown},
		{sdl.K_j, input.ActionDown},
		{sdl.K_s, input.ActionDown},
		{sdl.K_RETURN, input.ActionSelect},
		{sdl.K_KP_ENTER, input.ActionSelect},
		{sdl.K_SPACE, input.ActionSelect},
		{sdl.K_z, input.ActionSelect},
		{sdl.K_ESCAPE, input.ActionBack},
		{sdl.K_x, input.ActionBack},
		{sdl.K_BACKSPACE, input.ActionBack},
		{sdl.K_q, input.ActionQuit},
	}
	for _, c := range cases {
		got, ok := keyAction(c.sym)
		if !ok || got != c.want {
			t.Errorf("keyAction(%d) = (%v, %v), want (%v, true)", c.sym, got, ok, c.want)
		}
	}
	if _, ok := keyAction(sdl.K_a); ok {
		t.Error("keyAction(K_a) must not map")
	}
}

func TestSDLBackendPollActions(t *testing.T) {
	os.Setenv("SDL_VIDEODRIVER", "dummy")
	defer os.Unsetenv("SDL_VIDEODRIVER")

	cfg := config.Default()
	b, err := newSDL(cfg)
	if err != nil {
		t.Skipf("sdl backend unavailable: %v", err)
	}
	defer b.Close()

	w, h := b.Size()
	if w != cfg.Display.Width || h != cfg.Display.Height {
		t.Errorf("size = %dx%d, want %dx%d", w, h, cfg.Display.Width, cfg.Display.Height)
	}
	if !b.HandlesKeyboard() {
		t.Error("sdl backend must claim keyboard handling")
	}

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

	got := b.PollActions()
	want := []input.Action{input.ActionDown, input.ActionSelect, input.ActionDown}
	if !slices.Equal(got, want) {
		t.Errorf("PollActions = %v, want %v", got, want)
	}

	// Present must accept a canvas of the backend's size.
	if err := b.Present(NewCanvas(w, h)); err != nil {
		t.Errorf("Present: %v", err)
	}
}
