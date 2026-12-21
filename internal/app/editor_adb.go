package app

import (
	"slices"
	"strconv"
	"strings"

	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// adbModes are the ways a device is reached, as the editor names them and
// as the host keeps them.
func adbModes() (names, values []string) {
	return []string{locales.AdbWired(), locales.AdbWireless()},
		[]string{config.ADBUS, config.ADBTCP}
}

// adbPage is the editor's page of an Android device: whether it is on a
// cable or the network, and where it is.
func (a *App) adbPage(ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	names, values := adbModes()
	mode := ed.adbModeOrDefault()
	chosen := names[slices.Index(values, mode)]
	ui.Form(func() {
		ui.Fieldset(locales.SectionGeneral(), func() {
			ui.Field(locales.FieldName(), func() {
				input(textInput(&ed.name).Placeholder(locales.FieldNamePlaceholder()).Element)
			})
			ui.Field(locales.FieldADBConnection(), func() {
				selectInput(&chosen, names).Style(s.Width(200)).OnChange(func() {
					defer touch()

					if i := slices.Index(names, chosen); i >= 0 {
						ed.adbMode = values[i]
					}
					if ed.adbMode == config.ADBTCP && strings.TrimSpace(ed.port) == "22" {
						ed.port = strconv.Itoa(config.ADBPort)
					}
				})
			})
			if mode == config.ADBTCP {
				ui.Field(locales.FieldHost(), func() {
					input(autoFocusOnce(textInput(&ed.addr).Placeholder(locales.FieldHostPlaceholder())).Element)
				}).Error(errs[fieldAddr])
				ui.Field(locales.FieldPort(), func() {
					ui.Row().Children(func() {
						input(textInput(&ed.port).Style(s.Width(90)))
					})
				}).Error(errs[fieldPort]).Description(locales.AdbHint())
			} else {
				ui.Field(locales.FieldADBDevice(), func() {
					input(autoFocusOnce(textInput(&ed.adbDevice).Placeholder(locales.FieldADBDevicePlaceholder())).Element)
				}).Description(locales.FieldADBDeviceHint() + " · " + locales.AdbWiredHint())
				ui.Field(locales.AdbTools(), func() {
					a.adbToolsRow()
				})
			}
			ui.Field(locales.FieldNotes(), func() {
				textArea(&ed.notes).Lines(2, 4)
			})
		})
		if mode == config.ADBTCP {
			ui.Fieldset(locales.AdbPair(), func() {
				ui.Field(locales.AdbPairPort(), func() {
					ui.Row().Children(func() {
						textInput(&ed.adbPairPort).Placeholder(locales.AdbPairHint())
					})
				})
				ui.Field(locales.AdbPairCode(), func() {
					ui.Row().Children(func() {
						textInput(&ed.adbPairCode).Placeholder("123456").Style(s.Width(120))
					})
				})
				ui.Field("", func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						pair := ui.Button(locales.AdbPairButton()).
							Disabled(ed.adbPairing || strings.TrimSpace(ed.adbPairPort) == "" ||
								strings.TrimSpace(ed.adbPairCode) == "")
						pair.OnClick(func() {
							defer touch()

							a.adbPair(ed)
						})
						if ed.adbPairing {
							widgets.Muted(locales.AdbPairingNow()).Style(s.FontSize(11))
						}
					})
				})
				if ed.adbPairMsg != "" {
					color := theme.TextMuted
					if ed.adbPairErr {
						color = theme.Danger
					}
					ui.Text(ed.adbPairMsg).Style(s.FontSize(11), s.TextColor(color))
				}
			})
		}
	})
}

// adbModeOrDefault is the way the host is reached, a cable unless the
// editor says otherwise.
func (ed *connEditor) adbModeOrDefault() string {
	if ed.adbMode == config.ADBTCP {
		return config.ADBTCP
	}
	return config.ADBUS
}

// adbProblems is what is wrong with the ADB page: a device on the network
// needs its address, and the port it listens on.
func (ed *connEditor) adbProblems(errs map[editorField]string) {
	if ed.adbModeOrDefault() != config.ADBTCP {
		return
	}
	if strings.TrimSpace(ed.addr) == "" {
		errs[fieldAddr] = locales.ErrHostRequired()
	}
	if port, err := strconv.Atoi(strings.TrimSpace(ed.port)); err != nil || port < 1 || port > 65535 {
		errs[fieldPort] = locales.ErrPortInvalid()
	}
}

// saveADB saves the ADB page into h: its protocol, how the device is
// reached, and where.
func (a *App) saveADB(h *config.Host, ed *connEditor) {
	mode := ed.adbModeOrDefault()
	h.Protocol = config.ProtocolADB
	h.Redis, h.Object, h.Serial, h.RDP, h.VNC, h.WSL = nil, nil, nil, nil, nil, nil
	h.Name, h.Notes = strings.TrimSpace(ed.name), ed.notes
	h.User, h.Auth, h.KeyPath = "", config.AuthPassword, ""
	h.NoMonitor = true
	h.TermType, h.Backspace, h.Delete, h.Encoding = "", "", "", ""
	h.Proxy, h.Tunnels = nil, nil
	h.ADB = &config.ADBSettings{Mode: mode, Device: strings.TrimSpace(ed.adbDevice)}
	if mode == config.ADBTCP {
		h.Addr = strings.TrimSpace(ed.addr)
		h.Port, _ = strconv.Atoi(strings.TrimSpace(ed.port))
	} else {
		h.Addr, h.Port = "", 0
	}
}
