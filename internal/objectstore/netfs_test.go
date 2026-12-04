package objectstore

import (
	"testing"
)

// A file server address and what it opens are required, as the editor
// asks them.
func TestNetFSRequired(t *testing.T) {
	if _, err := NewFTP(FTPConfig{}); err == nil {
		t.Error("FTP without a server")
	}
	if _, err := NewWebDAV(WebDAVConfig{}); err == nil {
		t.Error("WebDAV without a URL")
	}
	if _, err := NewSMB(SMBConfig{Endpoint: "127.0.0.1"}); err == nil {
		t.Error("SMB without a share")
	}
	if _, err := NewNFS(NFSConfig{Endpoint: "127.0.0.1"}); err == nil {
		t.Error("NFS without an export")
	}
}
