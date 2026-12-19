package app

import (
	"fmt"
	"time"

	"finallyshell/internal/monitor"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// serialPanel is the System page of a serial tab: the line's link and pins,
// what the port carried and how fast, the errors the line and the app saw,
// the buffers, the frames' timing, and the lines the device printed
// (serialmeter.go samples them once a second).
func (a *App) serialPanel(s *Session) {
	m := a.serialMeter(s)
	v := m.view()
	h := s.Host
	ui.Column().Style(style.Width(style.Fill), style.Padding(10, 10, 8, 10), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			a.hostIcon(h, 16, theme.Text)
			ui.Text(h.Title()).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			ui.Spacer()
			widgets.StatusDot(serialStatusColor(s))
			// TODO(mygo 1.0): .TextColor(serialStatusColor(s)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(s.statusText()).Style(style.FontSize(11), style.TextColor(serialStatusColor(s)), style.NoShrink(true))
		})
		st := h.SerialPort()
		widgets.Muted(fmt.Sprintf("%s · %d %d %s %s", h.Target(), st.Baud, st.DataBits, st.Parity, st.StopBits)).
			Style(style.FontSize(11), style.SingleLine(true))

		// The link: the state, the line's settings, the output pins the
		// app raises, and the input pins the device does.
		section(locales.SerialLink(), nil)
		serialRow(locales.SerialStatus(), s.statusText(), serialStatusColor(s))
		serialRow(locales.SerialLineState(), serialLineState(v), serialLineStateColor(v))
		serialRow(locales.SerialLine(), fmt.Sprintf("%d %d %s %s",
			st.Baud, st.DataBits, st.Parity, st.StopBits), theme.TextMuted)
		ui.Row().Style(style.Gap(6)).Children(func() {
			a.serialPinToggle(m, locales.SerialDTR(), v.DTR, m.setDTR)
			a.serialPinToggle(m, locales.SerialRTS(), v.RTS, m.setRTS)
		})
		serialPair(
			func() {
				serialModemPin(locales.SerialDSR(), v.Bits.DSR, v.BitsOK)
				serialModemPin(locales.SerialDCD(), v.Bits.DCD, v.BitsOK)
			},
			func() {
				serialModemPin(locales.SerialCTS(), v.Bits.CTS, v.BitsOK)
				serialModemPin(locales.SerialRI(), v.Bits.RI, v.BitsOK)
			})

		// The traffic: the rates of the last second, the curves, and the
		// totals the port and the day have carried.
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
				serialRow("↓ "+locales.SerialToday(), formatBytes(float64(v.DayRX)), theme.Text)
			},
			func() {
				serialRow("↑ "+locales.SerialTotal(), formatBytes(float64(v.TX)), colors.tx)
				serialRow("↑ "+locales.SerialToday(), formatBytes(float64(v.DayTX)), theme.Text)
			})

		// The errors: the line's, which the driver counts, and the app's.
		section(locales.SerialErrors(), func() {
			if !v.ErrsOK {
				widgets.Muted(locales.SerialNoCounts()).Style(style.FontSize(11))
			}
		})
		serialPair(
			func() {
				serialCount(locales.SerialFrameErr(), v.FrameErr, v.ErrsOK)
				serialCount(locales.SerialOverrunErr(), v.OverrunErr, v.ErrsOK)
				serialCount(locales.SerialReadErr(), v.ReadErrs, true)
			},
			func() {
				serialCount(locales.SerialParityErr(), v.ParityErr, v.ErrsOK)
				serialCount(locales.SerialBreakErr(), v.BreakErr, v.ErrsOK)
				serialCount(locales.SerialDrops(), v.Drops, true)
			})

		// The buffers: the driver's two, and the queue the app writes
		// through.
		section(locales.SerialBuffers(), nil)
		serialPair(
			func() {
				serialRow(locales.SerialInQueue(), serialQueue(v.InQueue, v.QueuesOK), theme.Text)
			},
			func() {
				serialRow(locales.SerialOutQueue(), serialQueue(v.OutQueue, v.QueuesOK), theme.Text)
			})
		serialRow(locales.SerialPending(), fmt.Sprintf("%d · %s",
			v.PendingChunks, formatBytes(float64(v.PendingBytes))), theme.Text)
		serialRow(locales.SerialQueueAlert(), serialAlert(v), serialAlertColor(v))

		// The timing: how the frames came, and how long the device has been
		// quiet.
		section(locales.SerialTiming(), nil)
		serialPair(
			func() {
				serialRow(locales.SerialLastGap(), serialGap(v.LastGap), theme.Text)
				serialRow(locales.SerialMaxGap(), serialGap(v.MaxGap), theme.Text)
				serialRow(locales.SerialMaxFrame(), serialBytes(v.MaxFrame), theme.Text)
			},
			func() {
				serialRow(locales.SerialAvgGap(), serialGap(v.AvgGap), theme.Text)
				serialRow(locales.SerialAvgFrame(), serialBytes(v.AvgFrame), theme.Text)
			})
		serialRow(locales.SerialLastFrame(), serialIdle(v), serialIdleColor(v))

		// The lines: how many the device printed, the one it is still
		// printing, and the words of a crash in them.
		section(locales.SerialParse(), nil)
		serialPair(
			func() {
				serialRow(locales.SerialFrames(), formatCount(float64(v.Frames)), theme.Text)
				serialRow(locales.SerialTail(), serialBytes(v.Tail), theme.Text)
			},
			func() {
				serialRow(locales.SerialLines(), formatCount(float64(v.Lines)), theme.Text)
				on := v.Scan
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if checkbox(&on, locales.SerialScan()).Style(style.FontSize(11)).Changed() {
					m.scan.Store(on)
				}
			})
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			for i, kw := range []string{"panic", "crash", "error"} {
				color := theme.TextMuted
				if v.Keywords[i] > 0 {
					color = assetRed
				}
				ui.Textf("%s %d", kw, v.Keywords[i]).Style(style.FontSize(11), style.TextColor(color), style.NoShrink(true))
			}
		})
	})
}

// serialRow is a label and its value, the value at the end of the line.
func serialRow(label, value string, color style.Color) {
	ui.Row().Style(style.Gap(6)).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.NoShrink(true), style.SingleLine(true))
		ui.Spacer()
		ui.Text(value).Style(style.FontSize(11.5), style.TextColor(color), style.SingleLine(true), style.MinWidth(0))
	})
}

// serialPair is two columns of rows side by side, so that the narrow panel
// holds more of them.
func serialPair(left, right func()) {
	ui.Row().Style(style.Gap(12)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(left)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2)).Children(right)
	})
}

// serialPinToggle is an output pin the app raises and lowers: DTR resets
// many boards, RTS holds the line of others.
func (a *App) serialPinToggle(m *serialMeter, label string, on bool, set func(bool) error) {
	ui.Button(label+" "+serialOnOff(on)).Style(style.FontSize(10), style.NoShrink(true)).
		Tooltip(locales.SerialPinHint()).OnClick(func() {
		defer touch()

		if err := set(!on); err != nil {
			a.notify(describeError(err))
		}
		a.redraw()
	})
}

// serialModemPin is an input pin of the line: the ones a device or a modem
// raises.
func serialModemPin(label string, on, known bool) {
	ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
		if !known {
			ui.Text(label+" —").Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.SingleLine(true))
			return
		}
		color := theme.TextMuted
		if on {
			color = assetGreen
		}
		widgets.StatusDot(color)
		ui.Text(label+" "+serialOnOff(on)).Style(style.FontSize(11), style.TextColor(color), style.SingleLine(true))
	})
}

// serialLineState is what the driver's error counters say of the line: a
// dash where it does not report them, the errors once it has, and OK while
// it has none.
func serialLineState(v serialView) string {
	if !v.ErrsOK {
		return "—"
	}
	if v.FrameErr+v.ParityErr+v.OverrunErr+v.BreakErr > 0 {
		return locales.SerialErrors()
	}
	return locales.SerialLineOK()
}

// serialLineStateColor is red once the line has seen an error.
func serialLineStateColor(v serialView) style.Color {
	if v.ErrsOK && v.FrameErr+v.ParityErr+v.OverrunErr+v.BreakErr > 0 {
		return assetRed
	}
	return theme.TextMuted
}

// serialCount is an error counter: red once it has counted anything.
func serialCount(label string, n uint64, known bool) {
	if !known {
		serialRow(label, "—", theme.TextMuted)
		return
	}
	color := theme.Text
	if n > 0 {
		color = assetRed
	}
	serialRow(label, formatCount(float64(n)), color)
}

// serialStatusColor is the state's colour, as the session row shows it.
func serialStatusColor(s *Session) style.Color {
	switch s.status {
	case statusConnected:
		return assetGreen
	case statusFailed:
		return assetRed
	}
	return assetOrange
}

// serialOnOff is a pin's level as the page names it.
func serialOnOff(on bool) string {
	if on {
		return locales.SerialHigh()
	}
	return locales.SerialLow()
}

// serialGap is a gap between frames: milliseconds under a second, seconds
// over it, and a dash before there was one.
func serialGap(d time.Duration) string {
	switch {
	case d <= 0:
		return "—"
	case d < time.Second:
		return d.Round(time.Millisecond).String()
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

// serialBytes is a frame's size.
func serialBytes(n int) string {
	if n <= 0 {
		return "—"
	}
	return formatBytes(float64(n))
}

// serialQueue is what a driver's buffer holds, or a dash where the system
// does not report it.
func serialQueue(n int, known bool) string {
	if !known {
		return "—"
	}
	return formatBytes(float64(n))
}

// serialAlert says whether the buffers are backing up: the driver's read
// queue full, writes queueing because the device is not taking them, or a
// write already dropped.
func serialAlert(v serialView) string {
	if v.InQueue >= serialInQueueWarn || v.PendingBytes >= serialPendingWarn || v.Drops > 0 {
		return locales.SerialQueueBacklog()
	}
	return locales.SerialQueueOK()
}

// serialAlertColor is the alert's colour: red while it holds.
func serialAlertColor(v serialView) style.Color {
	if v.InQueue >= serialInQueueWarn || v.PendingBytes >= serialPendingWarn || v.Drops > 0 {
		return assetRed
	}
	return theme.TextMuted
}

// serialIdle is how long the device has been quiet, and whether that is
// past the point of a stopped one.
func serialIdle(v serialView) string {
	if v.LastFrame.IsZero() {
		return "—"
	}
	d := time.Since(v.LastFrame)
	if d > serialIdleWarn {
		return fmt.Sprintf(locales.SerialQuiet(), serialGap(d))
	}
	return fmt.Sprintf(locales.SerialAgo(), serialGap(d))
}

// serialIdleColor is red once the device has stopped sending.
func serialIdleColor(v serialView) style.Color {
	if !v.LastFrame.IsZero() && time.Since(v.LastFrame) > serialIdleWarn {
		return assetRed
	}
	return theme.TextMuted
}
