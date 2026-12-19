package app

import (
	"fmt"
	"strconv"

	"finallyshell/internal/icons"
	"finallyshell/internal/monitor"
	"finallyshell/internal/redis"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// redisPanel is the System page of a Redis tab — the side panel's own for
// the protocol, as the SSH one is —: what INFO says of the server, read
// every redisInfoPoll (redisinfo.go). The top sums it up as the SSH panel
// sums a server up, with its bars; below, every section INFO sends, the
// chosen one's fields as the key and value they are.
func (a *App) redisPanel(s *Session) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(10, 10, 8, 10), style.Gap(6)).Children(func() {
		addr := ""
		if s != nil && s.Host != nil {
			addr = s.redisOpts.Addr
			if addr == "" || s.redisOpts.Cluster {
				addr = s.Host.Target()
			}
		}
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Text("IP "+addr).Style(style.SingleLine(true), style.MinWidth(0))
			ui.Spacer()
			cp := ui.Box().Style(style.Width(16), style.Height(16), style.Align(style.Center), style.Justify(style.Center), style.Radius(4), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.Copy()).Tooltip(locales.Copy())
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if cp.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				cp.Background(theme.Text.Alpha(0.07))
			}
			cp.Children(func() {
				ui.Icon(icons.Get("copy")).Style(style.FontSize(12), style.TextColor(theme.Accent))
			})
			cp.OnClick(func() {
				defer touch()

				a.copyToClipboard(addr)
			})
		})
		switch {
		case s == nil || s.status != statusConnected:
			widgets.Muted(s.statusText())
			return
		case s.redisInfoErr != nil:
			widgets.Muted(fmt.Sprintf(locales.RedisInfoFailed(), describeError(s.redisInfoErr)))
			return
		case s.redisInfoAt.IsZero():
			widgets.Muted(locales.ReadingServerInfo())
			return
		}
		in := s.redisInfo
		// What the server is: master or replica, its Redis and its system
		// version, the clients connected, how long it has run.
		line := in.Value("Replication", "role")
		if v := in.Value("Server", "redis_version"); v != "" {
			line = joinDot(line, "Redis "+v)
		}
		if os := in.Value("Server", "os"); os != "" {
			line = joinDot(line, os)
		}
		line = joinDot(line, fmt.Sprintf(locales.RedisClientsNow(), in.Int("Clients", "connected_clients")))
		if days := in.Int("Server", "uptime_in_days"); days >= 0 {
			line = joinDot(line, locales.UptimeDays(int(days)))
		}
		widgets.Muted(line).Style(style.FontSize(11.5), style.Wrap(true))

		redisBars(in)
		redisRings(in)
		redisOpsCard(s)
		redisNetCard(s)
		redisKeysCard(in)
		ui.Button(locales.RedisBrowseKeys()).Style(style.Grow(1)).OnClick(func() {
			defer touch()

			a.openRedisKeys(s)
		})

		if len(in.Sections) == 0 {
			return
		}
		// The sections' fields are more than a narrow panel shows: the
		// button opens them, with what each field means (redisdialog.go).
		a.redisSection = a.redisSectionShown(in)
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Margin(4, 0, 0, 0)).Children(func() {
			widgets.Muted(locales.RedisSection()).Style(style.FontSize(11.5))
			ui.Button(a.redisSection).Style(style.Grow(1)).Tooltip(locales.RedisSectionsHint()).OnClick(func() {
				defer touch()

				a.openRedisSections(s, a.redisSection)
			})
		})
	})
}

// joinDot joins the parts that are not empty with a dot.
func joinDot(parts ...string) string {
	line := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		if line != "" {
			line += " · "
		}
		line += p
	}
	return line
}

// redisBars are the panel's bars, as the SSH panel's resources: the memory
// the server holds of its limit, the clients of those it takes, and how
// many of the lookups it answered from memory.
func redisBars(in redis.Info) {
	used := uint64(max(in.Int("Memory", "used_memory"), 0))
	if limit := uint64(max(in.Int("Memory", "maxmemory"), 0)); limit > 0 {
		widgets.UsageBar(locales.Memory(), ratio(used, limit), usage(used, limit), colors.mem)
	} else {
		widgets.UsageBar(locales.Memory(), 0, formatBytes(float64(used))+" / "+locales.RedisNoLimit(), colors.mem)
	}
	clients := uint64(max(in.Int("Clients", "connected_clients"), 0))
	maxClients := uint64(max(in.Int("Clients", "maxclients"), 0))
	widgets.UsageBar(locales.RedisClients(), ratio(clients, maxClients), usage(clients, maxClients), colors.cpu)

	hits, misses := in.Int("Stats", "keyspace_hits"), in.Int("Stats", "keyspace_misses")
	rate, text := 0.0, "-"
	if hits+misses > 0 {
		rate = float64(hits) / float64(hits+misses)
		text = percentText(rate)
	}
	widgets.UsageBar(locales.RedisHitRate(), rate, text, colors.disk)

	ui.Row().Style(style.Gap(10), style.Margin(2, 0, 0, 0)).Children(func() {
		widgets.Muted(fmt.Sprintf(locales.RedisOps(), in.Int("Stats", "instantaneous_ops_per_sec"))).Style(style.FontSize(11))
		widgets.Muted(fmt.Sprintf(locales.RedisKeysSum(), in.Keys())).Style(style.FontSize(11))
	})
}

// redisRings are the rings under the bars, as the SSH page's: the memory
// the server holds of its limit, the clients of those it takes, and the
// share of the lookups it answered itself.
func redisRings(in redis.Info) {
	mem := 0.0
	if limit := uint64(max(in.Int("Memory", "maxmemory"), 0)); limit > 0 {
		mem = ratio(uint64(max(in.Int("Memory", "used_memory"), 0)), limit)
	}
	clients := ratio(uint64(max(in.Int("Clients", "connected_clients"), 0)),
		uint64(max(in.Int("Clients", "maxclients"), 0)))
	hits, misses := in.Int("Stats", "keyspace_hits"), in.Int("Stats", "keyspace_misses")
	hit := 0.0
	if hits+misses > 0 {
		hit = float64(hits) / float64(hits+misses)
	}
	ui.Row().Style(style.Gap(4), style.Margin(0, 2, 0, 0)).Children(func() {
		widgets.Donut(locales.Memory(), mem, percentText(mem), colors.memRing)
		widgets.Donut(locales.RedisClients(), clients, percentText(clients), colors.cpuRing)
		widgets.Donut(locales.RedisHitRate(), hit, percentText(hit), colors.diskRing)
	})
}

// redisOpsCard is the commands the server runs, as the curve of the
// samples the panel read, with the latest and the largest.
func redisOpsCard(s *Session) {
	section(locales.RedisOpsTitle(), func() {
		widgets.Muted(graphWindow()).Style(style.FontSize(11))
	})
	ui.Row().Style(style.Gap(10), style.Margin(2, 0, 0, 0), style.Align(style.Center)).Children(func() {
		widgets.Muted(fmt.Sprintf(locales.RedisOps(),
			s.redisInfo.Int("Stats", "instantaneous_ops_per_sec"))).Style(style.FontSize(12))
		ui.Spacer()
		if peak := histPeak(s.redisOpsHist); peak > 0 {
			widgets.Muted(fmt.Sprintf(locales.NetPeak(), formatCount(peak))).Style(style.FontSize(11))
		}
	})
	widgets.Curve(monitor.HistoryLen, [][]float64{s.redisOpsHist}, []style.Color{colors.cpuRing}, 46)
}

// redisNetCard is the traffic the server read and wrote, from the totals
// INFO counts, which the panel turns into the rates of the curve.
func redisNetCard(s *Session) {
	last := func(h []float64) float64 {
		if len(h) == 0 {
			return 0
		}
		return h[len(h)-1]
	}
	section(locales.RedisNetTitle(), func() {
		widgets.Muted(graphWindow()).Style(style.FontSize(11))
	})
	ui.Row().Style(style.Gap(10), style.Margin(2, 0, 0, 0), style.Align(style.Center)).Children(func() {
		ui.Text("↓ "+formatRate(last(s.redisInHist))).Style(style.TextColor(colors.rx), style.FontSize(12), style.NoShrink(true))
		ui.Text("↑ "+formatRate(last(s.redisOutHist))).Style(style.TextColor(colors.tx), style.FontSize(12), style.NoShrink(true))
		ui.Spacer()
		if peak := histPeak(s.redisInHist, s.redisOutHist); peak > 0 {
			widgets.Muted(fmt.Sprintf(locales.NetPeak(), formatRate(peak))).Style(style.FontSize(11))
		}
	})
	widgets.Curve(monitor.HistoryLen, [][]float64{s.redisInHist, s.redisOutHist}, []style.Color{rxChart, txChart}, 46)
}

// redisKeysCard is the keys of each database, a bar for each, the fullest
// taking all of it.
func redisKeysCard(in redis.Info) {
	dbs := in.Databases()
	if len(dbs) == 0 {
		return
	}
	var most int64
	for _, db := range dbs {
		most = max(most, db.Keys)
	}
	section(locales.RedisKeysTitle(), func() {
		widgets.Muted(fmt.Sprintf(locales.RedisKeysSum(), in.Keys())).Style(style.FontSize(11))
	})
	for _, db := range dbs {
		widgets.UsageBar(db.Name, ratio(uint64(db.Keys), uint64(most)),
			fmt.Sprintf(locales.RedisKeyRow(), db.Keys, db.Expires), colors.disk)
	}
}

// formatCount is n in thousands, millions or billions, for the largest of a
// curve of counts.
func formatCount(n float64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1fB", n/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1fM", n/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.1fK", n/1e3)
	}
	return strconv.FormatInt(int64(n+0.5), 10)
}
