package app

import (
	"finallyshell/internal/widgets"

	"github.com/egoist/mygo/ui"
)

// sftpArea is the tab of an SFTP-only session: the file panel, with no
// terminal and no bottom panel of the shell's tabs, as an object storage
// shows its files.
func (a *App) sftpArea(c *ui.Context) {
	s := a.connSession()
	if s == nil || !s.isSFTP() {
		return
	}
	if s.status != statusConnected || s.sftp == nil {
		ui.Column(c).Fill().Center().Gap(8).Children(func() {
			if s.status == statusConnecting {
				ui.Spinner(c)
			}
			widgets.Muted(c, s.statusText())
			if s.err != nil {
				ui.Text(c, describeError(s.err)).TextColor(theme.Danger).Wrap().Width(520)
			}
		})
		return
	}
	ui.Column(c).Fill().Background(theme.Background).Children(func() {
		a.filePanel(c)
	})
}
