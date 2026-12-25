package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gurubook/retro-select/internal/config"
	"github.com/gurubook/retro-select/internal/cores"
	"github.com/gurubook/retro-select/internal/font"
	"github.com/gurubook/retro-select/internal/input"
)

// newTestApp builds an app with a temp ROM dir for one core ("snes9x") and
// one for the fallback chain ("gambatte").
func newTestApp(t *testing.T, found []cores.Core) *App {
	t.Helper()
	cfg := config.Default()
	cfg.Display.Width, cfg.Display.Height = 320, 320

	romRoot := t.TempDir()
	// The default fallback is <root>/<core name>.
	snesDir := filepath.Join(romRoot, "snes9x")
	gbDir := filepath.Join(romRoot, "gambatte")
	for _, d := range []string{snesDir, gbDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"mario.sfc", "zelda.sfc", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(snesDir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg.RomDirs = map[string]string{"default": romRoot}
	cfg.Launch.Template = "emulator -L {core} {rom}"
	cfg.Launch.ExitAfterLaunch = false

	fnt, err := font.LoadDefault(20)
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, fnt, found)
}

func testCores() []cores.Core {
	return []cores.Core{
		{Path: "/cores/gambatte_libretro.so", Name: "gambatte", Extensions: []string{".gb"}},
		{Path: "/cores/snes9x_libretro.so", Name: "snes9x", Extensions: []string{".sfc"}},
		{Path: "/cores/broken_libretro.so", Name: "broken", Err: errors.New("boom")},
	}
}

func TestNavigationWraps(t *testing.T) {
	a := newTestApp(t, testCores())
	// Three cores: down x3 returns to the first, select opens gambatte's
	// (empty) ROM list via the default/<name> fallback dir.
	for range 3 {
		a.Handle(input.ActionDown)
	}
	if got := a.takeCursor(); got != 0 {
		t.Errorf("cursor after 3 downs = %d, want 0", got)
	}
	a.Handle(input.ActionUp) // wraps to the last core
	if got := a.takeCursor(); got != 2 {
		t.Errorf("cursor after up-from-first = %d, want 2", got)
	}
}

func TestSelectCoreOpensRoms(t *testing.T) {
	a := newTestApp(t, testCores())
	a.Handle(input.ActionDown) // -> snes9x
	a.Handle(input.ActionSelect)
	if a.Screen() != ScreenRoms {
		t.Fatalf("screen = %v, want roms", a.Screen())
	}
	// .sfc files only, sorted; notes.txt filtered out.
	if got := a.takeRomNames(); !slices.Equal(got, []string{"mario.sfc", "zelda.sfc"}) {
		t.Errorf("roms = %v, want [mario.sfc zelda.sfc]", got)
	}
	// Back returns to the core list without exiting.
	a.Handle(input.ActionBack)
	if a.Screen() != ScreenCores {
		t.Fatalf("screen = %v, want cores", a.Screen())
	}
	if a.Quit() {
		t.Error("back from roms must not quit")
	}
}

func TestSelectBrokenCoreStays(t *testing.T) {
	a := newTestApp(t, testCores())
	for range 2 {
		a.Handle(input.ActionDown)
	}
	a.Handle(input.ActionSelect)
	if a.Screen() != ScreenCores {
		t.Fatalf("screen = %v, want cores (broken core must not open)", a.Screen())
	}
}

func TestSelectRomBuildsLaunchRequest(t *testing.T) {
	a := newTestApp(t, testCores())
	a.Handle(input.ActionDown) // -> snes9x
	a.Handle(input.ActionSelect)
	a.Handle(input.ActionSelect) // -> launch mario.sfc
	lr := a.TakeLaunch()
	if lr == nil {
		t.Fatal("no launch request")
	}
	want := []string{"emulator", "-L", "/cores/snes9x_libretro.so",
		filepath.Join(a.cfg.RomDir("snes9x"), "mario.sfc")}
	if !slices.Equal(lr.Args, want) {
		t.Errorf("args = %v, want %v", lr.Args, want)
	}
	// exit_after_launch=false: block until the emulator exits, then
	// return to the UI.
	if !lr.Wait {
		t.Error("exit_after_launch=false must mean Wait=true")
	}
	if a.TakeLaunch() != nil {
		t.Error("launch request must be consumed")
	}
}

func TestLaunchRomNoExtWithSpaces(t *testing.T) {
	a := newTestApp(t, testCores())
	// A ROM without an extension and with spaces in its name must be
	// listed and must launch as a single argument, even though the test
	// template does not quote {rom}.
	name := "Donkey Kong (arcade)"
	romPath := filepath.Join(a.cfg.RomDir("snes9x"), name)
	if err := os.WriteFile(romPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Handle(input.ActionDown) // -> snes9x
	a.Handle(input.ActionSelect)
	if got := a.takeRomNames(); !slices.Contains(got, name) {
		t.Fatalf("roms = %v, want it to contain %q", got, name)
	}
	// Move the cursor onto the new ROM (it sorts first).
	for i := 0; i < len(a.roms); i++ {
		if a.roms[a.romList.cursor].Name == name {
			break
		}
		a.Handle(input.ActionDown)
	}
	if a.roms[a.romList.cursor].Name != name {
		t.Fatalf("cursor never reached %q", name)
	}
	a.Handle(input.ActionSelect)
	lr := a.TakeLaunch()
	if lr == nil {
		t.Fatal("no launch request")
	}
	want := []string{"emulator", "-L", "/cores/snes9x_libretro.so", romPath}
	if !slices.Equal(lr.Args, want) {
		t.Errorf("args = %q, want %q", lr.Args, want)
	}
}

func TestBackAtRootQuits(t *testing.T) {
	a := newTestApp(t, testCores())
	a.Handle(input.ActionBack)
	if !a.Quit() {
		t.Error("back at root must quit")
	}
	a2 := newTestApp(t, testCores())
	a2.Handle(input.ActionQuit)
	if !a2.Quit() {
		t.Error("quit action must quit")
	}
}

func TestEmptyCoreList(t *testing.T) {
	a := newTestApp(t, nil)
	a.Handle(input.ActionSelect) // must not panic, must not move
	if a.Screen() != ScreenCores {
		t.Fatalf("screen = %v, want cores", a.Screen())
	}
	if a.Quit() {
		t.Error("select on empty list must not quit")
	}
}

func TestDraw(t *testing.T) {
	a := newTestApp(t, testCores())
	if !a.Dirty() {
		t.Fatal("fresh app must be dirty")
	}
	a.Draw()
	if a.Dirty() {
		t.Error("Draw must clear dirty")
	}
	if a.Canvas().W != 320 || a.Canvas().H != 320 {
		t.Errorf("canvas = %dx%d, want 320x320", a.Canvas().W, a.Canvas().H)
	}
	// Drawing every screen must not panic.
	a.Handle(input.ActionDown)
	a.Handle(input.ActionSelect)
	a.Draw()
	a.Handle(input.ActionBack)
	a.Draw()
}

// takeCursor exposes the core-list cursor for tests (via draw state is
// overkill; navigation correctness is observable through selection).
func (a *App) takeCursor() int { return a.coreList.cursor }

func (a *App) takeRomNames() []string {
	names := make([]string, 0, len(a.roms))
	for _, e := range a.roms {
		names = append(names, e.Name)
	}
	return names
}
