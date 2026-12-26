//go:build !sdl

package input

import "testing"

func TestStubOpenKeyboard(t *testing.T) {
	for _, d := range []string{"", "off", "OFF", " none "} {
		kb, err := OpenKeyboard(d)
		if kb != nil || err != nil {
			t.Errorf("OpenKeyboard(%q) = (%v, %v), want (nil, nil)", d, kb, err)
		}
	}
	for _, d := range []string{"auto", "sdl", "/dev/input/event0"} {
		kb, err := OpenKeyboard(d)
		if kb != nil || err == nil {
			t.Errorf("OpenKeyboard(%q) = (%v, %v), want (nil, error)", d, kb, err)
		}
	}
}

func TestStubKeyboardNoop(t *testing.T) {
	kb := &Keyboard{}
	if got := kb.Poll(); len(got) != 0 {
		t.Errorf("Poll = %v, want empty", got)
	}
	if err := kb.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
	if kb.String() == "" {
		t.Error("String must not be empty")
	}
}
