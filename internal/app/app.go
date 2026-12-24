// Package app is the window: its state and the views that show it.
//
// The view runs on the UI thread and reads the state freely. Goroutines
// that connect, poll and transfer change the state only through App.post,
// which runs a function on the UI thread.
package app

import (
	"slices"
	"time"

	"finallyshell/internal/cloudsync"
	"finallyshell/internal/config"
	"finallyshell/internal/importer"
	"finallyshell/internal/uikit"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Platform is what the app asks of the system. The program passes the
// real one; tests pass a fake.
type Platform interface {
	// Post runs fn on the UI thread. It returns without waiting; the
	// caller redraws what fn changed, with Touch or TouchData.
	Post(fn func())
	// OpenFiles asks for files to upload, or one folder with folder set:
	// nil when canceled. It blocks; the app calls it on a goroutine.
	OpenFiles(title string, folder bool) ([]string, error)
	// ChooseFolder asks for a folder to download into, over the window of
	// parent as OpenFile does: "" when canceled. It blocks too.
	ChooseFolder(parent WindowKind, title string) (string, error)
	// OpenFile asks for one file to read, as a private key, starting in
	// dir ("" for the system's choice), over the window of parent, or the
	// main window when that is not open: "" when canceled. It blocks too.
	OpenFile(parent WindowKind, title, dir string) (string, error)
	// OpenImage asks for an image file, over the window of parent as
	// OpenFile does: "" when canceled. It blocks too.
	OpenImage(parent WindowKind, title string) (string, error)
	// OpenVSIX asks for a VSIX file (a VS Code extension), over the window
	// of parent as OpenFile does: "" when canceled. It blocks too.
	OpenVSIX(parent WindowKind, title string) (string, error)
	// OpenFolder asks for a folder to read, as FinalShell's, over the
	// window of parent as OpenFile does, hidden folders shown: "" when
	// canceled. It blocks too.
	OpenFolder(parent WindowKind, title string) (string, error)
	// OpenFileOfType asks for a file to read, as a list of connections to
	// import, with one of extensions (without the dot; any file for none),
	// files of which typeName names, over the window of parent as
	// OpenFile does, hidden files shown: "" when canceled. It blocks too.
	OpenFileOfType(parent WindowKind, title, typeName string, extensions []string) (string, error)
	// SaveFile asks where to save a file, as a template to fill in,
	// starting at path (its folder and name), with one of extensions,
	// files of which typeName names, over the window of parent as
	// OpenFile does: "" when canceled. It blocks too.
	SaveFile(parent WindowKind, title, path, typeName string, extensions []string) (string, error)
	// DownloadsDir is where downloads go unless the user chooses.
	DownloadsDir() string
	// ShowInFolder shows a file in the system's file manager.
	ShowInFolder(path string)
	// OpenPath opens a file with the system's default app for it, or a
	// folder in the file manager.
	OpenPath(path string) error
	// ShowTransfers shows on the app's icon (the Dock on macOS, the
	// taskbar button on Windows) how many transfers are under way, and
	// the fraction of their bytes done: -1 when none knows its size yet.
	// Zero transfers clear both. See downloads.go.
	ShowTransfers(count int, progress float64)
	// TempDir is a folder of the app's for the copies of remote files it
	// opens with other apps.
	TempDir() string
	// SetLocale shows the language of tag, or the system's for "".
	SetLocale(tag string)
	// Languages are the languages the app is written in.
	Languages() []string
	// SetAppearance makes every window light or dark, native title bars
	// included, or follow the system's appearance.
	SetAppearance(a config.Appearance)

	// OpenWindow opens a secondary window showing view, as spec says, a
	// child of the window of spec.Parent, or of the main window for "".
	// It calls closed once the window is gone, however it went: closed by
	// the user, by CloseWindow, or with its parent. Titles follow the
	// language as it changes.
	OpenWindow(spec WindowSpec, view func(), closed func())
	// RetitleWindow sets the title of the open window of kind again, from
	// its spec's Title, as it changed.
	RetitleWindow(kind WindowKind)
	// FocusWindow brings the open window of kind to the front, with the
	// keyboard; WindowMain the main window, out of the tray too.
	FocusWindow(kind WindowKind)
	// CloseWindow closes the window of kind, and its children.
	CloseWindow(kind WindowKind)
	// WindowSize reports the content size of the window of kind, in DIPs,
	// that its view lays out in: zeros when the window is not open.
	WindowSize(kind WindowKind) (width, height int)
	// Redraw draws every open window again, the main one included.
	Redraw()

	// HideToTray hides the main window to an
	// icon in the tray (the menu bar on macOS) whose menu shows it again
	// or quits. It returns false, leaving the window as it is, when the
	// system has no tray.
	HideToTray() bool
	// HasTray tells whether the system has a tray to keep the app in:
	// Windows and macOS do, and Linux with libayatana-appindicator3.
	HasTray() bool
	// Confirm asks q in a message box and tells whether the user chose OK.
	// It blocks; the app calls it on a goroutine.
	Confirm(q Confirmation) bool
	// Quit quits the app, as the tray's Quit does: the platform asks
	// QuitRequested first, then closes every window.
	Quit()

	// SecretGet returns the secret kept under key in the system's
	// credential store, with ok false when there is none. SecretSet keeps
	// value under key, replacing what it had; SecretDelete removes it,
	// and deleting a key without one is no error. Where the system has no
	// store they fail with an error for which errors.Is(err,
	// errors.ErrUnsupported) holds. They may block for long, while the
	// system asks the user: the app calls them on a goroutine
	// (secrets.go).
	SecretGet(key string) (value string, ok bool, err error)
	SecretSet(key, value string) error
	SecretDelete(key string) error

	// Updates reports what the updater knows now (options_updates.go). It
	// is cheap: views call it as they draw. When it changes, as a check
	// finds a version, the platform calls Redraw.
	Updates() UpdateStatus
	// CheckForUpdates checks as the user asked: the update window shows
	// at once. It returns without waiting.
	CheckForUpdates()
	// SetAutomaticUpdateChecks turns checking in the background on or off,
	// and keeps the choice.
	SetAutomaticUpdateChecks(on bool)
}

// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// App is the state of the window.
type App struct {
	plat     Platform
	settings config.Settings

	// serialDay is today's bytes of the serial ports, by host, read and
	// kept in the config directory (serialmeter.go).
	serialDay      serialDay
	serialDayRead  bool
	serialDaySaved time.Time

	// adbtools is the fetch of Android's platform-tools, which a device on
	// a cable needs on Windows and macOS (adbtools.go), and adbInstall the
	// APK its apps tab installs (adbinstall.go).
	adbtools   adbTools
	adbInstall adbInstall

	hosts     *config.Store     // deleted hosts included: lists show hosts.Live()
	passwords map[string]string // by host ID: what the host logs in with, this run
	secrets   secretStore       // the system's credential store (secrets.go)
	sessions  []*Session        // new tabs included
	active    int
	sessList  ListState
	start     startState // the start page shown while no row is selected

	rename renameState // the session row being renamed (rename.go)
	// notices are toasts asked for between frames, as by a goroutine,
	// which the next frame shows (paneview.go).
	notices []string
	// cmd is the quick launcher over the window (commandpalette.go).
	cmd commandPalette
	// shortcutFns are the window's shortcuts by key, for a key the
	// terminal has the focus for (shortcuts.go).
	shortcutFns map[keyCombo]func()
	// moving is the pane whose grip is pressed, to drag it, and the last
	// line of its screen, which the copy following the pointer shows
	// (paneview.go): nil while none is.
	moving     *pane
	movingLine string

	sideWidth   float32
	monitorPct  float32
	terminalPct float32
	treeWidth   float32
	bottomTab   int // tabFiles, tabTransfers, …
	termFont    terminal.Font
	termTheme   *terminal.Theme
	// termThemeDark is the terminal's theme in dark windows, which the
	// settings choose with the light one, or default to on their own.
	termThemeDark *terminal.Theme
	look          appearance // the rest of the terminal's look
	// dark is the window's appearance, as the last frame had it: the
	// theme's colors around the terminals, and the pages that set them.
	dark bool

	// sideHidden hides the whole left side, the monitor over the session
	// list, and the terminal takes the width (sidebarhide.go).
	sideHidden bool
	// bottomHidden collapses the bottom panel to its tabs (panelhide.go).
	bottomHidden bool
	// bottomSide is where the bottom panel is: "" under the terminal,
	// config.PanelRight in the right column (rightcolumn.go), rightWidth
	// wide. rightMonitorPct is the monitor's share of the column when
	// both are there.
	bottomSide      string
	rightWidth      float32
	rightMonitorPct float32
	// monitorSide is where the server monitor is: "" over the session
	// list, config.PanelRight on top of the right column.
	monitorSide string

	// The pane sizes changed since they were saved, last at layoutAt.
	layoutDirty bool
	layoutAt    time.Time
	// layoutAfter cancels the pending frame that saves the sizes once the
	// dividers rest, so that an old timer does not save mid-drag.
	layoutAfter func()
	// pointerAt is when the pointer last moved over the window, so that
	// the layout is not saved while it is still being moved.
	pointerAt time.Time

	saveHosts    func(*config.Store) error
	saveSettings func(config.Settings) error

	transfers transferQueue

	// The connection manager's window.
	manager managerState

	// The left panel's page, and the tree of the Connections page
	// (conntree.go).
	left     leftPanel
	connTree managerState

	// redisSection is the INFO section a Redis tab's System page shows,
	// as the panel last chose, and redisSectionsDlg the dialog of the
	// sections' fields (redispanel.go, redisdialog.go).
	redisSection     string
	redisSectionsDlg *redisSectionsDialog
	redisKeysDlg     *redisKeysDialog

	// The dialogs of the object panel (objectpanel.go).
	objectPrompt    *objectPrompt
	objectDeleteAsk *objectDeleteAsk

	// The database object editor's prompts (database_object.go).
	dbPrompt   *dbPrompt
	dbQuestion *dbQuestion

	// The notes page's tree, open note and prompts (notes.go).
	notes notesState

	// The assets window's counts (assets.go): this run's, the days kept in
	// asset_stats.json, and the range the window shows; the transcripts
	// counted for it, which it reads in again now and then.
	assetRun   assetTotals
	assetDays  []config.AssetDay
	assetRange string
	assetRecs  recCountCache

	// The plugin center (plugins.go): which plugins are on or pinned, and
	// the category its window shows; the host keys and danger rules windows'
	// state (hostkeys.go, danger.go).
	plugins   pluginStore
	pluginCat string
	hostKeys  hostKeysState
	danger    dangerState
	perf      perfState
	storage   storageState
	// This computer's traffic, and whether it is being sampled
	// (localtraffic.go).
	localNet      localTraffic
	localWatching bool
	// The day's traffic bases of the servers' interfaces (netday.go).
	netDay netDay
	// This run's session transcripts, and their window (record.go); the
	// connection diagnostics window (diag.go).
	records recordState
	diag    *diagDialog
	// The terminal's text highlighting rules, the one the editor is on and
	// whether it is open, and whether it is a new one (options_highlight.go).
	highlight []config.HighlightRule
	hlDraft   config.HighlightRule
	hlOpen    bool
	hlNew     bool
	runCmd    runCmdState
	guard     dangerGuardState

	// The connection editor's fields, while its window is open.
	editor *connEditor

	// The import window's state (import.go); its sources,
	// allImportSources() unless tests replace them, and the kind of the
	// one chosen last, "" for the first.
	imp           *importState
	importSources []importSource
	importKind    importer.Kind

	// The password prompt: the password a connection takes (a saved
	// host's, a jump host's or a proxy's), or a key's passphrase, and
	// what to do once it is entered (see proxy.go and secrets.go).
	pwOpen     bool
	pwNeed     *secretNeed
	pwThen     func()
	pwCancel   func() // on Cancel, for "Connect all" (connectall.go)
	pwText     string
	pwRemember bool  // "Remember password"
	pwErr      error // why the last one did not work, or nil

	// The secondary windows that are open.
	windows map[WindowKind]bool
	// focusBack makes the connection editor bring the window it was opened
	// from back to the front once it closes, as Windows otherwise leaves
	// the app behind another program with the dialog gone.
	focusBack bool

	// The editor of remote files (fileeditor.go).
	fe fileEditor

	// The options window's page.
	optionsNav widgets.NavState
	// The Check of the SSH agent's address on the General page (agent.go).
	agentOptionCheck agentCheck
	// Quitting: asking whether to, or told to go ahead.
	askingQuit, quitApproved bool

	// The question the close button asks the first time: quit, or keep
	// running in the tray, and whether to remember the answer
	// (closedialog.go).
	closeAsk, closeAskRemember bool

	// The question before replacing files.
	replace *replaceQuestion
	// The file panel's dialog: a rename, a new folder or file, a delete.
	fileDlg *fileDialog

	// The System info dialog, and what reads it (readSysInfo when nil).
	sysInfo     sysInfoState
	readSysInfo sysInfoReader

	// keepAliveUnit is how long a second of the keepalive setting is: a
	// second when 0, shorter in tests (session.go).
	keepAliveUnit time.Duration

	// The shortcuts page (shortcutspage.go), and full screen, which shows
	// the terminal alone (fullscreen.go).
	shortcutsUI shortcutsPage
	fullScreen  fullScreenState

	// The file panel's icon theme (fileicons.go), and the home folder,
	// where editors keep the extensions it lists: homeDir, which tests
	// replace.
	iconThemes iconThemeState
	home       func() string

	// Sync (sync.go), and how it makes its remote: syncRemote, which
	// tests replace.
	sync      syncState
	newRemote func(config.SyncSettings, string) (cloudsync.Remote, error)

	// The command bar's history of each host (commandbar_data.go).
	history cmdHistories

	// The polls of the bottom panel's tabs (polling.go), and the
	// Processes and Network tabs' shared state (processes.go,
	// network.go), with where IP addresses are (geo.go).
	polls     pollSet
	processes processesUI
	network   networkUI
	geo       geoState

	// The Commands tab's quick commands (quickcmds.go).
	quickUI quickState

	// The AI tabs' key and the Options › AI page (ai.go, aichat.go); the
	// conversations themselves are each session's.
	ai aiState

	// Where the command bar and the Commands tab send (sendtarget.go):
	// never saved, the current session at every start.
	sendTo sendTarget
}

// New makes the app's state, with the hosts and settings saved on disk.
func New(plat Platform) *App {
	resetUIBridge()
	a := &App{
		plat:            plat,
		passwords:       map[string]string{},
		windows:         map[WindowKind]bool{},
		active:          -1,
		manager:         managerState{row: -1, win: WindowManager},
		connTree:        managerState{row: -1, win: WindowMain},
		left:            leftPanel{page: leftConnections}, // to pick a host first
		start:           startState{row: -1},
		sideWidth:       defaultSideWidth,
		monitorPct:      defaultMonitorPct,
		terminalPct:     defaultTerminalPct,
		rightWidth:      defaultRightWidth,
		rightMonitorPct: defaultRightMonitorPct,
		treeWidth:       defaultTreeWidth,
		processes:       processesUI{listPct: defaultProcListPct, fieldsPct: defaultProcFieldsPct},
		network:         networkUI{listPct: defaultNetListPct},
		saveHosts:       config.SaveHosts,
		saveSettings:    config.SaveSettings,

		importSources: allImportSources(),
		home:          homeDir,
	}
	a.newRemote = func(s config.SyncSettings, credential string) (cloudsync.Remote, error) {
		if s.Provider == config.SyncStorage {
			return a.storageRemote(s, credential)
		}
		return syncRemote(s, credential)
	}
	a.hosts, _ = config.LoadHosts()
	a.settings = config.LoadSettings()
	a.assetDays = config.LoadAssetStats()
	a.assetRange = assetRange7d // the window's first range, a week
	a.highlight = config.LoadHighlightRules()
	a.netDay = loadNetDay()
	a.records.init()
	a.plugins.load(a.settings.Plugins)
	a.danger.load()
	a.loadAppearance()
	a.restoreLayout()
	a.restoreLeftPanel()
	a.transfers.init()
	return a
}

// postUI runs fn on the UI thread and redraws nothing by itself: fn
// touches what it changed.
func (a *App) postUI(fn func()) {
	a.plat.Post(fn)
}

func (a *App) post(fn func()) {
	a.plat.Post(func() {
		fn()
		touch()
	})
}

// postData runs fn on the UI thread and redraws only the parts of the
// window that show live data (DataView), not the whole view: making the
// whole view again would remake the terminal's view and flash it every
// time the data refreshes. fn returns whether anything shown changed.
func (a *App) postData(fn func() bool) {
	a.plat.Post(func() {
		if fn() {
			uikit.TouchData()
		}
	})
}

// dataChanged redraws the live data parts, as postData does, for a timer
// or a meter that changed the data on the UI thread.
func (a *App) dataChanged() { uikit.TouchData() }

func (a *App) current() *Session {
	if a.active >= 0 && a.active < len(a.sessions) {
		return a.sessions[a.active]
	}
	return nil
}

// View builds the window.
func (a *App) View() { dynamicView(a.viewBody, a.stopUnseenPolls) }

// viewBody is the body of View, made again whenever touch runs.
func (a *App) viewBody() {
	c := ui.Current()
	defer a.stopUnseenPolls()
	useTheme()
	a.dark = c.Theme().Dark
	a.backdrop(WindowMain)
	a.showNotices()
	a.shortcuts()
	a.saveLayoutAtRest()
	a.saveCmdTextAtRest()
	a.syncTick()
	root := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill))
	root.OnPointerMove(func(float32, float32) { a.pointerAt = c.Now() })
	root.Children(func() {
		a.titleBar()
		ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() { a.workspace() })
	})
	uikit.ObservePointer(root)
	a.dialogs()
	a.redisKeysDialogs()
	a.commandPaletteView()
}

// workspace is the window's panes: the left column beside the main area,
// the terminal alone in full screen or with the left column hidden.
func (a *App) workspace() {
	if a.fullScreen.on {
		if s := a.current(); s != nil && s.isDesktop() && s.status == statusConnected && s.desktop().bmp != nil {
			a.desktopFull(s)
			return
		}
		if s := a.current(); s.isDatabase() {
			a.databaseArea(s)
		} else if s.isPanelTab() {
			a.panelArea(s)
		} else {
			a.terminalArea()
		}
		return
	}
	if a.sideHidden {
		a.mainArea()
		return
	}
	// TODO(mygo 1.0): ui.Split takes a signal in 1.0, not a pointer: keep a.sideWidth in a *ui.Signal and pass it
	// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
	split := splitPanes(&a.sideWidth, false, false, func() { a.sidebar() }, func() { a.mainArea() }).Reset(defaultSideWidth)
	split.Style(style.Width(style.Fill), style.Height(style.Fill))
	a.splitMoved(split, &a.sideWidth, sidebarLimits)
}

func (a *App) cycle(d int) {
	if n := len(a.sessions); n > 0 {
		a.active = ((a.active+d)%n + n) % n
	}
}

// sidebar is the left column: its row of tabs over the page they choose,
// the server monitor, the session list, or the connections (conntree.go).
// The row and the page are panes of their own, with the gap of the panes
// between them, as the row of session tabs and the terminal are; the page
// keeps the row of its buttons at its top.
func (a *App) sidebar() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(colors.sidebar)).Children(func() {
		ui.Column().Style(style.Padding(cardGap, cardGap, 0, cardGap)).Children(func() { a.leftTabBar() })
		ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			card(style.Color{}, func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					a.leftToolBar()
					// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					switch a.leftPage() {
					case leftSystem:
						ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() { a.monitorPanel() })
					case leftConnections:
						a.connectionPage()
					case leftNotes:
						a.notesPage()
					default:
						a.sessionsPage()
					}
				})
			})
		})
	})
}

// mainArea is the row of session tabs over the terminal and the panel
// (sessiontabs.go), which mainContent builds.
func (a *App) mainArea() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// The row of tabs keeps the gap of the panes at its top and sides,
		// so that it starts level with them and its corners show as theirs
		// do.
		ui.Column().Style(style.Padding(cardGap, cardGap, 0, cardGap)).Children(func() { a.sessionTabs() })
		ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() { a.mainContent() })
	})
}

// mainContent is the terminal over the bottom panel, or over its tabs alone
// while it is collapsed (panelhide.go); the terminal beside the panel in
// the right column, or beside the strip that shows it while it is hidden
// (rightcolumn.go); or a panel row's panel (paneltab.go). With the
// monitor on the right, the right column holds it too, on top, over the
// panel when that is there.
func (a *App) mainContent() {
	// The notes page shows the chosen note in the main area, in place of
	// the sessions.
	if a.leftPage() == leftNotes {
		a.notesArea()
		return
	} // A Redis tab shows its command line alone, a serial or Telnet tab
	// its terminal, and an RDP or VNC tab its desktop: the panel's tabs,
	// the monitor and the rest are the shell's, which these protocols
	// have not.
	if s := a.current(); s.isRedis() || s.isRaw() || s.isDesktop() {
		a.terminalArea()
		return
	}
	// A database shows its SQL console and result grid: no terminal and no
	// panel of the shell's tabs, but the monitor still shows beside it
	// when it is on the right.
	if s := a.current(); s.isDatabase() {
		if a.monitorOnRight() {
			a.withRightColumn(func() { a.databaseArea(s) }, func() { a.rightMonitor() }, nil)
		} else {
			a.databaseArea(s)
		}
		return
	}
	// An object storage shows its files: it has no terminal to put them
	// beside, and no panel of the shell's tabs. An SFTP-only session shows
	// its files the same way.
	if s := a.current(); s.isObject() {
		a.objectArea()
		return
	}
	if s := a.current(); s.isSFTP() {
		a.sftpArea()
		return
	}
	var monitor func()
	if a.monitorOnRight() {
		monitor = func() { a.rightMonitor() }
	}
	terminal := func() { a.terminalArea() }
	if s := a.current(); s.isPanelTab() {
		a.withRightColumn(func() { a.panelArea(s) }, monitor, nil)
		return
	}
	if a.panelOnRight() {
		switch {
		case !a.bottomHidden:
			a.withRightColumn(terminal, monitor, func() { a.bottomPanel(&a.bottomTab) })
		case monitor != nil:
			a.withRightColumn(terminal, func() { a.monitorOverTabs() }, nil)
		default:
			a.hiddenRightMainArea()
		}
		return
	}
	a.withRightColumn(func() { a.terminalOverPanel() }, monitor, nil)
}

// terminalOverPanel is the terminal over the bottom panel, or over its
// tabs alone while it is collapsed.
func (a *App) terminalOverPanel() {
	if a.bottomHidden {
		a.collapsedMainArea()
		return
	}
	// TODO(mygo 1.0): ui.SplitVerticalPercent takes a signal in 1.0, not a pointer: keep a.terminalPct in a *ui.Signal and pass it
	// TODO(mygo 1.0): SplitReset is a split's .Reset in 1.0, called before Style
	split := splitPanes(&a.terminalPct, true, true, func() { a.terminalArea() }, func() { a.bottomPanel(&a.bottomTab) }).Reset(defaultTerminalPct)
	split.Style(style.Width(style.Fill), style.Height(style.Fill))
	a.splitMoved(split, &a.terminalPct, terminalLimits)
}

// The bottom panel's tabs, in order: their index in a.bottomTab, a panel
// row's panelTab and bottomTabs.
const (
	tabFiles = iota
	tabTransfers
	tabTunnels
	tabProcesses
	tabNetwork
	tabCommands
	tabAI
)

// bottomTab is a tab of the bottom panel: its label, and its page.
type bottomTab struct {
	label string
	page  func()
}

// bottomTabs are the bottom panel's tabs, by their constants.
func (a *App) bottomTabs() []bottomTab {
	transfersLabel := locales.TabTransfers()
	if n := a.transfers.active(); n > 0 {
		transfersLabel = locales.TabTransfersActive(n)
	}
	// A device has no shell of its own to follow and no server to monitor:
	// its panel is its apps, and the assistant.
	if s := a.connSession(); s != nil && s.isADB() {
		return []bottomTab{
			{locales.TabFiles(), a.adbFilesTab},
			{locales.TabApps(), a.adbAppsTab},
			{locales.TabProcesses(), a.adbProcessesTab},
			{locales.TabNetwork(), a.adbNetworkTab},
			{locales.Ai(), a.aiPanel},
		}
	}
	tunnelsLabel := locales.TabTunnels()
	if s := a.connSession(); s != nil && s.listening() > 0 {
		tunnelsLabel = locales.TabTunnelsActive(s.listening())
	}
	return []bottomTab{
		tabFiles:     {locales.TabFiles(), a.filePanel},
		tabTransfers: {transfersLabel, a.transferPanel},
		tabTunnels:   {tunnelsLabel, a.tunnelPanel},
		tabProcesses: {locales.TabProcesses(), a.processPanel},
		tabNetwork:   {locales.TabNetwork(), a.networkPanel},
		tabCommands:  {locales.TabCommands(), a.quickPanel},
		tabAI:        {locales.Ai(), a.aiPanel},
	}
}

// bottomPanel is the files of the active session, the transfers, and
// the session's other tabs, on the tab *tab: a.bottomTab under the
// terminal, a panel row's own in it.
func (a *App) bottomPanel(tab *int) {
	tabs := a.bottomTabs()
	// The column at the right is narrow already: its panel fills it.
	gap := float32(cardGap)
	if a.panelOnRight() {
		gap = 0
	}
	if len(tabs) > 0 && (*tab < 0 || *tab >= len(tabs)) {
		*tab = 0 // a tab of a protocol with more of them
	}
	cardInset(gap, style.Color{}, func() {
		a.panelTabRow(tabs, tab, false)
		if *tab >= 0 && *tab < len(tabs) {
			tabs[*tab].page()
		}
	})
}

// setLanguage shows tag, "" for the system's language, and keeps the
// choice.
func (a *App) setLanguage(tag string) {
	a.settings.Language = tag
	a.plat.SetLocale(tag)
	a.saveSettings(a.settings)
	a.redraw()
}

// openSession opens a session to h: in the selected row when it is a new
// tab, else in a tab of its own.
func (a *App) openSession(h *config.Host) { a.openSessionIn(a.selectedNewTab(), h) }

// openSessionIn opens a session to h in tab, a new tab, or in a tab of
// its own for nil. It reads the passwords connecting takes from the
// system's credential store first, those the app does not know yet, and
// asks for those the store does not have either: h's own, then its
// proxy's and jump hosts', one at a time.
func (a *App) openSessionIn(tab *Session, h *config.Host) {
	// A Redis host's own password may be none, and the server says when it
	// wants one; its proxy's and jump hosts' are asked for as SSH's are
	// (redis_session.go). A directory of this machine has no secret at
	// all, and an object storage's key is its own, asked for once.
	local := (h.IsObject() && h.ObjectProvider().Local) || h.IsSerial() || h.IsTelnet() || h.IsADB() || h.IsWSL()
	if !local {
		if a.readChainSecrets(h, func() { a.openSessionIn(tab, h) }) {
			return
		}
		need := a.missingSecret(h)
		if h.IsRedis() {
			need = a.chainSecret(h)
		}
		if h.IsVNC() {
			// A VNC server may ask for no password: an empty one is a
			// connection, not a prompt.
			need = nil
		}
		if need != nil {
			a.askSecret(need, func() { a.openSessionIn(tab, h) })
			return
		}
	}
	pw := a.passwords[h.ID]
	if tab != nil && tab.isNewTab() && !tab.isPanelTab() && slices.Contains(a.sessions, tab) {
		a.fillTab(tab, h, pw)
		return
	}
	s := newSession(h)
	a.sessions = append(a.sessions, s)
	if !a.settings.NoAutoSelectTab || a.current() == nil {
		a.active = len(a.sessions) - 1
	}
	a.connect(s, pw)
}

func (a *App) reconnect(s *Session) {
	if s.isNewTab() || !slices.Contains(a.sessions, s) {
		return
	}
	// The screens of the terminals this connection leaves go to the ones
	// it opens: the session keeps its history, rather than starting as a
	// window of its own.
	for _, p := range s.panes.panes() {
		p.keepHistory()
	}
	if s.isWSL() {
		a.connectWSL(s)
		return
	}
	if s.isLocal() { // its program again, in the same tab
		a.connectLocal(s)
		return
	}
	// A jump host or a proxy with a password not known yet, as the host
	// was edited to go through it, or one forgotten as it did not work. A
	// serial port and a Telnet server have no proxy, no jump host and no
	// password of the app's.
	if !s.isDirect() {
		if a.readChainSecrets(s.Host, func() { a.reconnect(s) }) {
			return
		}
		need := a.missingSecret(s.Host)
		if s.isRedis() {
			need = a.chainSecret(s.Host)
		}
		if need != nil {
			a.askSecret(need, func() { a.reconnect(s) })
			return
		}
	}
	if s.isRedis() { // its server again, with the password known
		s.disconnect()
		a.connect(s, a.passwords[s.Host.ID])
		return
	}
	s.disconnect()
	a.connect(s, a.passwords[s.Host.ID])
}

// closeSession closes the row of s: its session, with its panel row, or
// a panel row alone, which ends nothing.
func (a *App) closeSession(s *Session) {
	i := slices.Index(a.sessions, s)
	if i < 0 {
		return
	}
	if !s.isPanelTab() {
		if p := a.panelRowOf(s); p != nil {
			a.closeSession(p)
			i = slices.Index(a.sessions, s)
		}
		a.transfers.cancelSession(s)
		a.stopRecording(s, locales.RecordSessionEnded())
		if s.isDatabase() {
			a.saveDBQueries(s)
		}
		s.end()
	}
	a.sessions = slices.Delete(a.sessions, i, i+1)
	if a.active >= len(a.sessions) || a.active > i {
		a.active--
	}
	if a.active < 0 && len(a.sessions) > 0 {
		a.active = 0
	}
}

// CloseAll ends every connection, as the main window closes, closes the
// secondary windows, and saves the pane sizes the user changed and the
// command editor's text.
func (a *App) CloseAll() {
	a.fe.discard = true // the editor's changes go with the app
	a.closeWindows()
	if a.layoutDirty {
		a.saveLayout()
	}
	a.saveCmdText()
	for _, s := range a.sessions {
		if s.isPanelTab() {
			continue // its session's
		}
		if s.isDatabase() {
			a.saveDBQueries(s)
		}
		a.transfers.cancelSession(s)
		s.end()
	}
}

// moveSessions moves the rows dragged before the row to, as the list
// asks. A session takes its panel row along, right below it; a panel row
// does not move alone, and a drop between a session and its panel row
// goes below the panel row.
func (a *App) moveSessions(rows []int, to int) {
	cur := a.current()
	moved := make([]*Session, 0, len(rows))
	for _, r := range rows {
		s := a.sessions[r]
		if s.isPanelTab() || slices.Contains(moved, s) {
			continue
		}
		moved = append(moved, s)
		if p := a.panelRowOf(s); p != nil {
			moved = append(moved, p)
		}
	}
	if len(moved) == 0 {
		return
	}
	if to < len(a.sessions) && a.sessions[to].isPanelTab() {
		to++
	}
	var rest []*Session
	insert := 0
	for i, s := range a.sessions {
		if slices.Contains(moved, s) {
			continue
		}
		if i < to {
			insert++
		}
		rest = append(rest, s)
	}
	a.sessions = slices.Insert(rest, insert, moved...)
	a.active = slices.Index(a.sessions, cur)
}
