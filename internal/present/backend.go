package present

import (
	"fmt"
	"os"

	"github.com/gurubook/retro-select/internal/config"
	"github.com/gurubook/retro-select/internal/input"
)

// New creates the display backend selected by the configuration.
//
// With backend "auto": fbdev is used when the configured framebuffer
// device exists and its resolution matches the configured display size;
// otherwise SDL (when compiled in, -tags sdl); otherwise null.
func New(cfg *config.Config) (Backend, error) {
	switch cfg.Display.Backend {
	case config.BackendNull:
		return NewNull(), nil
	case config.BackendFBDev:
		return NewFBDev(cfg.Display.FB, cfg.Display.Width, cfg.Display.Height, cfg.Display.Format)
	case config.BackendSDL:
		return newSDL(cfg)
	case config.BackendAuto, "":
		if b, err := tryFBDevAuto(cfg); err == nil {
			return b, nil
		}
		if sdlCompiledIn() {
			if b, err := newSDL(cfg); err == nil {
				return b, nil
			}
		}
		fmt.Fprintln(os.Stderr, "warning: no display backend available, using null")
		return NewNull(), nil
	default:
		return nil, fmt.Errorf("unknown display.backend %q", cfg.Display.Backend)
	}
}

// tryFBDevAuto opens the configured framebuffer and accepts it only when
// its resolution matches the configured display size, so an unrelated fb
// device (e.g. a desktop's 1920x1080 panel) is never scribbled on.
func tryFBDevAuto(cfg *config.Config) (Backend, error) {
	if _, err := os.Stat(cfg.Display.FB); err != nil {
		return nil, err
	}
	return NewFBDev(cfg.Display.FB, cfg.Display.Width, cfg.Display.Height, cfg.Display.Format)
}

// Null is a backend that discards frames; useful headless.
type Null struct{}

// NewNull returns a Null backend.
func NewNull() *Null { return &Null{} }

func (n *Null) Size() (int, int)            { return 0, 0 }
func (n *Null) Present(*Canvas) error       { return nil }
func (n *Null) PollActions() []input.Action { return nil }
func (n *Null) HandlesKeyboard() bool       { return false }
func (n *Null) Close() error                { return nil }

// checkFormat compares an explicit configured format against the device's
// bits-per-pixel; it returns a warning string ("" when they agree or the
// format is auto).
func checkFormat(want string, gotBPP int) string {
	if want == "" || want == config.FormatAuto {
		return ""
	}
	switch want {
	case config.FormatRGB565:
		if gotBPP != 16 {
			return fmt.Sprintf("display.format=%s but device reports %d bpp", want, gotBPP)
		}
	case config.FormatXRGB8888:
		if gotBPP != 32 {
			return fmt.Sprintf("display.format=%s but device reports %d bpp", want, gotBPP)
		}
	}
	return ""
}
