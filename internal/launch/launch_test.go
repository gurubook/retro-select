package launch

import (
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestBuild(t *testing.T) {
	v := Vars{
		Core:     "/usr/lib/libretro/snes9x_libretro.so",
		CoreName: "snes9x",
		Rom:      "/roms/snes/zelda.sfc",
		RomDir:   "/roms/snes",
	}
	cases := []struct {
		in   string
		want []string
	}{
		{"retroarch -L {core} {rom}", []string{"retroarch", "-L", "/usr/lib/libretro/snes9x_libretro.so", "/roms/snes/zelda.sfc"}},
		// {core} must not clobber {core_name}.
		{"{core_name}:{core}", []string{"snes9x:/usr/lib/libretro/snes9x_libretro.so"}},
		{"emu --dir {rom_dir} --game {rom}", []string{"emu", "--dir", "/roms/snes", "--game", "/roms/snes/zelda.sfc"}},
		{"no placeholders", []string{"no", "placeholders"}},
		{"unbalanced { stays literal", []string{"unbalanced", "{", "stays", "literal"}},
	}
	for _, tc := range cases {
		got, err := Build(tc.in, v)
		if err != nil {
			t.Errorf("Build(%q): %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Build(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuildSpacesInValues(t *testing.T) {
	// ROM and core paths with spaces must survive as single arguments,
	// whether the template quotes the placeholder or not.
	v := Vars{
		Core:   "/cores/My Core_libretro.so",
		RomDir: "/roms/My Roms",
		Rom:    "/roms/My Roms/Donkey Kong (US).sfc",
	}
	cases := []struct {
		in   string
		want []string
	}{
		{"emu {core} {rom}", []string{"emu", "/cores/My Core_libretro.so", "/roms/My Roms/Donkey Kong (US).sfc"}},
		{`emu "{core}" "{rom}"`, []string{"emu", "/cores/My Core_libretro.so", "/roms/My Roms/Donkey Kong (US).sfc"}},
		{"emu --game={rom}", []string{"emu", "--game=/roms/My Roms/Donkey Kong (US).sfc"}},
		{"emu --dir={rom_dir}", []string{"emu", "--dir=/roms/My Roms"}},
	}
	for _, tc := range cases {
		got, err := Build(tc.in, v)
		if err != nil {
			t.Errorf("Build(%q): %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Build(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuildValueWithQuotes(t *testing.T) {
	// Substitution happens after tokenizing: a value containing quote
	// characters is inserted verbatim and cannot corrupt the arguments.
	v := Vars{Rom: `He said "hi".sfc`}
	got, err := Build(`emu {rom}`, v)
	want := []string{"emu", `He said "hi".sfc`}
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Build = %q, want %q", got, want)
	}
}

func TestBuildUnknownPlaceholder(t *testing.T) {
	_, err := Build("{core} {bogus}", Vars{})
	if err == nil || !strings.Contains(err.Error(), "{bogus}") {
		t.Fatalf("err = %v, want unknown placeholder {bogus}", err)
	}
}

func TestBuildUnterminatedQuote(t *testing.T) {
	if _, err := Build(`emu 'unterminated`, Vars{}); err == nil {
		t.Fatal("Build with unterminated quote in template succeeded")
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
