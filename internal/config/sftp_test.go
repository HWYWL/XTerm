package config

import "testing"

// A host with the SFTP protocol is an SFTP-only one: its protocol is
// kept as it is, and every other host is not.
func TestSFTPHost(t *testing.T) {
	h := &Host{Addr: "10.0.0.1", Protocol: ProtocolSFTP}
	if !h.IsSFTP() || h.ProtocolOrDefault() != ProtocolSFTP {
		t.Errorf("SFTP host: %v %q", h.IsSFTP(), h.ProtocolOrDefault())
	}
	if (&Host{Addr: "10.0.0.1"}).IsSFTP() || (&Host{Protocol: ProtocolSSH}).IsSFTP() {
		t.Error("a host that is not SFTP")
	}
}
