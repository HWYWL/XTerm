package config

// The protocols of a desktop, whose screen a session shows instead of a
// terminal.
const (
	// ProtocolRDP is a Windows desktop reached over RDP: the connection
	// is a TLS or NLA session, and the tab shows its framebuffer.
	ProtocolRDP = "rdp"
	// ProtocolVNC is a desktop reached over VNC (RFB): the tab shows the
	// framebuffer the server sends.
	ProtocolVNC = "vnc"
)

// The ports the protocols listen on, unless the editor says another.
const (
	RDPPort = 3389
	VNCPort = 5900
)

// The default size of an RDP desktop.
const (
	RDPDefaultWidth  = 1920
	RDPDefaultHeight = 1080
)

// RDPSettings are the fields of an RDP host that VNC has not: the size of
// the desktop it asks for, and the domain the account is in.
type RDPSettings struct {
	// Width and Height are the desktop's size in pixels, the defaults
	// when either is unset.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// Domain is the Windows domain of the account, "" for a local one.
	Domain string `json:"domain,omitempty"`
}

// WithDefaults is the settings as the app uses them.
func (s RDPSettings) WithDefaults() RDPSettings {
	if s.Width <= 0 {
		s.Width = RDPDefaultWidth
	}
	if s.Height <= 0 {
		s.Height = RDPDefaultHeight
	}
	return s
}

// VNCSettings are the fields of a VNC host besides its address, port and
// password.
type VNCSettings struct {
	// Screens is how many screens the server's framebuffer is made of,
	// side by side, 1 when unset: RFB has no layout to tell the app, so
	// the tab splits the width evenly to switch between them.
	Screens int `json:"screens,omitempty"`
}

// WithDefaults is the settings as the app uses them.
func (s VNCSettings) WithDefaults() VNCSettings {
	if s.Screens <= 0 {
		s.Screens = 1
	}
	if s.Screens > MaxDesktopScreens {
		s.Screens = MaxDesktopScreens
	}
	return s
}

// MaxDesktopScreens is the most screens a desktop is split into.
const MaxDesktopScreens = 4

// IsRDP tells whether the host is a Windows desktop reached over RDP;
// false for nil.
func (h *Host) IsRDP() bool { return h != nil && h.Protocol == ProtocolRDP }

// IsVNC tells whether the host is a desktop reached over VNC; false for
// nil.
func (h *Host) IsVNC() bool { return h != nil && h.Protocol == ProtocolVNC }

// IsDesktop tells whether the host shows its screen rather than a
// terminal: an RDP or VNC desktop.
func (h *Host) IsDesktop() bool { return h.IsRDP() || h.IsVNC() }

// RDPConfig is the settings of the host's desktop, with the defaults of
// the ones it does not name.
func (h *Host) RDPConfig() RDPSettings {
	if h == nil || h.RDP == nil {
		return RDPSettings{}.WithDefaults()
	}
	return h.RDP.WithDefaults()
}

// VNCConfig is the settings of the host's desktop, with the defaults of
// the ones it does not name.
func (h *Host) VNCConfig() VNCSettings {
	if h == nil || h.VNC == nil {
		return VNCSettings{}.WithDefaults()
	}
	return h.VNC.WithDefaults()
}

// PortOr3389 is the host's port, 3389 when unset: RDP's.
func (h *Host) PortOr3389() int {
	if h.Port == 0 {
		return RDPPort
	}
	return h.Port
}

// PortOr5900 is the host's port, 5900 when unset: VNC's.
func (h *Host) PortOr5900() int {
	if h.Port == 0 {
		return VNCPort
	}
	return h.Port
}
