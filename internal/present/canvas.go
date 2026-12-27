// Package present renders the UI to a display backend.
//
// The UI draws into a Canvas (an RGBA image); backends present it:
//
//   - fbdev: Linux framebuffer device (/dev/fb0), the handheld target
//   - sdl:   SDL2 window for desktop development (build with -tags sdl)
//   - null:  discard frames (headless testing)
package present

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/gurubook/retro-select/internal/font"
	"github.com/gurubook/retro-select/internal/input"
)

// Canvas is the in-memory frame the UI draws into.
type Canvas struct {
	Img *image.RGBA
	W   int
	H   int
}

// NewCanvas returns an empty canvas of the given size.
func NewCanvas(w, h int) *Canvas {
	return &Canvas{Img: image.NewRGBA(image.Rect(0, 0, w, h)), W: w, H: h}
}

// Fill paints the whole canvas.
func (c *Canvas) Fill(col color.RGBA) {
	draw.Draw(c.Img, c.Img.Bounds(), image.NewUniform(col), image.Point{}, draw.Src)
}

// FillRect paints a rectangle, clipped to the canvas.
func (c *Canvas) FillRect(x, y, w, h int, col color.RGBA) {
	r := image.Rect(x, y, x+w, y+h).Add(image.Pt(-c.Img.Bounds().Min.X, -c.Img.Bounds().Min.Y))
	r = r.Intersect(c.Img.Bounds())
	if r.Empty() {
		return
	}
	draw.Draw(c.Img, r, image.NewUniform(col), r.Min, draw.Src)
}

// Text renders s with its line-box top-left at (x, y).
func (c *Canvas) Text(f *font.Font, x, y int, s string, col color.RGBA) {
	f.Draw(c.Img, x, y, s, col)
}

// Measure returns the pixel width of s in the given font.
func (c *Canvas) Measure(f *font.Font, s string) int {
	return f.Measure(s)
}

// Backend presents canvases to a physical (or virtual) display and
// delivers input actions.
type Backend interface {
	// Size returns the display size in pixels.
	Size() (int, int)
	// Present shows a full canvas frame.
	Present(canvas *Canvas) error
	// PollEvents returns pending input events (non-blocking):
	// navigation actions and typed characters.
	PollEvents() []input.Event
	// HandlesKeyboard reports whether PollEvents delivers keyboard
	// input. Backends that cannot (fbdev: a bare framebuffer has no
	// input device attached) leave the keyboard to a separate source
	// such as input.Keyboard (SDL2).
	HandlesKeyboard() bool
	// Close releases the backend.
	Close() error
}
