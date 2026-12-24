package app

import (
	"context"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/monitor"
	"finallyshell/internal/osdetect"

	"golang.org/x/crypto/ssh"
)

// detectHostSystem asks an SSH host what it runs, once, and saves the name
// so its icon survives a restart. The probe is a second session, bounded by
// its own timeout; a host that refuses it keeps the default icon.
func (a *App) detectHostSystem(h *config.Host, client *ssh.Client) {
	if h == nil || h.ID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, _, _ := monitor.RunScript(ctx, client, osdetect.Probe)
	system := osdetect.Classify(string(client.ServerVersion()), out)
	if system == "" {
		return
	}
	a.postUI(func() {
		cur := a.hosts.Host(h.ID)
		if cur == nil || cur.System == string(system) {
			return
		}
		cur.System = string(system)
		a.saveHosts(a.hosts)
		a.dataChanged()
	})
}
