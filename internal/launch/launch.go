// Package launch runs the configured command when a ROM is selected.
package launch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Vars are the template substitutions available to a launch command.
type Vars struct {
	Core     string // {core}: path to the libretro shared object
	CoreName string // {core_name}: core library name
	Rom      string // {rom}: path to the selected ROM
	RomDir   string // {rom_dir}: directory the ROM was listed from
}

// Expand replaces {core}, {core_name}, {rom} and {rom_dir} in template in a
// single pass (so "{core}" never clobbers "{core_name}"). Unknown
// placeholders are an error.
func Expand(template string, v Vars) (string, error) {
	var b strings.Builder
	for i := 0; i < len(template); {
		if template[i] == '{' {
			if j := strings.IndexByte(template[i:], '}'); j >= 0 {
				name := template[i : i+j+1]
				val, ok := lookup(name, v)
				if !ok {
					return "", fmt.Errorf("unknown placeholder %s in launch template", name)
				}
				b.WriteString(val)
				i += j + 1
				continue
			}
		}
		b.WriteByte(template[i])
		i++
	}
	return b.String(), nil
}

func lookup(name string, v Vars) (string, bool) {
	switch name {
	case "{core}":
		return v.Core, true
	case "{core_name}":
		return v.CoreName, true
	case "{rom}":
		return v.Rom, true
	case "{rom_dir}":
		return v.RomDir, true
	}
	return "", false
}

// Tokenize splits a command line into arguments, honouring single quotes
// (fully literal) and double quotes (backslash escapes \" and \\ inside).
func Tokenize(line string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inToken := false
	i := 0
	for i < len(line) {
		c := line[i]
		switch {
		case c == ' ' || c == '\t':
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
			i++
		case c == '\'':
			inToken = true
			i++
			for i < len(line) && line[i] != '\'' {
				cur.WriteByte(line[i])
				i++
			}
			if i >= len(line) {
				return nil, errors.New("unterminated single quote in launch template")
			}
			i++ // closing quote
		case c == '"':
			inToken = true
			i++
			for i < len(line) && line[i] != '"' {
				if line[i] == '\\' && i+1 < len(line) && (line[i+1] == '"' || line[i+1] == '\\') {
					cur.WriteByte(line[i+1])
					i += 2
					continue
				}
				cur.WriteByte(line[i])
				i++
			}
			if i >= len(line) {
				return nil, errors.New("unterminated double quote in launch template")
			}
			i++ // closing quote
		default:
			inToken = true
			cur.WriteByte(c)
			i++
		}
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
}

// Run executes args. When wait is true it blocks until the command exits and
// returns its error; otherwise it starts the command and returns immediately
// (the child survives the caller's exit).
func Run(args []string, wait bool) (*exec.Cmd, error) {
	if len(args) == 0 {
		return nil, errors.New("launch: empty command")
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if wait {
		return cmd, cmd.Run()
	}
	return cmd, cmd.Start()
}
