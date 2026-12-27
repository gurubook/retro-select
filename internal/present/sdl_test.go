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

// TestSDLBackendPollEvents drives the backend through the shared
// input.KeyDownEvent translation (tested in the input package).
func TestSDLBackendPollEvents(t *testing.T) {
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
	push(sdl.K_a, 0)      // text: types 'a'
	push(sdl.K_x, 0)      // text: types 'x' (was: back)
	push(sdl.K_DOWN, 1)   // repeat: movement allowed

	got := b.PollEvents()
	want := []input.Event{
		{Act: input.ActionDown},
		{Act: input.ActionSelect},
		{Rune: 'a'},
		{Rune: 'x'},
		{Act: input.ActionDown},
	}
	if !slices.Equal(got, want) {
		t.Errorf("PollEvents = %v, want %v", got, want)
	}

	// Present must accept a canvas of the backend's size.
	if err := b.Present(NewCanvas(w, h)); err != nil {
		t.Errorf("Present: %v", err)
	}
}
