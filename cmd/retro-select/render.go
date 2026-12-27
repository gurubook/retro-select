package main

import (
	"flag"
	"fmt"
	"image/png"
	"os"
	"strings"

	"github.com/gurubook/retro-select/internal/config"
	"github.com/gurubook/retro-select/internal/cores"
	"github.com/gurubook/retro-select/internal/input"
	"github.com/gurubook/retro-select/internal/ui"
)

// cmdRenderFrame renders a UI screen headlessly to a PNG — the dev/testing
// loop for the UI without a display.
//
//	retro-select render-frame [-out PATH] cores
//	retro-select render-frame [-out PATH] -core NAME roms
//	retro-select render-frame [-out PATH] -query QUERY <screen>
func cmdRenderFrame(args []string) error {
	cfgPath, rest := extractConfig(args)
	fs := flag.NewFlagSet("render-frame", flag.ExitOnError)
	out := fs.String("out", "frame.png", "output PNG path")
	coreName := fs.String("core", "", "core name (required for the roms screen)")
	query := fs.String("query", "", "type-ahead search query to apply")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	positional := fs.Args()
	if len(positional) != 1 {
		return fmt.Errorf("usage: retro-select render-frame [-out PATH] [-core NAME] [-query QUERY] <cores|roms>")
	}
	screen := strings.ToLower(positional[0])

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	fnt, err := loadFont(cfg)
	if err != nil {
		return err
	}
	found, _ := cores.Scan(cfg.Cores.Dirs, cfg.Cores.Pattern)

	app := ui.New(cfg, fnt, found)
	switch screen {
	case "cores":
	case "roms":
		if *coreName == "" {
			return fmt.Errorf("render-frame roms requires -core NAME")
		}
		idx := -1
		for i := range found {
			if strings.EqualFold(found[i].Name, *coreName) {
				idx = i
				break
			}
		}
		if idx < 0 {
			return fmt.Errorf("core %q not found", *coreName)
		}
		app.SelectCore(idx)
	default:
		return fmt.Errorf("unknown screen %q (want cores|roms)", screen)
	}
	if *query != "" {
		for _, r := range *query {
			app.Handle(input.Event{Rune: r})
		}
	}

	app.Draw()
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := png.Encode(f, app.Canvas().Img); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%dx%d)\n", *out, app.Canvas().W, app.Canvas().H)
	return nil
}
