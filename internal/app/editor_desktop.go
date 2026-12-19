package app

import (
	"fmt"
	"strconv"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// rdpPage is the editor's page of a Windows desktop: where it is, the
// account, and the size of the screen asked for.
func (a *App) rdpPage(ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	ui.Form(func() {
		ui.Fieldset(locales.SectionGeneral(), func() {
			ui.Field(locales.FieldName(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.name in a *ui.Signal and pass it
				input(ui.TextInput(&ed.name).Placeholder(locales.FieldNamePlaceholder()))
			})
			ui.Field(locales.FieldHost(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.addr in a *ui.Signal and pass it
				input(ui.TextInput(&ed.addr).Placeholder(locales.FieldHostPlaceholder()).AutoFocus())
			}).Error(errs[fieldAddr])
			ui.Field(locales.FieldPort(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.port in a *ui.Signal and pass it
				input(ui.TextInput(&ed.port).Style(style.Width(90)))
			}).Error(errs[fieldPort])
			ui.Field(locales.FieldNotes(), func() {
				// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep ed.notes in a *ui.Signal and pass it
				ui.TextArea(&ed.notes).Lines(2, 4)
			})
		})
		ui.Fieldset(locales.SectionAuth(), func() {
			ui.Field(locales.FieldUser(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.user in a *ui.Signal and pass it
				input(ui.TextInput(&ed.user))
			}).Error(errs[fieldUser])
			a.passwordField(ed, "password", locales.FieldPassword(), &ed.password, input)
			ui.Field(locales.FieldDomain(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.domain in a *ui.Signal and pass it
				input(ui.TextInput(&ed.domain).Placeholder("CORP"))
			}).Description(locales.RdpLoginHint())
			a.rememberField(&ed.remember, false)
		})
		ui.Fieldset(locales.FieldDesktopSize(), func() {
			ui.Field("", func() {
				options := resolutionOptions(ed.rdpWidth, ed.rdpHeight)
				choice := resolutionLabelOf(ed.rdpWidth, ed.rdpHeight)
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep choice in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ui.Select(&choice, options).Style(style.Width(150)).Changed() {
					if w, h, ok := resolutionOf(choice); ok {
						ed.rdpWidth, ed.rdpHeight = strconv.Itoa(w), strconv.Itoa(h)
					}
				}
			}).Error(errs[fieldDesktopSize])
		})
	})
}

// vncPage is the editor's page of a VNC desktop: where it is, and the
// password its server asks for, if any.
func (a *App) vncPage(ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	ui.Form(func() {
		ui.Fieldset(locales.SectionGeneral(), func() {
			ui.Field(locales.FieldName(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.name in a *ui.Signal and pass it
				input(ui.TextInput(&ed.name).Placeholder(locales.FieldNamePlaceholder()))
			})
			ui.Field(locales.FieldHost(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.addr in a *ui.Signal and pass it
				input(ui.TextInput(&ed.addr).Placeholder(locales.FieldHostPlaceholder()).AutoFocus())
			}).Error(errs[fieldAddr])
			ui.Field(locales.FieldPort(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.port in a *ui.Signal and pass it
				input(ui.TextInput(&ed.port).Style(style.Width(90)))
			}).Error(errs[fieldPort])
			ui.Field(locales.FieldNotes(), func() {
				// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep ed.notes in a *ui.Signal and pass it
				ui.TextArea(&ed.notes).Lines(2, 4)
			})
			screensField(&ed.screens)
		})
		ui.Fieldset(locales.SectionAuth(), func() {
			a.passwordField(ed, "password", locales.FieldPassword(), &ed.password, input).Description(locales.VncLoginHint())
			a.rememberField(&ed.remember, false)
		})
	})
}

// The desktop sizes offered by the RDP page, instead of typing two sides.
var desktopResolutions = [][2]int{
	{1280, 720},
	{1600, 900},
	{1920, 1080},
	{2560, 1440},
	{3840, 2160},
}

func resolutionLabel(w, h int) string { return fmt.Sprintf("%d × %d", w, h) }

// resolutionOptions lists the standard sizes, with the host's own first
// when it is not one of them, so editing keeps it.
func resolutionOptions(width, height string) []string {
	w, _ := strconv.Atoi(strings.TrimSpace(width))
	h, _ := strconv.Atoi(strings.TrimSpace(height))
	options := make([]string, 0, len(desktopResolutions)+1)
	found := false
	for _, size := range desktopResolutions {
		label := resolutionLabel(size[0], size[1])
		if size[0] == w && size[1] == h {
			found = true
		}
		options = append(options, label)
	}
	if !found && w > 0 && h > 0 {
		options = append([]string{resolutionLabel(w, h)}, options...)
	}
	return options
}

func resolutionLabelOf(width, height string) string {
	w, _ := strconv.Atoi(strings.TrimSpace(width))
	h, _ := strconv.Atoi(strings.TrimSpace(height))
	return resolutionLabel(w, h)
}

func resolutionOf(label string) (width, height int, ok bool) {
	var w, h int
	if _, err := fmt.Sscanf(label, "%d × %d", &w, &h); err != nil {
		return 0, 0, false
	}
	return w, h, true
}

// screensField is how many screens the desktop is made of: the tab
// shows one at a time, side by side.
func screensField(p *string) {
	v := strings.TrimSpace(*p)
	switch v {
	case "2", "3", "4":
	default:
		v = "1"
	}
	ui.Field(locales.FieldScreens(), func() {
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
		ui.Select(&v, []string{"1", "2", "3", "4"}).Style(style.Width(80))
	})
	*p = v
}

// desktopProblems is what is wrong with a desktop's page: its address
// and port, the account of an RDP server, and the size of its screen.
func (ed *connEditor) desktopProblems(errs map[editorField]string) {
	if strings.TrimSpace(ed.addr) == "" {
		errs[fieldAddr] = locales.ErrHostRequired()
	}
	if port, err := strconv.Atoi(strings.TrimSpace(ed.port)); err != nil || port < 1 || port > 65535 {
		errs[fieldPort] = locales.ErrPortInvalid()
	}
	if ed.protocol != editorRDP {
		return
	}
	if strings.TrimSpace(ed.user) == "" {
		errs[fieldUser] = locales.ErrUserRequired()
	}
	if !validDesktopSide(ed.rdpWidth) || !validDesktopSide(ed.rdpHeight) {
		errs[fieldDesktopSize] = locales.ErrDesktopSize()
	}
}

// validDesktopSide tells whether s is a side of a desktop, in pixels: a
// size a server draws.
func validDesktopSide(s string) bool {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return err == nil && n >= 320 && n <= 8192
}

// saveRDP saves the RDP page into h: its protocol, its account and the
// size of its desktop.
func (a *App) saveRDP(h *config.Host, ed *connEditor) {
	desktopHost(h, ed)
	h.Protocol = config.ProtocolRDP
	h.User, h.Auth = strings.TrimSpace(ed.user), config.AuthPassword
	w, _ := strconv.Atoi(strings.TrimSpace(ed.rdpWidth))
	height, _ := strconv.Atoi(strings.TrimSpace(ed.rdpHeight))
	h.RDP = &config.RDPSettings{Width: w, Height: height, Domain: strings.TrimSpace(ed.domain)}
	h.VNC = nil
	h.WSL = nil
	a.keepLogin(h, ed.password, ed.remember, ed.readingSecret)
}

// saveVNC saves the VNC page into h: its protocol, its screens, and the
// password its server asks for, if any.
func (a *App) saveVNC(h *config.Host, ed *connEditor) {
	desktopHost(h, ed)
	h.Protocol = config.ProtocolVNC
	h.User, h.Auth = "", config.AuthPassword
	h.RDP = nil
	h.WSL = nil
	h.VNC = &config.VNCSettings{Screens: screensOf(ed.screens)}
	a.keepLogin(h, ed.password, ed.remember, ed.readingSecret)
}

// screensOf is the number of screens typed, 1 for none or a bad one.
func screensOf(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > config.MaxDesktopScreens {
		return 1
	}
	return n
}

// desktopHost saves what a desktop has like any host: its name, address,
// port and notes, and no shell to follow, monitor, proxy or tunnel.
func desktopHost(h *config.Host, ed *connEditor) {
	h.Redis, h.Object, h.Serial, h.ADB = nil, nil, nil, nil
	h.RDP, h.VNC, h.WSL = nil, nil, nil
	h.Name, h.Notes = strings.TrimSpace(ed.name), ed.notes
	h.Addr = strings.TrimSpace(ed.addr)
	h.Port, _ = strconv.Atoi(strings.TrimSpace(ed.port))
	h.KeyPath = ""
	h.NoMonitor = true
	h.Proxy, h.Tunnels = nil, nil
	h.TermType, h.Backspace, h.Delete, h.Encoding = "", "", "", ""
}
