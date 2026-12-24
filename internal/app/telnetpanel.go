package app

import (
	"fmt"
	"net"
	"time"

	"finallyshell/internal/monitor"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// telnetPanel is the System page of a Telnet tab: the link and what the
// server negotiated, what the connection carried, the errors the socket
// saw, and the IAC commands of the stream (telnetmeter.go samples them
// once a second).
func (a *App) telnetPanel(s *Session) {
	m := a.telnetMeter(s)
	v := m.view()
	h := s.Host
	link := telnetLinkOf(s, v)
	ui.Column().Style(style.Width(style.Fill), style.Padding(10, 10, 8, 10), style.Gap(6)).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			a.hostIcon(h, 16, theme.Text)
			ui.Text(h.Title()).Style(style.FontSize(12), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			ui.Spacer()
			widgets.StatusDot(telnetLinkColor(link))
			// TODO(mygo 1.0): .TextColor(telnetLinkColor(link)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(telnetLinkText(link)).Style(style.FontSize(11), style.TextColor(telnetLinkColor(link)), style.NoShrink(true))
		})
		widgets.Muted(h.Target()).Style(style.FontSize(11), style.SingleLine(true))

		// The link: its state, where it goes, what the server negotiated,
		// and whether the heartbeat still comes back.
		section(locales.TelnetLink(), nil)
		serialRow(locales.TelnetState(), telnetLinkText(link), telnetLinkColor(link))
		remoteHost, remotePort := telnetAddrParts(v.Addr, h.AddrPort(23))
		serialRow(locales.TelnetRemote(), remoteHost, theme.Text)
		serialRow(locales.TelnetPort(), remotePort, theme.Text)
		serialPair(
			func() {
				serialRow("ECHO", telnetOptionText(v.Opts.Echo), telnetOptionColor(v.Opts.Echo))
				serialRow("LINEMODE", telnetOptionText(v.Opts.Linemode),
					telnetOptionColor(v.Opts.Linemode))
			},
			func() {
				serialRow("SGA", telnetOptionText(v.Opts.SGA), telnetOptionColor(v.Opts.SGA))
				serialRow(locales.TelnetIdle(), telnetIdle(v), telnetIdleColor(v))
			})
		serialRow(locales.TelnetHeartbeat(),
			fmt.Sprintf(locales.TelnetBeats(), v.Beats, v.BeatsOK), telnetBeatColor(v))
		serialRow(locales.TelnetLastBeat(), telnetAgo(v.LastBeatOK), theme.TextMuted)

		// The traffic: the rates of the last second, the curves, the
		// totals, and the peaks of the session.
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
				serialRow(locales.TelnetSessionTotal(),
					formatBytes(float64(v.RX+v.TX)), theme.Text)
				serialRow(locales.TelnetPeaks(),
					"↓"+formatRate(v.PeakRX)+" ↑"+formatRate(v.PeakTX), theme.Text)
			})

		// The socket's errors: the timeouts, the reset, the refusals and
		// the attempts the session needed.
		section(locales.TelnetNetErrors(), nil)
		serialPair(
			func() {
				serialCount(locales.TelnetReadTimeouts(), v.ReadTimeouts, true)
				serialCount(locales.TelnetResets(), v.ST.Resets, true)
				serialCount(locales.TelnetConnectTimeouts(), uint64(v.DialTimeouts), true)
			},
			func() {
				serialCount(locales.TelnetWriteTimeouts(), v.WriteTimeouts, true)
				serialCount(locales.TelnetRefused(), uint64(v.Refused), true)
				serialCount(locales.TelnetReconnects(), uint64(v.Reconnects), true)
			})
		halfColor := theme.Text
		if v.HalfOpens > 0 {
			halfColor = assetRed
		}
		serialRow(locales.TelnetHalfOpens(), formatCount(float64(v.HalfOpens)), halfColor)

		// The protocol: the IAC commands of the stream, what each side
		// negotiated, and the sequences a broken server sends.
		section(locales.TelnetProto(), nil)
		widgets.Muted(locales.TelnetIAC()).Style(style.FontSize(10.5))
		serialPair(
			func() {
				serialCount("NOP", v.ST.NOP, true)
				serialCount("GA", v.ST.GA, true)
				serialCount("ECHO", v.ST.Echo, true)
				serialCount("SB", v.ST.Subneg, true)
			},
			func() {
				serialCount("WILL", v.ST.WILL, true)
				serialCount("WONT", v.ST.WONT, true)
				serialCount("DO", v.ST.DO, true)
				serialCount("DONT", v.ST.DONT, true)
			})
		widgets.Muted(locales.TelnetNegoSent()).Style(style.FontSize(10.5))
		serialPair(
			func() {
				serialCount("WILL", v.ST.SentWILL, true)
				serialCount("WONT", v.ST.SentWONT, true)
			},
			func() {
				serialCount("DO", v.ST.SentDO, true)
				serialCount("DONT", v.ST.SentDONT, true)
			})
		serialPair(
			func() {
				serialCount(locales.TelnetBadIAC(), v.ST.InvalidIAC, true)
			},
			func() {
				serialCount(locales.TelnetBadSub(), v.ST.Malformed, true)
			})
	})
}

// telnetAddrParts is the far end of the connection as its address and its
// port: the address it was dialled at, or the host's while it is not
// connected.
func telnetAddrParts(addr, fallback string) (host, port string) {
	if addr == "" {
		addr = fallback
	}
	if h, p, err := net.SplitHostPort(addr); err == nil {
		return h, p
	}
	return addr, "—"
}

// telnetLinkText names the link as the row shows it.
func telnetLinkText(l telnetLink) string {
	switch l {
	case telnetLinkConnecting:
		return locales.StatusConnecting()
	case telnetLinkConnected:
		return locales.TelnetConnected()
	case telnetLinkConnectTimeout:
		return locales.TelnetConnectTimeout()
	case telnetLinkReadTimeout:
		return locales.TelnetReadTimeout()
	case telnetLinkWriteFailed:
		return locales.TelnetWriteFailed()
	}
	return locales.TelnetDisconnected()
}

// telnetLinkColor is the link's colour: green while it carries bytes, red
// once it failed or went quiet.
func telnetLinkColor(l telnetLink) style.Color {
	switch l {
	case telnetLinkConnected:
		return assetGreen
	case telnetLinkConnecting:
		return assetOrange
	case telnetLinkDisconnected:
		return theme.TextMuted
	}
	return assetRed
}

// telnetBeatColor is the heartbeat's colour: muted until one went out, red
// once one went unanswered.
func telnetBeatColor(v telnetView) style.Color {
	if v.BeatMisses > 0 || v.HalfOpen {
		return assetRed
	}
	if v.BeatsOK > 0 {
		return assetGreen
	}
	return theme.TextMuted
}

// telnetIdleColor turns red once the socket has been quiet past the point
// the page takes for a dead link.
func telnetIdleColor(v telnetView) style.Color {
	if v.HalfOpen || v.Idle > telnetIdleWarn {
		return assetRed
	}
	if v.Idle > telnetIdleWarn/2 {
		return assetOrange
	}
	return theme.TextMuted
}

// telnetIdle is how long the socket has been quiet, or a dash before it
// has waited at all.
func telnetIdle(v telnetView) string {
	if v.Idle <= 0 {
		return "—"
	}
	return fmt.Sprintf(locales.SerialAgo(), serialGap(v.Idle))
}

// telnetAgo is when something happened, or a dash before it did.
func telnetAgo(at time.Time) string {
	if at.IsZero() {
		return "—"
	}
	return fmt.Sprintf(locales.SerialAgo(), serialGap(time.Since(at)))
}
