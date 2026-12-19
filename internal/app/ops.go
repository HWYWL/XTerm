package app

import (
	"strconv"
	"time"

	"finallyshell/internal/config"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The ops report window: the day counted as QuickTerm's report counts it,
// from what the assets window keeps in asset_stats.json: the logins and
// their failures, the commands and the risky ones, and the week's trend
// below them.

// opsWindow is its spec.
var opsWindow = WindowSpec{
	Kind:      WindowOpsReport,
	Title:     locales.OpsTitle,
	Width:     760,
	Height:    560,
	MinWidth:  620,
	MinHeight: 420,
}

// openOpsReport opens the report, which reads the days afresh each frame.
func (a *App) openOpsReport() { a.openWindow(opsWindow, a.opsView) }

// opsView is the window: today's four numbers, then the week's bars.
func (a *App) opsView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 14, 12, 14), s.Gap(10)).Children(func() {
		ui.Text(locales.OpsNote()).Style(s.FontSize(11), s.TextColor(theme.TextMuted), s.MaxLines(2))
		today := assetDayOf(a.assetDays, config.DayKey(time.Now()))
		ui.Row().Style(s.Gap(8)).Children(func() {
			statCard(locales.OpsLogin(), strconv.Itoa(today.Login), "", assetGreen)
			statCard(locales.OpsFail(), strconv.Itoa(today.LoginFail), "", assetRed)
			statCard(locales.OpsCmd(), strconv.Itoa(today.Cmd), "", assetBlue)
			statCard(locales.OpsRisk(), strconv.Itoa(today.Risk), "", assetOrange)
		})
		// The week, the oldest day on the left.
		cmd, risk := make([]assetBar, 0, 7), make([]assetBar, 0, 7)
		now := time.Now()
		for i := 6; i >= 0; i-- {
			key := config.DayKey(now.AddDate(0, 0, -i))
			d := assetDayOf(a.assetDays, key)
			label := key[5:] // MM-DD
			cmd = append(cmd, assetBar{label: label, n: d.Cmd, color: assetBlue})
			risk = append(risk, assetBar{label: label, n: d.Risk, color: assetOrange})
		}
		ui.Row().Style(s.Gap(8)).Children(func() {
			assetBarCard(locales.OpsWeekCmd(), cmd)
			assetBarCard(locales.OpsWeekRisk(), risk)
		})
	})
}

// assetDayOf is the day key in days, empty for one not kept.
func assetDayOf(days []config.AssetDay, key string) config.AssetDay {
	for _, d := range days {
		if d.Day == key {
			return d
		}
	}
	return config.AssetDay{}
}

// statCardHeight is the height every card of a row has, with a hint or
// without: a row's cards then line up with the next row's.
const statCardHeight = 92

// statCard is one number of the reports: its label, the number large, and a
// hint under it where there is one.
func statCard(label, value, hint string, color s.Color) {
	ui.Column().Style(s.Basis(0), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(statCardHeight), s.Gap(4), s.Padding(10, 12, 10, 12), s.Radius(8), s.BorderWidth(1), s.BorderColor(theme.Border)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(theme.TextMuted), s.SingleLine(true))
		ui.Text(value).Style(s.FontSize(22), s.FontWeight(700), s.TextColor(color), s.SingleLine(true), s.Ellipsis("…"))
		if hint != "" {
			ui.Text(hint).Style(s.FontSize(10), s.TextColor(theme.TextMuted), s.SingleLine(true))
		}
	})
}
