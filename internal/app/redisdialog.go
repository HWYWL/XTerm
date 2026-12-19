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
}

// openRedisSections opens the dialog on a section of the session's INFO,
// one dialog at a time.
func (a *App) openRedisSections(s *Session, section string) {
	a.redisSectionsDlg = &redisSectionsDialog{s: s, section: section}
}

// redisSectionsDialogs draws the dialog while it is open, and closes it
// when its session goes.
func (a *App) redisSectionsDialogs() {
	d := a.redisSectionsDlg
	if d == nil {
		return
	}
	open := true
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	modal(&open, func() { a.redisSectionsView(d, &open) })
	if !open || d.s.status != statusConnected || !slices.Contains(a.sessions, d.s) {
		if a.redisSectionsDlg == d {
			a.redisSectionsDlg = nil
		}
	}
}

// redisSectionsView is the dialog: the sections, the chosen one in the
// accent color, and the table of its fields.
func (a *App) redisSectionsView(d *redisSectionsDialog, open *bool) {
	in := d.s.redisInfo
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(in.Sections) == 0 {
		ui.Column().Style(style.Width(420), style.Gap(10)).Children(func() {
			widgets.Muted(locales.ReadingServerInfo())
			// TODO(mygo 1.0): this handler changes *open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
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
					// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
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
			pill := ui.Row().Style(style.Height(24), style.Padding(0, 11), style.Radius(12), style.BorderWidth(1), style.BorderColor(theme.Border), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			switch {
			case chosen:
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				pill.Background(theme.Accent)
			case pill.Hovered():
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				pill.Background(theme.SurfaceHover)
			}
			pill.Children(func() {
				t := ui.Text(sec.Name).Style(style.FontSize(11.5), style.SingleLine(true))
				if chosen {
					// TODO(mygo 1.0): .FontWeight is an attribute now: put s.FontWeight(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					t.TextColor(theme.AccentText).FontWeight(600)
				} else {
					// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
					t.TextColor(theme.TextMuted)
				}
			})
			// TODO(mygo 1.0): this handler changes d.section, a.redisSection, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			pill.OnClick(func() {
				defer touch()

				d.section, a.redisSection = sec.Name, sec.Name
			})
		}
	})
}
