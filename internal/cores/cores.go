// Package cores discovers libretro cores in configured directories and
// harvests their metadata (name, version, valid extensions) by dlopen'ing
// them and calling the metadata-only libretro entry points.
//
// The prober never calls retro_init: retro_api_version and
// retro_get_system_info are safe to call before init, which keeps probing
// side-effect free. dlopen handles are intentionally never closed; dlclose
// on a libretro core can crash the process.
//
// This package requires cgo.
package cores

/*
#cgo LDFLAGS: -ldl
#include <stdlib.h>
#include "retro_probe.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unsafe"
)

// Core is the probed metadata of one libretro core.
type Core struct {
	Path       string   // absolute path to the shared object
	Name       string   // library_name reported by the core (fallback: file base name)
	Version    string   // library_version reported by the core
	Extensions []string // valid_extensions split on '|'
	APIVersion uint32   // retro_api_version() result
	Err        error    // non-nil when probing failed; Name still usable for display
}

// Valid reports whether the core probed successfully.
func (c Core) Valid() bool { return c.Err == nil }

// Probe loads a single core shared object and reads its metadata.
func Probe(path string) Core {
	core := Core{Path: path, Name: fallbackName(path)}

	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))

	var res C.retro_probe_result
	C.retro_probe(cpath, &res)

	if res.ok == 0 {
		msg := strings.TrimSpace(C.GoString(&res.error[0]))
		if msg == "" {
			msg = "probe failed"
		}
		core.Err = errors.New(msg)
		return core
	}
	if name := C.GoString(&res.library_name[0]); name != "" {
		core.Name = name
	}
	core.Version = C.GoString(&res.library_version[0])
	core.APIVersion = uint32(res.api_version)
	if ext := C.GoString(&res.valid_extensions[0]); ext != "" {
		for _, e := range strings.Split(ext, "|") {
			if e = strings.TrimSpace(e); e != "" {
				core.Extensions = append(core.Extensions, e)
			}
		}
	}
	return core
}

// Scan finds core shared objects in dirs whose file names match pattern,
// probes each, and returns them sorted by name (valid cores first). The
// second return value lists directories that could not be read.
func Scan(dirs []string, pattern string) ([]Core, []error) {
	if _, err := filepath.Match(pattern, ""); err != nil {
		return nil, []error{fmt.Errorf("cores.pattern %q: %w", pattern, err)}
	}
	var out []Core
	var errs []error
	seen := map[string]bool{}
	for _, dir := range dirs {
		dirents, err := os.ReadDir(dir)
		if err != nil {
			errs = append(errs, fmt.Errorf("cores dir %s: %w", dir, err))
			continue
		}
		for _, de := range dirents {
			if de.IsDir() {
				continue
			}
			ok, err := filepath.Match(pattern, de.Name())
			if err != nil || !ok {
				continue
			}
			p := filepath.Join(dir, de.Name())
			if seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, Probe(p))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Valid() != out[j].Valid() {
			return out[i].Valid()
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, errs
}

// fallbackName derives a display name from a file path:
// "snes9x_libretro.so" -> "snes9x".
func fallbackName(path string) string {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	base = strings.TrimSuffix(base, "_libretro")
	return base
}
