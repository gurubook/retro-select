// Command retro-select is a graphical ROM selector for libretro cores,
// designed for small (320x320) framebuffer displays on Linux handhelds.
//
// Usage:
//
//	retro-select [command] [flags]
//
// Commands:
//
//	run                     start the selector UI (default)
//	list-cores              probe and list libretro cores
//	list-roms <core|path>   list the ROMs of one core
//	check                   validate config, cores, rom dirs, launch template
//	render-frame <screen>   render a UI screen to a PNG (headless testing)
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/gurubook/retro-select/internal/config"
	"github.com/gurubook/retro-select/internal/cores"
	"github.com/gurubook/retro-select/internal/launch"
	"github.com/gurubook/retro-select/internal/roms"
)

const usage = `retro-select — graphical ROM selector for libretro

Usage:
  retro-select [command] [flags]

Commands:
  run                     start the selector UI (default)
  list-cores              probe and list libretro cores
  list-roms <core|path>   list the ROMs of one core
  check                   validate config, cores, rom dirs, launch template
  render-frame <screen>   render a UI screen to a PNG (headless testing)

Flags (after the command):
  -config PATH            config file (default: $RETRO_SELECT_CONFIG,
                          ~/.config/retro-select/config.toml, ./config.toml)
`

func main() {
	args := os.Args[1:]
	cmd := "run"
	if len(args) > 0 {
		if !strings.HasPrefix(args[0], "-") {
			cmd = args[0]
			args = args[1:]
		}
	}

	var err error
	switch cmd {
	case "run":
		err = runUI(args)
	case "list-cores":
		err = cmdListCores(args)
	case "list-roms":
		err = cmdListRoms(args)
	case "check":
		err = cmdCheck(args)
	case "render-frame":
		err = cmdRenderFrame(args)
	case "help", "-h", "--help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "retro-select: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "retro-select:", err)
		os.Exit(1)
	}
}

// extractConfig pulls -config/--config (in any position, before or after
// positional arguments) out of args and returns it plus the remaining args.
// Go's flag package stops parsing at the first non-flag argument, which
// would make "-config" after a positional argument invisible.
func extractConfig(args []string) (string, []string) {
	var cfg string
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-config" || a == "--config" {
			if i+1 < len(args) {
				cfg = args[i+1]
				i++
				continue
			}
		} else if after, ok := cutFlagPrefix(a); ok {
			cfg = after
			continue
		}
		rest = append(rest, a)
	}
	return cfg, rest
}

func cutFlagPrefix(a string) (string, bool) {
	for _, p := range []string{"-config=", "--config="} {
		if strings.HasPrefix(a, p) {
			return a[len(p):], true
		}
	}
	return "", false
}

func cmdListCores(args []string) error {
	cfgPath, rest := extractConfig(args)
	fs := flag.NewFlagSet("list-cores", flag.ExitOnError)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	found, dirErrs := cores.Scan(cfg.Cores.Dirs, cfg.Cores.Pattern)

	w := tabwriter.NewWriter(os.Stdout, 2, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tVERSION\tAPI\tEXTENSIONS\tSTATUS\tPATH")
	for _, c := range found {
		status := "ok"
		if !c.Valid() {
			status = "error: " + c.Err.Error()
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\n",
			c.Name, c.Version, c.APIVersion, strings.Join(c.Extensions, ","), status, c.Path)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	for _, e := range dirErrs {
		fmt.Fprintln(os.Stderr, "warning:", e)
	}
	if len(found) == 0 {
		fmt.Fprintln(os.Stderr, "warning: no cores found")
	}
	return nil
}

func cmdListRoms(args []string) error {
	cfgPath, rest := extractConfig(args)
	fs := flag.NewFlagSet("list-roms", flag.ExitOnError)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	rest = fs.Args()
	if len(rest) != 1 {
		return fmt.Errorf("usage: retro-select list-roms [-config PATH] <core-name|core-path>")
	}
	arg := rest[0]

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}

	// Resolve the core: by explicit path, or by name among scanned cores.
	var core cores.Core
	if strings.ContainsRune(arg, '/') || strings.HasSuffix(arg, ".so") {
		core = cores.Probe(arg)
		if !core.Valid() {
			return fmt.Errorf("probe %s: %w", arg, core.Err)
		}
	} else {
		found, _ := cores.Scan(cfg.Cores.Dirs, cfg.Cores.Pattern)
		match := -1
		for i := range found {
			if strings.EqualFold(found[i].Name, arg) {
				match = i
				break
			}
		}
		if match < 0 {
			return fmt.Errorf("core %q not found in %s", arg, strings.Join(cfg.Cores.Dirs, ", "))
		}
		core = found[match]
	}

	dir := cfg.RomDir(core.Name)
	entries, err := roms.List(dir, core.Extensions)
	if err != nil {
		return err
	}
	fmt.Printf("core:    %s\npath:    %s\nrom dir: %s\nroms:    %d\n",
		core.Name, core.Path, dir, len(entries))
	for _, e := range entries {
		fmt.Printf("  %s\n", e.Name)
	}
	return nil
}

func cmdCheck(args []string) error {
	cfgPath, rest := extractConfig(args)
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}

	if cfg.Source() == "" {
		fmt.Println("config:   (built-in defaults)")
	} else {
		fmt.Printf("config:   %s\n", cfg.Source())
	}
	fmt.Printf("display:  %s %dx%d fb=%s format=%s\n",
		cfg.Display.Backend, cfg.Display.Width, cfg.Display.Height, cfg.Display.FB, cfg.Display.Format)
	fmt.Printf("cores:    dirs=%s pattern=%s\n", strings.Join(cfg.Cores.Dirs, ","), cfg.Cores.Pattern)

	found, dirErrs := cores.Scan(cfg.Cores.Dirs, cfg.Cores.Pattern)
	broken := 0
	for _, e := range dirErrs {
		fmt.Println("  warning:", e)
	}
	for _, c := range found {
		if c.Valid() {
			continue
		}
		broken++
		fmt.Printf("  warning: broken core %s: %v\n", c.Path, c.Err)
	}
	fmt.Printf("cores:    %d valid, %d broken\n", len(found)-broken, broken)
	if len(found) == 0 {
		fmt.Println("  warning: no cores found")
	}

	for _, c := range found {
		if !c.Valid() {
			continue
		}
		dir := cfg.RomDir(c.Name)
		entries, err := roms.List(dir, c.Extensions)
		if err != nil {
			fmt.Printf("  warning: rom dir for %s: %v\n", c.Name, err)
			continue
		}
		fmt.Printf("  roms: %-16s %s (%d)\n", c.Name, dir, len(entries))
	}

	// Validate the launch template: placeholders must be known and the
	// resulting command line must tokenize (quotes balanced).
	line, err := launch.Expand(cfg.Launch.Template, launch.Vars{
		Core: "{core}", CoreName: "{core_name}", Rom: "{rom}", RomDir: "{rom_dir}",
	})
	if err != nil {
		return fmt.Errorf("launch template: %w", err)
	}
	cmdArgs, err := launch.Tokenize(line)
	if err != nil {
		return fmt.Errorf("launch template: %w", err)
	}
	fmt.Printf("launch:   %s (exit_after_launch=%v)\n", strings.Join(cmdArgs, " "), cfg.Launch.ExitAfterLaunch)
	return nil
}
