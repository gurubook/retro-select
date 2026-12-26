// Package config loads and validates retro-select configuration.
//
// Configuration is TOML. When no explicit path is given, files are searched
// in this order:
//
//  1. $RETRO_SELECT_CONFIG
//  2. ~/.config/retro-select/config.toml
//  3. ./config.toml
//
// If no file is found, built-in defaults are used. Relative paths inside the
// file are resolved against the file's directory; "~" expands to the user's
// home directory.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Display backend selectors.
const (
	BackendAuto  = "auto" // fbdev if the device matches, else SDL, else null
	BackendFBDev = "fbdev"
	BackendSDL   = "sdl"
	BackendNull  = "null"
)

// Panel pixel formats.
const (
	FormatAuto     = "auto" // detect from the framebuffer device
	FormatRGB565   = "rgb565"
	FormatXRGB8888 = "xrgb8888"
)

// Display configures the output device.
type Display struct {
	Backend string `toml:"backend"`
	Width   int    `toml:"width"`
	Height  int    `toml:"height"`
	FB      string `toml:"fb"`     // framebuffer device path
	Format  string `toml:"format"` // panel pixel format
}

// Input configures the keyboard source used by backends that do not
// deliver keyboard input themselves (fbdev, null).
type Input struct {
	// "auto" or "sdl" open the SDL2 keyboard (SDL selects the input
	// devices itself); "" / "off" / "none" disable it. Explicit evdev
	// device paths are rejected when the keyboard is opened.
	Device string `toml:"device"`
}

// Cores configures libretro core discovery.
type Cores struct {
	Dirs    []string `toml:"dirs"`
	Pattern string   `toml:"pattern"`
}

// UI configures presentation.
type UI struct {
	Font     string `toml:"font"`      // optional TTF path; empty = embedded font
	FontSize int    `toml:"font_size"` // pixel size of the embedded font
}

// Launch configures the command run when a ROM is selected.
type Launch struct {
	Template        string `toml:"template"`
	ExitAfterLaunch bool   `toml:"exit_after_launch"`
}

// Config is the full retro-select configuration.
type Config struct {
	Display Display           `toml:"display"`
	Input   Input             `toml:"input"`
	Cores   Cores             `toml:"cores"`
	RomDirs map[string]string `toml:"rom_dirs"`
	UI      UI                `toml:"ui"`
	Launch  Launch            `toml:"launch"`

	dir string // directory of the loaded config file, for relative paths
	src string // file the config was loaded from ("" = built-in defaults)
}

// Default returns a config with sane built-in defaults.
func Default() *Config {
	return &Config{
		Display: Display{
			Backend: BackendAuto,
			Width:   320,
			Height:  320,
			FB:      "/dev/fb0",
			Format:  FormatAuto,
		},
		Input: Input{
			Device: "auto",
		},
		Cores: Cores{
			Dirs:    []string{"/usr/lib/libretro"},
			Pattern: "*_libretro.so",
		},
		RomDirs: map[string]string{},
		UI:      UI{FontSize: 20},
		Launch: Launch{
			Template:        "retrorun-sdl2-picocalc \"{core}\" \"{rom}\"",
			ExitAfterLaunch: true,
		},
	}
}

// Load reads configuration from path. An empty path searches the default
// locations and falls back to defaults when no file exists.
func Load(path string) (*Config, error) {
	if path == "" {
		p, err := findDefault()
		if err != nil {
			return nil, err
		}
		if p == "" {
			return Default(), nil
		}
		path = p
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	cfg := Default()
	if err := toml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	cfg.dir = filepath.Dir(path)
	cfg.src = path
	cfg.normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// findDefault returns the first existing default config location, or "".
func findDefault() (string, error) {
	if p := os.Getenv("RETRO_SELECT_CONFIG"); p != "" {
		return p, nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		if p := filepath.Join(home, ".config", "retro-select", "config.toml"); fileExists(p) {
			return p, nil
		}
	}
	if fileExists("config.toml") {
		return "config.toml", nil
	}
	return "", nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// normalize expands ~ and resolves relative paths against the config dir.
func (c *Config) normalize() {
	for i, d := range c.Cores.Dirs {
		c.Cores.Dirs[i] = c.expandPath(d)
	}
	for k, v := range c.RomDirs {
		c.RomDirs[k] = c.expandPath(v)
	}
	c.UI.Font = c.expandPath(c.UI.Font)
}

// expandPath resolves a leading "~" and makes relative paths absolute
// against the config file's directory.
func (c *Config) expandPath(p string) string {
	if p == "" {
		return p
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		rest := strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/")
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, rest)
		}
	}
	if !filepath.IsAbs(p) && c.dir != "" {
		p = filepath.Join(c.dir, p)
	}
	return filepath.Clean(p)
}

// Validate reports configuration errors.
func (c *Config) Validate() error {
	switch c.Display.Backend {
	case BackendAuto, BackendFBDev, BackendSDL, BackendNull:
	default:
		return fmt.Errorf("display.backend %q: want auto|fbdev|sdl|null", c.Display.Backend)
	}
	switch c.Display.Format {
	case FormatAuto, FormatRGB565, FormatXRGB8888:
	default:
		return fmt.Errorf("display.format %q: want auto|rgb565|xrgb8888", c.Display.Format)
	}
	if c.Display.Width <= 0 || c.Display.Height <= 0 {
		return errors.New("display.width and display.height must be positive")
	}
	if c.Cores.Pattern == "" {
		return errors.New("cores.pattern must not be empty")
	}
	if len(c.Cores.Dirs) == 0 {
		return errors.New("cores.dirs must not be empty")
	}
	return nil
}

// Source returns the config file the config was loaded from, or "" when the
// built-in defaults are in use.
func (c *Config) Source() string { return c.src }

// RomDir returns the ROM directory for a core, applying the fallback chain:
// per-core entry -> default entry + "/" + core name -> ~/roms/<core name>.
func (c *Config) RomDir(coreName string) string {
	if d, ok := c.RomDirs[coreName]; ok && d != "" {
		return d
	}
	root, ok := c.RomDirs["default"]
	if !ok || root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		root = filepath.Join(home, "roms")
	}
	return filepath.Join(root, coreName)
}
