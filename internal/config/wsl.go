package config

// ProtocolWSL is a shell in a Windows Subsystem for Linux distribution on
// this computer, reached through wsl.exe rather than the network.
const ProtocolWSL = "wsl"

// WSLSettings are the fields of a WSL host: the distribution, the Linux
// account, where it starts and what it runs before the shell.
type WSLSettings struct {
	Distro    string `json:"distro,omitempty"`
	User      string `json:"user,omitempty"`
	Directory string `json:"directory,omitempty"`
	Command   string `json:"command,omitempty"`
}

// IsWSL tells whether the host runs in WSL; false for nil.
func (h *Host) IsWSL() bool { return h != nil && h.Protocol == ProtocolWSL }

// WSLConfig is the host's WSL settings, empty when it has none.
func (h *Host) WSLConfig() WSLSettings {
	if h == nil || h.WSL == nil {
		return WSLSettings{}
	}
	return *h.WSL
}
