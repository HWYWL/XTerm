package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/serial"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// serialBauds are the speeds the editor offers: the ones consoles and
// boards use, from the slowest to the fastest.
var serialBauds = []string{"1200", "2400", "4800", "9600", "19200", "38400", "57600", "115200", "230400", "460800", "921600"}

// serialParities are the parity settings, as the editor names them and as
// the port takes them.
func serialParities() (names, values []string) {
	return []string{
			locales.SerialParityNone(), locales.SerialParityEven(), locales.SerialParityOdd(),
			locales.SerialParityMark(), locales.SerialParitySpace(),
		},
		[]string{"none", "even", "odd", "mark", "space"}
}

// serialPage is the editor's page of a device on a serial port: where the
// port is, and how the line is set.
func (a *App) serialPage(ed *connEditor, errs map[editorField]string, input func(ui.Element) ui.Element) {
	ui.Form(func() {
		ui.Fieldset(locales.SectionGeneral(), func() {
			ui.Field(locales.FieldName(), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.name in a *ui.Signal and pass it
				input(textInput(&ed.name).Placeholder(locales.FieldNamePlaceholder()))
			})
			ui.Field(locales.FieldSerialPort(), func() {
				// The ports this computer has, as a list; a port the list
				// does not have is typed, from the last item. The refresh
				// button asks the system again, for a device plugged in
				// while the editor was open.
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if len(ed.serialPorts) == 0 || ed.serialPortCustom {
						// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ed.serialPort in a *ui.Signal and pass it
						input(textInput(&ed.serialPort).Placeholder(locales.FieldSerialPortHint()).AutoFocus())
					} else {
						names := append(slices.Clone(ed.serialPorts), locales.FieldSerialPortCustom())
						chosen := ed.serialPort
						if chosen == "" {
							chosen = ed.serialPorts[0]
							ed.serialPort = chosen
						}
						// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
						// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
						if selectInput(&chosen, names).Style(s.Width(220)).Changed() {
							if chosen == locales.FieldSerialPortCustom() {
								ed.serialPortCustom, ed.serialPort = true, ""
							} else {
								ed.serialPort = chosen
							}
						}
					}
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if ed.serialRefreshing {
						ui.Row().Style(s.Gap(6), s.Height(28)).Children(func() {
							ui.Spinner().Style(s.FontSize(14), s.TextColor(theme.TextMuted))
							ui.Text(locales.SerialScanning()).Style(s.FontSize(12), s.TextColor(theme.TextMuted))
						})
					} else if ui.Button(locales.Refresh()).Clicked() {
						a.refreshSerialPorts(ed)
					}
				})
			}).Error(errs[fieldSerialPort]).Description(serialPortHint(ed.serialPorts))
			ui.Field(locales.FieldSerialBaud(), func() {
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep ed.serialBaud in a *ui.Signal and pass it
				selectInput(&ed.serialBaud, serialBauds).Style(s.Width(140))
			})
			ui.Field(locales.FieldSerialDataBits(), func() {
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep ed.serialDataBits in a *ui.Signal and pass it
				selectInput(&ed.serialDataBits, []string{"5", "6", "7", "8"}).Style(s.Width(90))
			})
			ui.Field(locales.FieldSerialParity(), func() {
				names, values := serialParities()
				chosen := names[slices.Index(values, ed.serialParity)]
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if selectInput(&chosen, names).Style(s.Width(140)).Changed() {
					ed.serialParity = values[slices.Index(names, chosen)]
				}
			})
			ui.Field(locales.FieldSerialStopBits(), func() {
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep ed.serialStopBits in a *ui.Signal and pass it
				selectInput(&ed.serialStopBits, []string{"1", "1.5", "2"}).Style(s.Width(90))
			})
			ui.Field(locales.FieldNotes(), func() {
				// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep ed.notes in a *ui.Signal and pass it
				textArea(&ed.notes).Lines(2, 4)
			})
		})
	})
}

// refreshSerialPorts asks the system for its serial ports again, keeping
// the chosen one when it is still there and selecting the first of the
// new list otherwise.
func (a *App) refreshSerialPorts(ed *connEditor) {
	if ed.serialRefreshing {
		return
	}
	ed.serialRefreshing = true
	a.redraw()
	go func() {
		// A short visible scan gives the button its press and spinner
		// time on screen, even when the system answers at once.
		time.Sleep(220 * time.Millisecond)
		ports := serial.Ports()
		a.post(func() {
			ed.serialRefreshing = false
			ed.serialPorts = ports
			if len(ports) == 0 {
				ed.serialPortCustom = true
			} else if ed.serialPort == "" || !slices.Contains(ports, ed.serialPort) {
				ed.serialPort, ed.serialPortCustom = ports[0], false
			} else {
				ed.serialPortCustom = false
			}
			a.redraw()
		})
	}()
}

// hasSerialPort tells whether the list of the computer's ports has port.
func hasSerialPort(ports []string, port string) bool { return slices.Contains(ports, port) }

// serialPortHint is what the port field says under it: how a port is
// named, and which ones this computer has.
func serialPortHint(ports []string) string {
	if len(ports) == 0 {
		return locales.FieldSerialPortHint()
	}
	return locales.FieldSerialPortHint() + " · " + fmt.Sprintf(locales.FieldSerialPorts(), strings.Join(ports, ", "))
}

// serialProblems is what is wrong with the serial page: the port is the
// one thing a serial host cannot do without.
func (ed *connEditor) serialProblems(errs map[editorField]string) {
	if strings.TrimSpace(ed.serialPort) == "" {
		errs[fieldSerialPort] = locales.ErrSerialPortRequired()
	}
}

// saveSerial saves the serial page into h: its protocol, the port and the
// line's settings.
func (a *App) saveSerial(h *config.Host, ed *connEditor) {
	h.Protocol = config.ProtocolSerial
	h.Redis, h.Object, h.ADB, h.RDP, h.VNC, h.WSL = nil, nil, nil, nil, nil, nil
	if h.Serial == nil {
		h.Serial = &config.SerialSettings{}
	}
	h.Name, h.Notes = strings.TrimSpace(ed.name), ed.notes
	h.Addr, h.Port, h.User, h.Auth, h.KeyPath = "", 0, "", config.AuthPassword, ""
	h.NoMonitor = true
	h.TermType, h.Backspace, h.Delete, h.Encoding = "", "", "", ""
	h.Proxy, h.Tunnels = nil, nil
	h.Serial.Port = strings.TrimSpace(ed.serialPort)
	h.Serial.Baud, _ = strconv.Atoi(ed.serialBaud)
	h.Serial.DataBits, _ = strconv.Atoi(ed.serialDataBits)
	h.Serial.Parity, h.Serial.StopBits = ed.serialParity, ed.serialStopBits
}
