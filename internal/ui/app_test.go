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

// nav and txt build input events for tests.
func nav(act input.Action) input.Event { return input.Event{Act: act} }
func txt(r rune) input.Event           { return input.Event{Rune: r} }

// typeText types a string into the app (list search).
func typeText(a *App, s string) {
	for _, r := range s {
		a.Handle(txt(r))
	}
}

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
		a.Handle(nav(input.ActionDown))
	}
	if got := a.takeCursor(); got != 0 {
		t.Errorf("cursor after 3 downs = %d, want 0", got)
	}
	a.Handle(nav(input.ActionUp)) // wraps to the last core
	if got := a.takeCursor(); got != 2 {
		t.Errorf("cursor after up-from-first = %d, want 2", got)
	}
}

func TestSelectCoreOpensRoms(t *testing.T) {
	a := newTestApp(t, testCores())
	a.Handle(nav(input.ActionDown)) // -> snes9x
	a.Handle(nav(input.ActionSelect))
	if a.Screen() != ScreenRoms {
		t.Fatalf("screen = %v, want roms", a.Screen())
	}
	// .sfc files only, sorted; notes.txt filtered out.
	if got := a.takeRomNames(); !slices.Equal(got, []string{"mario.sfc", "zelda.sfc"}) {
		t.Errorf("roms = %v, want [mario.sfc zelda.sfc]", got)
	}
	// Back returns to the core list without exiting.
	a.Handle(nav(input.ActionBack))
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
		a.Handle(nav(input.ActionDown))
	}
	a.Handle(nav(input.ActionSelect))
	if a.Screen() != ScreenCores {
		t.Fatalf("screen = %v, want cores (broken core must not open)", a.Screen())
	}
}

func TestSelectRomBuildsLaunchRequest(t *testing.T) {
	a := newTestApp(t, testCores())
	a.Handle(nav(input.ActionDown)) // -> snes9x
	a.Handle(nav(input.ActionSelect))
	a.Handle(nav(input.ActionSelect)) // -> launch mario.sfc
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
	a.Handle(nav(input.ActionDown)) // -> snes9x
	a.Handle(nav(input.ActionSelect))
	if got := a.takeRomNames(); !slices.Contains(got, name) {
		t.Fatalf("roms = %v, want it to contain %q", got, name)
	}
	// Move the cursor onto the new ROM (it sorts first).
	for i := 0; i < len(a.roms); i++ {
		if a.roms[a.romList.cursor].Name == name {
			break
		}
		a.Handle(nav(input.ActionDown))
	}
	if a.roms[a.romList.cursor].Name != name {
		t.Fatalf("cursor never reached %q", name)
	}
	a.Handle(nav(input.ActionSelect))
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
	a.Handle(nav(input.ActionBack))
	if !a.Quit() {
		t.Error("back at root must quit")
	}
	a2 := newTestApp(t, testCores())
	a2.Handle(nav(input.ActionQuit))
	if !a2.Quit() {
		t.Error("quit action must quit")
	}
}

func TestEmptyCoreList(t *testing.T) {
	a := newTestApp(t, nil)
	a.Handle(nav(input.ActionSelect)) // must not panic, must not move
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
	a.Handle(nav(input.ActionDown))
	a.Handle(nav(input.ActionSelect))
	a.Draw()
	a.Handle(nav(input.ActionBack))
	a.Draw()
	// Drawing while searching (and with no matches) must not panic.
	typeText(a, "snes")
	a.Draw()
	typeText(a, "zzz")
	a.Draw()
	a.Handle(nav(input.ActionBack)) // exit search
	a.Draw()
}

// TestSearchFiltersRoms covers type-ahead search on the ROM list:
// filtering, cursor snapping, and launching the highlighted match.
func TestSearchFiltersRoms(t *testing.T) {
	a := newTestApp(t, testCores())
	a.Handle(nav(input.ActionDown)) // -> snes9x
	a.Handle(nav(input.ActionSelect))
	typeText(a, "z")
	if got := a.visibleRomNames(); !slices.Equal(got, []string{"zelda.sfc"}) {
		t.Errorf("visible roms after 'z' = %v, want [zelda.sfc]", got)
	}
	if a.romList.cursor != 0 {
		t.Errorf("cursor = %d, want 0 (first match)", a.romList.cursor)
	}
	// Enter launches the match.
	a.Handle(nav(input.ActionSelect))
	lr := a.TakeLaunch()
	if lr == nil {
		t.Fatal("no launch request")
	}
	want := []string{"emulator", "-L", "/cores/snes9x_libretro.so",
		filepath.Join(a.cfg.RomDir("snes9x"), "zelda.sfc")}
	if !slices.Equal(lr.Args, want) {
		t.Errorf("args = %q, want %q", lr.Args, want)
	}
}

// TestSearchSubstringCaseInsensitive checks matching semantics: the
// query matches anywhere in the name, case-insensitively.
func TestSearchSubstringCaseInsensitive(t *testing.T) {
	a := newTestApp(t, testCores())
	a.Handle(nav(input.ActionDown)) // -> snes9x
	a.Handle(nav(input.ActionSelect))
	// 'a' is a substring of both names.
	typeText(a, "a")
	if got := a.visibleRomNames(); !slices.Equal(got, []string{"mario.sfc", "zelda.sfc"}) {
		t.Errorf("visible roms after 'a' = %v, want [mario.sfc zelda.sfc]", got)
	}
	// Adding 'r' narrows to mario.sfc ("ar" is not in "zelda.sfc").
	typeText(a, "r")
	if got := a.visibleRomNames(); !slices.Equal(got, []string{"mario.sfc"}) {
		t.Errorf("visible roms after 'ar' = %v, want [mario.sfc]", got)
	}
	// The query is case-insensitive: delete, then type uppercase.
	for range 2 {
		a.Handle(nav(input.ActionDelete))
	}
	typeText(a, "ZEL")
	if got := a.visibleRomNames(); !slices.Equal(got, []string{"zelda.sfc"}) {
		t.Errorf("visible roms after 'ZEL' = %v, want [zelda.sfc]", got)
	}
}

// TestSearchBackspaceAndEsc covers query editing and leaving search.
func TestSearchBackspaceAndEsc(t *testing.T) {
	a := newTestApp(t, testCores())
	a.Handle(nav(input.ActionDown)) // -> snes9x
	a.Handle(nav(input.ActionSelect))
	typeText(a, "mar")
	if got := a.visibleRomNames(); !slices.Equal(got, []string{"mario.sfc"}) {
		t.Fatalf("visible roms after 'mar' = %v, want [mario.sfc]", got)
	}
	a.Handle(nav(input.ActionDelete)) // pop 'r' -> "ma"
	if got := a.visibleRomNames(); !slices.Equal(got, []string{"mario.sfc"}) {
		t.Errorf("visible roms after 'ma' = %v, want [mario.sfc]", got)
	}
	a.Handle(nav(input.ActionDelete)) // pop 'a' -> "m"
	if got := a.visibleRomNames(); !slices.Equal(got, []string{"mario.sfc"}) {
		t.Errorf("visible roms after 'm' = %v, want [mario.sfc]", got)
	}
	a.Handle(nav(input.ActionDelete)) // empty query: still searching
	if !a.searching {
		t.Fatal("deleting to an empty query must stay in search mode")
	}
	if got := a.visibleRomNames(); !slices.Equal(got, []string{"mario.sfc", "zelda.sfc"}) {
		t.Errorf("visible roms with empty query = %v, want the full list", got)
	}
	a.Handle(nav(input.ActionDelete)) // no-op on an empty query
	if len(a.query) != 0 {
		t.Errorf("query = %q, want empty", string(a.query))
	}
	// Esc exits search: full list, cursor reset, still on the ROM screen.
	a.Handle(nav(input.ActionBack))
	if a.searching {
		t.Error("esc must exit search")
	}
	if a.Screen() != ScreenRoms {
		t.Errorf("screen = %v, want roms (esc must not leave the screen)", a.Screen())
	}
	if a.romList.cursor != 0 {
		t.Errorf("cursor = %d, want 0 after exiting search", a.romList.cursor)
	}
	if got := a.visibleRomNames(); !slices.Equal(got, []string{"mario.sfc", "zelda.sfc"}) {
		t.Errorf("visible roms after exit = %v, want the full list", got)
	}
}

// TestBackspaceActsAsBackOutsideSearch keeps the old Backspace role
// when no query is being edited.
func TestBackspaceActsAsBackOutsideSearch(t *testing.T) {
	a := newTestApp(t, testCores())
	a.Handle(nav(input.ActionDown)) // -> snes9x
	a.Handle(nav(input.ActionSelect))
	a.Handle(nav(input.ActionDelete)) // backspace = back
	if a.Screen() != ScreenCores {
		t.Errorf("screen = %v, want cores", a.Screen())
	}
	a2 := newTestApp(t, testCores())
	a2.Handle(nav(input.ActionDelete)) // backspace at root = back = quit
	if !a2.Quit() {
		t.Error("backspace at root must quit")
	}
}

// TestSearchFiltersCores covers search on the core screen and clearing
// the query on screen transitions.
func TestSearchFiltersCores(t *testing.T) {
	a := newTestApp(t, testCores())
	typeText(a, "snes")
	if got := a.visibleCoreNames(); !slices.Equal(got, []string{"snes9x"}) {
		t.Errorf("visible cores after 'snes' = %v, want [snes9x]", got)
	}
	a.Handle(nav(input.ActionSelect))
	if a.Screen() != ScreenRoms {
		t.Fatalf("screen = %v, want roms", a.Screen())
	}
	if a.searching {
		t.Error("opening a core must clear the search")
	}
	if got := a.takeRomNames(); !slices.Equal(got, []string{"mario.sfc", "zelda.sfc"}) {
		t.Errorf("roms = %v, want the unfiltered list", got)
	}
}

// TestSearchNoMatches checks the empty result set: select does nothing,
// navigation and drawing stay safe.
func TestSearchNoMatches(t *testing.T) {
	a := newTestApp(t, testCores())
	typeText(a, "zzz")
	if n := a.listLen(); n != 0 {
		t.Errorf("listLen = %d, want 0", n)
	}
	a.Handle(nav(input.ActionSelect)) // must not panic or launch
	if lr := a.TakeLaunch(); lr != nil {
		t.Error("select with no matches must not launch")
	}
	a.Handle(nav(input.ActionDown)) // empty view: navigation is safe
	a.Handle(nav(input.ActionUp))
	a.Draw() // must not panic
}

// TestSearchSpaceIsText verifies that Space feeds the query instead of
// selecting (launch is Enter/keypad-Enter only).
func TestSearchSpaceIsText(t *testing.T) {
	a := newTestApp(t, testCores())
	name := "Donkey Kong (arcade)"
	romPath := filepath.Join(a.cfg.RomDir("snes9x"), name)
	if err := os.WriteFile(romPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.Handle(nav(input.ActionDown)) // -> snes9x
	a.Handle(nav(input.ActionSelect))
	typeText(a, "donkey")
	if got := a.visibleRomNames(); !slices.Equal(got, []string{name}) {
		t.Fatalf("visible roms after 'donkey' = %v, want [%q]", got, name)
	}
	a.Handle(txt(' ')) // space must type, not select
	if !a.searching {
		t.Error("space must stay in search mode")
	}
	if lr := a.TakeLaunch(); lr != nil {
		t.Errorf("space must not launch, got %v", lr.Args)
	}
	if got := a.visibleRomNames(); !slices.Equal(got, []string{name}) {
		t.Errorf("visible roms after 'donkey ' = %v, want [%q]", got, name)
	}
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

// visibleRomNames returns the ROM names currently shown (filtered while
// searching).
func (a *App) visibleRomNames() []string {
	return itemNames(a.visibleRoms())
}

// visibleCoreNames returns the core names currently shown (filtered
// while searching).
func (a *App) visibleCoreNames() []string {
	return itemNames(a.visibleCores())
}

func itemNames(items []listItem) []string {
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.text)
	}
	return names
}
