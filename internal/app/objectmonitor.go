package app

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"finallyshell/internal/monitor"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// objectPanel is the System page of an object storage tab: whether its
// endpoint answers, how fast, what the tab's calls carried and cost, and
// what the bucket holds (objectmetrics.go).
func (a *App) objectPanel(s *Session) {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if s.status != statusConnected || s.object == nil {
		widgets.Muted(s.statusText()).Style(style.Wrap(true))
		if s.err != nil {
			ui.Text(describeError(s.err)).Style(style.FontSize(11.5), style.TextColor(theme.Danger))
		}
		return
	}
	m := s.objectMeter.snapshot()
	a.objectStatusHeader(s, m)
	objectRings(m)
	objectTraffic(m)
	objectRequests(m)
	objectLatency(m)
	objectCodes(m)
}

// objectHeader is where the storage is, and whether it answers.
func (a *App) objectStatusHeader(s *Session, m objectSnapshot) {
	c := ui.Current()
	h := s.Host
	where := ""
	if h.Object != nil && h.Object.Bucket != "" {
		where = h.Object.Bucket
	}
	if h.Object != nil && h.Object.LocalPath != "" {
		where = h.Object.LocalPath
	}
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		ui.Text(where).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true), style.MinWidth(0), style.Shrink(1)).Tooltip(where)
		ui.Spacer()
		widgets.IconButton("copy", locales.CopyPath()).OnClick(func() {
			defer touch()

			c.WriteClipboard(where)
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if widgets.IconButton("refresh-cw", locales.Refresh()).Clicked() && s.ctx != nil {
			a.probeObject(s, s.ctx, s.object)
		}
	})
	ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Margin(2, 0, 0, 0)).Children(func() {
		dot := theme.TextMuted
		state := locales.ObjectOffline()
		switch m.probeState {
		case "online":
			dot, state = theme.Success, locales.ObjectOnline()
		case "denied":
			dot, state = theme.Warning, locales.ObjectDenied()
		case "timeout":
			dot, state = theme.Warning, locales.ObjectTimeout()
		case "":
			state = locales.ObjectProbing()
		}
		widgets.StatusDot(dot)
		ui.Text(state).Style(style.FontSize(11.5))
		if m.probeLat > 0 && m.probeState != "timeout" {
			widgets.Muted(fmt.Sprintf(locales.ObjectProbeLatency(), m.probeLat.Round(time.Millisecond))).Style(style.FontSize(11))
		}
		ui.Spacer()
		if !m.probeAt.IsZero() {
			widgets.Muted(m.probeAt.Format("15:04:05")).Style(style.FontSize(10.5))
		}
	})
	if m.probeErr != nil && m.probeState != "online" && m.probeState != "denied" {
		widgets.Muted(describeError(m.probeErr)).Style(style.FontSize(10.5), style.SingleLine(true)).
			Tooltip(describeError(m.probeErr))
	}
	widgets.Muted(s.object.Kind()).Style(style.FontSize(11))
}

// objectRings are the share of the calls that worked, and the samples the
// page has seen.
func objectRings(m objectSnapshot) {
	total := m.ok + m.failed
	rate := 0.0
	if total > 0 {
		rate = float64(m.ok) / float64(total)
	}
	text := "-"
	if total > 0 {
		text = percentText(rate)
	}
	ui.Row().Style(style.Gap(6), style.Margin(2, 2, 0, 0), style.Align(style.Center)).Children(func() {
		widgets.Donut(locales.ObjectSuccess(), rate, text, colors.cpuRing)
		ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
			ui.Row().Children(func() {
				ui.Text(locales.ObjectOkCalls()).Style(style.FontSize(11))
				ui.Spacer()
				ui.Text(formatCount(float64(m.ok))).Style(style.FontSize(11), style.TextColor(theme.Success))
			})
			ui.Row().Children(func() {
				ui.Text(locales.ObjectFailed()).Style(style.FontSize(11))
				ui.Spacer()
				ui.Textf("%s · %s", formatCount(float64(m.failed)),
					fmt.Sprintf(locales.ObjectTimeoutCalls(), m.timeouts)).
					Style(style.FontSize(11), style.TextColor(theme.Danger))
			})
		})
	})
}

// objectTraffic is what the tab read and wrote, now and today.
func objectTraffic(m objectSnapshot) {
	last := func(h []float64) float64 {
		if len(h) == 0 {
			return 0
		}
		return h[len(h)-1]
	}
	section(locales.ObjectTraffic(), func() {
		widgets.Muted(fmt.Sprintf(locales.ObjectToday(), formatSize(int64(m.todayIn)), formatSize(int64(m.todayOut)))).Style(style.FontSize(10.5))
	})
	ui.Row().Style(style.Gap(10), style.Margin(2, 0, 0, 0), style.Align(style.Center)).Children(func() {
		ui.Text("↓ "+formatRate(last(m.inRate))).Style(style.TextColor(colors.rx), style.FontSize(12), style.NoShrink(true))
		ui.Text("↑ "+formatRate(last(m.outRate))).Style(style.TextColor(colors.tx), style.FontSize(12), style.NoShrink(true))
		ui.Spacer()
		if peak := histPeak(m.inRate, m.outRate); peak > 0 {
			widgets.Muted(fmt.Sprintf(locales.NetPeak(), formatRate(peak))).Style(style.FontSize(11))
		}
	})
	widgets.Curve(monitor.HistoryLen, [][]float64{m.inRate, m.outRate}, []style.Color{rxChart, txChart}, 46)
}

// objectRequests is the calls a second of each verb, and how many there
// were.
func objectRequests(m objectSnapshot) {
	verbs := []string{"Put", "Get", "List", "Delete"}
	var most float64
	counts := map[string]int64{}
	for _, verb := range verbs {
		counts[verb] = m.count(verb)
		if h := m.qps[verb]; len(h) > 0 && h[len(h)-1] > most {
			most = h[len(h)-1]
		}
	}
	section(locales.ObjectRequests(), func() {
		widgets.Muted(graphWindow()).Style(style.FontSize(10.5))
	})
	for _, verb := range verbs {
		now := 0.0
		if h := m.qps[verb]; len(h) > 0 {
			now = h[len(h)-1]
		}
		text := fmt.Sprintf("%s/s · %s", formatQPS(now), fmt.Sprintf(locales.ObjectCalls(), counts[verb]))
		widgets.UsageBar(verb, ratio64(now, most), text, colors.disk)
	}
}

// objectLatency is the end-to-end time of each verb, at the fiftieth, the
// ninetieth and the ninety-ninth percentile of its calls.
func objectLatency(m objectSnapshot) {
	verbs := []string{"Put", "Get", "List", "Delete"}
	section(locales.ObjectLatency(), func() {
		widgets.Muted(graphWindow()).Style(style.FontSize(10.5))
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(46), style.Height(1))
		ui.Spacer()
		for _, p := range []string{"P50", "P90", "P99"} {
			widgets.Muted(p).Style(style.FontSize(10.5), style.Width(56), style.NoShrink(true))
		}
	})
	for _, verb := range verbs {
		p50, p90, p99 := objectPercentiles(m.latency(verb))
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(verb).Style(style.FontSize(11), style.Width(46), style.NoShrink(true))
			ui.Spacer()
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, d := range []time.Duration{p50, p90, p99} {
				text := "—"
				if d > 0 {
					text = d.Round(time.Millisecond).String()
				}
				ui.Text(text).Style(style.FontSize(11), style.Width(56), style.NoShrink(true))
			}
		})
	}
}

// objectCodes counts the answers by their status, and the requests that
// never got one.
func objectCodes(m objectSnapshot) {
	codes := []int{200, 401, 403, 404, 500}
	var total int64 = m.timeouts
	shown := map[string]int64{locales.ObjectTimeout(): m.timeouts}
	for _, code := range codes {
		n := m.codes[code]
		total += n
		if n > 0 {
			shown[strconv.Itoa(code)] = n
		}
	}
	if total == 0 {
		section(locales.ObjectCodes(), func() {})
		widgets.Muted(locales.ObjectNoSamples()).Style(style.FontSize(11))
		return
	}
	keys := make([]string, 0, len(shown))
	for k, n := range shown {
		if n > 0 || k == locales.ObjectTimeout() {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return shown[keys[i]] > shown[keys[j]] })
	section(locales.ObjectCodes(), func() {
		widgets.Muted(fmt.Sprintf(locales.ObjectCalls(), total)).Style(style.FontSize(10.5))
	})
	for _, k := range keys {
		n := shown[k]
		color := colors.disk
		switch k {
		case "200":
			color = theme.Success
		case "401", "403":
			color = theme.Warning
		case "404", "500":
			color = theme.Danger
		case locales.ObjectTimeout():
			color = theme.Danger
		}
		widgets.UsageBar(k, ratio64(float64(n), float64(total)), formatCount(float64(n)), color)
	}
}

// objectPercentiles are the latencies at p50, p90 and p99, of the calls
// kept.
func objectPercentiles(lat []time.Duration) (p50, p90, p99 time.Duration) {
	if len(lat) == 0 {
		return 0, 0, 0
	}
	sorted := append([]time.Duration(nil), lat...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	at := func(p float64) time.Duration {
		i := int(float64(len(sorted)-1) * p)
		return sorted[i]
	}
	return at(0.50), at(0.90), at(0.99)
}

// ratio64 is n of most, 0 when most is 0.
func ratio64(n, most float64) float64 {
	if most <= 0 {
		return 0
	}
	return n / most
}

// formatQPS writes calls a second with one decimal when it is small.
func formatQPS(v float64) string {
	if v >= 100 {
		return strconv.FormatInt(int64(v+0.5), 10)
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}
