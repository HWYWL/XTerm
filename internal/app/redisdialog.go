package app

import (
	"slices"
	"strconv"

	"finallyshell/internal/redis"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// redisSectionsDialog is INFO's sections as a dialog, opened from a Redis
// tab's System page: the sections to choose from at its top, and under
// them the fields of the chosen one — the field, its value, and what the
// field means, as redis.io documents it.
type redisSectionsDialog struct {
	s       *Session
	section string
	open    bool
}

// openRedisSections opens the dialog on a section of the session's INFO,
// one dialog at a time.
func (a *App) openRedisSections(s *Session, section string) {
	a.redisSectionsDlg = &redisSectionsDialog{s: s, section: section, open: true}
}

// redisSectionsDialogs draws the dialog while it is open, and closes it
// when its session goes.
func (a *App) redisSectionsDialogs() {
	d := a.redisSectionsDlg
	if d == nil {
		return
	}
	if !d.open || d.s.status != statusConnected || !slices.Contains(a.sessions, d.s) {
		if a.redisSectionsDlg == d {
			a.redisSectionsDlg = nil
		}
		return
	}
	modal(&d.open, func() { a.redisSectionsView(d, &d.open) })
	if !d.open {
		if a.redisSectionsDlg == d {
			a.redisSectionsDlg = nil
		}
	}
}

// redisSectionsView is the dialog: the sections, the chosen one in the
// accent color, and the table of its fields.
func (a *App) redisSectionsView(d *redisSectionsDialog, open *bool) {
	in := d.s.redisInfo
	if len(in.Sections) == 0 {
		ui.Column().Style(style.Width(420), style.Gap(10)).Children(func() {
			widgets.Muted(locales.ReadingServerInfo())
			ui.Button(locales.Close()).OnClick(func() {
				defer touch()
				*open = false
			})
		})
		return
	}
	if in.Section(d.section) == nil {
		d.section = in.Sections[0].Name
	}
	sec := in.Section(d.section)
	addr := d.s.redisOpts.Addr
	if addr == "" && d.s.Host != nil {
		addr = d.s.Host.Target()
	}
	ui.Column().Style(style.Width(780), style.MaxWidth(920)).Children(func() {
		ui.Row().Style(style.Padding(12, 16), style.Gap(10), style.Align(style.Center), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Box().Style(style.Width(3), style.Height(18), style.Radius(2), style.Background(theme.Accent), style.NoShrink(true))
			ui.Text(locales.RedisSectionsTitle()).Style(style.FontSize(15), style.FontWeight(style.Bold), style.NoShrink(true))
			widgets.Muted(addr).Style(style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			ui.Spacer()
			ui.Button(locales.Close()).OnClick(func() {
				defer touch()

				*open = false
			})
		})
		scrollView().Style(style.MaxHeight(560)).Children(func() {
			ui.Column().Style(style.Padding(14, 16, 16, 16), style.Gap(12)).Children(func() {
				a.redisSectionPills(d, in)
				ui.Column().Style(style.Width(style.Fill)).Children(func() {
					ui.Row().Style(style.Padding(6, 8), style.Gap(10), style.Align(style.Center), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
						widgets.Muted(locales.RedisColField()).Style(style.Width(200), style.NoShrink(true), style.FontSize(11))
						widgets.Muted(locales.RedisColValue()).Style(style.Width(220), style.NoShrink(true), style.FontSize(11))
						widgets.Muted(locales.RedisColMeaning()).Style(style.Grow(1), style.FontSize(11))
						widgets.Muted(strconv.Itoa(len(sec.Fields))).Style(style.NoShrink(true), style.FontSize(11))
					})
					for _, f := range sec.Fields {
						meaning := redisInfoDoc(f.Key)
						shown := meaning
						if shown == "" { // a field of a newer server than the app knows
							shown = locales.RedisNoMeaning()
						}
						ui.Row().Style(style.Padding(5, 8), style.Gap(10), style.Align(style.Center), style.BorderColor(colors.rowLine), style.BorderWidth(0, 0, 1, 0)).Children(func() {
							ui.Text(f.Key).Style(style.Width(200), style.NoShrink(true), style.FontSize(11.5), style.SingleLine(true)).Tooltip(f.Key)
							ui.Text(f.Value).Style(style.Width(220), style.NoShrink(true), style.FontSize(11.5), style.SingleLine(true)).
								Selectable().Tooltip(f.Value)
							widgets.Muted(shown).Style(style.Grow(1), style.MinWidth(0), style.FontSize(11), style.SingleLine(true)).
								Tooltip(shown)
						})
					}
				})
			})
		})
	})
}

// redisSectionPills is the sections of INFO as pills, the chosen one in
// the accent color; one chosen stays chosen as the dialog, and the page
// behind it, shows it.
func (a *App) redisSectionPills(d *redisSectionsDialog, in redis.Info) {
	ui.Row().Style(style.Gap(6), style.Wrap(true)).Children(func() {
		for _, sec := range in.Sections {
			chosen := sec.Name == d.section
			pillAttrs := []style.Attr{style.Height(24), style.Padding(0, 11), style.Radius(12), style.BorderWidth(1), style.BorderColor(theme.Border), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)}
			if chosen {
				pillAttrs = append(pillAttrs, style.Background(theme.Accent))
			} else {
				pillAttrs = append(pillAttrs, style.Hover(style.Background(theme.SurfaceHover)))
			}
			pill := ui.Row().Style(pillAttrs...)
			pill.Children(func() {
				textAttrs := []style.Attr{style.FontSize(11.5), style.SingleLine(true)}
				if chosen {
					textAttrs = append(textAttrs, style.TextColor(theme.AccentText), style.FontWeight(600))
				} else {
					textAttrs = append(textAttrs, style.TextColor(theme.TextMuted))
				}
				ui.Text(sec.Name).Style(textAttrs...)
			})
			sec := sec
			pill.OnClick(func() {
				defer touch()
				d.section, a.redisSection = sec.Name, sec.Name
			})
		}
	})
}
