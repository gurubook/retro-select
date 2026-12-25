//go:build !sdl

package present

import (
	"errors"

	"github.com/gurubook/retro-select/internal/config"
)

func sdlCompiledIn() bool { return false }

func newSDL(cfg *config.Config) (Backend, error) {
	return nil, errors.New("sdl backend not compiled in (build with -tags sdl)")
}
