package app

import (
	"context"
	"strings"

	"finallyshell/internal/redis"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// redisKeysDialog browses the keys of a Redis session: SCAN for names,
// then TYPE and a value command for the selected one; strings can be
// edited and keys deleted.
type redisKeysDialog struct {
	s        *Session
	pattern  string
	keys     []string
	cursor   string
	selected string
	kind     string
	value    string
	editing  string
	editMode bool
	loading  bool
	err      string
	confirm  bool
}

// openRedisKeys opens the key browser on s.
func (a *App) openRedisKeys(s *Session) {
	d := &redisKeysDialog{s: s, pattern: "*", cursor: "0"}
	a.redisKeysDlg = d
	a.redisKeysScan(d)
}

// redisKeysDialogs draws the browser while it is open.
func (a *App) redisKeysDialogs() {
	d := a.redisKeysDlg
	if d == nil {
		return
	}
	open := true
	// TODO(mygo 1.0): ui.Modal takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	// TODO(mygo 1.0): ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })
	modal(&open, func() { a.redisKeysView(d, &open) })
	if !open || d.s.status != statusConnected {
		if a.redisKeysDlg == d {
			a.redisKeysDlg = nil
		}
	}
}

func (a *App) redisKeysView(d *redisKeysDialog, open *bool) {
	ui.Column().Style(style.Width(820), style.MaxWidth(940)).Children(func() {
		ui.Row().Style(style.Padding(12, 16), style.Gap(10), style.Align(style.Center), style.BorderColor(colors.line), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Box().Style(style.Width(3), style.Height(18), style.Radius(2), style.Background(theme.Accent), style.NoShrink(true))
			ui.Text(locales.RedisKeysTitle()).Style(style.FontSize(15), style.FontWeight(style.Bold), style.NoShrink(true))
			widgets.Muted(d.s.Host.Target()).Style(style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			ui.Spacer()
			// TODO(mygo 1.0): this handler changes *open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.Close()).OnClick(func() {
				defer touch()

				*open = false
			})
		})
		ui.Row().Style(style.Padding(12, 16), style.Gap(8), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.pattern in a *ui.Signal and pass it
			textInput(&d.pattern).Label(locales.RedisKeyPattern()).Style(style.Width(240))
			// TODO(mygo 1.0): this handler changes d.cursor, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(locales.RedisScan()).Disabled(d.loading).OnClick(func() {
				defer touch()

				d.cursor = "0"
				a.redisKeysScan(d)
			})
			ui.Button(locales.RedisScanMore()).Disabled(d.loading || d.cursor == "0").OnClick(func() {
				defer touch()

				a.redisKeysScan(d)
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d.loading {
				ui.Spinner().Style(style.FontSize(14), style.TextColor(theme.TextMuted))
			}
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d.err != "" {
				ui.Text(d.err).Style(style.FontSize(11), style.TextColor(theme.Danger), style.SingleLine(true), style.Ellipsis("…"))
			}
		})
		ui.Row().Style(style.Grow(1), style.MinHeight(360)).Children(func() {
			ui.Column().Style(style.Width(280), style.Height(style.Fill), style.BorderColor(colors.line), style.BorderWidth(0, 1, 0, 0)).Children(func() {
				scrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					ui.Column().Style(style.Padding(8), style.Gap(2)).Children(func() {
						// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						for _, key := range d.keys {
							row := ui.Row().Style(style.Height(26), style.Padding(0, 8), style.Radius(5), style.Align(style.Center), style.Cursor(style.CursorPointer)).Role(ui.RoleButton).Label(key)
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if key == d.selected {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								row.Background(theme.Accent)
							} else if row.Hovered() {
								// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
								row.Background(theme.SurfaceHover)
							}
							row.Children(func() {
								t := ui.Text(key).Style(style.FontSize(11.5), style.SingleLine(true), style.Ellipsis("…"))
								if key == d.selected {
									// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
									t.TextColor(theme.AccentText)
								}
							})
							// TODO(mygo 1.0): this handler changes d.selected, d.confirm, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							row.OnClick(func() {
								defer touch()

								d.selected, d.confirm = key, false
								a.redisKeysLoad(d, key)
							})
						}
						if len(d.keys) == 0 && !d.loading {
							widgets.Muted(locales.RedisNoKeys()).Style(style.FontSize(11.5), style.Padding(8))
						}
					})
				})
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Padding(12, 14), style.Gap(8)).Children(func() {
				if d.selected == "" {
					widgets.Muted(locales.RedisPickKey())
					return
				}
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text(d.selected).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true), style.Ellipsis("…"))
					ui.Spacer()
					widgets.Muted(d.kind).Style(style.FontSize(11))
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if d.kind == "string" && ui.Button(locales.RedisEditKey()).Clicked() {
						d.editing, d.editMode = d.value, true
					}
					ui.Button(locales.Delete()).OnClick(func() {
						defer touch()

						if d.confirm {
							a.redisKeysDelete(d)
						} else {
							d.confirm = true
						}
					})
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if d.confirm {
					ui.Text(locales.RedisDeleteConfirm()).Style(style.FontSize(11.5), style.TextColor(theme.Warning))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if d.kind == "string" && d.editMode {
					// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep d.editing in a *ui.Signal and pass it
					textArea(&d.editing).Lines(8, 16).Style(style.Width(style.Fill))
					ui.Button(locales.Save()).OnClick(func() {
						defer touch()

						a.redisKeysSave(d)
					})
				} else if d.kind == "string" {
					// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep d.editing in a *ui.Signal and pass it
					textArea(&d.editing).Lines(8, 16).Style(style.Width(style.Fill)).Disabled(true)
				} else {
					scrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
						ui.Text(d.value).Style(style.FontSize(11.5)).Selectable()
					})
				}
			})
		})
	})
}

func (a *App) redisKeysScan(d *redisKeysDialog) {
	if d.s.redisStats == nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	client := d.s.redisStats
	cursor, pattern := d.cursor, d.pattern
	a.redraw()
	go func() {
		reply, err := client.Do(context.Background(), "SCAN", cursor, "MATCH", pattern, "COUNT", "200")
		next, keys := parseRedisScan(reply)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = err.Error()
			} else {
				d.cursor = next
				if cursor == "0" {
					d.keys = keys
				} else {
					d.keys = append(d.keys, keys...)
				}
			}
			a.redraw()
		})
	}()
}

func parseRedisScan(reply redis.Reply) (string, []string) {
	if len(reply.Items) != 2 {
		return "0", nil
	}
	cursor := reply.Items[0].Str
	var keys []string
	for _, item := range reply.Items[1].Items {
		keys = append(keys, item.Str)
	}
	return cursor, keys
}

func (a *App) redisKeysLoad(d *redisKeysDialog, key string) {
	if d.s.redisStats == nil {
		return
	}
	client := d.s.redisStats
	a.redraw()
	go func() {
		ctx := context.Background()
		typ, err := client.Do(ctx, "TYPE", key)
		if err != nil {
			a.post(func() { d.err = err.Error(); a.redraw() })
			return
		}
		kind := strings.ToLower(typ.Str)
		var reply redis.Reply
		switch kind {
		case "string":
			reply, err = client.Do(ctx, "GET", key)
		case "hash":
			reply, err = client.Do(ctx, "HGETALL", key)
		case "list":
			reply, err = client.Do(ctx, "LRANGE", key, "0", "199")
		case "set":
			reply, err = client.Do(ctx, "SMEMBERS", key)
		case "zset":
			reply, err = client.Do(ctx, "ZRANGE", key, "0", "199", "WITHSCORES")
		}
		a.post(func() {
			d.kind, d.editing, d.editMode = kind, "", false
			if err != nil {
				d.err = err.Error()
				a.redraw()
				return
			}
			switch kind {
			case "string":
				d.value, d.editing = reply.Str, reply.Str
			default:
				var b strings.Builder
				for i, item := range reply.Items {
					if i > 0 {
						b.WriteByte('\n')
					}
					b.WriteString(item.Str)
				}
				d.value = b.String()
			}
			a.redraw()
		})
	}()
}

func (a *App) redisKeysSave(d *redisKeysDialog) {
	if d.s.redisStats == nil {
		return
	}
	client := d.s.redisStats
	key, value := d.selected, d.editing
	go func() {
		_, err := client.Do(context.Background(), "SET", key, value)
		a.post(func() {
			if err != nil {
				d.err = err.Error()
			} else {
				d.value, d.editMode = value, false
			}
			a.redraw()
		})
	}()
}

func (a *App) redisKeysDelete(d *redisKeysDialog) {
	if d.s.redisStats == nil {
		return
	}
	client, key := d.s.redisStats, d.selected
	go func() {
		_, err := client.Do(context.Background(), "DEL", key)
		a.post(func() {
			if err != nil {
				d.err = err.Error()
			} else {
				d.selected, d.kind, d.value, d.editing, d.confirm = "", "", "", "", false
				kept := d.keys[:0]
				for _, k := range d.keys {
					if k != key {
						kept = append(kept, k)
					}
				}
				d.keys = kept
			}
			a.redraw()
		})
	}()
}
