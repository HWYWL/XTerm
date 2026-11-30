package config

import "testing"

// A desktop is reached at its protocol's port, and is neither raw nor a
// shell: its tab shows the screen.
func TestDesktopHosts(t *testing.T) {
	rdp := &Host{Name: "win", Addr: "10.0.0.20", User: "Administrator", Protocol: ProtocolRDP}
	if !rdp.IsRDP() || !rdp.IsDesktop() || rdp.IsVNC() || rdp.IsRaw() {
		t.Errorf("an RDP host is not RDP alone")
	}
	if got, want := rdp.Target(), "Administrator@10.0.0.20:3389"; got != want {
		t.Errorf("RDP target %q, want %q", got, want)
	}
	if got := rdp.PortOr3389(); got != 3389 {
		t.Errorf("RDP port %d", got)
	}
	rdp.Port = 3390
	if got, want := rdp.Target(), "Administrator@10.0.0.20:3390"; got != want {
		t.Errorf("RDP target %q, want %q", got, want)
	}

	vnc := &Host{Addr: "10.0.0.21", Protocol: ProtocolVNC}
	if !vnc.IsVNC() || !vnc.IsDesktop() || vnc.IsRDP() {
		t.Errorf("a VNC host is not VNC alone")
	}
	if got := vnc.Target(); got != "10.0.0.21:5900" {
		t.Errorf("VNC target %q", got)
	}
	if got := vnc.PortOr5900(); got != 5900 {
		t.Errorf("VNC port %d", got)
	}

	if (&Host{}).IsDesktop() {
		t.Errorf("an SSH host is a desktop")
	}
}

// An RDP host's size and domain are kept, and a host without them gets
// the defaults.
func TestRDPDefaults(t *testing.T) {
	h := &Host{Protocol: ProtocolRDP}
	if c := h.RDPConfig(); c.Width != RDPDefaultWidth || c.Height != RDPDefaultHeight || c.Domain != "" {
		t.Errorf("defaults %+v", c)
	}
	h.RDP = &RDPSettings{Width: 1920, Height: 1080, Domain: "CORP"}
	if c := h.RDPConfig(); c.Width != 1920 || c.Height != 1080 || c.Domain != "CORP" {
		t.Errorf("settings %+v", c)
	}
	if c := (&Host{RDP: &RDPSettings{Width: 800}}).RDPConfig(); c.Width != 800 || c.Height != RDPDefaultHeight {
		t.Errorf("half a size %+v", c)
	}
	if c := (&Host{}).VNCConfig(); c.Screens != 1 {
		t.Errorf("VNC defaults %+v", c)
	}
	if c := (&Host{VNC: &VNCSettings{Screens: 2}}).VNCConfig(); c.Screens != 2 {
		t.Errorf("VNC settings %+v", c)
	}
}

// The settings survive hosts.json, and a clone shares nothing with the
// host it copies.
func TestRDPJSONAndClone(t *testing.T) {
	h := &Host{ID: "h1", Addr: "10.0.0.20", Protocol: ProtocolRDP,
		RDP: &RDPSettings{Width: 1024, Height: 768, Domain: "CORP"}}
	data, err := h.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var back Host
	if err := back.UnmarshalJSON(data); err != nil {
		t.Fatal(err)
	}
	if back.RDP == nil || *back.RDP != *h.RDP {
		t.Errorf("settings after a round trip %+v", back.RDP)
	}
	c := h.Clone()
	if c.RDP == h.RDP {
		t.Fatalf("the clone shares its settings")
	}
	c.RDP.Domain = "OTHER"
	if h.RDP.Domain != "CORP" {
		t.Errorf("the clone changed the host: %+v", h.RDP)
	}
}
