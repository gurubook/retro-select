// Package ui implements the selector screens: a paginated libretro core
// list and, per core, a paginated ROM list. The UI is a pure state
// machine: Handle consumes input.Action values, Draw renders into a
// present.Canvas, and launching a ROM produces a LaunchRequest the caller
// executes.
package ui

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/gurubook/retro-select/internal/config"
	"github.com/gurubook/retro-select/internal/cores"
	"github.com/gurubook/retro-select/internal/font"
	"github.com/gurubook/retro-select/internal/input"
	"github.com/gurubook/retro-select/internal/launch"
	"github.com/gurubook/retro-select/internal/present"
	"github.com/gurubook/retro-select/internal/roms"
)

// Palette: high-contrast retro colors for a small panel.
var (
	colBG     = color.RGBA{12, 12, 24, 255}
	colPanel  = color.RGBA{34, 36, 62, 255}
	colText   = color.RGBA{228, 228, 236, 255}
	colDim    = color.RGBA{136, 136, 156, 255}
	colAccent = color.RGBA{255, 190, 60, 255}
	colSelect = color.RGBA{20, 90, 140, 255}
)

const (
	headerH = 40
	footerH = 28
	padX    = 8
	rowPad  = 4 // vertical padding inside a row
)

// Screen identifies the active screen.
type Screen int

const (
	ScreenCores Screen = iota
	ScreenRoms
)

func (s Screen) String() string {
	if s == ScreenRoms {
		return "roms"
	}
	return "cores"
}

// LaunchRequest is a fully expanded command to run when a ROM is selected.
type LaunchRequest struct {
	Args []string
	Wait bool // true: block until it exits; false: fire-and-forget, then quit
}

// listState tracks cursor and scroll offset for a paginated list.
type listState struct {
	cursor int
	offset int
	rows   int
}

func (st *listState) move(delta, total int) {
	if total <= 0 {
		st.cursor, st.offset = 0, 0
		return
	}
	st.cursor = ((st.cursor+delta)%total + total) % total
	st.ensureVisible()
}

func (st *listState) ensureVisible() {
	if st.cursor < st.offset {
		st.offset = st.cursor
	}
	if st.cursor >= st.offset+st.rows {
		st.offset = st.cursor - st.rows + 1
	}
}

// App is the selector state machine.
type App struct {
	cfg    *config.Config
	fnt    *font.Font
	canvas *present.Canvas
	cores  []cores.Core

	screen Screen
	core   *cores.Core // selected core (ROM screen)
	romDir string
	roms   []roms.Entry

	coreList listState
	romList  listState

	message string // transient status line (footer)
	quit    bool
	dirty   bool
	launch  *LaunchRequest
}

// New creates the app on the core list screen.
func New(cfg *config.Config, fnt *font.Font, found []cores.Core) *App {
	a := &App{cfg: cfg, fnt: fnt, cores: found}
	a.canvas = present.NewCanvas(cfg.Display.Width, cfg.Display.Height)
	rows := a.rowsFor()
	a.coreList.rows = rows
	a.romList.rows = rows
	a.dirty = true
	return a
}

// rowsFor computes how many list rows fit between header and footer.
func (a *App) rowsFor() int {
	rowH := a.fnt.Height() + 2*rowPad
	area := a.cfg.Display.Height - headerH - footerH
	if rowH <= 0 || area <= 0 {
		return 1
	}
	n := area / rowH
	if n < 1 {
		n = 1
	}
	return n
}

// Canvas exposes the render target.
func (a *App) Canvas() *present.Canvas { return a.canvas }

// Screen returns the active screen.
func (a *App) Screen() Screen { return a.screen }

// Dirty reports whether the UI changed since the last Draw.
func (a *App) Dirty() bool { return a.dirty }

// MarkDirty forces a redraw on the next frame.
func (a *App) MarkDirty() { a.dirty = true }

// Quit reports that the app should exit (Back at the root screen, or an
// explicit quit action).
func (a *App) Quit() bool { return a.quit }

// TakeLaunch consumes and returns a pending launch request, if any.
func (a *App) TakeLaunch() *LaunchRequest {
	l := a.launch
	a.launch = nil
	return l
}

// Handle applies a navigation action.
func (a *App) Handle(act input.Action) {
	if act == input.ActionNone {
		return
	}
	a.dirty = true
	a.message = ""
	if act == input.ActionQuit {
		a.quit = true
		return
	}
	switch a.screen {
	case ScreenCores:
		a.handleCores(act)
	case ScreenRoms:
		a.handleRoms(act)
	}
}

func (a *App) handleCores(act input.Action) {
	switch act {
	case input.ActionUp:
		a.coreList.move(-1, len(a.cores))
	case input.ActionDown:
		a.coreList.move(+1, len(a.cores))
	case input.ActionSelect:
		a.selectCoreAt(a.coreList.cursor)
	case input.ActionBack:
		a.quit = true // root screen: back exits
	}
}

func (a *App) handleRoms(act input.Action) {
	switch act {
	case input.ActionUp:
		a.romList.move(-1, len(a.roms))
	case input.ActionDown:
		a.romList.move(+1, len(a.roms))
	case input.ActionSelect:
		a.selectRom()
	case input.ActionBack:
		a.screen = ScreenCores
		a.core = nil
	}
}

// SelectCore opens the ROM list for the core at index. Used by Handle and
// by the render-frame command.
func (a *App) SelectCore(index int) {
	if index < 0 || index >= len(a.cores) {
		return
	}
	a.selectCoreAt(index)
}

func (a *App) selectCoreAt(index int) {
	if len(a.cores) == 0 {
		a.message = "no cores found"
		return
	}
	c := a.cores[index]
	if !c.Valid() {
		a.message = "core unavailable"
		return
	}
	a.core = &c
	a.romDir = a.cfg.RomDir(c.Name)
	entries, err := roms.List(a.romDir, c.Extensions)
	if err != nil {
		a.roms = nil
		a.message = a.romDir // footer truncates; shows which dir failed
	} else {
		a.roms = entries
	}
	a.romList.cursor = 0
	a.romList.offset = 0
	a.screen = ScreenRoms
}

func (a *App) selectRom() {
	if len(a.roms) == 0 {
		a.message = "no ROMs"
		return
	}
	e := a.roms[a.romList.cursor]
	// Build tokenizes the template first and substitutes afterwards, so
	// ROM paths with spaces (or quotes) stay a single argument whether
	// or not the template quotes the placeholder.
	args, err := launch.Build(a.cfg.Launch.Template, launch.Vars{
		Core:     a.core.Path,
		CoreName: a.core.Name,
		Rom:      e.Path,
		RomDir:   a.romDir,
	})
	if err != nil {
		a.message = "bad launch template"
		return
	}
	fmt.Printf("Will launch %s\n", strings.Join(args, " "))
	a.launch = &LaunchRequest{Args: args, Wait: !a.cfg.Launch.ExitAfterLaunch}
}

// Draw renders the current screen into the canvas.
func (a *App) Draw() {
	a.dirty = false
	a.canvas.Fill(colBG)
	switch a.screen {
	case ScreenCores:
		a.drawCores()
	case ScreenRoms:
		a.drawRoms()
	}
}

type listItem struct {
	text string
	dim  bool
}

func (a *App) drawCores() {
	items := make([]listItem, 0, len(a.cores))
	for _, c := range a.cores {
		it := listItem{text: c.Name}
		if !c.Valid() {
			it.text = c.Name + " (unavailable)"
			it.dim = true
		}
		items = append(items, it)
	}
	a.drawList("SELECT CORE", items, &a.coreList, "ENTER=select ESC=quit")
}

func (a *App) drawRoms() {
	title := "ROMS"
	if a.core != nil {
		title = a.core.Name
	}
	items := make([]listItem, 0, len(a.roms))
	for _, e := range a.roms {
		items = append(items, listItem{text: e.Name})
	}
	a.drawList(title, items, &a.romList, "ENTER=launch ESC=back")
}

func (a *App) drawList(title string, items []listItem, st *listState, hint string) {
	W, H := a.canvas.W, a.canvas.H
	rowH := a.fnt.Height() + 2*rowPad

	// Header.
	a.canvas.FillRect(0, 0, W, headerH, colPanel)
	a.canvas.Text(a.fnt, padX, (headerH-a.fnt.Height())/2,
		a.truncate(title, W-2*padX), colAccent)

	// Rows.
	textW := W - 2*padX - 8
	for i := st.offset; i < len(items) && i < st.offset+st.rows; i++ {
		y := headerH + (i-st.offset)*rowH
		if i == st.cursor {
			a.canvas.FillRect(padX/2, y+1, W-padX, rowH-2, colSelect)
		}
		col := colText
		if items[i].dim {
			col = colDim
		}
		a.canvas.Text(a.fnt, padX+4, y+(rowH-a.fnt.Height())/2,
			a.truncate(items[i].text, textW), col)
	}

	// Footer: position on the left, hint/message on the right.
	fy := H - footerH
	a.canvas.FillRect(0, fy, W, footerH, colPanel)
	pos := fmt.Sprintf("%d/%d", st.cursor+1, len(items))
	if len(items) == 0 {
		pos = "0/0"
	}
	posY := fy + (footerH-a.fnt.Height())/2
	a.canvas.Text(a.fnt, padX, posY, pos, colDim)

	msg, msgCol := hint, colDim
	if a.message != "" {
		msg, msgCol = a.message, colAccent
	}
	maxMsgW := W - 2*padX - a.fnt.Measure(pos) - 16
	msgTrunc := a.truncate(msg, maxMsgW)
	msgW := a.fnt.Measure(msgTrunc)
	a.canvas.Text(a.fnt, W-padX-msgW, posY, msgTrunc, msgCol)
}

// truncate shortens s (rune-safe) with an ellipsis so it fits maxW pixels.
func (a *App) truncate(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if a.fnt.Measure(s) <= maxW {
		return s
	}
	const ell = "..."
	runes := []rune(s)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		cand := string(runes) + ell
		if a.fnt.Measure(cand) <= maxW {
			return cand
		}
	}
	return ""
}
