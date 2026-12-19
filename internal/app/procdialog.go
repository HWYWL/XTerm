package app

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"finallyshell/internal/monitor"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// procDetailDialog is the process details as a dialog, opened by a double
// click on a row, as QuickTerm shows them: what the process is, its causal
// chain, its command line and paths, and what may be done with it.
type procDetailDialog struct {
	s   *Session
	p   monitor.Process // the row's values: the CPU and memory of the list
	tab *procTab        // what reads the details, as the tab below the list

	// The causal chain, read apart from the details so the tab below the
	// list does not pay for it.
	chain        monitor.Causality
	chainLoading bool
	chainErr     error
	chainGen     int
	chainCancel  context.CancelFunc

	msg  string // the last action's receipt
	fail bool
	busy bool
}

// openProcDialog opens p's details as a dialog, and reads them.
func (a *App) openProcDialog(s *Session, p monitor.Process) {
	a.closeProcDialog()
	d := &procDetailDialog{s: s, p: p, tab: &procTab{pid: p.PID, name: p.Name, start: p.Start, envRow: -1}}
	a.processes.detail = d
	a.readProcTab(s, d.tab)
	a.readProcChain(d)
}

// closeProcDialog closes the dialog, stopping its reads.
func (a *App) closeProcDialog() {
	if d := a.processes.detail; d != nil {
		if d.tab.cancel != nil {
			d.tab.cancel()
		}
		if d.chainCancel != nil {
			d.chainCancel()
		}
	}
	a.processes.detail = nil
}

// readProcChain traces d's process on a goroutine: the processes that
// started it, from init down.
func (a *App) readProcChain(d *procDetailDialog) {
	if d.chainCancel != nil {
		d.chainCancel()
	}
	d.chainGen++
	if d.s.status != statusConnected {
		d.chainLoading, d.chainErr, d.chainCancel = false, errNoClient, nil
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), procTimeout)
	gen, client, api := d.chainGen, d.s.client, a.procAPI()
	d.chainLoading, d.chainErr, d.chainCancel = true, nil, cancel
	go func() {
		chain, err := api.causality(ctx, client, d.p.PID)
		if ctx.Err() == context.DeadlineExceeded {
			err = context.DeadlineExceeded
		}
		cancel()
		a.post(func() {
			if d.chainGen != gen {
				return
			}
			d.chainLoading, d.chainCancel = false, nil
			d.chain, d.chainErr = chain, err
		})
	}()
}

// procDetailDialogs draws the details dialog while it is open.
func (a *App) procDetailDialogs() {
	d := a.processes.detail
	if d == nil {
		return
	}
	open := true
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	modal(&open, func() { a.procDetailDialogView(d, &open) })
	if !open || d.s.status != statusConnected || !slices.Contains(a.sessions, d.s) {
		if a.processes.detail == d {
			a.closeProcDialog()
		}
	}
}

// procDetailDialogView is the dialog: the process's numbers, its command
// line, its paths, and the buttons that act on it.
func (a *App) procDetailDialogView(d *procDetailDialog, open *bool) {
	c := ui.Current()
	p, t := d.p, d.tab
	connected := d.s.status == statusConnected
	ui.Column().Style(style.Width(560), style.MaxWidth(680)).Children(func() {
		ui.Row().Style(style.Padding(12, 16), style.Gap(10), style.Align(style.Center), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Box().Style(style.Width(3), style.Height(18), style.Radius(2), style.Background(theme.Accent), style.NoShrink(true))
			ui.Text(locales.ProcDialogTitle()).Style(style.FontSize(15), style.FontWeight(style.Bold), style.NoShrink(true))
			widgets.Muted(p.Name+" · PID "+strconv.Itoa(p.PID)).Style(style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			ui.Spacer()
			// TODO(mygo 1.0): this handler changes *open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.Close()).OnClick(func() {
				defer touch()

				*open = false
			})
		})
		scrollView().Style(style.MaxHeight(520)).Children(func() {
			ui.Column().Style(style.Padding(14, 16, 16, 16), style.Gap(14)).Children(func() {
				procDialogSection(locales.ProcDialogSection(), func() {
					procDialogField(locales.ColPID(), strconv.Itoa(p.PID))
					procDialogField(locales.ColProcUser(), orDash(t.d.User))
					procDialogField(locales.ColProcCPU(), fmt.Sprintf("%.1f%%", p.CPU))
					procDialogField(locales.ColProcMemory(), formatSize(int64(p.RSS)))
					procDialogField(locales.ProcDialogState(), procStateText(t.d.State))
				})
				procDialogSection(locales.ProcDialogChain(), func() {
					// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					switch {
					case d.chainLoading:
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Spinner().Label(locales.ProcChainReading())
							widgets.Muted(locales.ProcChainReading())
						})
					case d.chainErr != nil:
						ui.Text(describeProcError(d.chainErr)).Style(style.TextColor(theme.Danger), style.FontSize(12))
					case !d.chain.Found:
						ui.Text(procChainReason(d.chain.Reason)).Style(style.FontSize(12), style.TextColor(theme.TextMuted))
					default:
						ui.Column().Style(style.Gap(5)).Children(func() {
							for i, n := range d.chain.Nodes {
								procChainNode(n, i)
							}
						})
						if len(d.chain.Warnings) > 0 {
							ui.Column().Style(style.Gap(3)).Children(func() {
								for _, w := range d.chain.Warnings {
									procChainWarning(w)
								}
							})
						}
					}
				})
				procDialogSection(locales.ProcDialogCommand(), func() {
					ui.Text(orDash(p.Args)).Selectable().Style(style.FontSize(12.5))
				})
				procDialogSection(locales.ProcDialogPaths(), func() {
					procDialogFieldDenied(locales.ColProcPath(), orDash(t.d.Path), t.d.PathDenied)
					procDialogFieldDenied(locales.ProcCwd(), orDash(t.d.Cwd), t.d.CwdDenied)
				})
				procDialogSection(locales.ProcDialogActions(), func() {
					ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
						// TODO(mygo 1.0): this handler changes d.msg, d.fail, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						ui.Button(locales.ProcCopyCommand()).OnClick(func() {
							defer touch()

							c.WriteClipboard(p.Args)
							d.msg, d.fail = locales.ProcDialogCopied(), false
						})
						ui.Button(locales.ProcDialogLowerPriority()).Disabled(!connected || d.busy).OnClick(func() {
							defer touch()

							a.reniceProcess(d)
						})
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if ui.Button(locales.ProcKill()).Disabled(!connected).Clicked() {
							a.closeProcDialog()
							a.askSignal(d.s, p, "TERM", true)
							return
						}
						// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if ui.Button("SIGKILL · " + locales.SigKILLShort()).Clicked() {
							a.closeProcDialog()
							a.askSignal(d.s, p, "KILL", false)
							return
						}
					})
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if d.busy {
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Spinner().Label(locales.ReadingServerInfo())
							widgets.Muted(locales.ReadingServerInfo())
						})
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if d.msg != "" {
						color := theme.TextMuted
						if d.fail {
							color = theme.Danger
						}
						ui.Text(d.msg).Style(style.FontSize(12), style.TextColor(color))
					}
					// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					switch {
					case t.loading && t.d.PID == 0:
						ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
							ui.Spinner().Label(locales.ReadingServerInfo())
							widgets.Muted(locales.ReadingServerInfo())
						})
					case t.err != nil && t.d.PID == 0:
						ui.Text(procDetailsError(t)).Style(style.TextColor(theme.Danger), style.FontSize(12))
					}
				})
			})
		})
	})
}

// procDialogSection is a titled card of the dialog.
func procDialogSection(title string, body func()) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		widgets.Muted(title).Style(style.FontSize(11.5))
		ui.Column().Style(style.Width(style.Fill), style.Gap(6), style.Padding(10, 12), style.Radius(8), style.Background(colors.sidebar), style.BorderWidth(1), style.BorderColor(colors.line)).Children(body)
	})
}

// procDialogField is a label and a value on a line.
func procDialogField(label, value string) {
	procDialogFieldDenied(label, value, false)
}

// procDialogFieldDenied is procDialogField, saying when the value needs
// root to be read.
func procDialogFieldDenied(label, value string, denied bool) {
	ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
		widgets.Muted(label).Style(style.Width(96), style.NoShrink(true), style.FontSize(12))
		ui.Row().Style(style.Gap(8), style.Grow(1), style.MinWidth(0), style.Wrap(true)).Children(func() {
			ui.Text(value).Style(style.FontSize(12.5)).Selectable()
			if denied {
				widgets.Muted(locales.ProcNeedsRoot()).Style(style.FontSize(11))
			}
		})
	})
}

// procStateText says what the process's state letter means.
func procStateText(state byte) string {
	switch state {
	case 'R':
		return locales.ProcStateRunning()
	case 'S', 'I':
		return locales.ProcStateSleeping()
	case 'D':
		return locales.ProcStateWaiting()
	case 'Z':
		return locales.ProcStateZombie()
	case 'T', 't':
		return locales.ProcStateStopped()
	}
	return "-"
}

// procChainNode is a process on the causal chain: its PID, where it came
// from, who runs it and how long it has run, and its command, indented by
// its depth under the root.
func procChainNode(n monitor.CausalityNode, depth int) {
	marker, color := "·", theme.TextMuted
	if n.IsTarget {
		marker, color = "▸", theme.Accent
	}
	ui.Column().Style(style.Gap(1), style.PaddingStart(float32(depth)*10)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(marker).Style(style.FontSize(11), style.TextColor(color), style.NoShrink(true))
			ui.Text(strconv.Itoa(n.PID)).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(color), style.NoShrink(true))
			widgets.Muted(procChainKind(n.Kind)).Style(style.FontSize(11), style.NoShrink(true))
			ui.Spacer()
			ui.Text(procChainFacts(n)).Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.Shrink(1), style.SingleLine(true))
		})
		ui.Text(orDash(n.Command)).Style(style.FontSize(12), style.PaddingStart(20), style.SingleLine(true))
	})
}

// procChainFacts is a node's owner, state, age and memory, on one line.
func procChainFacts(n monitor.CausalityNode) string {
	return n.User + " · " + procStateText(n.State) + " · " + procChainAge(n.Age) + " · " + procChainRSS(n.RSS)
}

func procChainAge(seconds uint64) string {
	if seconds == 0 {
		return "-"
	}
	return formatUptime(time.Duration(seconds) * time.Second)
}

func procChainRSS(rss uint64) string {
	if rss == 0 {
		return "-"
	}
	return formatSize(int64(rss))
}

// procChainWarning is what the chain says of the target, in the color of
// how much it matters.
func procChainWarning(w monitor.CausalityWarning) {
	color := theme.TextMuted
	switch w.Level {
	case "danger":
		color = theme.Danger
	case "warn":
		color = theme.Warning
	}
	ui.Row().Style(style.Gap(8)).Children(func() {
		ui.Text("·").Style(style.FontSize(11), style.TextColor(color), style.NoShrink(true))
		ui.Text(procChainWarningText(w)).Style(style.FontSize(11.5), style.TextColor(color), style.Grow(1), style.MinWidth(0))
	})
}

// procChainKind says where a process on the chain came from.
func procChainKind(kind string) string {
	switch kind {
	case "init":
		return locales.ProcChainKindInit()
	case "ssh":
		return locales.ProcChainKindSSH()
	case "cron":
		return locales.ProcChainKindCron()
	case "container":
		return locales.ProcChainKindContainer()
	case "multiplexer":
		return locales.ProcChainKindMultiplexer()
	case "shell":
		return locales.ProcChainKindShell()
	case "orphan":
		return locales.ProcChainKindOrphan()
	}
	return locales.ProcChainKindProc()
}

// procChainWarningText is a warning of the chain, in words.
func procChainWarningText(w monitor.CausalityWarning) string {
	switch w.Code {
	case "zombie":
		return locales.ProcChainWarnZombie()
	case "stopped":
		return locales.ProcChainWarnStopped()
	case "uninterruptible":
		return locales.ProcChainWarnUninterruptible()
	case "root":
		return locales.ProcChainWarnRoot()
	case "long-running":
		return locales.ProcChainWarnLongRunning(w.Arg)
	case "big-rss":
		return locales.ProcChainWarnBigRSS(w.Arg)
	case "container":
		return locales.ProcChainWarnContainer()
	case "ssh":
		return locales.ProcChainWarnSSH()
	case "adopted":
		return locales.ProcChainWarnAdopted()
	case "no-init":
		return locales.ProcChainWarnNoInit()
	case "non-root":
		return locales.ProcChainWarnNonRoot()
	case "no-cwd":
		return locales.ProcChainWarnNoCwd()
	case "injected":
		return locales.ProcChainWarnInjected(w.Arg)
	}
	return w.Code
}

// procChainReason says why there is no chain.
func procChainReason(reason string) string {
	switch reason {
	case "gone":
		return locales.ProcChainReasonGone()
	case "not-linux":
		return locales.ProcChainReasonNotLinux()
	}
	return locales.ProcChainReasonNoData()
}

// reniceProcess raises d's process's nice value on a goroutine, so it
// yields to others, and shows how it went.
func (a *App) reniceProcess(d *procDetailDialog) {
	s := d.s
	if d.busy || s.status != statusConnected {
		return
	}
	d.busy, d.msg, d.fail = true, "", false
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), procTimeout)
		defer cancel()
		err := monitor.SetNice(ctx, s.client, d.p.PID)
		a.post(func() {
			d.busy = false
			if err != nil {
				d.msg, d.fail = locales.ProcDialogNiceFailed(describeProcError(err)), true
			} else {
				d.msg, d.fail = locales.ProcDialogReniced(), false
			}
		})
	}()
}
