package app

import (
	"time"

	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) dialogs() {
	a.sysInfoDialog()
	a.closeAskView()
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep a.pwOpen in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	modal(&a.pwOpen, func() { a.passwordView() })
	a.passwordCancelled()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s := a.pendingHostKey(); s != nil {
		open := true
		// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
		modal(&open, func() { a.hostKeyView(s) })
		if !open && s.hostKeyQ != nil { // Escape or a click outside
			s.hostKeyQ.Answer <- false
			s.hostKeyQ = nil
		}
	}
	if d := a.fileDlg; d != nil {
		if a.fileBackendOf(d.sess) == nil { // its session is gone
			a.hideFileDialog(d)
		} else {
			open := true
			a.dialogModal(&d.motion, &open, func() { a.fileDialogView(d) })
			if !open { // Escape, a click outside, or the dialog's own
				a.closeFileDialog(d)
			}
			if d.motion.gone(time.Now()) {
				a.hideFileDialog(d)
			}
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if q := a.replace; q != nil {
		open := true
		// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
		modal(&open, func() { a.replaceView(q) })
		if !open {
			a.replace = nil
		}
	}
	a.signalDialogs()
	a.procDetailDialogs()
	a.redisSectionsDialogs()
	a.objectDialogs()
	a.recFilesDialog()
	a.diagDialogs()
	a.sendAskDialog()
	a.traceDialogs()
	// The Connections page's names and questions (conntree.go).
	a.managerPromptView(&a.connTree)
	a.managerQuestionView(&a.connTree)
	a.databaseDialogs()
	a.notesDialogs()
}

func (a *App) passwordView() {
	need := a.pwNeed
	if need == nil {
		return
	}
	ui.Column().Style(style.Width(380), style.Gap(12)).Children(func() {
		ui.Text(need.title()).Style(style.FontSize(16), style.FontWeight(style.Bold))
		ui.Column().Style(style.Gap(2)).Children(func() {
			widgets.Muted(need.who)
			if need.detail != "" {
				widgets.Muted(need.detail).Style(style.FontSize(12))
			}
			if need.via != "" {
				widgets.Muted(locales.PasswordOnTheWay(need.via)).Style(style.FontSize(12))
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.pwErr != nil {
			ui.Text(describeError(a.pwErr)).Style(style.TextColor(theme.Danger))
		}
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep a.pwText in a *ui.Signal and pass it
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		autoFocusOnce(textInput(&a.pwText)).Password(true).OnSubmit(func() {
			defer touch()

			a.passwordEntered()
		})
		ui.Column().Style(style.Gap(4)).Children(func() {
			a.rememberBox(&a.pwRemember, need.passphrase)
			widgets.Muted(a.rememberNote(a.pwRemember)).Style(style.FontSize(12))
		})
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.pwOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.Cancel()).OnClick(func() {
				defer touch()

				a.pwOpen = false
			})
			// TODO(mygo 1.0): this handler changes submit, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.PrimaryButton(locales.Connect()).OnClick(func() {
				defer touch()

				a.passwordEntered()
			})
		})
	})
}

func (a *App) pendingHostKey() *Session {
	for _, s := range a.sessions {
		if s.hostKeyQ != nil {
			return s
		}
	}
	return nil
}

func (a *App) hostKeyView(s *Session) {
	q := s.hostKeyQ
	ui.Column().Style(style.Width(460), style.Gap(10)).Children(func() {
		ui.Text(locales.HostKeyTitle()).Style(style.FontSize(16), style.FontWeight(style.Bold))
		ui.Text(locales.HostKeyBody(q.Host))
		ui.Column().Style(style.Gap(4), style.Padding(8), style.Radius(6), style.Background(colors.note)).Children(func() {
			widgets.Muted(q.KeyType)
			ui.Text(q.Fingerprint).Style(style.Font("monospace")).Selectable()
		})
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes s.hostKeyQ, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.Reject()).OnClick(func() {
				defer touch()

				q.Answer <- false
				s.hostKeyQ = nil
			})
			ui.PrimaryButton(locales.TrustAndConnect()).OnClick(func() {
				defer touch()

				q.Answer <- true
				s.hostKeyQ = nil
			})
		})
	})
}

func (a *App) replaceView(q *replaceQuestion) {
	ui.Column().Style(style.Width(420), style.Gap(12)).Children(func() {
		ui.Text(locales.ReplaceTitle()).Style(style.FontSize(16), style.FontWeight(style.Bold))
		ui.Text(locales.ReplaceBody(q.count, q.dir))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			// TODO(mygo 1.0): this handler changes a.replace, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.Cancel()).OnClick(func() {
				defer touch()

				a.replace = nil
			})
			ui.PrimaryButton(locales.Replace()).OnClick(func() {
				defer touch()

				a.replace = nil
				q.yes()
			})
		})
	})
}
