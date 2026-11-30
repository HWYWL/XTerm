package config

import "testing"

func TestWSLHost(t *testing.T) {
	h := &Host{Protocol: ProtocolWSL, WSL: &WSLSettings{Distro: "Ubuntu", User: "me", Directory: "/home/me", Command: "cd x"}}
	if !h.IsWSL() || h.IsDesktop() || h.IsRDP() {
		t.Errorf("a WSL host is something else")
	}
	if got := h.Target(); got != "me@Ubuntu" {
		t.Errorf("target %q", got)
	}
	c := h.Clone()
	c.WSL.Distro = "Debian"
	if h.WSL.Distro != "Ubuntu" {
		t.Errorf("Clone shares WSL settings")
	}
}
