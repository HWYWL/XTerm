package config

// ProtocolSFTP is a host reached over SSH for its files only: its tab
// shows the file panel, with no shell (sftp_session.go).
const ProtocolSFTP = "sftp"

// IsSFTP tells whether the host is an SFTP-only one.
func (h *Host) IsSFTP() bool { return h != nil && h.Protocol == ProtocolSFTP }
