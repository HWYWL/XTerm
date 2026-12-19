package app

// The apps tab of an ADB tab: the apps installed on the device, the APKs
// dropped on it or chosen to install, and what is done with a chosen app
// (adbapps.go, adbinstall.go).

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"finallyshell/internal/icons"
	"finallyshell/internal/remotefs"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// adbApp is an app installed on the device.
type adbApp struct {
	Package string
	Path    string // the base APK
	System  bool
}

// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// adbAppsState is a session's apps tab.
type adbAppsState struct {
	list    []adbApp
	loaded  bool
	loading bool
	err     string
	filter  string
	system  bool // the list includes the system's apps
	unzip   bool // the device has unzip, so labels cost little
	table   ListState
	row     int
	inited  bool
	ask     *adbAppAsk          // a question before deleting what it changes
	info    map[string]*appInfo // labels and icons, by package
	asking  map[string]bool     // the apps whose label is being read
	failed  map[string]bool     // the apps whose label could not be read
}

// adbAppAsk asks before an action that cannot be undone.
type adbAppAsk struct {
	open   bool
	motion dialogMotion
	title  string
	body   string
	ok     string
	run    func()
}

// adbAppColumns are the table's: the package, whether the device shipped
// it, and its APK.
func adbAppColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "app", Title: locales.AdbAppsName(), MinWidth: 170},
		{ID: "package", Title: locales.AdbAppsPackage(), MinWidth: 170},
		{ID: "kind", Title: locales.AdbAppsKind(), Width: 80},
	}
}

// shown is the apps matching the filter, in package order.
func (st *adbAppsState) shown() []adbApp {
	query := strings.ToLower(strings.TrimSpace(st.filter))
	out := make([]adbApp, 0, len(st.list))
	for _, a := range st.list {
		if query == "" || strings.Contains(strings.ToLower(a.Package), query) ||
			strings.Contains(strings.ToLower(a.Path), query) {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Package < out[j].Package })
	return out
}

// chosen is the app chosen in the table, when exactly one is.
func (st *adbAppsState) chosen() (adbApp, bool) {
	view := st.shown()
	if st.row < 0 || st.row >= len(view) {
		return adbApp{}, false
	}
	return view[st.row], true
}

// adbAppsTab is the page: install an APK, and manage the apps already on
// the device.
func (a *App) adbAppsTab() {
	c := ui.Current()
	s := a.connSession()
	if s == nil || !s.isADB() {
		return
	}
	st := &s.adbApps
	if !st.inited {
		st.inited, st.row = true, -1
	}
	hasConn := a.adbConn(s) != nil
	if hasConn && !st.loaded && !st.loading && st.err == "" {
		a.loadADBApps(s)
	}
	ins := &a.adbInstall

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10, 12), style.Gap(8)).Children(func() {
		zone := ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(6, 10), style.Radius(8), style.BorderWidth(1), style.BorderColor(theme.Border))
		// TODO(mygo 1.0): FileDragOver() is gone: use .OnFileDragOver(func(over bool) { … })
		if zone.FileDragOver() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			zone.Border(2, theme.Accent).Background(theme.Accent.Alpha(0.06))
		}
		zone.Children(func() {
			ui.Icon(icons.Get("upload")).Style(style.FontSize(20), style.TextColor(theme.TextMuted))
			ui.Column().Style(style.Gap(1), style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(locales.AdbInstallDrop()).Style(style.FontSize(12), style.SingleLine(true))
				widgets.Muted(locales.AdbSplitHint()).Style(style.FontSize(10.5), style.SingleLine(true))
			})
			ui.Button(locales.AdbInstallPick()).Style(style.NoShrink(true)).OnClick(func() {
				defer touch()

				a.pickAPK(s)
			})
		})
		// TODO(mygo 1.0): DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })
		if files := zone.DroppedFiles(); len(files) > 0 {
			a.installAPKs(s, apkFiles(files))
		}
		if !hasConn {
			widgets.Muted(locales.AdbInstallNoDevice()).Style(style.FontSize(12))
			return
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case ins.busy:
			frac := 0.0
			if ins.total > 0 {
				frac = float64(ins.sent) / float64(ins.total)
			}
			widgets.UsageBar(ins.name, frac, fmt.Sprintf("%.0f%% · %s / %s",
				frac*100, formatBytes(float64(ins.sent)), formatBytes(float64(ins.total))), theme.Accent)
		case ins.msg != "":
			color := theme.Success
			if ins.failed {
				color = theme.Danger
			}
			ui.Text(ins.msg).Style(style.FontSize(11.5), style.TextColor(color))
		}

		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep st.filter in a *ui.Signal and pass it
			searchField(&st.filter).Placeholder(locales.AdbAppsFilter()).
				Label(locales.AdbAppsFilter()).Style(style.Grow(1), style.MinWidth(120))
			sys := st.system
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep sys in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if checkbox(&sys, locales.AdbAppsSystem()).Style(style.FontSize(11)).Changed() {
				st.system = sys
				st.loaded = false
				a.loadADBApps(s)
			}
			widgets.IconButton("refresh-cw", locales.Refresh()).OnClick(func() {
				defer touch()

				a.loadADBApps(s)
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.loading {
				ui.Spinner()
			}
			widgets.Muted(fmt.Sprintf(locales.AdbAppsCount(), len(st.list))).Style(style.FontSize(11))
		})
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case st.err != "":
			ui.Text(locales.AdbAppsFailed(st.err)).Style(style.TextColor(theme.Danger), style.FontSize(11))
		case st.loading && !st.loaded:
			widgets.Muted(locales.AdbAppsReading()).Style(style.FontSize(11))
		}

		view := st.shown()
		st.table.Selected = &st.row
		st.table.Key = func(i int) any { return view[i].Package }
		st.table.Label = func(i int) string { return view[i].Package }
		// TODO(mygo 1.0): ui.Table takes the items and a key in 1.0, not a *ListState: tableView(items, key, columns, func(it T, col int) { … }); selection is .Select or .SelectMany
		t := tableView(&st.table, adbAppColumns(), len(view), func(row, col int) {
			app := view[row]
			switch col {
			case 0:
				label, icon := app.Package, (*ui.Bitmap)(nil)
				if info := st.info[app.Package]; info != nil {
					if info.Label != "" {
						label = info.Label
					}
					icon = info.Icon
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if icon != nil {
						ui.Image(icon).Style(style.Width(18), style.Height(18), style.Radius(4), style.NoShrink(true))
					} else {
						ui.Avatar(label, nil).Style(style.Width(20), style.Height(20))
					}
					ui.Text(label).Style(style.SingleLine(true))
				})
			case 1:
				widgets.Muted(app.Package).Style(style.FontSize(10.5), style.SingleLine(true))
			case 2:
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if app.System {
					widgets.Muted(locales.AdbAppsSystem())
				} else {
					ui.Text(locales.AdbAppsUser())
				}
			}
		}).Style(style.Grow(1))
		// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
		if t.Submitted() && st.row >= 0 && st.row < len(view) {
			a.runADBApp(s, "launch", view[st.row].Package)
		}
		if len(view) == 0 && !st.loading && st.err == "" {
			widgets.Muted(locales.AdbAppsNone()).Style(style.FontSize(11))
		}
		t.ContextMenu(func(m *ui.Menu) {
			app, ok := st.chosen()
			if !ok {
				return
			}
			m.Item(locales.AdbLaunch()).OnClick(func() {
				defer touch()

				a.runADBApp(s, "launch", app.Package)
			})
			m.Item(locales.AdbForceStop()).OnClick(func() {
				defer touch()

				a.runADBApp(s, "stop", app.Package)
			})
			m.Item(locales.AdbClearData()).OnClick(func() {
				defer touch()

				a.askADBApp(s, locales.AdbClearAsk(app.Package), "", locales.AdbClearData(), func() {
					a.runADBApp(s, "clear", app.Package)
				})
			})
			m.Item(locales.AdbExportAPK()).OnClick(func() {
				defer touch()

				a.exportADBApp(s, app)
			})
			m.Separator()
			m.Item(locales.AdbUninstall()).OnClick(func() {
				defer touch()

				a.askADBApp(s, locales.AdbUninstallAsk(app.Package), "", locales.AdbUninstall(), func() {
					a.runADBApp(s, "uninstall", app.Package)
				})
			})
			m.Item(locales.AdbCopyPackage()).OnClick(func() {
				defer touch()

				c.WriteClipboard(app.Package)
			})
		})

		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			app, one := st.chosen()
			launch := ui.Button(locales.AdbLaunch()).Disabled(!one)
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if launch.Clicked() && one {
				a.runADBApp(s, "launch", app.Package)
			}
			uninstall := ui.Button(locales.AdbUninstall()).Disabled(!one)
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if uninstall.Clicked() && one {
				a.askADBApp(s, locales.AdbUninstallAsk(app.Package), "", locales.AdbUninstall(), func() {
					a.runADBApp(s, "uninstall", app.Package)
				})
			}
			export := ui.Button(locales.AdbExportAPK()).Disabled(!one)
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if export.Clicked() && one {
				a.exportADBApp(s, app)
			}
			ui.Spacer()
			if ins.installed > 0 {
				widgets.Muted(fmt.Sprintf(locales.AdbInstallCount(), ins.installed)).Style(style.FontSize(11))
			}
		})
		a.adbAppAskView(st)
	})
}

// askADBApp asks a question before an irreversible action.
func (a *App) askADBApp(s *Session, title, body, ok string, run func()) {
	s.adbApps.ask = &adbAppAsk{open: true, title: title, body: body, ok: ok, run: run}
}

// adbAppAskView draws the question a chosen app asks, if there is one.
func (a *App) adbAppAskView(st *adbAppsState) {
	ask := st.ask
	if ask == nil {
		return
	}
	open := ask.open
	a.dialogModal(&ask.motion, &open, func() {
		ui.Column().Style(style.Width(400), style.Gap(12)).Children(func() {
			ui.Text(ask.title).Style(style.FontSize(15), style.FontWeight(style.Bold))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if ask.body != "" {
				ui.Text(ask.body)
			}
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.Cancel()).OnClick(func() {
					defer touch()

					open = false
				})
				ok := ask.ok
				if ok == "" {
					ok = locales.Delete()
				}
				// TODO(mygo 1.0): this handler changes ask.run, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.PrimaryButton(ok).OnClick(func() {
					defer touch()

					open = false
					if run := ask.run; run != nil {
						ask.run = nil
						run()
					}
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

// loadADBApps reads the apps installed on the device, the system's too
// when the list shows them.
func (a *App) loadADBApps(s *Session) {
	st := &s.adbApps
	conn := a.adbConn(s)
	if conn == nil || st.loading {
		return
	}
	st.loading, st.err = true, ""
	ctx := adbCtx(s)
	system := st.system
	go func() {
		cmd := "pm list packages -f -3"
		if system {
			cmd = "echo __USER__; pm list packages -f -3; echo __SYSTEM__; pm list packages -f -s"
		}
		out, err := conn.Exec(ctx, cmd)
		unzip := false
		if err == nil {
			if bin, uerr := conn.Run(ctx, "command -v unzip"); uerr == nil && strings.TrimSpace(bin) != "" {
				unzip = true
			}
		}
		var list []adbApp
		if err == nil {
			list = parseADBPackages(out)
		}
		a.post(func() {
			st.loading = false
			if err != nil {
				st.err = err.Error()
			} else {
				st.list, st.loaded = list, true
				st.unzip, st.failed = unzip, nil
				if st.row >= len(st.shown()) {
					st.row = -1
				}
				a.fetchAppInfos(s)
			}
			a.redraw()
		})
	}()
}

// parseADBPackages reads `pm list packages -f`'s
// "package:/path/base.apk=com.app" lines; the ones after __SYSTEM__ are the
// device's own.
func parseADBPackages(out string) []adbApp {
	seen := map[string]bool{}
	var list []adbApp
	system := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case "__SYSTEM__":
			system = true
			continue
		case "__USER__":
			system = false
			continue
		}
		line = strings.TrimPrefix(line, "package:")
		if line == "" || !strings.Contains(line, "=") {
			continue
		}
		i := strings.LastIndex(line, "=")
		apk, pkg := line[:i], line[i+1:]
		if pkg == "" || seen[pkg] {
			continue
		}
		seen[pkg] = true
		list = append(list, adbApp{Package: pkg, Path: apk, System: system})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Package < list[j].Package })
	return list
}

// runADBApp opens, stops, clears or uninstalls an app, on a goroutine.
func (a *App) runADBApp(s *Session, action, pkg string) {
	conn := a.adbConn(s)
	if conn == nil {
		a.notify(locales.AdbInstallNoDevice())
		return
	}
	ctx := adbCtx(s)
	q := remotefs.ShellQuote(pkg)
	go func() {
		var out string
		var err error
		switch action {
		case "launch":
			out, err = conn.Run(ctx, "monkey -p "+q+" -c android.intent.category.LAUNCHER 1")
			if err == nil && (strings.Contains(out, "No activities found") || strings.Contains(out, "** Error")) {
				err = fmt.Errorf("%s", strings.TrimSpace(out))
			}
		case "stop":
			out, err = conn.Run(ctx, "am force-stop "+q)
		case "clear":
			out, err = conn.Run(ctx, "pm clear "+q)
		case "uninstall":
			out, err = conn.Run(ctx, "pm uninstall --user 0 "+q)
			if err != nil || !strings.Contains(out, "Success") {
				// A package may refuse the user's copy of it: the plain
				// form, and what it says, is the answer then.
				out2, err2 := conn.Run(ctx, "pm uninstall "+q)
				out += out2
				err = err2
			}
		}
		if err == nil && !strings.Contains(out, "Success") && action != "launch" && action != "stop" {
			err = fmt.Errorf("%s", strings.TrimSpace(out))
		}
		a.post(func() {
			if err != nil {
				switch action {
				case "launch":
					a.notify(locales.AdbLaunchFailed(pkg, err.Error()))
				case "stop":
					a.notify(locales.AdbStopFailed(pkg, err.Error()))
				case "clear":
					a.notify(locales.AdbClearFailed(err.Error()))
				case "uninstall":
					a.notify(locales.AdbUninstallFailed(err.Error()))
				}
				return
			}
			switch action {
			case "launch":
				a.notify(locales.AdbLaunched(pkg))
			case "stop":
				a.notify(locales.AdbStopped(pkg))
			case "clear":
				a.notify(locales.AdbCleared(pkg))
			case "uninstall":
				a.notify(locales.AdbUninstalled(pkg))
				a.loadADBApps(s)
			}
		})
	}()
}

// exportADBApp saves an app's base APK where the user chooses.
func (a *App) exportADBApp(s *Session, app adbApp) {
	conn := a.adbConn(s)
	if conn == nil {
		a.notify(locales.AdbInstallNoDevice())
		return
	}
	ctx := adbCtx(s)
	go func() {
		out, err := conn.Run(ctx, "pm path "+remotefs.ShellQuote(app.Package))
		var apk string
		if err == nil {
			for _, line := range strings.Split(out, "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "package:") {
					apk = strings.TrimPrefix(line, "package:")
					break
				}
			}
		}
		if apk == "" {
			msg := strings.TrimSpace(out)
			if msg == "" {
				msg = locales.AdbAppsNone()
			}
			a.notify(locales.AdbExportFailed(msg))
			return
		}
		to, err := a.plat.SaveFile(WindowMain, locales.AdbExportAPK(), app.Package+".apk", "", nil)
		if err != nil || to == "" {
			return
		}
		if err := a.pullADBFile(ctx, conn, apk, to); err != nil {
			a.notify(locales.AdbExportFailed(err.Error()))
			return
		}
		a.notify(locales.AdbExported(filepath.Base(to)))
	}()
}
