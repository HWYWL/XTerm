// Package wsl starts Windows Subsystem for Linux distributions and lists
// the ones installed. The parsing is plain string work; only starting
// wsl.exe and asking it for the list are Windows-only.
package wsl

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Settings select a distribution, an account in it and where it starts.
type Settings struct {
	Distro    string
	User      string
	Directory string
	Command   string
}

// ErrUnsupported is returned when this system has no WSL.
var ErrUnsupported = errors.New("wsl: not available on this system")

// ValidName tells whether a distribution name is one wsl.exe can take as a
// name rather than as an option or a sentence.
func ValidName(name string) bool {
	if name == "" || len(name) > 128 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if !ok && (i == 0 || c != '.' && c != '_' && c != '-') {
			return false
		}
	}
	return true
}

// ValidUser tells whether a Linux user name can be passed to --user.
func ValidUser(user string) bool {
	if user == "" {
		return true
	}
	if len(user) > 256 || strings.HasPrefix(user, "-") {
		return false
	}
	return strings.IndexFunc(user, func(r rune) bool {
		return unicode.IsControl(r) || unicode.IsSpace(r) || strings.ContainsRune(`"\/`, r)
	}) < 0
}

// ValidDirectory tells whether a Linux directory can be passed to --cd.
func ValidDirectory(dir string) bool {
	if dir == "" {
		return true
	}
	return strings.HasPrefix(dir, "/") && len(dir) <= 2048 &&
		strings.IndexFunc(dir, unicode.IsControl) < 0
}

// ParseList reads the output of `wsl.exe --list --quiet`: one name a
// line, usually UTF-16. WSL's service distributions, which have no shell,
// and lines that are not names are left out.
func ParseList(output []byte) []string {
	text := decode(output)
	var names []string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		name := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if !ValidName(name) || strings.HasPrefix(strings.ToLower(name), "docker-desktop") || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		names = append(names, name)
	}
	return names
}

func decode(output []byte) string {
	if len(output) >= 2 && (output[0] == 0xff && output[1] == 0xfe || output[1] == 0) {
		units := make([]uint16, 0, len(output)/2)
		for i := 0; i+1 < len(output); i += 2 {
			units = append(units, uint16(output[i])|uint16(output[i+1])<<8)
		}
		return string(utf16.Decode(units))
	}
	return strings.ReplaceAll(string(output), "\x00", "")
}

// ShellCommand is how to start the distribution as an interactive shell:
// wsl.exe, its arguments, and the environment additions for the terminal.
func ShellCommand(s Settings) ([]string, []string, error) {
	exe, err := executable()
	if err != nil {
		return nil, nil, err
	}
	args := make([]string, 0, 12)
	if s.Distro != "" {
		if !ValidName(s.Distro) {
			return nil, nil, errors.New("wsl: invalid distribution name")
		}
		args = append(args, "-d", s.Distro)
	}
	if s.User != "" {
		if !ValidUser(s.User) {
			return nil, nil, errors.New("wsl: invalid user name")
		}
		args = append(args, "--user", s.User)
	}
	dir := s.Directory
	if dir == "" {
		dir = "~"
	} else if !ValidDirectory(dir) {
		return nil, nil, errors.New("wsl: invalid directory")
	}
	args = append(args, "--cd", dir)
	if s.Command != "" {
		// Run the command, then leave the login shell in the same tab. The
		// script is base64 because wsl.exe re-splits its arguments.
		script := "unset IFS\nset +f\n" + s.Command + "\nexec \"${SHELL:-/bin/sh}\" -l"
		payload := base64.StdEncoding.EncodeToString([]byte(script))
		line := "_wsl_script=$(printf %s " + payload + "|base64 -d) || exec ${SHELL:-/bin/sh} -l; IFS=;set -f;eval $_wsl_script"
		args = append(args, "-e", "/bin/sh", "-c", line, "sh")
	}
	env := []string{"TERM=xterm-256color", "COLORTERM=truecolor", "WSLENV=TERM:COLORTERM"}
	return append([]string{exe}, args...), env, nil
}

// scriptLine is a single argument for sh -c that runs script, encoded so
// wsl.exe's argument splitting cannot change it.
func scriptLine(script string) string {
	payload := base64.StdEncoding.EncodeToString([]byte("unset IFS\nset +f\n" + script))
	return "_wsl_script=$(printf %s " + payload + "|base64 -d) || exit; IFS=;set -f;eval $_wsl_script"
}
