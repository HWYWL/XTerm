package wsl

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestParseList(t *testing.T) {
	units := utf16.Encode([]rune("Ubuntu-24.04\r\nDebian\r\ndocker-desktop\r\n"))
	out := make([]byte, 0, len(units)*2)
	for _, u := range units {
		out = append(out, byte(u), byte(u>>8))
	}
	got := ParseList(out)
	if len(got) != 2 || got[0] != "Ubuntu-24.04" || got[1] != "Debian" {
		t.Errorf("ParseList = %v", got)
	}
}

func TestValidWSL(t *testing.T) {
	for _, name := range []string{"Ubuntu", "Ubuntu-24.04", "Debian_12"} {
		if !ValidName(name) {
			t.Errorf("%q is not a name", name)
		}
	}
	for _, name := range []string{"", "-bad", "a b", "ü"} {
		if ValidName(name) {
			t.Errorf("%q is a name", name)
		}
	}
	if !ValidUser("me") || ValidUser("a b") || ValidUser("-root") {
		t.Error("user validation")
	}
	if !ValidDirectory("/home/me") || ValidDirectory("home") || ValidDirectory("/a\n") {
		t.Error("directory validation")
	}
}

func TestShellCommand(t *testing.T) {
	if !Supported() {
		t.Skip("no wsl.exe")
	}
	cmd, env, err := ShellCommand(Settings{Distro: "Ubuntu", User: "me", Directory: "/home/me"})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd, " ")
	if !strings.Contains(joined, "-d Ubuntu") || !strings.Contains(joined, "--user me") || !strings.Contains(joined, "--cd /home/me") {
		t.Errorf("command %q", joined)
	}
	if len(env) == 0 {
		t.Error("no environment")
	}
	cmd, _, err = ShellCommand(Settings{Distro: "Ubuntu", Command: "cd ~/x"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(cmd, " "), "-e /bin/sh -c") {
		t.Errorf("command without script %q", cmd)
	}
}
