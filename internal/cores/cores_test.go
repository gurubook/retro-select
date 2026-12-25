package cores

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeCoreSrc is a minimal libretro core. FAKE_* macros are injected via -D.
const fakeCoreSrc = `
#include "libretro.h"

unsigned retro_api_version(void) { return FAKE_API_VERSION; }

void retro_get_system_info(struct retro_system_info *info) {
    info->library_name = FAKE_NAME;
    info->library_version = FAKE_VERSION;
    info->valid_extensions = FAKE_EXTENSIONS;
    info->need_fullpath = true;
    info->block_extract = false;
}
`

// buildFakeCore compiles a fake libretro core shared object into dir and
// returns its path. Tests skip when gcc is unavailable.
func buildFakeCore(t *testing.T, dir, fileName string, defines [][2]string) string {
	t.Helper()
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gcc not available")
	}
	hdr, err := filepath.Abs(filepath.Join("..", "..", "third_party"))
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, fileName+".c")
	out := filepath.Join(dir, fileName)
	if err := os.WriteFile(src, []byte(fakeCoreSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"-shared", "-fPIC", "-o", out, src, "-I", hdr}
	for _, d := range defines {
		args = append(args, "-D"+d[0]+"="+d[1])
	}
	cmd := exec.Command("gcc", args...)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc %v: %v\n%s", args, err, msg)
	}
	return out
}

func TestProbeValid(t *testing.T) {
	dir := t.TempDir()
	so := buildFakeCore(t, dir, "snes9x_libretro.so", [][2]string{
		{"FAKE_API_VERSION", "1"},
		{"FAKE_NAME", `"snes9x"`},
		{"FAKE_VERSION", `"1.0.0"`},
		{"FAKE_EXTENSIONS", `"smc|sfc"`},
	})
	c := Probe(so)
	if !c.Valid() {
		t.Fatalf("Probe: %v", c.Err)
	}
	if c.Name != "snes9x" {
		t.Errorf("Name = %q, want snes9x", c.Name)
	}
	if c.Version != "1.0.0" {
		t.Errorf("Version = %q", c.Version)
	}
	if c.APIVersion != 1 {
		t.Errorf("APIVersion = %d, want 1", c.APIVersion)
	}
	if strings.Join(c.Extensions, "|") != "smc|sfc" {
		t.Errorf("Extensions = %v", c.Extensions)
	}
}

func TestProbeMissingSymbol(t *testing.T) {
	dir := t.TempDir()
	// A shared object without any retro_* symbols.
	src := filepath.Join(dir, "notacore.c")
	out := filepath.Join(dir, "notacore_libretro.so")
	if err := os.WriteFile(src, []byte("int dummy(void){return 0;}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gcc not available")
	}
	cmd := exec.Command("gcc", "-shared", "-fPIC", "-o", out, src)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, msg)
	}
	c := Probe(out)
	if c.Valid() {
		t.Fatal("Probe succeeded on a non-core .so")
	}
	if !strings.Contains(c.Err.Error(), "retro_api_version") {
		t.Errorf("Err = %v, want missing retro_api_version", c.Err)
	}
	// Fallback name still works for display purposes.
	if c.Name != "notacore" {
		t.Errorf("Name = %q, want notacore", c.Name)
	}
}

func TestProbeMissingFile(t *testing.T) {
	c := Probe("/nonexistent/path/core_libretro.so")
	if c.Valid() {
		t.Fatal("Probe succeeded on a missing file")
	}
}

func TestScan(t *testing.T) {
	dir := t.TempDir()
	a := buildFakeCore(t, dir, "aaa_libretro.so", [][2]string{
		{"FAKE_API_VERSION", "1"},
		{"FAKE_NAME", `"zeta"`},
		{"FAKE_VERSION", `"1"`},
		{"FAKE_EXTENSIONS", `"bin"`},
	})
	b := buildFakeCore(t, dir, "bbb_libretro.so", [][2]string{
		{"FAKE_API_VERSION", "1"},
		{"FAKE_NAME", `"alpha"`},
		{"FAKE_VERSION", `"2"`},
		{"FAKE_EXTENSIONS", `"rom"`},
	})
	_ = a
	_ = b
	// A broken core (no retro symbols) and a non-matching file.
	broken := filepath.Join(dir, "broken_libretro.so")
	if err := os.WriteFile(broken, []byte{0x7f, 'E', 'L', 'F'}, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	found, errs := Scan([]string{dir, "/definitely/missing/dir"}, "*_libretro.so")
	if len(errs) != 1 {
		t.Errorf("errs = %v, want exactly 1 (missing dir)", errs)
	}

	var names []string
	var validCount int
	for _, c := range found {
		names = append(names, c.Name)
		if c.Valid() {
			validCount++
		}
	}
	if validCount != 2 {
		t.Errorf("valid cores = %d, want 2", validCount)
	}
	// Valid cores sort first, alphabetically; broken core last.
	want := []string{"alpha", "zeta", "broken"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("names = %v, want %v", names, want)
	}
}
