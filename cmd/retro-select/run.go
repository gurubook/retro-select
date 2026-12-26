package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gurubook/retro-select/internal/config"
	"github.com/gurubook/retro-select/internal/cores"
	"github.com/gurubook/retro-select/internal/font"
	"github.com/gurubook/retro-select/internal/input"
	"github.com/gurubook/retro-select/internal/launch"
	"github.com/gurubook/retro-select/internal/present"
	"github.com/gurubook/retro-select/internal/ui"
)

// runUI is the selector main loop: poll input, handle actions, redraw when
// dirty, present, launch on selection.
func runUI(args []string) error {
	cfgPath, rest := extractConfig(args)
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	if err := fs.Parse(rest); err != nil {
		return err
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}

	fnt, err := loadFont(cfg)
	if err != nil {
		return err
	}

	backend, err := present.New(cfg)
	if err != nil {
		return fmt.Errorf("display: %w", err)
	}
	defer backend.Close()

	// Keyboard input: backends that do not deliver it themselves (fbdev,
	// null) fall back to a raw evdev keyboard — the same kernel event
	// source SDL2 reads on the desktop.
	var kb *input.Keyboard
	if !backend.HandlesKeyboard() {
		kb, err = input.OpenKeyboard(cfg.Input.Device)
		if err != nil {
			if strings.EqualFold(strings.TrimSpace(cfg.Input.Device), "auto") {
				fmt.Fprintln(os.Stderr, "warning: keyboard input disabled:", err)
			} else {
				return fmt.Errorf("keyboard: %w", err)
			}
			kb = nil
		}
	}
	if kb != nil {
		defer kb.Close()
		fmt.Fprintf(os.Stderr, "input: keyboard %s\n", kb)
	}

	found, dirErrs := cores.Scan(cfg.Cores.Dirs, cfg.Cores.Pattern)
	for _, e := range dirErrs {
		fmt.Fprintln(os.Stderr, "warning:", e)
	}
	if len(found) == 0 {
		fmt.Fprintln(os.Stderr, "warning: no cores found")
	}

	app := ui.New(cfg, fnt, found)

	const tick = 10 * time.Millisecond
	for {
		actions := backend.PollActions()
		if kb != nil {
			actions = append(actions, kb.Poll()...)
		}
		for _, act := range actions {
			app.Handle(act)
			if app.Quit() {
				return nil
			}
		}
		if lr := app.TakeLaunch(); lr != nil {
			if kb != nil {
				fmt.Fprintln(os.Stdout, "Releasing keyboard")
				kb.Close()
				kb = nil
			}
			if _, err := launch.Run(lr.Args, lr.Wait); err != nil {
				fmt.Fprintln(os.Stderr, "launch:", err)
				if lr.Wait {
					app.MarkDirty()
					continue
				}
				return err
			}
			if !lr.Wait {
				return nil // exit_after_launch: the emulator owns the screen now
			}

			// re-open the keyboard after returning from the launched process
			if !backend.HandlesKeyboard() {
				fmt.Fprintln(os.Stdout, "Re-opening keyboard")
				kb, err = input.OpenKeyboard(cfg.Input.Device)
				if err != nil {
					if strings.EqualFold(strings.TrimSpace(cfg.Input.Device), "auto") {
						fmt.Fprintln(os.Stderr, "warning: keyboard input disabled:", err)
					} else {
						return fmt.Errorf("keyboard: %w", err)
					}
					kb = nil
				}
			}
			if kb != nil {
				defer kb.Close()
				fmt.Fprintf(os.Stderr, "input: keyboard %s\n", kb)
			}
			app.MarkDirty() // wait mode: emulator exited, back to the UI
			continue
		}
		if app.Dirty() {
			app.Draw()
			if err := backend.Present(app.Canvas()); err != nil {
				return fmt.Errorf("present: %w", err)
			}
		}
		time.Sleep(tick)
	}
}

// loadFont loads the configured (or embedded default) font.
func loadFont(cfg *config.Config) (*font.Font, error) {
	size := float64(cfg.UI.FontSize)
	if size <= 0 {
		size = 20
	}
	if cfg.UI.Font != "" {
		return font.LoadPath(cfg.UI.Font, size)
	}
	return font.LoadDefault(size)
}
