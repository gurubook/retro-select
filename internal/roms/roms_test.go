package roms

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMatchesExt(t *testing.T) {
	cases := []struct {
		name string
		exts []string
		want bool
	}{
		{"game.sfc", []string{"sfc", "smc"}, true},
		{"GAME.SFC", []string{"sfc"}, true},
		{"game.sfc", []string{".sfc"}, true},
		{"game.zip", []string{"sfc"}, false},
		{"game.sfc", nil, true},          // empty list matches all
		{"game.sfc", []string{""}, true}, // empty ext entry matches all
		{"snapshot.state.sfc", []string{"sfc"}, true},
		// Files without any extension are ROM candidates for every core.
		{"Donkey Kong", []string{"sfc"}, true},
		{"Donkey Kong", []string{""}, true},
		{"game v1.2", []string{"sfc"}, false},              // has a (non-matching) extension
		{"'Oddworld - Abe's Oddysee (Europe)'", nil, true}, // no extension, space inside and special chars should match
	}
	for _, tc := range cases {
		if got := MatchesExt(tc.name, tc.exts); got != tc.want {
			t.Errorf("MatchesExt(%q, %v) = %v, want %v", tc.name, tc.exts, got, tc.want)
		}
	}
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"Super Mario World.sfc": "abc",
		"zelda.sfc":             "de",
		"Alpha.zip":             "f",
		"notes.txt":             "g",
		".hidden.sfc":           "h",
		"Donkey Kong":           "abc", // no extension, spaces in the name
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir.sfc"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := List(dir, []string{"sfc"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var names []string
	for _, e := range got {
		names = append(names, e.Name)
	}
	// Sorted case-insensitively; .txt/.zip/hidden/dir excluded, the
	// extension-less "Donkey Kong" included.
	want := []string{"Donkey Kong", "Super Mario World.sfc", "zelda.sfc"}
	if len(names) != len(want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("names = %v, want %v", names, want)
		}
	}
	if got[0].Size != 3 {
		t.Errorf("size = %d, want 3", got[0].Size)
	}
	if got[0].Path != filepath.Join(dir, "Donkey Kong") {
		t.Errorf("path = %q", got[0].Path)
	}
}

func TestListMissingDir(t *testing.T) {
	if _, err := List(filepath.Join(t.TempDir(), "nope"), nil); err == nil {
		t.Fatal("List on missing dir succeeded")
	}
}
