//go:build linux

package input

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Event type and key codes from uapi/linux/input-event-codes.h.
const (
	evKey = 0x01 // EV_KEY

	keyEsc       = 0x01 // KEY_ESC
	keyBackspace = 0x0e // KEY_BACKSPACE
	keyQ         = 0x10 // KEY_Q
	keyW         = 0x11 // KEY_W
	keyEnter     = 0x1c // KEY_ENTER
	keyS         = 0x1f // KEY_S
	keyJ         = 0x24 // KEY_J
	keyK         = 0x25 // KEY_K
	keyZ         = 0x2c // KEY_Z
	keyX         = 0x2d // KEY_X
	keySpace     = 0x39 // KEY_SPACE
	keyKpEnter   = 0x60 // KEY_KPENTER
	keyUp        = 0x67 // KEY_UP
	keyDown      = 0x6c // KEY_DOWN
)

// Keyboard reads navigation keys from a Linux evdev device
// (/dev/input/event*): the keyboard source for backends that do not
// deliver input themselves (fbdev, null). It consumes the same kernel
// event stream that SDL2's Linux video drivers read internally, so the
// selector also gets keyboard input on bare-metal handhelds that have
// no display server (and therefore no SDL input path).
type Keyboard struct {
	fd   int
	path string
	name string
	rb   []byte // scratch buffer for reads
	acc  []byte // bytes of a not-yet-complete event
}

// OpenKeyboard opens an evdev device as a keyboard source. The process
// needs read access to the device (typically: the user belongs to the
// "input" group).
func OpenKeyboard(path string) (*Keyboard, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w (read access needed, e.g. group \"input\")", path, err)
	}
	k := &Keyboard{fd: fd, path: path, rb: make([]byte, 512)}
	k.name = k.deviceName()
	return k, nil
}

// AutoKeyboard returns the first evdev keyboard: the first
// /dev/input/event* device (sorted by name) that reports key
// capability. Mice, touchscreens and gamepads are skipped.
func AutoKeyboard() (*Keyboard, error) {
	paths, _ := filepath.Glob("/dev/input/event*")
	sort.Strings(paths)
	var firstErr error
	for _, p := range paths {
		k, err := OpenKeyboard(p)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if !k.hasKeys() {
			k.Close() // not a keyboard
			continue
		}
		return k, nil
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return nil, errors.New("no keyboard device under /dev/input")
}

// KeyboardFor opens the keyboard source named by device: "" / "off" /
// "none" disable it, "auto" detects one, any other value is a device
// path.
func KeyboardFor(device string) (*Keyboard, error) {
	switch strings.ToLower(strings.TrimSpace(device)) {
	case "", "off", "none":
		return nil, nil
	case "auto":
		return AutoKeyboard()
	default:
		return OpenKeyboard(device)
	}
}

// Poll returns the navigation actions triggered by pending key events.
// It never blocks: the device is read in non-blocking mode.
func (k *Keyboard) Poll() []Action {
	var out []Action
	for {
		n, err := syscall.Read(k.fd, k.rb)
		if n > 0 {
			k.acc = append(k.acc, k.rb[:n]...)
			out = append(out, k.decode()...)
		}
		if err != nil || n <= 0 {
			break // EAGAIN when drained; any other error: stop reading
		}
	}
	return out
}

// decode consumes whole events from the accumulator and maps key
// presses to actions.
func (k *Keyboard) decode() []Action {
	stride, typeOff := eventLayout(strconv.IntSize)
	return k.decodeWith(stride, typeOff)
}

func (k *Keyboard) decodeWith(stride, typeOff int) []Action {
	var out []Action
	for len(k.acc) >= stride {
		ev := k.acc[:stride]
		k.acc = k.acc[stride:]
		if binary.LittleEndian.Uint16(ev[typeOff:]) != evKey {
			continue // EV_SYN, EV_MSC, ...
		}
		act, ok := keyCodeAction(binary.LittleEndian.Uint16(ev[typeOff+2:]))
		if !ok {
			continue
		}
		// Value: 1 = press, 2 = auto-repeat, 0 = release. Key repeat is
		// honoured for movement only, never for select/back/quit.
		switch binary.LittleEndian.Uint32(ev[typeOff+4:]) {
		case 1:
			out = append(out, act)
		case 2:
			if act == ActionUp || act == ActionDown {
				out = append(out, act)
			}
		}
	}
	return out
}

// eventLayout returns the byte size and the type-field offset of
// struct input_event for the given pointer size: the embedded timeval
// is two longs, so 8 bytes on 32-bit ABIs and 16 on 64-bit ones.
func eventLayout(intSize int) (stride, typeOff int) {
	if intSize == 64 {
		return 24, 16
	}
	return 16, 8
}

// keyCodeAction maps evdev key codes to navigation actions, mirroring
// the SDL2 key map of the present package.
func keyCodeAction(code uint16) (Action, bool) {
	switch code {
	case keyUp, keyW, keyK:
		return ActionUp, true
	case keyDown, keyS, keyJ:
		return ActionDown, true
	case keyEnter, keyKpEnter, keySpace, keyZ:
		return ActionSelect, true
	case keyEsc, keyX, keyBackspace:
		return ActionBack, true
	case keyQ:
		return ActionQuit, true
	}
	return ActionNone, false
}

// evdev ioctls, encoded as _IOC(_IOC_READ, 'E', nr, len) — the same
// encoding on the Linux ABIs this package targets.
func evdevIO(nr, length int) uintptr {
	return (2 << 30) | uintptr(length)<<16 | uintptr('E')<<8 | uintptr(nr)
}

const (
	eviocgname = 0x06 // EVIOCGNAME: device name
	eviocgbit  = 0x21 // EVIOCGBIT(EV_KEY, len): key capability bitmap
)

func (k *Keyboard) deviceName() string {
	var buf [128]byte
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(k.fd),
		evdevIO(eviocgname, len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return ""
	}
	return strings.TrimRight(string(buf[:]), "\x00")
}

// hasKeys reports whether the device has any KEY_* capability. Codes
// at or above BTN_* (0x110) are ignored: gamepads and mice report
// only BTN_* codes or no key codes at all.
func (k *Keyboard) hasKeys() bool {
	var bitmap [128]byte // 1024 bits, more than KEY_CNT
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(k.fd),
		evdevIO(eviocgbit, len(bitmap)), uintptr(unsafe.Pointer(&bitmap[0])))
	if errno != 0 {
		return false
	}
	for code := 1; code < 0x110; code++ {
		if bitmap[code/8]&(1<<uint(code%8)) != 0 {
			return true
		}
	}
	return false
}

// Close releases the device.
func (k *Keyboard) Close() error {
	return syscall.Close(k.fd)
}

// String describes the source for logging: device path and name.
func (k *Keyboard) String() string {
	if k.name == "" {
		return k.path
	}
	return k.path + " (" + k.name + ")"
}
