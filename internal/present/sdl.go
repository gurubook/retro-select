//go:build sdl

package present

import (
	"fmt"
	"unsafe"

	"github.com/gurubook/retro-select/internal/config"
	"github.com/gurubook/retro-select/internal/input"
	"github.com/veandco/go-sdl2/sdl"
)

func sdlCompiledIn() bool { return true }

func newSDL(cfg *config.Config) (Backend, error) {
	w, h := int32(cfg.Display.Width), int32(cfg.Display.Height)
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("sdl: invalid window size %dx%d", w, h)
	}
	if err := sdl.Init(sdl.INIT_VIDEO); err != nil {
		return nil, fmt.Errorf("sdl init: %w", err)
	}
	win, err := sdl.CreateWindow("retro-select", sdl.WINDOWPOS_UNDEFINED, sdl.WINDOWPOS_UNDEFINED, w, h, sdl.WINDOW_SHOWN)
	if err != nil {
		sdl.Quit()
		return nil, fmt.Errorf("sdl window: %w", err)
	}
	// flags 0: let SDL pick the best driver (accelerated when available,
	// software otherwise — fine for a 320x320 canvas and works headless).
	ren, err := sdl.CreateRenderer(win, -1, 0)
	if err != nil {
		win.Destroy()
		sdl.Quit()
		return nil, fmt.Errorf("sdl renderer: %w", err)
	}
	tex, err := ren.CreateTexture(sdl.PIXELFORMAT_ARGB8888, sdl.TEXTUREACCESS_STREAMING, w, h)
	if err != nil {
		ren.Destroy()
		win.Destroy()
		sdl.Quit()
		return nil, fmt.Errorf("sdl texture: %w", err)
	}
	return &sdlBackend{win: win, renderer: ren, tex: tex, w: w, h: h}, nil
}

type sdlBackend struct {
	win      *sdl.Window
	renderer *sdl.Renderer
	tex      *sdl.Texture
	w, h     int32
}

func (b *sdlBackend) Size() (int, int) { return int(b.w), int(b.h) }

func (b *sdlBackend) Present(canvas *Canvas) error {
	// image.RGBA memory layout (R,G,B,A bytes) matches
	// SDL_PIXELFORMAT_ARGB8888 on little-endian hosts.
	if len(canvas.Img.Pix) == 0 {
		return nil
	}
	if err := b.tex.Update(nil, unsafe.Pointer(&canvas.Img.Pix[0]), canvas.Img.Stride); err != nil {
		return fmt.Errorf("sdl texture update: %w", err)
	}
	b.renderer.Clear()
	b.renderer.Copy(b.tex, nil, nil)
	b.renderer.Present()
	return nil
}

// HandlesKeyboard reports that the SDL2 backend delivers keyboard
// input through PollActions; no separate keyboard source is needed.
func (b *sdlBackend) HandlesKeyboard() bool { return true }

func (b *sdlBackend) PollActions() []input.Action {
	var actions []input.Action
	for {
		ev := sdl.PollEvent()
		if ev == nil {
			break
		}
		switch e := ev.(type) {
		case *sdl.QuitEvent:
			return append(actions, input.ActionQuit)
		case *sdl.WindowEvent:
			if e.Event == sdl.WINDOWEVENT_CLOSE {
				return append(actions, input.ActionQuit)
			}
		case *sdl.KeyboardEvent:
			if e.Type != sdl.KEYDOWN {
				continue
			}
			act, ok := keyAction(e.Keysym.Sym)
			if !ok {
				continue
			}
			// Allow key repeat only for movement; never for
			// select/launch or quit.
			if e.Repeat > 0 && act != input.ActionUp && act != input.ActionDown {
				continue
			}
			actions = append(actions, act)
		}
	}
	return actions
}

func keyAction(sym sdl.Keycode) (input.Action, bool) {
	switch sym {
	case sdl.K_UP, sdl.K_k, sdl.K_w:
		return input.ActionUp, true
	case sdl.K_DOWN, sdl.K_j, sdl.K_s:
		return input.ActionDown, true
	case sdl.K_RETURN, sdl.K_KP_ENTER, sdl.K_SPACE, sdl.K_z:
		return input.ActionSelect, true
	case sdl.K_ESCAPE, sdl.K_x, sdl.K_BACKSPACE:
		return input.ActionBack, true
	case sdl.K_q:
		return input.ActionQuit, true
	}
	return input.ActionNone, false
}

func (b *sdlBackend) Close() error {
	if b.tex != nil {
		b.tex.Destroy()
	}
	if b.renderer != nil {
		b.renderer.Destroy()
	}
	if b.win != nil {
		b.win.Destroy()
	}
	sdl.Quit()
	return nil
}
