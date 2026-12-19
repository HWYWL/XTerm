package app

import (
	"fmt"
	"strconv"
	"time"

	"finallyshell/internal/adb"
	"finallyshell/internal/monitor"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// adbPanel is the System page of an ADB tab: the link and its versions, the
// traffic and its timing, the ADB packets and channels, the log stream, and
// the device's own numbers when they are collected (adbmeter.go).
func (a *App) adbPanel(s *Session) {
	m := a.adbMeter(s)
	v := m.view()
	h := s.Host
	link := adbLinkState(s, v)
	ui.Column().Style(style.Width(style.Fill), style.Padding(10, 10, 8, 10), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			a.hostIcon(h, 16, theme.Text)
			ui.Text(h.Title()).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			ui.Spacer()
			widgets.StatusDot(telnetLinkColor(telnetLinkOfText(link)))
			// TODO(mygo 1.0): .TextColor(telnetLinkColor(telnetLinkOfText(link))) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(link).Style(style.FontSize(11), style.TextColor(telnetLinkColor(telnetLinkOfText(link))), style.NoShrink(true))
		})
		widgets.Muted(h.Target()).Style(style.FontSize(11), style.SingleLine(true))

		// The device's own numbers, collected every few seconds: what the
		// phone is doing, before what the connection is.
		section(locales.AdbMetricsTitle(), nil)
		metricsOn := v.Metrics
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep metricsOn in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Checkbox(&metricsOn, locales.AdbMetricsOn()).Style(style.FontSize(11)).Changed() {
			m.setMetrics(metricsOn)
		}
		if v.Metrics {
			adbDeviceRows(v)
		}

		// The link: the device, how it is reached, and the versions.
		section(locales.TelnetLink(), nil)
		serialRow(locales.TelnetState(), link, telnetLinkColor(telnetLinkOfText(link)))
		device := v.Serial
		if device == "" {
			device = "—" // a device on the network has no serial written on it
		}
		mode := v.Mode
		if mode == "" {
			if h.ADBConfig().Wireless() {
				mode = locales.AdbWireless() + " " + h.Target()
			} else {
				mode = locales.AdbWired()
			}
		}
		serialRow(locales.AdbSerial(), device, theme.Text)
		serialRow(locales.AdbConnection(), mode, theme.Text)
		if v.State != "" {
			serialRow(locales.AdbState(), v.State, adbStateColor(v.State))
		}
		version := v.ST.ClientVersion
		if version == 0 {
			version = adb.ClientVersion
		}
		serialRow(locales.AdbProtocol(), "client "+adbVersionText(version), theme.TextMuted)
		serialRow(locales.TelnetReconnects(), strconv.Itoa(v.Reconnects), theme.Text)

		// The traffic, as the serial and Telnet pages have it.
		section(locales.SerialTraffic(), func() {
			widgets.Muted(graphWindow()).Style(style.FontSize(11))
		})
		ui.Row().Style(style.Gap(10), style.Margin(2, 0, 0, 0), style.Align(style.Center)).Children(func() {
			ui.Text("↓ "+formatRate(v.RXRate)).Style(style.TextColor(colors.rx), style.FontSize(12), style.NoShrink(true))
			ui.Text("↑ "+formatRate(v.TXRate)).Style(style.TextColor(colors.tx), style.FontSize(12), style.NoShrink(true))
			ui.Spacer()
			if peak := max(v.PeakRX, v.PeakTX); peak > 0 {
				widgets.Muted(fmt.Sprintf(locales.NetPeak(), formatRate(peak))).Style(style.FontSize(11))
			}
		})
		widgets.Curve(monitor.HistoryLen, [][]float64{v.RXHist, v.TXHist},
			[]style.Color{rxChart, txChart}, 46)
		serialPair(
			func() {
				serialRow("↓ "+locales.SerialTotal(), formatBytes(float64(v.RX)), colors.rx)
				serialRow("↑ "+locales.SerialTotal(), formatBytes(float64(v.TX)), colors.tx)
			},
			func() {
				serialCount(locales.AdbTimeouts(), v.ST.Timeouts, true)
				serialCount(locales.AdbIOErrs(), v.ST.ReadErrs+v.ST.WriteErrs, true)
				serialRow(locales.AdbLastData(), adbAgo(v.LastFrame), theme.TextMuted)
			})
		serialPair(
			func() {
				serialRow(locales.AdbMaxIdle(), adbSeconds(v.MaxGap), theme.TextMuted)
				serialRow(locales.AdbGap(), adbSeconds(v.LastGap), theme.TextMuted)
			},
			func() {
				serialRow(locales.AdbPackets(), formatCount(float64(v.ST.Packets)), theme.Text)
			})

		// The ADB packets the connection opened and closed, and its
		// channels, which is where a leak shows.
		section(locales.AdbPacketsTitle(), nil)
		serialPair(
			func() {
				serialCount("CNXN", v.ST.CNXN, true)
				serialCount("OPEN", v.ST.OPEN, true)
				serialCount("OKAY", v.ST.OKAY, true)
			},
			func() {
				serialCount("CLSE", v.ST.CLSE, true)
				serialCount("WRTE", v.ST.Packets, true)
				serialCount(locales.AdbAbnormal(), v.ST.Failures+v.ST.Malformed, true)
			})
		serialRow(locales.AdbActiveChannels(),
			fmt.Sprintf(locales.AdbChannelCount(), v.ST.Active), adbChannelColor(v.ST))
		serialRow("shell · exec · logcat",
			fmt.Sprintf("%d · %d · %d", v.ST.ActiveByChannel[0], v.ST.ActiveByChannel[1],
				v.ST.ActiveByChannel[2]), theme.TextMuted)
		serialRow("sync · jdwp",
			fmt.Sprintf("%d · %d", v.ST.ActiveByChannel[3], v.ST.ActiveByChannel[4]), theme.TextMuted)

		// The log stream, which reads the device's log over a channel of
		// its own while it is on.
		section(locales.AdbLogTitle(), func() {
			if v.Logcat {
				widgets.Muted(locales.AdbLogHint()).Style(style.FontSize(10.5))
			}
		})
		logOn := v.Logcat
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep logOn in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ui.Checkbox(&logOn, locales.AdbLogOn()).Style(style.FontSize(11)).Changed() {
			m.setLogcat(s, logOn)
		}
		if v.Logcat {
			serialPair(
				func() {
					serialRow(locales.AdbLogAlive(), adbYesNo(v.ST.Logcat.Alive), theme.TextMuted)
					serialRow(locales.AdbLogLines(), formatCount(float64(v.ST.Logcat.Lines)), theme.Text)
				},
				func() {
					serialRow(locales.AdbLogBytes(), formatBytes(float64(v.ST.Logcat.Bytes)), theme.Text)
					serialCount(locales.AdbLogErrors(),
						v.ST.Logcat.E+v.ST.Logcat.F, true)
				})
			serialRow("V · D · I · W · E · F",
				fmt.Sprintf("%d · %d · %d · %d · %d · %d",
					v.ST.Logcat.V, v.ST.Logcat.D, v.ST.Logcat.I,
					v.ST.Logcat.W, v.ST.Logcat.E, v.ST.Logcat.F), theme.TextMuted)
		}
	})
}

// adbDeviceRows are the device's own numbers, as the poll reported them.
func adbDeviceRows(v adbView) {
	if v.DeviceErr != "" && !v.DeviceOK {
		widgets.Muted(v.DeviceErr).Style(style.FontSize(11), style.Wrap(true))
		return
	}
	if !v.DeviceOK {
		widgets.Muted(locales.AdbCollecting()).Style(style.FontSize(11))
		return
	}
	d := v.Device
	serialRow(locales.AdbModel(), d.Model, theme.Text)
	serialRow(locales.AdbAndroid(), d.Android+" · SDK "+d.SDK, theme.Text)
	serialRow(locales.AdbUptime(), adbUptime(d.Uptime), theme.Text)
	serialRow(locales.Cpu(), adbPercent(d.CPU), theme.Text)
	serialRow(locales.Memory(), fmt.Sprintf("%s / %s",
		formatBytes(float64(d.MemTotal-d.MemFree)), formatBytes(float64(d.MemTotal))), theme.Text)
	if d.DataTotal > 0 {
		serialRow(locales.AdbStorage(), fmt.Sprintf("%s / %s",
			formatBytes(float64(d.DataUsed)), formatBytes(float64(d.DataTotal))), theme.Text)
	}
	serialRow(locales.AdbProcs(), formatCount(float64(d.Procs)), theme.Text)
	bat := fmt.Sprintf("%d%%", d.Battery)
	if d.Charging {
		bat += " · " + locales.AdbCharging()
	}
	if d.BatteryTemp > 0 {
		bat += fmt.Sprintf(" · %.1f°C", d.BatteryTemp)
	}
	serialRow(locales.AdbBattery(), bat, theme.Text)
	if d.SoCTemp > 0 {
		serialRow(locales.AdbSoCTemp(), fmt.Sprintf("%.1f°C", d.SoCTemp), theme.Text)
	}
	serialRow(locales.AdbRoot(), adbYesNo(d.Root), theme.Text)
	if since := time.Since(v.DeviceAt); since > 0 && !v.DeviceAt.IsZero() {
		widgets.Muted(fmt.Sprintf(locales.AdbSampled(), adbSeconds(since))).Style(style.FontSize(10.5))
	}
}

// setLogcat starts or stops reading the device's log.
func (m *adbMeter) setLogcat(s *Session, on bool) {
	m.mu.Lock()
	m.logcat = on
	conn, ctx := m.conn, s.ctx
	if ctx == nil {
		ctx = s.ctx
	}
	m.mu.Unlock()
	if !on || conn == nil || ctx == nil {
		return
	}
	conn.WatchLogcat(ctx)
}

// setMetrics turns the collection of the device's numbers on or off.
func (m *adbMeter) setMetrics(on bool) {
	m.mu.Lock()
	m.metrics = on
	if on {
		m.devAt = time.Time{} // due at once
	}
	m.mu.Unlock()
}

// adbStateColor is the device's state as the ADB server says it: green
// when it is a device, red when it is not.
func adbStateColor(state string) style.Color {
	if state == "device" {
		return assetGreen
	}
	return assetOrange
}

// adbChannelColor is red once a channel failed, or one is left behind.
func adbChannelColor(st adb.Stats) style.Color {
	if st.Failures > 0 || st.Malformed > 0 {
		return assetRed
	}
	return theme.Text
}

// adbYesNo is a switch as the page writes it.
func adbYesNo(on bool) string {
	if on {
		return "✓"
	}
	return "—"
}

// adbVersionText is an ADB protocol version as adb writes it: 1.0.1.
func adbVersionText(v uint32) string {
	return fmt.Sprintf("%d.%d.%d", v>>24, (v>>16)&0xff, v&0xffff)
}

// adbUptime writes a device's uptime as days, hours and minutes.
func adbUptime(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	}
	return fmt.Sprintf("%dh %dm", hours, mins)
}

// adbAgo is when something last happened, or a dash before it did.
func adbAgo(at time.Time) string {
	if at.IsZero() {
		return "—"
	}
	return fmt.Sprintf(locales.SerialAgo(), adbSeconds(time.Since(at)))
}

// telnetLinkOfText is the link's colour from its words, which the ADB page
// borrows the Telnet page's.
func telnetLinkOfText(text string) telnetLink {
	switch text {
	case locales.TelnetConnected():
		return telnetLinkConnected
	case locales.StatusConnecting():
		return telnetLinkConnecting
	case locales.TelnetReadTimeout(), locales.TelnetConnectTimeout():
		return telnetLinkReadTimeout
	case locales.TelnetDisconnected():
		return telnetLinkDisconnected
	}
	return telnetLinkWriteFailed
}
