//go:build linux

package input

import (
	"encoding/binary"
	"testing"
)

func TestKeyCodeAction(t *testing.T) {
	cases := []struct {
		code uint16
		want Action
	}{
		{keyUp, ActionUp},
		{keyW, ActionUp},
		{keyK, ActionUp},
		{keyDown, ActionDown},
		{keyS, ActionDown},
		{keyJ, ActionDown},
		{keyEnter, ActionSelect},
		{keyKpEnter, ActionSelect},
		{keySpace, ActionSelect},
		{keyZ, ActionSelect},
		{keyEsc, ActionBack},
		{keyX, ActionBack},
		{keyBackspace, ActionBack},
		{keyQ, ActionQuit},
	}
	for _, c := range cases {
		got, ok := keyCodeAction(c.code)
		if !ok || got != c.want {
			t.Errorf("keyCodeAction(0x%x) = (%v, %v), want (%v, true)", c.code, got, ok, c.want)
		}
	}
	// Keys outside the navigation set must not map.
	for _, code := range []uint16{0x02 /* KEY_1 */, 0x1e /* KEY_A */, 0x2a /* KEY_LEFTSHIFT */} {
		if _, ok := keyCodeAction(code); ok {
			t.Errorf("keyCodeAction(0x%x) must not map", code)
		}
	}
}

// makeEvent builds one struct input_event as the kernel delivers it for
// the given pointer size.
func makeEvent(intSize int, typ uint16, code uint16, val uint32) []byte {
	stride, typeOff := eventLayout(intSize)
	ev := make([]byte, stride)
	binary.LittleEndian.PutUint16(ev[typeOff:], typ)
	binary.LittleEndian.PutUint16(ev[typeOff+2:], code)
	binary.LittleEndian.PutUint32(ev[typeOff+4:], val)
	return ev
}

func TestDecodeEvents(t *testing.T) {
	// concat joins whole events into one accumulator buffer.
	concat := func(evs ...[]byte) []byte {
		var out []byte
		for _, e := range evs {
			out = append(out, e...)
		}
		return out
	}
	for _, intSize := range []int{32, 64} {
		stride, typeOff := eventLayout(intSize)
		k := &Keyboard{}
		k.acc = concat(
			makeEvent(intSize, evKey, keyDown, 1),  // press
			makeEvent(intSize, 0, 0, 0),            // EV_SYN
			makeEvent(intSize, evKey, keyDown, 2),  // auto-repeat: movement allowed
			makeEvent(intSize, evKey, keyEnter, 2), // repeat of select: ignored
			makeEvent(intSize, evKey, keyDown, 0),  // release: ignored
			makeEvent(intSize, evKey, 0x1e, 1),     // unmapped key: ignored
		)
		got := k.decodeWith(stride, typeOff)
		want := []Action{ActionDown, ActionDown}
		if len(got) != len(want) {
			t.Fatalf("size %d: decode = %v, want %v", intSize, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("size %d: decode[%d] = %v, want %v", intSize, i, got[i], want[i])
			}
		}
		if len(k.acc) != 0 {
			t.Errorf("size %d: %d bytes left over after whole events", intSize, len(k.acc))
		}
	}
}

func TestDecodePartialEvent(t *testing.T) {
	for _, intSize := range []int{32, 64} {
		stride, typeOff := eventLayout(intSize)
		k := &Keyboard{}
		full := makeEvent(intSize, evKey, keyEsc, 1)
		k.acc = append(k.acc, full[:stride-1]...)
		if got := k.decodeWith(stride, typeOff); len(got) != 0 {
			t.Errorf("size %d: partial event produced actions %v", intSize, got)
		}
		k.acc = append(k.acc, full[stride-1:]...)
		got := k.decodeWith(stride, typeOff)
		if len(got) != 1 || got[0] != ActionBack {
			t.Errorf("size %d: completed event = %v, want [back]", intSize, got)
		}
	}
}

func TestKeyboardFor(t *testing.T) {
	for _, d := range []string{"", "off", "OFF", " none "} {
		kb, err := KeyboardFor(d)
		if kb != nil || err != nil {
			t.Errorf("KeyboardFor(%q) = (%v, %v), want (nil, nil)", d, kb, err)
		}
	}
	if _, err := KeyboardFor("/nonexistent/event9"); err == nil {
		t.Error("KeyboardFor with a bad device path must fail")
	}
}

func TestOpenKeyboardMissing(t *testing.T) {
	if _, err := OpenKeyboard("/nonexistent/event9"); err == nil {
		t.Error("OpenKeyboard with a missing device must fail")
	}
}

// TestAutoKeyboardSmoke only checks that detection copes with whatever
// the machine has: a keyboard or a clean error, never both.
func TestAutoKeyboardSmoke(t *testing.T) {
	kb, err := AutoKeyboard()
	if kb != nil && err != nil {
		t.Fatalf("AutoKeyboard = (%v, %v)", kb, err)
	}
	if kb != nil {
		defer kb.Close()
		_ = kb.Poll() // must not block or panic without events
	}
}
