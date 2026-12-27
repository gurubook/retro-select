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

	// List search (type-ahead): typing any printable character filters
	// the active screen's list to the entries whose name contains the
	// query (case-insensitive). matches holds indices into the active
	// screen's full list; the lists themselves are never modified.
	searching bool
	query     []rune
	matches   []int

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

// Handle applies one input event: a navigation action or a typed
// character. Any printable character starts (or continues) the
// type-ahead search on the active screen; Backspace deletes the last
// query character while searching and acts like Back otherwise.
func (a *App) Handle(ev input.Event) {
	if ev.Act == input.ActionNone && ev.Rune == 0 {
		return
	}
	a.dirty = true
	a.message = ""
	switch {
	case ev.Act == input.ActionQuit:
		a.quit = true
		return
	case ev.Rune != 0:
		a.typeRune(ev.Rune)
		return
	case ev.Act == input.ActionDelete:
		if a.searching {
			a.deleteRune()
			return
		}
		ev.Act = input.ActionBack // Backspace acts as Back outside search
	}
	switch a.screen {
	case ScreenCores:
		a.handleCores(ev.Act)
	case ScreenRoms:
		a.handleRoms(ev.Act)
	}
}

// typeRune appends a typed character to the search query and refilters
// the active list.
func (a *App) typeRune(r rune) {
	a.searching = true
	a.query = append(a.query, r)
	a.refilter()
}

// deleteRune removes the last character of the query and refilters.
// With an empty query it is a no-op: Esc exits search mode.
func (a *App) deleteRune() {
	if len(a.query) == 0 {
		return
	}
	a.query = a.query[:len(a.query)-1]
	a.refilter()
}

// refilter recomputes the matches for the current query (case-
// insensitive substring) and snaps the cursor to the first match.
func (a *App) refilter() {
	q := strings.ToLower(string(a.query))
	a.matches = a.matches[:0]
	switch a.screen {
	case ScreenCores:
		for i, c := range a.cores {
			if strings.Contains(strings.ToLower(c.Name), q) {
				a.matches = append(a.matches, i)
			}
		}
	case ScreenRoms:
		for i, e := range a.roms {
			if strings.Contains(strings.ToLower(e.Name), q) {
				a.matches = append(a.matches, i)
			}
		}
	}
	st := a.activeList()
	st.cursor = 0
	st.offset = 0
}

// exitSearch leaves search mode, restoring the full list.
func (a *App) exitSearch() {
	a.clearSearch()
	st := a.activeList()
	st.cursor = 0
	st.offset = 0
}

// clearSearch drops the search state without touching the lists. Used
// on screen transitions, where the query belonged to the old screen.
func (a *App) clearSearch() {
	a.searching = false
	a.query = nil
	a.matches = nil
}

// activeList returns the list state of the current screen.
func (a *App) activeList() *listState {
	if a.screen == ScreenRoms {
		return &a.romList
	}
	return &a.coreList
}

// listLen returns the number of entries in the active screen's visible
// list: the full list when not searching, the matches otherwise.
func (a *App) listLen() int {
	if a.searching {
		return len(a.matches)
	}
	if a.screen == ScreenRoms {
		return len(a.roms)
	}
	return len(a.cores)
}

// fullIndex maps a visible-list position to an index in the active
// screen's underlying full list, or -1 when the position is invalid
// (empty search result).
func (a *App) fullIndex(pos int) int {
	if !a.searching {
		return pos
	}
	if pos < 0 || pos >= len(a.matches) {
		return -1
	}
	return a.matches[pos]
}

func (a *App) handleCores(act input.Action) {
	switch act {
	case input.ActionUp:
		a.coreList.move(-1, a.listLen())
	case input.ActionDown:
		a.coreList.move(+1, a.listLen())
	case input.ActionSelect:
		if a.searching && len(a.matches) == 0 {
			a.message = "no matches"
			return
		}
		a.selectCoreAt(a.fullIndex(a.coreList.cursor))
	case input.ActionBack:
		if a.searching {
			a.exitSearch()
			return
		}
		a.quit = true // root screen: back exits
	}
}

func (a *App) handleRoms(act input.Action) {
	switch act {
	case input.ActionUp:
		a.romList.move(-1, a.listLen())
	case input.ActionDown:
		a.romList.move(+1, a.listLen())
	case input.ActionSelect:
		a.selectRom()
	case input.ActionBack:
		if a.searching {
			a.exitSearch()
			return
		}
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
	a.clearSearch() // the query belonged to the core list
	a.screen = ScreenRoms
}

func (a *App) selectRom() {
	if a.listLen() == 0 {
		if a.searching {
			a.message = "no matches"
		} else {
			a.message = "no ROMs"
		}
		return
	}
	e := a.roms[a.fullIndex(a.romList.cursor)]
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
	hint := "ENTER=select ESC=quit"
	if a.searching {
		hint = "ENTER=select ESC=exit"
	}
	a.drawList("SELECT CORE", a.visibleCores(), &a.coreList, hint)
}

// visibleCores returns the core-list items currently shown: every
// entry when not searching, the query matches otherwise.
func (a *App) visibleCores() []listItem {
	if a.searching {
		items := make([]listItem, 0, len(a.matches))
		for _, i := range a.matches {
			items = append(items, coreListItem(a.cores[i]))
		}
		return items
	}
	items := make([]listItem, 0, len(a.cores))
	for _, c := range a.cores {
		items = append(items, coreListItem(c))
	}
	return items
}

func coreListItem(c cores.Core) listItem {
	it := listItem{text: c.Name}
	if !c.Valid() {
		it.text = c.Name + " (unavailable)"
		it.dim = true
	}
	return it
}

func (a *App) drawRoms() {
	title := "ROMS"
	if a.core != nil {
		title = a.core.Name
	}
	hint := "ENTER=launch ESC=back"
	if a.searching {
		hint = "ENTER=launch ESC=exit"
	}
	a.drawList(title, a.visibleRoms(), &a.romList, hint)
}

// visibleRoms returns the ROM-list items currently shown: every entry
// when not searching, the query matches otherwise.
func (a *App) visibleRoms() []listItem {
	if a.searching {
		items := make([]listItem, 0, len(a.matches))
		for _, i := range a.matches {
			items = append(items, listItem{text: a.roms[i].Name})
		}
		return items
	}
	items := make([]listItem, 0, len(a.roms))
	for _, e := range a.roms {
		items = append(items, listItem{text: e.Name})
	}
	return items
}

func (a *App) drawList(title string, items []listItem, st *listState, hint string) {
	W, H := a.canvas.W, a.canvas.H
	rowH := a.fnt.Height() + 2*rowPad
	hy := (headerH - a.fnt.Height()) / 2

	// Header: the title, or the search query while searching.
	a.canvas.FillRect(0, 0, W, headerH, colPanel)
	if a.searching {
		a.drawSearchQuery(hy)
	} else {
		a.canvas.Text(a.fnt, padX, hy,
			a.truncate(title, W-2*padX), colAccent)
	}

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
	if a.searching && len(items) == 0 {
		msg, msgCol = "no matches", colAccent
	}
	if a.message != "" {
		msg, msgCol = a.message, colAccent
	}
	maxMsgW := W - 2*padX - a.fnt.Measure(pos) - 16
	msgTrunc := a.truncate(msg, maxMsgW)
	msgW := a.fnt.Measure(msgTrunc)
	a.canvas.Text(a.fnt, W-padX-msgW, posY, msgTrunc, msgCol)
}

// drawSearchQuery renders the search query in the header, followed by
// a block cursor drawn as a rectangle (font-independent).
func (a *App) drawSearchQuery(y int) {
	W := a.canvas.W
	q := "> " + string(a.query)
	blockW := a.fnt.Height() / 2
	if blockW < 2 {
		blockW = 2
	}
	maxW := W - 2*padX - blockW - 4
	q = a.truncate(q, maxW)
	qw := a.fnt.Measure(q)
	a.canvas.Text(a.fnt, padX, y, q, colAccent)
	a.canvas.FillRect(padX+qw+4, y, blockW, a.fnt.Height(), colAccent)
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
