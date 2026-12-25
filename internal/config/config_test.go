package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("RETRO_SELECT_CONFIG", "")
	// Package dir has no config.toml, so nothing is found and defaults apply.
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Source() != "" {
		t.Errorf("Source = %q, want \"\"", cfg.Source())
	}
	if cfg.Display.Width != 320 || cfg.Display.Height != 320 {
		t.Errorf("display = %dx%d, want 320x320", cfg.Display.Width, cfg.Display.Height)
	}
	if cfg.Input.Device != "auto" {
		t.Errorf("input.device = %q, want \"auto\"", cfg.Input.Device)
	}
	if cfg.Cores.Pattern != "*_libretro.so" {
		t.Errorf("cores.pattern = %q", cfg.Cores.Pattern)
	}
	if cfg.Launch.Template == "" || !cfg.Launch.ExitAfterLaunch {
		t.Errorf("launch = %+v", cfg.Launch)
	}
}

func TestLoadFileExpansion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `
[display]
width = 240
height = 320

[input]
device = "/dev/input/event1"

[cores]
dirs = ["cores", "/usr/lib/libretro"]
pattern = "*_libretro.so"

[rom_dirs]
default = "~/roms"
snes9x = "roms/snes"

[launch]
template = "myemu {rom}"
exit_after_launch = false
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", "/home/tester")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Source() != path {
		t.Errorf("Source = %q, want %q", cfg.Source(), path)
	}
	if cfg.Display.Width != 240 {
		t.Errorf("display.width = %d, want 240 (file value must win)", cfg.Display.Width)
	}
	if cfg.Display.Height != 320 {
		t.Errorf("display.height = %d, want 320 (default kept)", cfg.Display.Height)
	}
	if cfg.Input.Device != "/dev/input/event1" {
		t.Errorf("input.device = %q, want /dev/input/event1", cfg.Input.Device)
	}
	// Relative dirs resolve against the config file's directory.
	want := filepath.Join(dir, "cores")
	if cfg.Cores.Dirs[0] != want {
		t.Errorf("cores.dirs[0] = %q, want %q", cfg.Cores.Dirs[0], want)
	}
	// Absolute dirs are untouched.
	if cfg.Cores.Dirs[1] != "/usr/lib/libretro" {
		t.Errorf("cores.dirs[1] = %q", cfg.Cores.Dirs[1])
	}
	// ~ expands to home; relative rom dir resolves against config dir.
	if got, want := cfg.RomDirs["default"], "/home/tester/roms"; got != want {
		t.Errorf("rom_dirs.default = %q, want %q", got, want)
	}
	if got, want := cfg.RomDirs["snes9x"], filepath.Join(dir, "roms/snes"); got != want {
		t.Errorf("rom_dirs.snes9x = %q, want %q", got, want)
	}
	if cfg.Launch.ExitAfterLaunch {
		t.Error("exit_after_launch = true, want false")
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*Config)
		want bool // want error
	}{
		{"ok", func(*Config) {}, false},
		{"bad backend", func(c *Config) { c.Display.Backend = "x11" }, true},
		{"bad format", func(c *Config) { c.Display.Format = "bgr" }, true},
		{"zero width", func(c *Config) { c.Display.Width = 0 }, true},
		{"empty pattern", func(c *Config) { c.Cores.Pattern = "" }, true},
		{"no dirs", func(c *Config) { c.Cores.Dirs = nil }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mut(cfg)
			err := cfg.Validate()
			if (err != nil) != tc.want {
				t.Fatalf("Validate() err = %v, wantError = %v", err, tc.want)
			}
		})
	}
}

func TestRomDirFallback(t *testing.T) {
	t.Setenv("HOME", "/home/tester")
	cfg := Default()

	// No entries at all: ~/roms/<name>.
	if got, want := cfg.RomDir("snes9x"), "/home/tester/roms/snes9x"; got != want {
		t.Errorf("RomDir = %q, want %q", got, want)
	}

	cfg.RomDirs = map[string]string{"default": "/roms"}
	if got, want := cfg.RomDir("gambatte"), "/roms/gambatte"; got != want {
		t.Errorf("RomDir = %q, want %q", got, want)
	}

	// Per-core override wins over default.
	cfg.RomDirs["gambatte"] = "/special/gb"
	if got, want := cfg.RomDir("gambatte"), "/special/gb"; got != want {
		t.Errorf("RomDir = %q, want %q", got, want)
	}
}
