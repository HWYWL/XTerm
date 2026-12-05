package app

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/internal/serial"
	"finallyshell/internal/sshx"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/ui"
)

// WindowEditor is the connection editor, FinalShell's "New connection"
// window: one at a time, for a new host or an existing one.
const WindowEditor WindowKind = "editor"

// editorSpec is how the connection editor opens, for a new host or, with
// editing, one saved. Opened from the main window, it belongs to it and
// does not block it: a modal window would be a sheet covering the main
// window on macOS, and would block every window of the app on Linux (see
// docs/zh-CN/development.md). Opened from the connection manager, openEditor makes it modal
// to the manager, as FinalShell's is.
func editorSpec(editing bool) WindowSpec {
	title := locales.NewConnection
	if editing {
		title = locales.EditConnection
	}
	return WindowSpec{
		Kind:  WindowEditor,
		Title: title,
		Width: 680, Height: 600,
		MinWidth: 600, MinHeight: 440,
	}
}

// The editor's pages.
const (
	editorSSH      = "ssh"
	editorSFTP     = "sftp"
	editorRedis    = "redis"
	editorObject   = "object"
	editorSerial   = "serial"
	editorDatabase = "database"
	editorTelnet   = "telnet"
	editorADB      = "adb"
	editorWSL      = "wsl"
	editorRDP      = "rdp"
	editorVNC      = "vnc"
	editorTerminal = "terminal"
	editorProxy    = "proxy"
	editorTunnels  = "tunnels"
	editorJump     = "jump"
)

// editorProtocols are the protocols the editor offers at its top.
var editorProtocols = []struct {
	id   string
	name func() string
}{
	{editorSSH, func() string { return "SSH" }},
	{editorSFTP, func() string { return "SFTP" }},
	{editorRedis, locales.ProtocolRedis},
	{editorObject, locales.ProtocolObject},
	{editorRDP, locales.ProtocolRDP},
	{editorVNC, locales.ProtocolVNC},
	{editorSerial, locales.ProtocolSerial},
	{editorDatabase, locales.ProtocolDatabase},
	{editorTelnet, func() string { return "Telnet" }},
	{editorADB, func() string { return "ADB" }},
	{editorWSL, func() string { return "WSL" }},
}

// editorField names a field of the editor that can be wrong.
type editorField int

const (
	fieldAddr editorField = iota
	fieldPort
	fieldUser
	fieldKeyPath
	fieldTermType
	fieldSeeds
	fieldDB
	fieldSerialPort
	fieldDesktopSize
	fieldWSLUser
	fieldWSLDir
)

// page is the editor's page that shows f.
func (f editorField) page() string {
	switch {
	case f == fieldTermType:
		return editorTerminal
	case f == fieldJumpHost:
		return editorJump
	case slices.Contains(proxyFieldOrder, f):
		return editorProxy
	case f == fieldSeeds || f == fieldDB:
		return editorRedis
	case f == fieldEndpoint || f == fieldBucket || f == fieldAccessKey || f == fieldLocalPath:
		return editorObject
	case f == fieldSerialPort:
		return editorSerial
	case f == fieldDesktopSize:
		return editorRDP
	}
	return editorSSH
}

// connEditor is what the connection editor shows: the fields of a host,
// as typed, until OK saves them into the host.
type connEditor struct {
	id  string           // the host edited; "" for a new one
	nav widgets.NavState // the page shown

	// protocol is the protocol of the host, editorSSH or editorRedis,
	// chosen by the row at the top of the window.
	protocol string

	name, addr, port, notes string
	dbName, dbParams        string
	dbKind                  string // a database protocol: mysql, tidb, oceanbase, postgres, sqlserver or oracle
	auth                    config.AuthKind
	user                    string
	password                string
	keyPath, passphrase     string
	remember                bool // in the system's credential store
	monitor                 bool
	forwardAgent            bool // ssh -A: the server's programs use the agent here

	termType  string
	backspace config.BackspaceKey
	delete    config.DeleteKey
	encoding  config.Encoding
	proxy     proxyFields  // the Proxy page (editor_proxy.go)
	tunnels   tunnelEditor // see editor_tunnels.go
	folder    string       // a new host's, from the manager
	// tree is the tree of hosts that opened the editor, which shows the
	// host once saved: the manager's when nil.
	tree *managerState

	// The Redis page's fields: whether the host is a cluster, its seeds
	// one a line, and its database as typed (editor_redis.go).
	cluster bool
	seeds   string
	db      string

	// The object storage page's fields (editor_object.go): the storage's
	// kind, where it is, the credential's key, the folder it opens on and,
	// for the local one, the directory. The secret key is password, above.
	objectProvider string
	endpoint       string
	region         string
	bucket         string
	accessKey      string
	objectRoot     string
	localPath      string
	pathStyle      bool
	tlsInsecure    bool // a WebDAV server's self-signed certificate is accepted
	regionCustom   bool // the region is typed, not one of the cloud's

	// The serial page's fields (editor_serial.go): the port, and the line
	// as the lists name it.
	serialPort     string
	serialBaud     string
	serialDataBits string
	serialParity   string
	serialStopBits string
	serialPorts    []string // the ports this computer has, as hints
	// serialRefreshing is the refresh button's scan in progress, which
	// the page shows with a spinner.
	serialRefreshing bool
	// serialPortCustom says the port is typed, not one of the ones the
	// list shows.
	serialPortCustom bool

	// The ADB page's fields (editor_adb.go): whether the device is on a
	// cable or the network, the serial of one on a cable, and the pairing
	// port and code a device on the network asks for the first time
	// (adb_pair.go).
	adbMode     string
	adbDevice   string
	adbPairPort string
	adbPairCode string
	adbPairing  bool
	adbPairMsg  string
	adbPairErr  bool

	// The RDP page's fields (editor_desktop.go): the domain, the size of
	// the desktop as typed, and how many screens it is made of.
	domain    string
	rdpWidth  string
	rdpHeight string
	screens   string

	// The WSL page's fields: the distribution, its account and folder,
	// and a command to run before its shell. distros is what wsl.exe
	// listed when the page opened.
	wslDistro, wslUser, wslDir, wslCommand string
	wslDistros                             []string
	wslLoading                             bool

	// show tells which password fields show what they hold; focusPassword
	// is the one to take the keyboard again in the next frame, after its
	// eye toggled it.
	show          map[string]bool
	focusPassword string

	// readingSecret is set while the host's saved password, or
	// passphrase, is read from the credential store into the fields.
	readingSecret bool
	// readingProxySecret is the same of its proxy's password.
	readingProxySecret bool

	// agentCheck is what the SSH agent's Check found (agent.go).
	agentCheck agentCheck

	// checked is set once OK was pressed: from then on the errors show,
	// and follow the fields as they change.
	checked bool
	// saveErr says why saving failed, in the language shown.
	saveErr func() string
}

// newConnection opens the connection editor for a new host, or brings
// the open editor to the front. OK adds the host to the saved ones.
func (a *App) newConnection() {
	a.openEditor(nil, WindowMain)
}

// newConnectionThrough opens the editor on a new host that goes through h,
// h being the host of the session on screen: a jump host's menu leaves the
// app's channels — the monitor's exec channel, SFTP, the assistant's
// commands — at h, and a host of its own through it reaches the host the
// shell went to.
func (a *App) newConnectionThrough(h *config.Host) {
	if h == nil || h.IsRedis() || h.Deleted() {
		return
	}
	if a.windowOpen(WindowEditor) {
		a.plat.FocusWindow(WindowEditor)
		return
	}
	a.openEditor(nil, WindowMain)
	a.editor.proxy.kind, a.editor.proxy.jump = config.ProxyJump, h.ID
	a.editor.proxy.hosts = a.hosts
}

// editConnection opens the connection editor on h, a saved host, or
// brings the open editor to the front, whichever host it edits: there is
// one editor at a time, and what it holds is not thrown away. OK saves
// the changes into h, which sessions open to it use the next time they
// connect.
func (a *App) editConnection(h *config.Host) {
	a.openEditor(h, WindowMain)
}

// openEditor opens the editor on h, nil for a new host, from the window of
// kind from: modal to the connection manager when from is it.
func (a *App) openEditor(h *config.Host, from WindowKind) {
	if a.windowOpen(WindowEditor) {
		a.plat.FocusWindow(WindowEditor)
		return
	}
	ed := &connEditor{protocol: editorSSH, port: "22", user: "root", auth: config.AuthPassword, remember: true, monitor: true, db: "0"}
	if h != nil {
		ed.id = h.ID
		ed.name, ed.addr, ed.notes = h.Name, h.Addr, h.Notes
		ed.remember = h.RemembersPassword()
		ed.protocol = h.ProtocolOrDefault()
		if h.IsRedis() {
			ed.port = "6379"
			if h.Port != 0 {
				ed.port = strconv.Itoa(h.Port)
			}
			if h.Redis != nil {
				ed.cluster = h.Redis.Cluster
				ed.seeds = strings.Join(h.Redis.Seeds, "\n")
				ed.db = strconv.Itoa(h.Redis.DB)
			}
			ed.password = a.passwords[h.ID]
			ed.auth = config.AuthPassword
		} else if h.IsSerial() {
			s := h.SerialPort()
			ed.serialPort, ed.serialBaud = s.Port, strconv.Itoa(s.Baud)
			ed.serialDataBits, ed.serialParity = strconv.Itoa(s.DataBits), s.Parity
			ed.serialStopBits = s.StopBits
			ed.serialPorts = serial.Ports()
			ed.serialPortCustom = s.Port == "" || !hasSerialPort(ed.serialPorts, s.Port)
		} else if h.IsDatabase() {
			ed.protocol, ed.nav.Page = editorDatabase, editorDatabase
			ed.dbKind = h.Protocol
			if ed.dbKind == "" {
				ed.dbKind = config.ProtocolMySQL
			}
			ed.port = strconv.Itoa(h.DatabasePort())
			ed.dbName = h.DatabaseName()
			ed.dbParams = h.DatabaseParams()
			ed.user, ed.auth = h.User, config.AuthPassword
			ed.password = a.passwords[h.ID]
		} else if h.IsTelnet() {
			ed.port = strconv.Itoa(h.PortOr23())
			ed.auth = config.AuthPassword
		} else if h.IsADB() {
			cfg := h.ADBConfig()
			ed.adbMode, ed.adbDevice = cfg.Mode, cfg.Device
			ed.port = strconv.Itoa(h.PortOr5555())
			ed.auth = config.AuthPassword
		} else if h.IsRDP() {
			cfg := h.RDPConfig()
			ed.port = strconv.Itoa(h.PortOr3389())
			ed.user, ed.auth = h.User, config.AuthPassword
			if strings.TrimSpace(ed.user) == "" {
				ed.user = "Administrator"
			}
			ed.domain = cfg.Domain
			ed.rdpWidth, ed.rdpHeight = strconv.Itoa(cfg.Width), strconv.Itoa(cfg.Height)
			ed.password = a.passwords[h.ID]
		} else if h.IsWSL() {
			cfg := h.WSLConfig()
			ed.auth = config.AuthPassword
			ed.wslDistro, ed.wslUser = cfg.Distro, cfg.User
			ed.wslDir, ed.wslCommand = cfg.Directory, cfg.Command
			a.loadWSLDistros(ed)
		} else if h.IsVNC() {
			ed.port = strconv.Itoa(h.PortOr5900())
			ed.auth = config.AuthPassword
			ed.screens = strconv.Itoa(h.VNCConfig().Screens)
			ed.password = a.passwords[h.ID]
		} else if h.IsObject() {
			p := h.ObjectProvider()
			ed.objectProvider = p.ID
			if h.Object != nil {
				ed.endpoint, ed.region, ed.bucket = h.Object.Endpoint, h.Object.Region, h.Object.Bucket
				ed.accessKey, ed.objectRoot, ed.localPath = h.Object.AccessKey, h.Object.Root, h.Object.LocalPath
				ed.pathStyle = h.Object.PathStyle
				ed.tlsInsecure = h.Object.TLSInsecure
			}
			ed.regionCustom = !slices.Contains(p.Regions, ed.region)
			ed.password = a.passwords[h.ID]
			ed.auth = config.AuthPassword
		} else {
			ed.port = strconv.Itoa(h.PortOr22())
			ed.auth, ed.user, ed.keyPath = h.Auth, h.User, h.KeyPath
			switch ed.auth {
			case config.AuthAgent:
			case config.AuthKey:
				ed.passphrase = a.passwords[h.ID]
			default:
				ed.auth = config.AuthPassword
				ed.password = a.passwords[h.ID]
			}
			ed.monitor = h.MonitorEnabled()
			ed.forwardAgent = h.ForwardAgent
		}
		ed.termType, ed.backspace, ed.delete, ed.encoding = h.TermType, h.Backspace, h.Delete, h.Encoding
	}
	ed.proxy = a.proxyFieldsOf(h)
	ed.tunnels = newTunnelEditor(h)
	a.editor = ed
	a.readEditorSecret(ed, h)
	spec := editorSpec(h != nil)
	if from == WindowManager && a.windowOpen(WindowManager) {
		// A sheet of the manager on macOS, showing its title inside;
		// on Linux GTK blocks the main window too while it is open, as
		// FinalShell's own dialogs do. Saving shows in the manager.
		spec.Parent, spec.Modal = WindowManager, true
	}
	parent := spec.Parent
	spec.CloseRequested = func() bool {
		a.focusBack = true
		return true
	}
	spec.Closed = func() {
		if !a.focusBack {
			return
		}
		a.focusBack = false
		if parent != "" && a.windowOpen(parent) {
			a.plat.FocusWindow(parent)
			return
		}
		a.plat.FocusWindow(WindowMain)
	}
	a.openWindow(spec, a.editorView)
}

// validTermType tells whether s can be a terminal type, a terminfo
// name: letters, digits and a few signs.
func validTermType(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-.+_", r))
	})
}

// isDefaultPort tells whether the port typed is one of the protocols'
// own, which the editor replaces with the chosen protocol's.
func isDefaultPort(port string, defaults ...string) bool {
	port = strings.TrimSpace(port)
	return slices.Contains(defaults, port)
}

// problems are what is wrong with the fields, said in the language shown.
func (ed *connEditor) problems() map[editorField]string {
	errs := map[editorField]string{}
	if ed.protocol == editorSerial {
		ed.serialProblems(errs)
		return errs
	}
	if ed.protocol == editorDatabase {
		ed.databaseProblems(errs)
		return errs
	}
	if ed.protocol == editorTelnet {
		ed.telnetProblems(errs)
		return errs
	}
	if ed.protocol == editorADB {
		ed.adbProblems(errs)
		return errs
	}
	if ed.protocol == editorRDP || ed.protocol == editorVNC {
		ed.desktopProblems(errs)
		return errs
	}
	if ed.protocol == editorWSL {
		ed.wslProblems(errs)
		return errs
	}
	if ed.protocol == editorObject {
		ed.objectProblems(errs)
		return errs
	}
	if ed.protocol == editorRedis {
		ed.redisProblems(errs)
		if !validTermType(strings.TrimSpace(ed.termType)) {
			errs[fieldTermType] = locales.ErrTermTypeInvalid()
		}
		ed.proxyProblems(errs)
		return errs
	}
	if strings.TrimSpace(ed.addr) == "" {
		errs[fieldAddr] = locales.ErrHostRequired()
	}
	if port, err := strconv.Atoi(strings.TrimSpace(ed.port)); err != nil || port < 1 || port > 65535 {
		errs[fieldPort] = locales.ErrPortInvalid()
	}
	if strings.TrimSpace(ed.user) == "" {
		errs[fieldUser] = locales.ErrUserRequired()
	}
	if ed.auth == config.AuthKey && strings.TrimSpace(ed.keyPath) == "" {
		errs[fieldKeyPath] = locales.ErrKeyFileRequired()
	}
	if !validTermType(strings.TrimSpace(ed.termType)) {
		errs[fieldTermType] = locales.ErrTermTypeInvalid()
	}
	ed.proxyProblems(errs)
	return errs
}

// pageOf is the page a field's error is shown on: a protocol that has a
// page of its own keeps its errors there, whatever field they are about.
func (ed *connEditor) pageOf(f editorField) string {
	switch ed.protocol {
	case editorSerial:
		return editorSerial
	case editorDatabase:
		return editorDatabase
	case editorTelnet:
		return editorTelnet
	case editorADB:
		return editorADB
	case editorRDP:
		return editorRDP
	case editorVNC:
		return editorVNC
	case editorWSL:
		return editorWSL
	}
	return f.page()
}

// saveEditor checks the editor's fields and saves them, closing the
// editor; when something is wrong it shows the first page with an error,
// and keeps the editor open.
func (a *App) saveEditor() {
	ed := a.editor
	ed.checked = true
	if errs := ed.problems(); len(errs) > 0 {
		first, here := "", false
		for _, f := range append([]editorField{fieldAddr, fieldPort, fieldUser, fieldKeyPath, fieldTermType, fieldSeeds, fieldDB, fieldSerialPort, fieldDesktopSize, fieldWSLUser, fieldWSLDir}, proxyFieldOrder...) {
			if errs[f] != "" {
				first = cmp.Or(first, ed.pageOf(f))
				here = here || ed.pageOf(f) == ed.nav.Page
			}
		}
		if !here {
			ed.nav.Page = first
		}
		return
	}
	var h *config.Host
	if ed.id != "" {
		// Deleted in the manager while the editor was open: not saved back.
		if h = a.hosts.Host(ed.id); h == nil || h.Deleted() {
			ed.saveErr = locales.ErrHostDeleted
			return
		}
	} else {
		h = &config.Host{Folder: ed.folder, CreatedAt: time.Now()}
		a.hosts.Add(h)
		ed.id = h.ID
	}
	h.Database = nil
	switch ed.protocol {
	case editorRedis:
		a.saveRedis(h, ed)
	case editorObject:
		a.saveObject(h, ed)
	case editorSerial:
		a.saveSerial(h, ed)
	case editorDatabase:
		a.saveDatabase(h, ed)
	case editorTelnet:
		a.saveTelnet(h, ed)
	case editorADB:
		a.saveADB(h, ed)
	case editorRDP:
		a.saveRDP(h, ed)
	case editorVNC:
		a.saveVNC(h, ed)
	case editorWSL:
		a.saveWSL(h, ed)
	default:
		h.Protocol, h.Redis, h.Object, h.Serial, h.ADB, h.RDP, h.VNC, h.WSL = "", nil, nil, nil, nil, nil, nil, nil
		if ed.protocol == editorSFTP {
			h.Protocol = config.ProtocolSFTP
		}
		port, _ := strconv.Atoi(strings.TrimSpace(ed.port))
		h.Name, h.Addr, h.Port, h.Notes = strings.TrimSpace(ed.name), strings.TrimSpace(ed.addr), port, ed.notes
		h.User, h.Auth = strings.TrimSpace(ed.user), ed.auth
		secret := ed.password
		h.KeyPath = ""
		switch ed.auth {
		case config.AuthKey:
			h.KeyPath, secret = strings.TrimSpace(ed.keyPath), ed.passphrase
		case config.AuthAgent:
			secret = ""
		}
		a.keepLogin(h, secret, ed.remember, ed.readingSecret)
		if ed.protocol == editorSFTP {
			// No shell: no monitor, no agent to forward, no terminal, and
			// nothing to tunnel.
			h.NoMonitor, h.ForwardAgent = true, false
			h.TermType, h.Backspace, h.Delete, h.Encoding = "", "", "", ""
			a.saveProxy(h, &ed.proxy)
			h.Tunnels = nil
		} else {
			h.NoMonitor = !ed.monitor
			h.ForwardAgent = ed.forwardAgent
			h.TermType, h.Backspace, h.Delete, h.Encoding = strings.TrimSpace(ed.termType), ed.backspace, ed.delete, ed.encoding
			if h.TermType == config.DefaultTermType {
				h.TermType = ""
			}
			a.saveProxy(h, &ed.proxy)
			h.Tunnels = ed.tunnels.result()
		}
		a.keepProxySecret(h, ed.remember, ed.readingProxySecret)
	}
	tree := ed.tree
	if tree == nil {
		tree = &a.manager
	}
	tree.reveal(managerItem{host: h.ID})
	a.redraw() // the manager, the Connections page and the sessions show the host

	if err := a.saveHosts(a.hosts); err != nil {
		ed.saveErr = func() string { return locales.ErrSaveFailed(err.Error()) }
		return
	}
	ed.saveErr = nil
	a.focusBack = true
	a.closeWindow(WindowEditor)
}

// browseKey asks for the private key file, starting where the one typed
// is, else in ~/.ssh.
func (a *App) browseKey() {
	ed := a.editor
	dir := ""
	if p := strings.TrimSpace(ed.keyPath); p != "" {
		dir = filepath.Dir(sshx.ExpandHome(p))
	} else if home, err := os.UserHomeDir(); err == nil {
		if fi, err := os.Stat(filepath.Join(home, ".ssh")); err == nil && fi.IsDir() {
			dir = filepath.Join(home, ".ssh")
		}
	}
	title := locales.ChooseKeyFile()
	go func() {
		path, err := a.plat.OpenFile(WindowEditor, title, dir)
		if err != nil || path == "" {
			return
		}
		a.post(func() {
			if a.editor == ed {
				ed.keyPath = path
			}
		})
	}()
}

// termTypes are the terminal types the editor suggests.
var termTypes = []string{"xterm-256color", "xterm", "xterm-color", "vt100", "vt220", "linux", "screen-256color", "tmux-256color", "ansi"}

// protocolRow is the row of protocols at the top of the editor: SSH and
// Redis, either of which it configures, chosen; and the others, which are
// not supported yet, muted and saying so.
func (a *App) protocolRow(c *ui.Context, ed *connEditor) {
	ui.Row(c).Padding(10, 14).Justify(ui.Center).Children(func() {
		ui.Row(c).Padding(3).Radius(14).Gap(2).AlignItems(ui.Center).
			Background(theme.Surface).Border(1, theme.Border).Children(func() {
			for _, p := range editorProtocols {
				active := p.id == ed.protocol
				supported := p.id == editorSSH || p.id == editorSFTP || p.id == editorRedis || p.id == editorObject ||
					p.id == editorSerial || p.id == editorDatabase || p.id == editorTelnet || p.id == editorADB ||
					p.id == editorRDP || p.id == editorVNC || p.id == editorWSL
				if ed.id != "" && p.id != ed.protocol {
					supported = false
				}
				pill := ui.Row(c).Height(26).Padding(0, 10).Radius(11).
					AlignItems(ui.Center).Justify(ui.Center)
				if active {
					pill.Background(theme.Background).Border(1, theme.Border)
				}
				pill.Children(func() {
					text := ui.Text(c, protocolTabName(p)).FontSize(12).SingleLine()
					if active {
						text.TextColor(theme.Text).FontWeight(600)
					} else if supported {
						text.TextColor(theme.TextMuted)
					} else {
						text.TextColor(theme.TextMuted.Alpha(0.6))
					}
				})
				if !supported {
					pill.Tooltip(locales.ProtocolUnsupported())
				}
				if supported && pill.Cursor(ui.CursorPointer).Clicked() {
					a.chooseProtocol(ed, p.id)
				}
			}
		})
	})
}

// protocolPage is the page a protocol's fields are edited on: SFTP uses
// SSH's page, with its address and login.
func protocolPage(id string) string {
	if id == editorSFTP {
		return editorSSH
	}
	return id
}

// protocolTabName is the short name of a protocol in the segmented row;
// the page itself keeps the full name.
func protocolTabName(p struct {
	id   string
	name func() string
}) string {
	if p.id == editorObject {
		return locales.ProtocolObjectShort()
	}
	return p.name()
}

// chooseProtocol shows the page of the protocol chosen, with the fields it
// has: SSH's address and login, or Redis's mode, nodes and password.
func (a *App) chooseProtocol(ed *connEditor, id string) {
	if ed.id != "" && ed.protocol != id {
		return // an existing host keeps the protocol it was saved with
	}
	if ed.protocol == id {
		ed.nav.Page = protocolPage(id)
		return
	}
	ed.protocol = id
	ed.nav.Page = protocolPage(id)
	// The ports of the protocols differ: the one typed is kept only when
	// it is not another protocol's.
	switch {
	case id == editorSFTP && isDefaultPort(ed.port, "23", "6379", "3389", "5900"):
		ed.port = "22"
	case id == editorRedis && strings.TrimSpace(ed.port) == "22":
		ed.port = "6379"
	case id == editorRDP && isDefaultPort(ed.port, "22", "23", "6379", "5900"):
		ed.port = "3389"
	case id == editorVNC && isDefaultPort(ed.port, "22", "23", "6379", "3389"):
		ed.port = "5900"
	case id == editorTelnet && isDefaultPort(ed.port, "22", "6379", "3389", "5900"):
		ed.port = "23"
	case id == editorADB && isDefaultPort(ed.port, "22", "23", "6379", "3389", "5900"):
		ed.port = strconv.Itoa(config.ADBPort)
	case id == editorSSH && isDefaultPort(ed.port, "6379", "23", "3389", "5900"):
		ed.port = "22"
	}
	// A serial port starts as a console's: 115200, 8 data bits, no parity,
	// one stop bit.
	if id == editorDatabase {
		if ed.dbKind == "" {
			ed.dbKind = config.ProtocolMySQL
		}
		if isDefaultPort(ed.port, "22", "23", "3306", "4000", "2881", "5432", "1433", "1521", "0", "8080", "10000", "27017", "6379", "3389", "5900") {
			ed.port = strconv.Itoa(config.DatabaseDefaultPort(ed.dbKind))
		}
	}
	if id == editorSerial {
		if ed.serialPorts == nil {
			ed.serialPorts = serial.Ports()
		}
		if ed.serialBaud == "" {
			ed.serialBaud = strconv.Itoa(config.SerialBaud)
		}
		if ed.serialDataBits == "" {
			ed.serialDataBits = strconv.Itoa(config.SerialDataBits)
		}
		if ed.serialParity == "" {
			ed.serialParity = config.SerialParity
		}
		if ed.serialStopBits == "" {
			ed.serialStopBits = config.SerialStopBits
		}
	}
	if id == editorObject && strings.TrimSpace(ed.endpoint) == "" {
		ed.setObjectProvider(config.ObjectProviderOf(ed.objectProvider))
	}
	// A desktop starts at the size of the app's own, and an RDP account
	// starts as the Windows administrator's rather than SSH's root.
	if id == editorRDP {
		if user := strings.TrimSpace(ed.user); user == "" || user == "root" {
			ed.user = "Administrator"
		}
		if strings.TrimSpace(ed.rdpWidth) == "" {
			ed.rdpWidth = strconv.Itoa(config.RDPDefaultWidth)
		}
		if strings.TrimSpace(ed.rdpHeight) == "" {
			ed.rdpHeight = strconv.Itoa(config.RDPDefaultHeight)
		}
	}
	if id == editorVNC && strings.TrimSpace(ed.screens) == "" {
		ed.screens = "1"
	}
	if id == editorWSL && len(ed.wslDistros) == 0 {
		a.loadWSLDistros(ed)
	}
}

// editorView is the connection editor's window: the pages on the left,
// OK and Cancel below. Enter is OK, but in the notes, where it breaks
// the line, and Escape is Cancel.
func (a *App) editorView(c *ui.Context) {
	ed := a.editor
	if ed == nil {
		return
	}
	// Enter where no field takes it, and Enter in a text input, which
	// takes it as submitting.
	submit := c.Shortcut(0, ui.KeyEnter)
	input := func(e ui.Element) ui.Element {
		submit = e.Submitted() || submit
		return e
	}
	var errs map[editorField]string
	if ed.checked {
		errs = ed.problems()
	}
	// The protocol's page is not an entry of the tree: the row of protocols
	// above chooses it, and the tree holds the pages beside it, which both
	// protocols have: a Redis server too is reached through a proxy or a
	// jump host, and its command line is a terminal.
	if ed.nav.Page == "" {
		ed.nav.Page = protocolPage(ed.protocol)
	}
	main := widgets.NavPage{ID: editorSSH, Hidden: true, Title: locales.EditorPageSSH, View: func(c *ui.Context) { a.sshPage(c, ed, errs, input) }}
	switch ed.protocol {
	case editorRedis:
		main = widgets.NavPage{ID: editorRedis, Hidden: true, Title: locales.EditorPageRedis, View: func(c *ui.Context) { a.redisPage(c, ed, errs, input) }}
	case editorObject:
		main = widgets.NavPage{ID: editorObject, Hidden: true, Title: locales.EditorPageObject, View: func(c *ui.Context) { a.objectPage(c, ed, errs, input) }}
	case editorSerial:
		main = widgets.NavPage{ID: editorSerial, Hidden: true, Title: locales.EditorPageSerial, View: func(c *ui.Context) { a.serialPage(c, ed, errs, input) }}
	case editorDatabase:
		main = widgets.NavPage{ID: editorDatabase, Hidden: true, Title: locales.EditorPageDatabase, View: func(c *ui.Context) { a.databasePage(c, ed, errs, input) }}
	case editorTelnet:
		main = widgets.NavPage{ID: editorTelnet, Hidden: true, Title: locales.EditorPageTelnet, View: func(c *ui.Context) { a.telnetPage(c, ed, errs, input) }}
	case editorADB:
		main = widgets.NavPage{ID: editorADB, Hidden: true, Title: locales.EditorPageADB, View: func(c *ui.Context) { a.adbPage(c, ed, errs, input) }}
	case editorRDP:
		main = widgets.NavPage{ID: editorRDP, Hidden: true, Title: locales.EditorPageRDP, View: func(c *ui.Context) { a.rdpPage(c, ed, errs, input) }}
	case editorVNC:
		main = widgets.NavPage{ID: editorVNC, Hidden: true, Title: locales.EditorPageVNC, View: func(c *ui.Context) { a.vncPage(c, ed, errs, input) }}
	case editorWSL:
		main = widgets.NavPage{ID: editorWSL, Hidden: true, Title: locales.EditorPageWSL, View: func(c *ui.Context) { a.wslPage(c, ed, errs, input) }}
	}
	pages := []widgets.NavPage{main}
	if ed.protocol == editorSFTP {
		pages = append(pages,
			widgets.NavPage{ID: editorProxy, Title: locales.EditorPageProxy, View: func(c *ui.Context) { a.proxyPage(c, ed, errs, input) }},
			widgets.NavPage{ID: editorJump, Title: locales.EditorPageJumpHost, View: func(c *ui.Context) { a.jumpPage(c, ed, errs) }},
		)
	}
	// A serial port and a Telnet server have no shell of their own to
	// configure and nothing to tunnel: their page is all there is. An
	// object storage is the same, though its shell would be a terminal;
	// a desktop has no shell, proxy or tunnels either.
	if ed.protocol != editorSFTP && ed.protocol != editorObject && ed.protocol != editorSerial &&
		ed.protocol != editorDatabase &&
		ed.protocol != editorTelnet && ed.protocol != editorADB &&
		ed.protocol != editorRDP && ed.protocol != editorVNC && ed.protocol != editorWSL {
		pages = append(pages,
			widgets.NavPage{ID: editorTerminal, Title: locales.EditorPageTerminal, View: func(c *ui.Context) { a.terminalPage(c, ed, errs, input) }},
			widgets.NavPage{ID: editorProxy, Title: locales.EditorPageProxy, View: func(c *ui.Context) { a.proxyPage(c, ed, errs, input) }},
			widgets.NavPage{ID: editorTunnels, Title: locales.EditorPageTunnels, View: func(c *ui.Context) { a.tunnelsPage(c, ed) }},
			widgets.NavPage{ID: editorJump, Title: locales.EditorPageJumpHost, View: func(c *ui.Context) { a.jumpPage(c, ed, errs) }},
		)
	}
	ui.Column(c).Fill().Children(func() {
		a.protocolRow(c, ed)
		widgets.NavPages(c, &ed.nav, pages).Grow(1).MinHeight(0)
		ui.Row(c).Gap(8).Padding(10, 16).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(theme.Border).Children(func() {
			if ed.saveErr != nil {
				ui.Text(c, ed.saveErr()).TextColor(theme.Danger).Grow(1).MinWidth(0)
			} else {
				ui.Spacer(c)
			}
			if ui.Button(c, locales.Cancel()).Clicked() {
				a.focusBack = true
				a.closeWindow(WindowEditor)
			}
			if ui.PrimaryButton(c, locales.Ok()).Clicked() {
				submit = true
			}
		})
	})
	if submit && a.editor == ed {
		a.saveEditor()
	}
}

// passwordField is a field of a password, with an eye that shows and hides
// what it holds. key names the field in the editor, so that each password
// has its own eye.
func (a *App) passwordField(c *ui.Context, ed *connEditor, key, label string, value *string, input func(ui.Element) ui.Element) ui.Element {
	show := ed.show[key]
	return ui.Field(c, label, func() {
		ui.Row(c).Grow(1).Gap(6).AlignItems(ui.Center).Children(func() {
			field := ui.TextInput(c, value).Grow(1).MinWidth(0)
			if !show {
				field.Password()
			}
			input(field)
			if ed.focusPassword == key {
				field.AutoFocus()
				ed.focusPassword = ""
			}
			eye := ui.Box(c).Size(26, 26).Center().Radius(4).Shrink(0).
				Label(locales.ShowPassword()).Tooltip(locales.ShowPassword()).Cursor(ui.CursorPointer)
			if show {
				eye.Label(locales.HidePassword()).Tooltip(locales.HidePassword())
			}
			if eye.Hovered() {
				eye.Background(theme.Text.Alpha(0.07))
			}
			eye.Children(func() {
				name := "eye"
				if show {
					name = "eye-off"
				}
				ui.Icon(c, icons.Get(name)).FontSize(15).TextColor(theme.TextMuted)
			})
			if eye.Clicked() {
				if ed.show == nil {
					ed.show = map[string]bool{}
				}
				ed.show[key] = !show
				ed.focusPassword = key
				a.redraw()
			}
		})
	})
}

// sshPage is the editor's first page: the address, how to log in, and
// whether to monitor the server. input marks a text input whose Enter is
// OK.
func (a *App) sshPage(c *ui.Context, ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	ui.Form(c, func() {
		ui.Fieldset(c, locales.SectionGeneral(), func() {
			ui.Field(c, locales.FieldName(), func() {
				input(ui.TextInput(c, &ed.name).Placeholder(locales.FieldNamePlaceholder()))
			})
			ui.Field(c, locales.FieldHost(), func() {
				input(ui.TextInput(c, &ed.addr).Placeholder(locales.FieldHostPlaceholder()).AutoFocus())
			}).Error(errs[fieldAddr])
			ui.Field(c, locales.FieldPort(), func() {
				input(ui.TextInput(c, &ed.port).Width(90))
			}).Error(errs[fieldPort])
			ui.Field(c, locales.FieldNotes(), func() {
				ui.TextArea(c, &ed.notes).Lines(2, 4)
			})
		})
		ui.Fieldset(c, locales.SectionAuth(), func() {
			ui.Field(c, locales.FieldAuth(), func() {
				kinds := []config.AuthKind{config.AuthPassword, config.AuthKey, config.AuthAgent}
				names := []string{locales.AuthPassword(), locales.AuthKey(), locales.AuthAgent()}
				chosen := names[max(slices.Index(kinds, ed.auth), 0)]
				if ui.Select(c, &chosen, names).Width(160).Changed() {
					ed.auth = kinds[slices.Index(names, chosen)]
				}
			})
			ui.Field(c, locales.FieldUser(), func() {
				input(ui.TextInput(c, &ed.user))
			}).Error(errs[fieldUser])
			switch ed.auth {
			case config.AuthAgent:
				a.agentField(c, ed)
			case config.AuthKey:
				ui.Field(c, locales.FieldKeyFile(), func() {
					ui.Row(c).Gap(8).Children(func() {
						input(ui.TextInput(c, &ed.keyPath).Placeholder("~/.ssh/id_ed25519").Grow(1).MinWidth(0))
						if ui.Button(c, locales.Browse()).Clicked() {
							a.browseKey()
						}
					})
				}).Error(errs[fieldKeyPath])
				a.passwordField(c, ed, "passphrase", locales.FieldPassphrase(), &ed.passphrase, func(e ui.Element) ui.Element {
					return input(e.Placeholder(locales.PassphrasePlaceholder()))
				})
			default:
				a.passwordField(c, ed, "password", locales.FieldPassword(), &ed.password, input)
			}
			if ed.auth != config.AuthAgent {
				a.rememberField(c, &ed.remember, ed.auth == config.AuthKey)
			}
		})
		if ed.protocol != editorSFTP {
			ui.Fieldset(c, locales.SectionAdvanced(), func() {
				ui.Field(c, "", func() {
					ui.Checkbox(c, &ed.monitor, locales.MonitorChannel())
				}).Description(locales.MonitorChannelHint())
				ui.Field(c, "", func() {
					ui.Checkbox(c, &ed.forwardAgent, locales.FieldForwardAgent())
				}).Description(locales.FieldForwardAgentHint())
			})
		}
	})
}

// agentField is the SSH agent's line of the editor, for a host that logs
// in with one: the address is the options', and Check lists its keys.
func (a *App) agentField(c *ui.Context, ed *connEditor) {
	ui.Field(c, locales.FieldAgent(), func() {
		ui.Column(c).Gap(8).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, locales.AgentUsesOptions())
				if ui.Button(c, locales.AgentCheck()).Label(locales.AgentCheckLabel()).Disabled(ed.agentCheck.running).Clicked() {
					a.checkAgent(&ed.agentCheck)
				}
			})
			agentCheckView(c, &ed.agentCheck)
		})
	}).Description(locales.AgentEditorNote())
}

// terminalPage is the editor's page of the terminal's options.
func (a *App) terminalPage(c *ui.Context, ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	ui.Form(c, func() {
		ui.Field(c, locales.FieldTermType(), func() {
			input(ui.Autocomplete(c, &ed.termType, termTypes).Placeholder(config.DefaultTermType).Width(240))
		}).Error(errs[fieldTermType])
		ui.Field(c, locales.FieldEncoding(), func() {
			def := a.settings.TermEncodingName()
			choiceSelect(c, locales.FieldEncoding(), &ed.encoding, encodingChoices, &def)
		}).Description(locales.EncodingHint())
		ui.Field(c, locales.FieldBackspace(), func() {
			def := a.settings.TermBackspaceKey()
			choiceSelect(c, locales.FieldBackspace(), &ed.backspace, backspaceChoices, &def)
		})
		ui.Field(c, locales.FieldDelete(), func() {
			def := a.settings.TermDeleteKey()
			choiceSelect(c, locales.FieldDelete(), &ed.delete, deleteChoices, &def)
		})
	})
	widgets.Muted(c, locales.TerminalNextConnect()).FontSize(12)
}
