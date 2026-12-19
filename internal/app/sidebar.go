package app

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"finallyshell/internal/icons"
	"finallyshell/internal/monitor"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// monitorPanel shows the active session's server, as FinalShell's left
// column does: the skeleton for a new tab. Its context menu chooses the
// parts that show (monitorparts.go). A local terminal has no server: a
// line says what it is.
func (a *App) monitorPanel() {
	s := a.connSession()
	if s != nil && s.isNewTab() {
		s = nil
	}
	panel := scrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		switch {
		case s.isRedis():
			a.redisPanel(s)
		case s.isDatabase():
			a.databasePanel(s)
		case s.isObject():
			a.objectPanel(s)
		case s.isSerial():
			a.serialPanel(s)
		case s.isTelnet():
			a.telnetPanel(s)
		case s.isADB():
			a.adbPanel(s)
		case s.isDesktop():
			a.desktopPanel(s)
		case s.isWSL():
			a.serverView(s)
		case s.isLocal():
			a.localMonitor()
		default:
			a.serverView(s)
		}
	})
	// The parts the menu shows are the SSH page's: a Redis page has its own,
	// and a desktop none.
	if s == nil || (!s.isRedis() && !s.isDesktop()) {
		panel.ContextMenu(a.monitorMenu)
	}
}

// serverView is a server as the side panel shows it: its IP, the System
// info button, and its stats, without the parts the user hid. Without a
// session, or before the first stats, it is the skeleton FinalShell
// shows: dashes and empty bars.
func (a *App) serverView(s *Session) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(10, 10, 8, 10), style.Gap(6)).Children(func() {
		// The IP, with all the width it can have, and the copy of it tucked
		// against the System info button at the end of the line, so the IP
		// keeps the room before them.
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ip := "-"
			if s != nil {
				ip = s.ip
				if ip == "" {
					ip = s.Host.Addr
				}
			}
			label := "IP " + ip
			if s != nil && s.isWSL() {
				label = "WSL: " + s.Host.Target()
			}
			ui.Text(label).Style(style.SingleLine(true), style.MinWidth(0))
			ui.Spacer()
			ui.Row().Style(style.Gap(0), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if s != nil {
					// The copy, a button the size of the text.
					cp := ui.Box().Style(style.Width(16), style.Height(16), style.Align(style.Center), style.Justify(style.Center), style.Radius(4), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.Copy()).Tooltip(locales.Copy())
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					if cp.Hovered() {
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						cp.Background(theme.Text.Alpha(0.07))
					}
					cp.Children(func() {
						ui.Icon(icons.Get("copy")).Style(style.FontSize(12), style.TextColor(theme.Accent))
					})
					cp.OnClick(func() {
						defer touch()

						if s != nil && s.isWSL() {
							a.copyToClipboard(s.Host.Target())
						} else {
							a.copyToClipboard(ip)
						}
					})
				}
				if s == nil || !s.isWSL() {
					a.sysInfoButton(s)
				}
			})
		})
		// A shell that went to another host, as a jump host's menu does,
		// shows that host: what is here is the host the app connected to,
		// and so are the monitor, the files and the assistant.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s != nil && s.status == statusConnected && s.jumpedFrom() {
			widgets.Muted(locales.JumpedSession()).Style(style.FontSize(11.5))
			ui.Button(locales.NewConnectionThrough()).Style(style.FontSize(10)).OnClick(func() {
				defer touch()

				a.newConnectionThrough(s.Host)
			})
		}
		var st *monitor.Stats
		switch {
		case s == nil:
		case s.status != statusConnected:
			widgets.Muted(s.statusText())
		case !execAllowed(s.Host) && !s.isWSL():
			widgets.Muted(locales.MonitorOff())
		case !s.stats.OK:
			widgets.Muted(locales.ReadingServerInfo())
		default:
			st = &s.stats
		}
		var today func(monitor.NetView) (uint64, uint64)
		if s != nil && s.Host != nil {
			today = a.netToday(s.Host.ID)
		}
		serverStats(st, a.monitorHidden(), a.netPicker(s), &a.localNet, today)
	})
}

// copyToClipboard puts text in the clipboard, and says so in a toast at the
// bottom of the window, which fades out two seconds later.
func (a *App) copyToClipboard(text string) {
	c := ui.Current()
	c.WriteClipboard(text)
	c.AddToast(ui.Toast{ID: "copied", Title: locales.Copied(), Timeout: 2 * time.Second})
}

// serverStats shows st, or the skeleton for nil, without the parts in
// hidden, or the hint to the panel's menu when every part is; net is the
// choice of network interfaces, and today the traffic of the day so far,
// when a session is there to keep it for.
func serverStats(st *monitor.Stats, hidden hiddenParts, net netPicker, local *localTraffic, today func(monitor.NetView) (uint64, uint64)) {
	if hidden.none() {
		monitorHint()
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st == nil {
		if hidden.shows(partUptime) {
			ui.Text(locales.UptimeUnknown())
			ui.Text(locales.LoadAverage("-"))
		}
		if hidden.shows(partCPU) {
			section(locales.Resources(), nil)
			widgets.UsageBar(locales.Cpu(), 0, "0%", colors.cpu)
			widgets.UsageBar(locales.Memory(), 0, "0%", colors.mem)
			widgets.UsageBar(locales.Swap(), 0, "0%", colors.swap)
			widgets.UsageBar(locales.SysDisks(), 0, "0%", colors.disk)
			donutRow(nil)
			statCards(nil)
		}
		if hidden.shows(partNetwork) {
			netCard(monitor.NetView{}, "", "", nil, 0, 0)
		}
		if hidden.shows(partLocalNet) {
			localNetGraph(nil)
		}
		if hidden.shows(partLatency) {
			latencyCard(0, nil)
		}
		if hidden.shows(partDisks) {
			section(locales.MonitorPartDisks(), nil)
			diskTable(nil)
		}
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if hidden.shows(partUptime) {
		ui.Text(locales.UptimeDays(int(st.Uptime.Hours() / 24)))
		ui.Text(locales.LoadAverage(fmt.Sprintf("%.2f, %.2f, %.2f", st.Load[0], st.Load[1], st.Load[2])))
	}
	if hidden.shows(partCPU) {
		section(locales.Resources(), nil)
		widgets.UsageBar(locales.Cpu(), st.CPU/100, fmt.Sprintf("%.0f%%", st.CPU), colors.cpu)
		widgets.UsageBar(locales.Memory(), ratio(st.MemUsed, st.MemTotal), usage(st.MemUsed, st.MemTotal), colors.mem)
		widgets.UsageBar(locales.Swap(), ratio(st.SwapUsed, st.SwapTotal), usage(st.SwapUsed, st.SwapTotal), colors.swap)
		diskUsed, diskTotal := diskUsage(st.Disks)
		widgets.UsageBar(locales.SysDisks(), ratio(diskUsed, diskTotal), usage(diskUsed, diskTotal), colors.disk)
		donutRow(st)
		statCards(st)
	}
	if hidden.shows(partNetwork) {
		v := st.Net(net.chosen)
		label, tip := netLabel(v)
		if v.Speed > 0 {
			label = fmt.Sprintf(locales.NetLinkSpeed(), label, strconv.FormatFloat(v.Speed, 'f', -1, 64))
		}
		var menu func(m *ui.Menu)
		if net.choose != nil {
			menu = func(m *ui.Menu) {
				// TODO(mygo 1.0): netMenu reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
				netMenu(st, v, net)
			}
		}
		var rx, tx uint64
		if today != nil {
			rx, tx = today(v)
		}
		netCard(v, label, tip, menu, rx, tx)
	}
	if hidden.shows(partLocalNet) {
		localNetGraph(local)
	}
	if hidden.shows(partLatency) {
		latencyCard(st.Latency, st.LatHist)
	}
	if hidden.shows(partDisks) {
		section(locales.MonitorPartDisks(), func() {
			widgets.Muted(fmt.Sprintf(locales.Mounts(), len(st.Disks)))
		})
		diskTable(st.Disks)
	}
}

// netCard is the network part of the panel: the section with the link at
// its right, the download and upload speeds of the latest sample, the
// graph of both, and under it the traffic of the day and the graph's
// peak, as FinalShell's network card has them.
func netCard(v monitor.NetView, label, tip string, menu func(m *ui.Menu), todayRx, todayTx uint64) {
	var hint func()
	switch {
	case menu != nil:
		hint = func() { netLabelButton(label, tip, menu) }
	case label != "":
		hint = func() { widgets.Muted(label).Style(style.SingleLine(true)) }
	}
	section(locales.RemoteNet(), hint)
	ui.Row().Style(style.Gap(10), style.Margin(2, 0, 0, 0), style.Align(style.Center)).Children(func() {
		ui.Text("↓ "+formatRate(v.RxRate)).Style(style.TextColor(colors.rx), style.FontSize(12), style.NoShrink(true))
		ui.Text("↑ "+formatRate(v.TxRate)).Style(style.TextColor(colors.tx), style.FontSize(12), style.NoShrink(true))
		ui.Spacer()
		widgets.Muted(graphWindow()).Style(style.FontSize(11))
	})
	widgets.Curve(monitor.HistoryLen, [][]float64{v.RxHist, v.TxHist}, []style.Color{rxChart, txChart}, 56)
	ui.Row().Style(style.Gap(8), style.Margin(2, 0, 0, 0), style.Align(style.Center)).Children(func() {
		ui.Textf(locales.NetToday(), formatBytes(float64(todayRx)), formatBytes(float64(todayTx))).
			Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.SingleLine(true))
		ui.Spacer()
		ui.Textf(locales.NetPeak(), formatRate(histPeak(v.RxHist, v.TxHist))).
			Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.SingleLine(true))
	})
}

// latencyCard is the latency part, under the network's: the latest round
// trip and the graph's peak over the curve, in the graph's green.
func latencyCard(d time.Duration, hist []float64) {
	value := "-"
	if d > 0 {
		value = formatLatency(d)
	}
	ui.Row().Style(style.Gap(8), style.Margin(8, 0, 2, 0), style.Align(style.Center)).Children(func() {
		ui.Text(locales.Latency()).Style(style.FontSize(12), style.TextColor(theme.TextMuted))
		ui.Text(value).Style(style.FontSize(13), style.FontWeight(600), style.SingleLine(true))
		ui.Spacer()
		ui.Textf(locales.NetPeak(), latencyPeak(hist)).
			Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.SingleLine(true))
	})
	widgets.Curve(monitor.HistoryLen, [][]float64{hist}, []style.Color{latencyChart}, 46)
}

// latencyPeak is the graph's largest round trip, "-" for no sample yet.
func latencyPeak(hist []float64) string {
	if len(hist) == 0 {
		return "-"
	}
	return formatLatency(time.Duration(histPeak(hist) * float64(time.Millisecond)))
}

// graphWindow is how much of the past the graphs span: their samples, at
// the interval the panel reads the server.
func graphWindow() string {
	return fmt.Sprintf(locales.NetWindow(), int(monitor.Interval/time.Second)*monitor.HistoryLen)
}

// histPeak is the largest value of the series, 0 when there is none.
func histPeak(series ...[]float64) float64 {
	peak := 0.0
	for _, s := range series {
		for _, v := range s {
			peak = math.Max(peak, v)
		}
	}
	return peak
}

// section is one category of the panel: its title, the hint at its right
// when there is one, and the line under them that keeps the categories
// apart — the resources from the network from the processes.
func section(title string, hint func()) {
	ui.Row().Style(style.Height(20), style.Gap(6), style.Margin(6, 0, 0, 0), style.Align(style.Center)).Children(func() {
		ui.Text(title).Style(style.FontSize(12), style.FontWeight(600), style.SingleLine(true))
		ui.Spacer()
		if hint != nil {
			hint()
		}
	})
	ui.Box().Style(style.Height(1), style.Margin(0, 0, 2, 0), style.Background(colors.frame))
}

func ratio(a, b uint64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

func usage(used, total uint64) string {
	return fmt.Sprintf("%.0f%%  %s/%s", 100*ratio(used, total), formatBytes(float64(used)), formatBytes(float64(total)))
}

// donutRow is the ring gauges under the bars: the CPU, the memory and
// the disks as a whole, which is what the bars cannot show — each of them
// reads one part at a glance, the three of them side by side.
func donutRow(st *monitor.Stats) {
	cpu, mem, disk := 0.0, 0.0, 0.0
	if st != nil {
		cpu = st.CPU / 100
		mem = ratio(st.MemUsed, st.MemTotal)
		disk = diskUsedRatio(st.Disks)
	}
	ui.Row().Style(style.Gap(4), style.Margin(0, 2, 0, 0)).Children(func() {
		widgets.Donut(locales.Cpu(), cpu, percentText(cpu), colors.cpuRing)
		widgets.Donut(locales.Memory(), mem, percentText(mem), colors.memRing)
		widgets.Donut(locales.SysDisks(), disk, percentText(disk), colors.diskRing)
	})
}

// percentText is a share, from 0 to 1, as the rings show it.
func percentText(frac float64) string {
	return fmt.Sprintf("%.0f%%", math.Max(0, math.Min(1, frac))*100)
}

// diskUsage is how much of the disks is used, their partitions summed:
// the bar and the ring show them as one disk, as the others show one
// server.
func diskUsage(disks []monitor.Disk) (used, total uint64) {
	for _, d := range disks {
		if d.Size > d.Avail {
			used += d.Size - d.Avail
		}
		total += d.Size
	}
	return used, total
}

// diskUsedRatio is how much of the disks is used, from 0 to 1.
func diskUsedRatio(disks []monitor.Disk) float64 {
	used, total := diskUsage(disks)
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total)
}

// statCards are the three numbers under the rings: the hottest sensor, the
// processes and those logged in — what the bars and the rings leave out.
func statCards(st *monitor.Stats) {
	temp, procs, users := "—", "—", "—"
	if st != nil {
		if st.TempC > 0 {
			temp = fmt.Sprintf("%.0f℃", st.TempC)
		}
		if st.ProcTotal > 0 {
			procs = strconv.Itoa(st.ProcTotal)
		}
		if st.Users > 0 {
			users = strconv.Itoa(st.Users)
		}
	}
	ui.Row().Style(style.Gap(6), style.Margin(0, 2, 0, 0)).Children(func() {
		monitorCard(locales.CpuTemp(), temp)
		monitorCard(locales.MonitorPartProcesses(), procs)
		monitorCard(locales.Users(), users)
	})
}

// monitorCard is one of them: its label over its number, small enough for
// the side panel, unlike the reports' statCard.
func monitorCard(label, value string) {
	ui.Column().Style(style.Basis(0), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2), style.Padding(6), style.Radius(6), style.BorderWidth(1), style.BorderColor(colors.frame)).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.SingleLine(true))
		ui.Text(value).Style(style.FontSize(15), style.FontWeight(600), style.SingleLine(true), style.Ellipsis("…"))
	})
}

// localNetGraph is this computer's traffic, under the server's: the
// speeds of the latest sample, the graph of both directions and the peak,
// as the server's card has them.
func localNetGraph(lt *localTraffic) {
	up, down := 0.0, 0.0
	var upHist, downHist []float64
	if lt != nil {
		up, down = lt.up, lt.down
		upHist, downHist = lt.upHist, lt.downHist
	}
	section(locales.LocalNet(), func() { widgets.Muted(graphWindow()).Style(style.FontSize(11)) })
	ui.Row().Style(style.Gap(10), style.Margin(2, 0, 0, 0), style.Align(style.Center)).Children(func() {
		ui.Text("↓ "+formatRate(down)).Style(style.TextColor(colors.rx), style.FontSize(12), style.NoShrink(true))
		ui.Text("↑ "+formatRate(up)).Style(style.TextColor(colors.tx), style.FontSize(12), style.NoShrink(true))
		ui.Spacer()
		ui.Textf(locales.NetPeak(), formatRate(histPeak(downHist, upHist))).
			Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.SingleLine(true))
	})
	widgets.Curve(monitor.HistoryLen, [][]float64{downHist, upHist}, []style.Color{rxChart, txChart}, 46)
}

func diskTable(disks []monitor.Disk) {
	ui.Column().Style(style.Margin(6, 0, 0, 0), style.Radius(6), style.BorderWidth(1), style.BorderColor(colors.frame), style.Overflow(style.Clip)).Children(func() {
		ui.Row().Style(style.Padding(0, 6, 0, 6), style.Height(20), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(locales.DiskPath()).Style(style.Grow(1), style.FontSize(12))
			ui.Text(locales.DiskFreeSize()).Style(style.FontSize(12))
		})
		for i, d := range disks {
			ui.Row().Key(i).Style(style.Padding(0, 6, 0, 6), style.Height(19), style.Gap(6)).Children(func() {
				ui.Text(d.Mount).Style(style.FontSize(12), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
				ui.Text(formatBytes(float64(d.Avail)) + "/" + formatBytes(float64(d.Size))).Style(style.FontSize(12))
			})
		}
	})
}

// sessionsPage is the list of open sessions, the page of the left column
// it opens on (conntree.go).
func (a *App) sessionsPage() {
	ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		// No Key: with one, the list follows the chosen session by it, and
		// chooses none once that session is gone, even though a.active
		// already holds the neighbor closeSession picked, which is on the
		// same row. a.active is the app's: closeSession and moveSessions
		// keep it on the right row.
		a.sessList.Selected = &a.active
		a.sessList.Label = func(i int) string { return listLabel(a.sessions[i]) }
		a.sessList.Reorder = a.moveSessions
		// A row asks to close its session, which closes once the list is
		// built: closing it in the row would leave the rows after it to
		// build with fewer sessions than the list was given.
		var closing *Session
		// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: listView(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
		listView(&a.sessList, len(a.sessions), func(i int) {
			if a.sessionRow(a.sessions[i], i == a.active) {
				closing = a.sessions[i]
			}
		}).Style(style.Grow(1), style.Padding(0, 4, 4, 4)).Children(func() {
			if len(a.sessions) == 0 {
				widgets.Muted(locales.NoSessions()).Style(style.Padding(8, 10))
			}
		})
		a.renameKey()
		if closing != nil {
			a.closeSession(closing)
		}
	})
}

// sessionCount is the number of sessions, local terminals included, new
// tabs and panel rows left out.
func (a *App) sessionCount() int {
	n := 0
	for _, s := range a.sessions {
		if !s.isNewTab() {
			n++
		}
	}
	return n
}

// sessionRow is the tab of s. It reports whether the user closed it.
func (a *App) sessionRow(s *Session, active bool) (closed bool) {
	if s.isPanelTab() {
		return a.panelRow(s, active)
	}
	row := ui.Row().Style(style.Gap(8), style.Padding(5, 4, 5, 8), style.Radius(5))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hovered := row.Hovered()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.isNewTab() {
		row.ContextMenu(func(m *ui.Menu) {
			// TODO(mygo 1.0): this handler changes closed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(locales.Close()).Danger().OnClick(func() {
				defer touch()

				closed = true
			})
		})
		row.Children(func() {
			// As wide as a status dot, so that the names line up.
			ui.Box().Style(style.Width(8), style.Height(8), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				// TODO(mygo 1.0): .TextColor(rowSubColor(active)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Icon(icons.Get("app-window")).Style(style.FontSize(13), style.TextColor(rowSubColor(active)))
			})
			closed = rowText(locales.NewTab(), locales.NotConnected(), active, hovered) || closed
		})
		return closed
	}
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(locales.Reconnect()).OnClick(func() {
			defer touch()

			a.reconnect(s)
		})
		m.Item(locales.DuplicateSession()).OnClick(func() {
			defer touch()

			// In a tab of its own, though a new tab is selected.
			a.duplicateSession(s)
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if m.Item(locales.NewConnectionThrough()).Disabled(s.isLocal() || s.isRedis() || s.isDesktop()).Chosen() &&
			!s.isLocal() && !s.isRedis() && !s.isDesktop() {
			a.newConnectionThrough(s.Host)
		}
		m.Item(locales.Disconnect()).Disabled(s.status != statusConnected && s.status != statusConnecting).OnClick(func() {
			defer touch()

			a.disconnectSession(s)
		})
		diag := s.status != statusConnected || s.isLocal() || s.isRedis() || s.isDesktop()
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if m.Item(locales.DiagTitle()).Disabled(diag).Chosen() && !diag {
			a.openDiag(s)
		}
		m.Item(locales.RecordFiles()).OnClick(func() {
			defer touch()

			a.openRecFiles()
		})
		m.Separator()
		a.recordMenu(m, s)
		a.paneMenu(m, s)
		m.Separator()
		a.renameMenu(m, s)
		m.Separator()
		m.Item(locales.Close()).Danger().OnClick(func() {
			defer touch()

			closed = true
		})
	})
	// RowDoubleClicked, not DoubleClicked: that makes this row clickable,
	// and the press goes to the innermost clickable element, so the
	// list's row, which chooses the session, would never see a click.
	renaming := a.renaming(s)
	// TODO(mygo 1.0): RowDoubleClicked is gone: the collection's .OnActivate(func(item T) { … }) runs on a double click and on Enter
	if row.RowDoubleClicked() && !renaming && s.status != statusConnected && s.status != statusConnecting {
		a.reconnect(s)
	}
	if s.name != "" && !renaming {
		row.Tooltip(renamedTooltip(s))
	}
	row.Children(func() {
		sessionMark(s, active)
		sub := s.target()
		switch {
		case s.status != statusConnected:
			sub = s.statusText()
		case s.isLocal() && s.programTitle() != "":
			sub = s.programTitle() // the program's own, as a terminal app's tab
		}
		sub += a.recordSub(s)
		name := func() { a.sessionName(s, active) }
		if renaming {
			name = func() { a.renameField(active) }
		}
		closed = rowLines(name, sub, active, hovered) || closed
	})
	return closed
}

// rowText is the name and the line under it of a session row, and its
// close button, which shows on the selected row and the row hovered. It
// reports whether the button was clicked.
func rowText(name, sub string, active, hovered bool) bool {
	return rowLines(func() { rowName(name, active) }, sub, active, hovered)
}

// rowLines is rowText with its name line built by name: the field of a
// row being renamed (rename.go).
func rowLines(name func(), sub string, active, hovered bool) bool {
	ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
		name()
		// TODO(mygo 1.0): .TextColor(rowSubColor(active)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(sub).Style(style.FontSize(11.5), style.SingleLine(true), style.TextColor(rowSubColor(active)))
	})
	closeBtn := widgets.IconButton("x", locales.CloseSession()).Style(style.Width(20), style.Height(20))
	if !hovered && !active {
		// TODO(mygo 1.0): .Invisible is an attribute now: put s.Invisible(true) in the element's Style, given a signal or a function of the state
		closeBtn.Invisible()
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return closeBtn.Clicked()
}

// rowName is the name line of a session row.
func rowName(name string, active bool) ui.Element {
	t := ui.Text(name).Style(style.SingleLine(true))
	if active {
		// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
		t.Bold()
	}
	return t
}

func rowSubColor(active bool) style.Color {
	if active {
		return theme.AccentText.Alpha(0.8)
	}
	return theme.TextMuted
}
