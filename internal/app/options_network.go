package app

import (
	"finallyshell/internal/config"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// networkPage is the Network monitor page: IP locations, from the data
// the user downloads and, if turned on, online; and what Trace Route
// runs. The explanations are here rather than in the tab.
func (a *App) networkPage() {
	on := a.locationsOn()
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Text(locales.OptionGeoHeading()).Style(s.FontWeight(s.Bold))
		show := on
		checkbox(&show, locales.OptionShowLocations(geoDownloadSize(false))).OnChange(func() {
			defer touch()
			a.setLocations(show)
		})
		widgets.Muted(locales.OptionShowLocationsNote()).Style(s.FontSize(12), s.PaddingStart(18))
		v6 := a.settings.GeoLocationsV6 == config.GeoOn
		checkbox(&v6, locales.OptionLocationsV6(geoDownloadSize(true))).Disabled(!on).OnChange(func() {
			defer touch()
			a.setLocationsV6(v6)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.geo.dl != nil {
			ui.Row().Style(s.PaddingStart(18)).Children(func() { a.geoBar() })
		}
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
			size, known := a.geoDataSize()
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case known && size > 0:
				ui.Text(locales.OptionGeoData(formatSize(size)))
			case known:
				widgets.Muted(locales.OptionGeoNoData())
			}
			ui.Button(locales.GeoDeleteData()).Disabled(!known || size == 0).OnClick(func() {
				defer touch()

				a.askDeleteGeoData()
			})
		})
		widgets.Muted(locales.GeoCredit()).Style(s.FontSize(12))
	})

	ui.Column().Style(s.Gap(8), s.Padding(8, 0, 0, 0)).Children(func() {
		online := a.settings.GeoOnline
		checkbox(&online, locales.OptionGeoOnline()).Disabled(!on).OnChange(func() {
			defer touch()
			a.setOnline(online)
		})
		widgets.Muted(locales.OptionGeoOnlineNote()).Style(s.FontSize(12), s.PaddingStart(18))
	})

	ui.Column().Style(s.Gap(8), s.Padding(8, 0, 0, 0)).Children(func() {
		ui.Text(locales.OptionTraceHeading()).Style(s.FontWeight(s.Bold))
		widgets.Muted(locales.OptionTraceNote()).Style(s.FontSize(12))
	})
}
