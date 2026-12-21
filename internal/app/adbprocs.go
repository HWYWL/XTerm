package app

// The processes tab of an ADB tab: what the device runs, read over a shell
// channel of its own. The server's same page reads /proc over SSH
// (processes.go); a device's ps prints enough for a list, and kill ends a
// process.

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// adbProcRefresh is how often the tab reads the list while it shows.
const adbProcRefresh = 2 * time.Second

// adbProc is a process of the device, as ps prints it.
type adbProc struct {
	PID   int
	User  string
	State string
	Name  string
	RSS   int64 // bytes, from ps's KiB
}

// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// adbProcsState is a session's processes tab for a device.
type adbProcsState struct {
	list    []adbProc
	loaded  bool
	loading bool
	err     string
	filter  string
	table   ListState
	sort    ui.SortOrder
	row     int
	pid     int // the process chosen, which a refresh keeps
	inited  bool
	started bool
	seen    bool // drawn since the last stop of the unseen polls
	wake    chan struct{}
	stop    chan struct{}
	ask     *adbKillAsk
}

// adbKillAsk asks before ending a process.
type adbKillAsk struct {
	open   bool
	motion dialogMotion
	pid    int
	name   string
	force  bool
}

// adbProcColumns are the table's columns; their IDs are the sort's.
func adbProcColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "pid", Title: locales.ColPID(), Width: 72, Align: style.End, Sortable: true},
		{ID: "user", Title: locales.ColProcUser(), Width: 96, Sortable: true},
		{ID: "mem", Title: locales.ColProcMemory(), Width: 88, Align: style.End, Sortable: true},
		{ID: "state", Title: locales.ColNetState(), Width: 64, Sortable: true},
		{ID: "name", Title: locales.ColProcName(), MinWidth: 180, Sortable: true},
	}
}

// shown is the processes matching the filter, in the order of the sort.
func (st *adbProcsState) shown() []adbProc {
	query := strings.ToLower(strings.TrimSpace(st.filter))
	out := make([]adbProc, 0, len(st.list))
	for _, p := range st.list {
		if query == "" || strings.Contains(strings.ToLower(p.Name), query) ||
			strings.Contains(strings.ToLower(p.User), query) ||
			strconv.Itoa(p.PID) == query {
			out = append(out, p)
		}
	}
	by, desc := st.sort.Column, st.sort.Descending
	slices.SortStableFunc(out, func(x, y adbProc) int {
		c := compareADBProcs(by, x, y)
		if desc {
			c = -c
		}
		if c == 0 {
			return cmp.Compare(x.PID, y.PID)
		}
		return c
	})
	return out
}

// compareADBProcs orders two processes by a column of the table.
func compareADBProcs(by string, x, y adbProc) int {
	switch by {
	case "pid":
		return cmp.Compare(x.PID, y.PID)
	case "user":
		return strings.Compare(x.User, y.User)
	case "mem":
		return cmp.Compare(x.RSS, y.RSS)
	case "state":
		return strings.Compare(x.State, y.State)
	}
	return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
}

// adbProcessesTab is the page: the search, the count, and the list.
func (a *App) adbProcessesTab() {
	c := ui.Current()
	s := a.connSession()
	if s == nil || !s.isADB() {
		return
	}
	st := &s.adbProcs
	if !st.inited {
		st.inited, st.row = true, -1
		st.sort = ui.SortOrder{Column: "mem", Descending: true}
	}
	if a.adbConn(s) == nil {
		widgets.Muted(locales.AdbInstallNoDevice()).Style(style.FontSize(12))
		return
	}
	dataView(func() {
		st.seen = true
		a.pollADBProcs(s)
		view := st.shown()
		// The process chosen stays chosen across a read, when it is still there.
		st.row = -1
		if st.pid != 0 {
			st.row = slices.IndexFunc(view, func(p adbProc) bool { return p.PID == st.pid })
		}

		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Row().Style(style.Padding(4, 8), style.Gap(8), style.Align(style.Center), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep st.filter in a *ui.Signal and pass it
				searchField(&st.filter).Placeholder(locales.ProcFilter()).
					Label(locales.ProcFilter()).Style(style.Width(300), style.Shrink(1), style.MinWidth(120))
				widgets.IconButton("refresh-cw", locales.Refresh()).OnClick(func() {
					defer touch()

					select {
					case st.wake <- struct{}{}:
					default:
					}
				})
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case st.loading && !st.loaded:
					ui.Spinner()
					widgets.Muted(locales.ProcReading()).Style(style.FontSize(11))
				case st.err != "":
					ui.Text(locales.AdbProcFailed(st.err)).Style(style.TextColor(theme.Danger), style.FontSize(11), style.Shrink(1), style.MinWidth(0))
				default:
					n, shown := len(st.list), len(view)
					text := locales.ProcCount(n)
					if shown != n {
						text = locales.ProcCountFiltered(shown, n)
					}
					widgets.Muted(text).Style(style.FontSize(11))
				}
				ui.Spacer()
			})
			st.table.Selected = &st.row
			st.table.Sort = &st.sort
			st.table.KeepOffset = true
			st.table.Key = func(i int) any { return view[i].PID }
			st.table.Label = func(i int) string { return view[i].Name }
			// TODO(mygo 1.0): ui.Table takes the items and a key in 1.0, not a *ListState: tableView(items, key, columns, func(it T, col int) { … }); selection is .Select or .SelectMany
			t := tableView(&st.table, adbProcColumns(), len(view), func(row, col int) {
				p := view[row]
				switch col {
				case 0:
					ui.Text(strconv.Itoa(p.PID))
				case 1:
					ui.Text(p.User).Style(style.SingleLine(true))
				case 2:
					ui.Text(formatBytes(float64(p.RSS)))
				case 3:
					ui.Text(p.State)
				case 4:
					ui.Text(p.Name).Style(style.SingleLine(true))
				}
			}).Style(style.Grow(1))
			if st.row >= 0 && st.row < len(view) {
				st.pid = view[st.row].PID
				p := view[st.row]
				t.ContextMenu(func(m *ui.Menu) {
					if p.PID > 1 {
						m.Item(locales.AdbProcKill()).OnClick(func() {
							defer touch()

							a.askADBKill(s, p, false)
						})
						m.Item(locales.AdbProcKillForce()).OnClick(func() {
							defer touch()

							a.askADBKill(s, p, true)
						})
						m.Separator()
					}
					m.Item(locales.AdbProcCopyPID()).OnClick(func() {
						defer touch()

						c.WriteClipboard(strconv.Itoa(p.PID))
					})
				})
			} else {
				st.pid = 0
			}
			if len(view) == 0 && !st.loading && st.err == "" {
				widgets.Muted(locales.AdbProcNone()).Style(style.Padding(12, 14))
			}
			ui.Row().Style(style.Padding(4, 8), style.Gap(8), style.Align(style.Center)).Children(func() {
				p, one := adbProc{}, false
				if st.row >= 0 && st.row < len(view) {
					p, one = view[st.row], true
				}
				ui.Button(locales.AdbProcKill()).Disabled(!one || p.PID <= 1).OnClick(func() {
					defer touch()

					a.askADBKill(s, p, false)
				})
				ui.Button(locales.AdbProcKillForce()).Disabled(!one || p.PID <= 1).OnClick(func() {
					defer touch()

					a.askADBKill(s, p, true)
				})
			})
			a.adbKillAskView(s, st)
		})
	})
}

// pollADBProcs reads the device's processes every couple of seconds, on a
// goroutine of its own, while the connection is up.
func (a *App) pollADBProcs(s *Session) {
	st := &s.adbProcs
	if st.started {
		return
	}
	if a.adbConn(s) == nil {
		return
	}
	if st.wake == nil {
		st.wake = make(chan struct{}, 1)
	}
	st.stop = make(chan struct{})
	stop := st.stop
	st.started, st.loading = true, true
	ctx := adbCtx(s)
	go func() {
		defer a.postData(func() bool {
			st.started, st.loading = false, false
			return true
		})
		for {
			conn := a.adbConn(s)
			if conn == nil || ctx.Err() != nil {
				return
			}
			out, err := conn.Exec(ctx, "ps -A -o PID,USER,RSS,VSZ,S,NAME")
			var list []adbProc
			if err == nil {
				list, err = parseADBProcs(out)
			}
			a.postData(func() bool {
				st.loading = false
				if err != nil {
					st.err = err.Error()
				} else {
					st.list, st.loaded, st.err = list, true, ""
				}
				return true
			})
			select {
			case <-time.After(adbProcRefresh):
			case <-st.wake:
			case <-stop:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
}

// parseADBProcs reads `ps -A -o PID,USER,RSS,VSZ,S,NAME`: the header, then
// a line for each process, its name last and possibly with spaces.
func parseADBProcs(out string) ([]adbProc, error) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) == 0 || !strings.Contains(strings.ToUpper(lines[0]), "PID") {
		return nil, fmt.Errorf("%s", strings.TrimSpace(out))
	}
	var list []adbProc
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		rss, _ := strconv.ParseInt(f[2], 10, 64)
		list = append(list, adbProc{
			PID: pid, User: f[1], RSS: rss * 1024, State: f[4],
			Name: strings.Join(f[5:], " "),
		})
	}
	return list, nil
}

// halt stops a poll that has not been drawn since the last frame.
func (st *adbProcsState) halt() {
	if st.stop != nil {
		close(st.stop)
		st.stop = nil
	}
}

// askADBKill asks before ending a process.
func (a *App) askADBKill(s *Session, p adbProc, force bool) {
	s.adbProcs.ask = &adbKillAsk{open: true, pid: p.PID, name: p.Name, force: force}
}

// adbKillAskView draws the question before a process is ended.
func (a *App) adbKillAskView(s *Session, st *adbProcsState) {
	ask := st.ask
	if ask == nil {
		return
	}
	open := ask.open
	label := locales.AdbProcKill()
	if ask.force {
		label = locales.AdbProcKillForce()
	}
	a.dialogModal(&ask.motion, &open, func() {
		ui.Column().Style(style.Width(400), style.Gap(12)).Children(func() {
			ui.Text(label).Style(style.FontSize(15), style.FontWeight(style.Bold))
			ui.Text(locales.AdbProcKillAsk(ask.name, strconv.Itoa(ask.pid)))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.Cancel()).OnClick(func() {
					defer touch()

					open = false
				})
				// TODO(mygo 1.0): this handler changes st.ask, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.PrimaryButton(label).OnClick(func() {
					defer touch()

					open = false
					st.ask = nil
					a.killADBProcess(s, st, ask)
				})
			})
		})
	})
	if !open {
		st.ask = nil
		return
	}
	ask.open = open
}

// killADBProcess sends SIGTERM or SIGKILL to a process of the device.
func (a *App) killADBProcess(s *Session, st *adbProcsState, ask *adbKillAsk) {
	conn := a.adbConn(s)
	if conn == nil {
		return
	}
	ctx := adbCtx(s)
	sig := "-TERM"
	if ask.force {
		sig = "-KILL"
	}
	go func() {
		_, err := conn.Run(ctx, "kill "+sig+" "+strconv.Itoa(ask.pid))
		a.post(func() {
			if err != nil {
				a.notify(locales.AdbProcKillFailed(err.Error()))
			} else {
				a.notify(locales.AdbProcKilled(ask.name))
			}
			select {
			case st.wake <- struct{}{}:
			default:
			}
			a.redraw()
		})
	}()
}
