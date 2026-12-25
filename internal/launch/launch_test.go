package launch

import (
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestExpand(t *testing.T) {
	v := Vars{
		Core:     "/usr/lib/libretro/snes9x_libretro.so",
		CoreName: "snes9x",
		Rom:      "/roms/snes/zelda.sfc",
		RomDir:   "/roms/snes",
	}
	cases := []struct{ in, want string }{
		{"retroarch -L {core} {rom}", "retroarch -L /usr/lib/libretro/snes9x_libretro.so /roms/snes/zelda.sfc"},
		// {core} must not clobber {core_name}.
		{"{core_name}:{core}", "snes9x:/usr/lib/libretro/snes9x_libretro.so"},
		{"emu --dir {rom_dir} --game {rom}", "emu --dir /roms/snes --game /roms/snes/zelda.sfc"},
		{"no placeholders", "no placeholders"},
		{"unbalanced { stays literal", "unbalanced { stays literal"},
	}
	for _, tc := range cases {
		got, err := Expand(tc.in, v)
		if err != nil {
			t.Errorf("Expand(%q): %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Expand(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExpandUnknownPlaceholder(t *testing.T) {
	_, err := Expand("{core} {bogus}", Vars{})
	if err == nil || !strings.Contains(err.Error(), "{bogus}") {
		t.Fatalf("err = %v, want unknown placeholder {bogus}", err)
	}
}

func TestTokenize(t *testing.T) {
	cases := []struct {
		in   string
		want []string
		err  bool
	}{
		{`retroarch -L core.so rom.sfc`, []string{"retroarch", "-L", "core.so", "rom.sfc"}, false},
		{`  spaced   out  `, []string{"spaced", "out"}, false},
		{`cmd 'single quoted arg'`, []string{"cmd", "single quoted arg"}, false},
		{`cmd "double \"quoted\" arg"`, []string{"cmd", `double "quoted" arg`}, false},
		{`cmd ""`, []string{"cmd", ""}, false},
		// Quotes adjacent to bare text merge into one token; the space
		// after the closing quote still splits:
		// "pre" + "fix mid" + "dle" = "prefix middle", then "post".
		{`pre"fix mid"dle post`, []string{"prefix middle", "post"}, false},
		{`cmd 'unterminated`, nil, true},
		{`cmd "unterminated`, nil, true},
		{``, nil, false},
	}

	for _, tc := range cases {
		got, err := Tokenize(tc.in)
		if tc.err {
			if err == nil {
				t.Errorf("Tokenize(%q) = %v, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("Tokenize(%q): %v", tc.in, err)
			continue
		}
		if len(tc.want) == 0 {
			if len(got) != 0 {
				t.Errorf("Tokenize(%q) = %v, want empty", tc.in, got)
			}
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Tokenize(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRunWait(t *testing.T) {
	if _, err := exec.LookPath("true"); err != nil {
		t.Skip("true not available")
	}
	if _, err := Run([]string{"true"}, true); err != nil {
		t.Errorf("Run(true): %v", err)
	}
}

func TestRunEmpty(t *testing.T) {
	if _, err := Run(nil, true); err == nil {
		t.Fatal("Run(nil) succeeded")
	}
}
