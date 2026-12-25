// Package roms lists ROM files for a libretro core.
package roms

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Entry is one ROM file.
type Entry struct {
	Path string // full path
	Name string // file base name
	Size int64
}

// MatchesExt reports whether name carries one of extensions
// (case-insensitive, with or without a leading dot). An empty extension
// list — or an empty entry within it — matches every file, and a file
// without any extension (no dot in its name) matches every core: ROMs
// are not always named with one.
func MatchesExt(name string, extensions []string) bool {
	fmt.Println("Checking if", name, "matches extensions", extensions)
	if len(extensions) == 0 {
		fmt.Println("Zero extensions, accepting all files")
		return true
	}
	if filepath.Ext(name) == "" {
		fmt.Println("No extension, accepting all files")
		return true
	}
	lower := strings.ToLower(name)
	for _, ext := range extensions {
		ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
		if strings.HasSuffix(lower, "."+ext) {
			return true
		}
	}
	return false
}

// List returns the ROM files in dir whose names match extensions (files
// without an extension always match), sorted case-insensitively by name.
// Directories and hidden files (leading ".") are skipped. Names may
// contain spaces; callers pass them to exec directly and must not
// re-tokenize them.
func List(dir string, extensions []string) ([]Entry, error) {
	dirents, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read rom dir %s: %w", dir, err)
	}
	var out []Entry
	for _, de := range dirents {
		fmt.Println("Processing dir entry", de.Name())
		if de.IsDir() {
			continue
		}
		name := de.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if !MatchesExt(name, extensions) {
			continue
		}
		info, err := de.Info()
		if err != nil {
			continue
		}
		out = append(out, Entry{
			Path: filepath.Join(dir, name),
			Name: name,
			Size: info.Size(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}
