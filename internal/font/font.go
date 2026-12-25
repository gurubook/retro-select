// Package font loads and renders text. The default font is VT323
// (SIL Open Font License 1.1, see OFL.txt), embedded in the binary.
package font

import (
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed VT323-Regular.ttf
var defaultTTF []byte

// Font is a loaded typeface at a fixed pixel size.
type Font struct {
	face   font.Face
	size   float64
	ascent int
	height int
}

// LoadDefault returns the embedded VT323 font at the given pixel size.
func LoadDefault(size float64) (*Font, error) {
	return LoadBytes(defaultTTF, size)
}

// LoadBytes parses TTF data and returns a Font at the given pixel size.
func LoadBytes(ttf []byte, size float64) (*Font, error) {
	tf, err := opentype.Parse(ttf)
	if err != nil {
		return nil, fmt.Errorf("parse font: %w", err)
	}
	face, err := opentype.NewFace(tf, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		return nil, fmt.Errorf("new font face: %w", err)
	}
	m := face.Metrics()
	f := &Font{face: face, size: size}
	f.ascent = int((m.Ascent + 32) / 64)
	f.height = int((m.Height + 32) / 64)
	if f.height <= 0 {
		return nil, fmt.Errorf("font size %g produced no usable metrics", size)
	}
	return f, nil
}

// LoadPath reads a TTF file and returns a Font at the given pixel size.
func LoadPath(path string, size float64) (*Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read font %s: %w", path, err)
	}
	f, err := LoadBytes(data, size)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

// Ascent returns the font ascent in pixels (baseline below the line-box top).
func (f *Font) Ascent() int { return f.ascent }

// Height returns the recommended line height in pixels.
func (f *Font) Height() int { return f.height }

// Measure returns the rendered width of s in pixels (advance widths plus
// kerning adjustments).
func (f *Font) Measure(s string) int {
	runes := []rune(s)
	var adv fixed.Int26_6
	for i, r := range runes {
		if a, ok := f.face.GlyphAdvance(r); ok {
			adv += a
		}
		if i > 0 {
			adv += f.face.Kern(runes[i-1], r)
		}
	}
	return int((adv + 32) / 64)
}

// Draw renders s into dst with its line-box top-left at (x, y).
func (f *Font) Draw(dst draw.Image, x, y int, s string, col color.RGBA) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: f.face,
		Dot:  fixed.P(x, y+f.ascent),
	}
	d.DrawString(s)
}
