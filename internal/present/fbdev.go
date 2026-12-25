//go:build linux

package present

/*
#cgo CFLAGS: -I.
#include <stdlib.h>
#include "fbdev.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"github.com/gurubook/retro-select/internal/input"
)

// FBDev presents to a Linux framebuffer device.
type FBDev struct {
	s      C.fbdev_screen
	width  int
	height int
}

// NewFBDev opens the framebuffer device at path. The canvas is expected to
// be width×height; a mismatching device resolution is rejected. wantFormat
// ("" / "auto" / "rgb565" / "xrgb8888") is sanity-checked against the
// device and only warns on mismatch.
func NewFBDev(path string, width, height int, wantFormat string) (*FBDev, error) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))

	var s C.fbdev_screen
	if C.fbdev_open(cpath, &s) != 0 {
		return nil, errors.New(C.GoString(&s.error[0]))
	}
	b := &FBDev{s: s, width: width, height: height}

	if int(s.xres) != width || int(s.yres) != height {
		b.closeScreen()
		return nil, fmt.Errorf("%s: device is %dx%d, config wants %dx%d",
			path, s.xres, s.yres, width, height)
	}
	if w := checkFormat(wantFormat, int(s.bpp)); w != "" {
		fmt.Fprintln(os.Stderr, "warning:", w, "("+path+")")
	}
	fmt.Fprintf(os.Stderr, "fbdev: %s %dx%d %dbpp id=%s\n",
		path, s.xres, s.yres, s.bpp, C.GoString(&s.id[0]))
	return b, nil
}

func (b *FBDev) closeScreen() {
	C.fbdev_close(&b.s)
}

func (b *FBDev) Size() (int, int) { return b.width, b.height }

func (b *FBDev) Present(canvas *Canvas) error {
	if b.s.ok == 0 {
		return errors.New("fbdev: screen closed")
	}
	if len(canvas.Img.Pix) == 0 {
		return nil
	}
	C.fbdev_present(&b.s,
		(*C.uchar)(unsafe.Pointer(&canvas.Img.Pix[0])),
		C.int(canvas.W), C.int(canvas.H))
	return nil
}

// PollActions returns no actions: a framebuffer device has no input
// attached. Keyboard input comes from a separate evdev source
// (internal/input.Keyboard).
func (b *FBDev) PollActions() []input.Action { return nil }

// HandlesKeyboard reports false: fbdev is display-only, the caller is
// expected to attach an evdev keyboard.
func (b *FBDev) HandlesKeyboard() bool { return false }

func (b *FBDev) Close() error {
	b.closeScreen()
	return nil
}
