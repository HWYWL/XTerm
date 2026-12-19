package app

import (
	"finallyshell/internal/widgets"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sftpArea is the tab of an SFTP-only session: the file panel, with no
// terminal and no bottom panel of the shell's tabs, as an object storage
// shows its files.
func (a *App) sftpArea() {
	s := a.connSession()
	if s == nil || !s.isSFTP() {
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.status != statusConnected || s.sftp == nil {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
			if s.status == statusConnecting {
				ui.Spinner()
			}
			widgets.Muted(s.statusText())
			if s.err != nil {
				ui.Text(describeError(s.err)).Style(style.TextColor(theme.Danger), style.Width(520))
			}
		})
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() {
		a.filePanel()
	})
}
