package app

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"finallyshell/internal/config"
	"finallyshell/internal/record"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The assets window: the saved connections and the sessions counted, as
// QuickTerm's dashboard does on the tablet. It is a plugin of the plugin
// center, pinned to the row of session tabs by default (plugins.go), and
// counts afresh on every frame.
//
// The counts of logins and commands are kept a day at a time in
// asset_stats.json (config.AssetStatsFile): the logins that worked and
// those that did not, the commands sent, and the risky ones.

// assetsWeeks is how many weeks the activity grid covers.
const assetsWeeks = 30

// The ranges of the window's counts, as the buttons name them.
const (
	assetRangeRun  = "run"
	assetRange3d   = "3d"
	assetRange7d   = "7d"
	assetRange15d  = "15d"
	assetRange30d  = "30d"
	assetRangeAll  = "all"
	assetRangeDays = 180
)

var assetRanges = []struct {
	id    string
	label func() string
}{
	{assetRangeRun, locales.AssetsRangeRun},
	{assetRange3d, locales.AssetsRange3d},
	{assetRange7d, locales.AssetsRange7d},
	{assetRange15d, locales.AssetsRange15d},
	{assetRange30d, locales.AssetsRange30d},
	{assetRangeAll, locales.AssetsRangeAll},
}

// assetTotals are a range's counts.
type assetTotals struct {
	login, fail, cmd, risk int
}

// assetWindow is everything the window draws, counted at the frame.
type assetWindow struct {
	assets     int
	online     int
	connecting int
	failed     int
	closed     int

	never  int
	recent int

	authPassword int
	authKey      int
	authAgent    int

	available   int
	unknown     int
	unavailable int

	assetTotals
	recordings int

	// protocols is the ring of the ways the assets are reached.
	protocols []assetSlice

	// heat is the commands a day, the oldest week first, Monday first
	// within a week.
	heat    [assetsWeeks][7]int
	heatMax int
}

// assetWindowAt counts the connections, the sessions and the ranges at now.
func (a *App) assetWindowAt(now time.Time) assetWindow {
	var st assetWindow
	today := startOfDay(now)
	weekStart := startOfWeek(today)
	protos := map[string]int{}
	for _, h := range a.hosts.Live() {
		st.assets++
		protos[assetProtocolOf(h)]++
		switch h.Auth {
		case config.AuthKey:
			st.authKey++
		case config.AuthAgent:
			st.authAgent++
		default:
			st.authPassword++
		}
		if h.LastConnectedAt.IsZero() {
			st.never++
		} else if now.Sub(h.LastConnectedAt) <= 7*24*time.Hour {
			st.recent++
		}
		// The health is the last thing known of the host: a connection
		// that worked, one that failed, or nothing tried yet.
		switch {
		case h.LastConnectedAt.IsZero() && h.LastFailedAt.IsZero():
			st.unknown++
		case h.LastFailedAt.After(h.LastConnectedAt):
			st.unavailable++
		default:
			st.available++
		}
	}
	st.protocols = assetProtocolSlices(protos)
	for _, s := range a.sessions {
		if s.Host == nil {
			continue
		}
		switch s.status {
		case statusConnected:
			st.online++
		case statusConnecting:
			st.connecting++
		case statusFailed:
			st.failed++
		default:
			st.closed++
		}
	}
	st.assetTotals = a.assetTotalsAt(now, a.assetRange)
	st.recordings = a.assetRecordingCount(now, a.assetRange)
	st.heat = a.assetHeat(today, weekStart)
	for _, week := range st.heat {
		for _, n := range week {
			if n > st.heatMax {
				st.heatMax = n
			}
		}
	}
	return st
}

// assetTotalsAt adds the days a range covers, today's included.
func (a *App) assetTotalsAt(now time.Time, rng string) assetTotals {
	if rng == assetRangeRun {
		return a.assetRun
	}
	from := assetRangeFrom(now, rng)
	var t assetTotals
	for _, d := range a.assetDays {
		if from != "" && d.Day < from {
			continue
		}
		t.login += d.Login
		t.fail += d.LoginFail
		t.cmd += d.Cmd
		t.risk += d.Risk
	}
	return t
}

// assetRangeFrom is the first day a range counts, as a day key; empty for
// every day kept, and for this run, which the days do not hold.
func assetRangeFrom(now time.Time, rng string) string {
	days := 0
	switch rng {
	case assetRange3d:
		days = 3
	case assetRange7d:
		days = 7
	case assetRange15d:
		days = 15
	case assetRange30d:
		days = 30
	}
	if days <= 0 {
		return ""
	}
	return config.DayKey(now.AddDate(0, 0, -(days - 1)))
}

// recCountCache is the transcripts of each day, as the assets window counts
// them: it is read again every recCountAfter, as the window counts on each
// frame and walking the folder that often is too much. run is the
// transcripts this run started.
type recCountCache struct {
	at   time.Time
	days map[string]int
	run  int
}

// recCountAfter is how long the transcripts' counts are kept before their
// folder is read again.
const recCountAfter = 2 * time.Second

// assetRecordingCount is how many transcripts the range covers: the ones
// this run started for "run", the files of its days otherwise. A file
// belongs to the day its folder names, or to the day it was written when
// the folder is not one.
func (a *App) assetRecordingCount(now time.Time, rng string) int {
	if rng == assetRangeRun {
		return a.assetRecs.run
	}
	days := a.recordingDays(now)
	from := assetRangeFrom(now, rng)
	today := config.DayKey(now)
	n := 0
	for day, count := range days {
		if day > today || (from != "" && day < from) {
			continue
		}
		n += count
	}
	return n
}

// recordingDays reads the transcripts' folder, by day.
func (a *App) recordingDays(now time.Time) map[string]int {
	if a.assetRecs.days != nil && now.Sub(a.assetRecs.at) < recCountAfter {
		return a.assetRecs.days
	}
	days := map[string]int{}
	_ = filepath.WalkDir(record.Dir(config.Dir()), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".log") {
			return nil
		}
		day := filepath.Base(filepath.Dir(path))
		if _, perr := time.ParseInLocation("2006-01-02", day, now.Location()); perr != nil {
			info, ierr := d.Info()
			if ierr != nil {
				return nil
			}
			day = config.DayKey(info.ModTime())
		}
		days[day]++
		return nil
	})
	a.assetRecs.at, a.assetRecs.days = now, days
	return days
}

// assetProtocols are the ways an asset is reached, as the protocol card
// names and colors them, in the card's order.
var assetProtocols = []struct {
	id    string
	label func() string
	color style.Color
}{
	{"ssh", locales.AssetsSsh, assetBlue},
	{"sftp", func() string { return "SFTP" }, assetBlue},
	{"telnet", locales.ProtocolTelnet, assetCyan},
	{"serial", locales.ProtocolSerial, assetOrange},
	{"adb", locales.ProtocolADB, assetGreen},
	{"rdp", locales.ProtocolRDP, assetPurple},
	{"vnc", locales.ProtocolVNC, assetPink},
	{"redis", locales.ProtocolRedis, assetLime},
	{"database", locales.ProtocolDatabase, assetIndigo},
	{"object", locales.ProtocolObject, assetTeal},
	{"wsl", locales.ProtocolWSL, assetYellow},
}

// assetProtocolOf is the family h belongs to: every database engine is
// "database", whatever it speaks, and a host with no protocol is SSH.
func assetProtocolOf(h *config.Host) string {
	switch {
	case h.IsDatabase():
		return "database"
	case h.IsSFTP():
		return "sftp"
	case h.IsObject():
		return "object"
	case h.IsRedis():
		return "redis"
	case h.IsRDP():
		return "rdp"
	case h.IsVNC():
		return "vnc"
	case h.IsADB():
		return "adb"
	case h.IsSerial():
		return "serial"
	case h.IsTelnet():
		return "telnet"
	case h.IsWSL():
		return "wsl"
	}
	return "ssh"
}

// assetProtocolSlices is the protocol card's ring: the families that have
// an asset, in the card's order.
func assetProtocolSlices(counts map[string]int) []assetSlice {
	var slices []assetSlice
	for _, p := range assetProtocols {
		if n := counts[p.id]; n > 0 {
			slices = append(slices, assetSlice{n: n, color: p.color, label: p.label()})
		}
	}
	return slices
}

// assetHeat puts the commands of the days kept on the grid: the last week
// is this one, and a row is a day from Monday.
func (a *App) assetHeat(today, weekStart time.Time) [assetsWeeks][7]int {
	var heat [assetsWeeks][7]int
	for _, d := range a.assetDays {
		day, err := time.ParseInLocation("2006-01-02", d.Day, today.Location())
		if err != nil || day.After(today) || d.Cmd == 0 {
			continue
		}
		weeksAgo := int(weekStart.Sub(startOfWeek(day)).Hours() / (24 * 7))
		if weeksAgo < 0 || weeksAgo >= assetsWeeks {
			continue
		}
		heat[assetsWeeks-1-weeksAgo][(int(day.Weekday())+6)%7] += d.Cmd
	}
	return heat
}

// startOfDay is t at midnight, in its own zone.
func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// startOfWeek is the Monday of t's week, at midnight.
func startOfWeek(t time.Time) time.Time {
	d := startOfDay(t)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// assetAdd counts what happened now, and keeps the day.
func (a *App) assetAdd(login, fail, cmd, risk int) {
	a.assetRun.login += login
	a.assetRun.fail += fail
	a.assetRun.cmd += cmd
	a.assetRun.risk += risk
	key := config.DayKey(time.Now())
	last := len(a.assetDays) - 1
	if last < 0 || a.assetDays[last].Day != key {
		a.assetDays = append(a.assetDays, config.AssetDay{Day: key})
		last++
	}
	a.assetDays[last].Login += login
	a.assetDays[last].LoginFail += fail
	a.assetDays[last].Cmd += cmd
	a.assetDays[last].Risk += risk
	if len(a.assetDays) > assetRangeDays {
		a.assetDays = a.assetDays[len(a.assetDays)-assetRangeDays:]
	}
	_ = config.SaveAssetStats(a.assetDays) // the next frame counts them again
}

// assetLogin counts a login that worked, or one that did not; a failure is
// noted on the host too, so the window's health knows the last thing that
// happened to it.
func (a *App) assetLogin(h *config.Host, ok bool) {
	if ok {
		a.assetAdd(1, 0, 0, 0)
		return
	}
	if h != nil && a.hosts.MarkFailed(h.ID, time.Now()) {
		a.saveHosts(a.hosts)
	}
	a.assetAdd(0, 1, 0, 0)
}

// assetCommand counts a command sent whole, from the command bar or a quick
// command.
func (a *App) assetCommand(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	risk := 0
	if a.risky(line) { // the danger rules decide it (danger.go)
		risk = 1
	}
	a.assetAdd(0, 0, 1, risk)
}

// assetKey follows the keys typed in s's terminal, so that Enter counts the
// command, and Ctrl+C, Ctrl+U and Backspace empty it.
func (a *App) assetKey(s *Session, mods ui.Modifiers, key ui.Key) {
	switch {
	case mods == 0 && key == ui.KeyEnter:
		line := strings.TrimSpace(s.cmdLine)
		s.cmdLine, s.cmdEdited = "", false
		if line != "" {
			a.recordCommand(s, line)
			a.assetCommand(line)
		}
	case mods == ui.Ctrl && (key == ui.KeyC || key == ui.KeyU):
		s.cmdLine, s.cmdEdited = "", false
	case mods == 0 && key == ui.KeyBackspace:
		if n := len(s.cmdLine); n > 0 {
			s.cmdLine = s.cmdLine[:n-1]
		}
	case movingKey(key):
		// The line went through the arrows: what is tracked from here on is
		// no longer what the shell has (dangerguard.go).
		s.cmdEdited = true
	default:
		if mods == 0 {
			if ch, ok := keyChar(key); ok && len(s.cmdLine) < 512 {
				s.cmdLine += ch
			}
		}
	}
}

// keyChar is the character a key types without a modifier, as the app maps
// the keys it needs for the command count.
func keyChar(key ui.Key) (string, bool) {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('a' + key - ui.KeyA)), true
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0)), true
	}
	switch key {
	case ui.KeySpace:
		return " ", true
	case ui.KeyMinus:
		return "-", true
	case ui.KeyEqual:
		return "=", true
	case ui.KeyPeriod:
		return ".", true
	case ui.KeyComma:
		return ",", true
	case ui.KeySlash:
		return "/", true
	case ui.KeySemicolon:
		return ";", true
	case ui.KeyQuote:
		return "'", true
	}
	return "", false
}

// movingKey tells whether a key moves about the line instead of typing into
// it, which leaves the tracked line unlike the shell's.
func movingKey(key ui.Key) bool {
	switch key {
	case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd, ui.KeyDelete:
		return true
	}
	return false
}

// resetAssetStats empties the counts, the days kept and this run's.
func (a *App) resetAssetStats() {
	a.assetRun = assetTotals{}
	a.assetDays = nil
	a.assetRecs = recCountCache{}
	_ = config.SaveAssetStats(nil)
}

// assetsWindow is the assets window's spec: it opens over the main window
// as the options do.
var assetsWindow = WindowSpec{
	Kind:      WindowAssets,
	Title:     locales.AssetsTitle,
	Width:     1000,
	Height:    740,
	MinWidth:  820,
	MinHeight: 520,
}

// openAssets opens the assets window, or brings it to the front.
func (a *App) openAssets() { a.openWindow(assetsWindow, a.assetsView) }

// assetsView is the window: the ranges, the counts, the cards and the grid.
func (a *App) assetsView() {
	st := a.assetWindowAt(time.Now())
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(12, 14, 12, 14), style.Gap(10)).Children(func() {
		a.assetsHeader()
		// The cards keep their own heights, and the window scrolls when
		// they are taller than it: a squeezed card would draw its grid or
		// its note past its border.
		scrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				a.assetCounts(st)
				a.assetCards(st)
				assetHeatCard(st)
			})
		})
	})
}

// assetsHeader is the title, the ranges and reset; the window's own title
// bar closes it.
func (a *App) assetsHeader() {
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		ui.Text(locales.AssetsTitle()).Style(style.FontSize(18), style.FontWeight(700))
		ui.Spacer()
		ui.Text(locales.AssetsRange()).Style(style.FontSize(11), style.TextColor(theme.TextMuted))
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, r := range assetRanges {
			id := r.id
			if id == a.assetRange {
				ui.PrimaryButton(r.label())
				continue
			}
			// TODO(mygo 1.0): this handler changes a.assetRange, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(r.label()).OnClick(func() {
				defer touch()

				a.assetRange = id
			})
		}
		ui.Button(locales.AssetsReset()).OnClick(func() {
			defer touch()

			a.resetAssetStats()
		})
	})
}

// assetCounts is the row of six counts: the connections and the sessions,
// and the range's logins and commands.
func (a *App) assetCounts(st assetWindow) {
	items := []struct {
		label string
		value int
	}{
		{locales.AssetsTotal(), st.assets},
		{locales.AssetsOnline(), st.online},
		{locales.AssetsRecordings(), st.recordings},
		{locales.AssetsCommands(), st.cmd},
		{locales.AssetsLoginOK(), st.login},
		{locales.AssetsLoginFail(), st.fail},
	}
	ui.Column().Style(style.Gap(8)).Children(func() {
		for i := 0; i < len(items); i += 3 {
			row := items[i:min(i+3, len(items))]
			ui.Row().Style(style.Gap(8)).Children(func() {
				for _, it := range row {
					ui.Column().Style(style.Basis(0), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(2), style.Padding(10, 12, 10, 12), style.Radius(8), style.BorderWidth(1), style.BorderColor(theme.Border)).Children(func() {
						ui.Text(strconv.Itoa(it.value)).Style(style.FontSize(19), style.FontWeight(700))
						ui.Text(it.label).Style(style.FontSize(11), style.TextColor(theme.TextMuted), style.SingleLine(true), style.MinWidth(0))
					})
				}
			})
		}
	})
}

// assetSlice is a part of a ring.
type assetSlice struct {
	n     int
	color style.Color
	label string
}

// assetCards is the two rows of three cards: the protocols, the health and
// the sessions, then the risky commands, the logins and the scale.
func (a *App) assetCards(st assetWindow) {
	ui.Row().Style(style.Gap(8)).Children(func() {
		assetRing(locales.AssetsProtocols(), st.protocols)
		assetBarCard(locales.AssetsHealth(), []assetBar{
			{label: locales.AssetsAvailable(), n: st.available, color: assetGreen},
			{label: locales.AssetsUnavailable(), n: st.unavailable, color: assetRed},
			{label: locales.AssetsUnknown(), n: st.unknown, color: assetOrange},
		})
		assetRing(locales.AssetsSessions(), []assetSlice{
			{n: st.online, color: assetGreen, label: locales.AssetsOnline()},
			{n: st.connecting, color: assetOrange, label: locales.StatusConnecting()},
			{n: st.closed, color: assetBlue, label: locales.AssetsOffline()},
			{n: st.failed, color: assetRed, label: locales.StatusFailed()},
		})
	})
	ui.Row().Style(style.Gap(8)).Children(func() {
		assetBarCard(locales.AssetsCmdRisk(), []assetBar{
			{label: locales.AssetsNormal(), n: st.cmd - st.risk, color: assetGreen},
			{label: locales.AssetsRisky(), n: st.risk, color: assetRed},
		})
		assetRing(locales.AssetsLogins(), []assetSlice{
			{n: st.login, color: assetGreen, label: locales.AssetsSuccess()},
			{n: st.fail, color: assetRed, label: locales.AssetsFailed()},
		})
		assetBarCard(locales.AssetsScale(), []assetBar{
			{label: locales.AssetsCommands(), n: st.cmd, color: assetOrange},
			{label: locales.AssetsRecordings(), n: st.recordings, color: assetPurple},
			{label: locales.AssetsOnline(), n: st.online, color: assetCyan},
			{label: locales.AssetsTotal(), n: st.assets, color: assetBlue},
		})
	})
}

// assetCardFrame is the frame of a card, with its title at the top.
func assetCardFrame(title string) ui.Element {
	e := ui.Column().Style(style.Basis(0), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(8), style.Padding(10, 12, 10, 12), style.Radius(8), style.BorderWidth(1), style.BorderColor(theme.Border))
	e.Children(func() {
		ui.Text(title).Style(style.FontSize(12), style.FontWeight(600))
	})
	return e
}

// assetRing is a card with a ring and its legend.
func assetRing(title string, slices []assetSlice) {
	total := 0
	for _, s := range slices {
		total += s.n
	}
	assetCardFrame(title).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(92), style.Height(92), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
				if total > 0 {
					drawRing(p, r, slices, total)
				}
			})
			if total == 0 {
				ui.Text(locales.AssetsEmpty()).Style(style.FontSize(11), style.TextColor(theme.TextMuted))
				return
			}
			// A long legend is split in two columns, so the card keeps
			// about the ring's height instead of growing with it.
			perCol := len(slices)
			if perCol > 6 {
				perCol = (perCol + 1) / 2
			}
			ui.Row().Style(style.Gap(8), style.Grow(1), style.MinWidth(0), style.Align(style.Start)).Children(func() {
				for start := 0; start < len(slices); start += perCol {
					group := slices[start:min(start+perCol, len(slices))]
					ui.Column().Style(style.Gap(4), style.Basis(0), style.Grow(1), style.MinWidth(0)).Children(func() {
						for _, s := range group {
							assetLegendRow(s)
						}
					})
				}
			})
		})
	})
}

// assetLegendRow is a slice's line of the legend: its color, its name and
// its count.
func assetLegendRow(s assetSlice) {
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(s.color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(s.color), style.NoShrink(true))
		ui.Text(s.label).Style(style.FontSize(11), style.SingleLine(true), style.MinWidth(0), style.Grow(1)).Tooltip(s.label)
		ui.Text(strconv.Itoa(s.n)).Style(style.FontSize(11), style.TextColor(theme.TextMuted))
	})
}

// assetBarCard is a card of bars, wide in proportion to the largest.
func assetBarCard(title string, bars []assetBar) {
	maxN := 0
	for _, b := range bars {
		if b.n > maxN {
			maxN = b.n
		}
	}
	assetCardFrame(title).Children(func() {
		if maxN == 0 {
			ui.Text(locales.AssetsEmpty()).Style(style.FontSize(11), style.TextColor(theme.TextMuted))
			return
		}
		for _, b := range bars {
			bar := b
			ui.Row().Style(style.Gap(6), style.Height(18), style.Align(style.Center)).Children(func() {
				ui.Text(bar.label).Style(style.Width(70), style.FontSize(11), style.TextColor(theme.TextMuted), style.SingleLine(true), style.MinWidth(0))
				ui.Box().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(7), style.Radius(3), style.Background(assetTrack)).
					Draw(func(p *ui.Painter, r ui.Rect) {
						if bar.n == 0 {
							return
						}
						p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(bar.n) / float32(maxN), H: r.H}, bar.color, r.H/2)
					})
				ui.Text(strconv.Itoa(bar.n)).Style(style.Width(30), style.FontSize(11), style.TextAlign(style.End), style.TextColor(theme.TextMuted))
			})
		}
	})
}

// assetBar is one line of a card: a name, its count and the color of its
// bar.
type assetBar struct {
	label string
	n     int
	color style.Color
}

// The colors of the counts, the bars and the grid, as QuickTerm's dashboard
// has them.
var (
	assetGreen  = style.RGBA(0, 185, 107, 1)
	assetRed    = style.RGBA(255, 77, 79, 1)
	assetBlue   = style.RGBA(59, 130, 246, 1)
	assetPurple = style.RGBA(163, 113, 247, 1)
	assetCyan   = style.RGBA(57, 197, 207, 1)
	assetOrange = style.RGBA(250, 173, 20, 1)
	assetPink   = style.RGBA(236, 72, 153, 1)
	assetLime   = style.RGBA(132, 204, 22, 1)
	assetIndigo = style.RGBA(99, 102, 241, 1)
	assetTeal   = style.RGBA(20, 184, 166, 1)
	assetYellow = style.RGBA(234, 179, 8, 1)
	assetTrack  = style.RGBA(128, 128, 128, 0.25)
)

// drawRing strokes the slices as one ring, from the top round clockwise.
func drawRing(p *ui.Painter, r ui.Rect, slices []assetSlice, total int) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	rad := min(r.W, r.H)/2 - 7
	start := -math.Pi / 2
	for _, s := range slices {
		if s.n == 0 {
			continue
		}
		sweep := 2 * math.Pi * float64(s.n) / float64(total)
		steps := max(int(sweep/0.05), 3)
		var path ui.Path
		for i := 0; i <= steps; i++ {
			a := start + sweep*float64(i)/float64(steps)
			x, y := cx+rad*float32(math.Cos(a)), cy+rad*float32(math.Sin(a))
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		p.StrokePath(&path, 14, s.color)
		start += sweep
	}
}

// assetHeatCard is the activity card: a column a week, the last one this
// week, a row a day from Monday, a cell darker with more commands that day.
// The cells fill the card's width and the grid's own height, so the grid
// stays inside the card whatever the window's size.
func assetHeatCard(st assetWindow) {
	assetCardFrame(locales.AssetsActivity()).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(132)).Draw(func(p *ui.Painter, r ui.Rect) {
			w, h := r.W/assetsWeeks, r.H/7
			for col := 0; col < assetsWeeks; col++ {
				for row := 0; row < 7; row++ {
					p.Fill(ui.Rect{
						X: r.X + float32(col)*w + 0.5,
						Y: r.Y + float32(row)*h + 0.5,
						W: w - 1,
						H: h - 1,
					}, assetHeatColor(st.heat[col][row], st.heatMax), 1.5)
				}
			}
		})
		ui.Text(locales.AssetsHeatNote()).Style(style.FontSize(10), style.TextColor(theme.TextMuted))
	})
}

// assetHeatColor is a cell's color: no command is the track, and the rest
// go from light to solid blue in four steps up to the busiest day.
func assetHeatColor(n, maxN int) style.Color {
	if n <= 0 || maxN <= 0 {
		return assetTrack
	}
	level := (n*4 + maxN - 1) / maxN // 1..4, rounded up
	switch level {
	case 1:
		return style.RGBA(59, 130, 246, 0.25)
	case 2:
		return style.RGBA(59, 130, 246, 0.45)
	case 3:
		return style.RGBA(59, 130, 246, 0.7)
	default:
		return assetBlue
	}
}
