package present

import (
	"testing"

	"github.com/gurubook/retro-select/internal/config"
)

func TestNewNullBackend(t *testing.T) {
	cfg := config.Default()
	cfg.Display.Backend = config.BackendNull
	b, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(*Null); !ok {
		t.Fatalf("backend = %T, want *Null", b)
	}
	if b.HandlesKeyboard() {
		t.Error("Null backend must not claim keyboard handling")
	}
	if err := b.Present(NewCanvas(4, 4)); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNewUnknownBackend(t *testing.T) {
	cfg := config.Default()
	cfg.Display.Backend = "wayland"
	if _, err := New(cfg); err == nil {
		t.Fatal("want error for unknown backend")
	}
}

func TestNewExplicitFBDevMissing(t *testing.T) {
	cfg := config.Default()
	cfg.Display.Backend = config.BackendFBDev
	cfg.Display.FB = "/nonexistent/fb0-retro-select-test"
	if _, err := New(cfg); err == nil {
		t.Fatal("want error for missing fb device")
	}
}

func TestCheckFormat(t *testing.T) {
	cases := []struct {
		want string
		bpp  int
		warn bool
	}{
		{"auto", 16, false},
		{"", 24, false},
		{"rgb565", 16, false},
		{"rgb565", 32, true},
		{"xrgb8888", 32, false},
		{"xrgb8888", 16, true},
	}
	for _, c := range cases {
		got := checkFormat(c.want, c.bpp)
		if (got != "") != c.warn {
			t.Errorf("checkFormat(%q, %d) = %q, want warn=%v", c.want, c.bpp, got, c.warn)
		}
	}
}
