package app

import (
	"context"
	"strings"

	"finallyshell/internal/redis"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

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
func (a *App) redisKeysDialogs(c *ui.Context) {
	d := a.redisKeysDlg
	if d == nil {
		return
	}
	open := true
	ui.Modal(c, &open, func() { a.redisKeysView(c, d, &open) })
	if !open || d.s.status != statusConnected {
		if a.redisKeysDlg == d {
			a.redisKeysDlg = nil
		}
	}
}

func (a *App) redisKeysView(c *ui.Context, d *redisKeysDialog, open *bool) {
	ui.Column(c).Width(820).MaxWidth(940).Children(func() {
		ui.Row(c).Padding(12, 16).Gap(10).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(colors.line).Children(func() {
			ui.Box(c).Size(3, 18).Radius(2).Background(theme.Accent).Shrink(0)
			ui.Text(c, locales.RedisKeysTitle()).FontSize(15).Bold().Shrink(0)
			widgets.Muted(c, d.s.Host.Target()).SingleLine().Shrink(1).MinWidth(0)
			ui.Spacer(c)
			if ui.Button(c, locales.Close()).Clicked() {
				*open = false
			}
		})
		ui.Row(c).Padding(12, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.TextInput(c, &d.pattern).Label(locales.RedisKeyPattern()).Width(240)
			if ui.Button(c, locales.RedisScan()).Disabled(d.loading).Clicked() {
				d.cursor = "0"
				a.redisKeysScan(d)
			}
			if ui.Button(c, locales.RedisScanMore()).Disabled(d.loading || d.cursor == "0").Clicked() {
				a.redisKeysScan(d)
			}
			if d.loading {
				ui.Spinner(c).FontSize(14).TextColor(theme.TextMuted)
			}
			ui.Spacer(c)
			if d.err != "" {
				ui.Text(c, d.err).FontSize(11).TextColor(theme.Danger).SingleLine().Ellipsis("…")
			}
		})
		ui.Row(c).Grow(1).MinHeight(360).Children(func() {
			ui.Column(c).Width(280).FillHeight().BorderWidth(0, 1, 0, 0).BorderColor(colors.line).Children(func() {
				ui.Scroll(c).Fill().Children(func() {
					ui.Column(c).Padding(8).Gap(2).Children(func() {
						for _, key := range d.keys {
							row := ui.Row(c).Height(26).Padding(0, 8).Radius(5).AlignItems(ui.Center).
								Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(key)
							if key == d.selected {
								row.Background(theme.Accent)
							} else if row.Hovered() {
								row.Background(theme.SurfaceHover)
							}
							row.Children(func() {
								t := ui.Text(c, key).FontSize(11.5).SingleLine().Ellipsis("…")
								if key == d.selected {
									t.TextColor(theme.AccentText)
								}
							})
							if row.Clicked() {
								d.selected, d.confirm = key, false
								a.redisKeysLoad(d, key)
							}
						}
						if len(d.keys) == 0 && !d.loading {
							widgets.Muted(c, locales.RedisNoKeys()).FontSize(11.5).Padding(8)
						}
					})
				})
			})
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Padding(12, 14).Gap(8).Children(func() {
				if d.selected == "" {
					widgets.Muted(c, locales.RedisPickKey())
					return
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, d.selected).FontSize(12).Bold().SingleLine().Ellipsis("…")
					ui.Spacer(c)
					widgets.Muted(c, d.kind).FontSize(11)
					if d.kind == "string" && ui.Button(c, locales.RedisEditKey()).Clicked() {
						d.editing, d.editMode = d.value, true
					}
					if ui.Button(c, locales.Delete()).Clicked() {
						if d.confirm {
							a.redisKeysDelete(d)
						} else {
							d.confirm = true
						}
					}
				})
				if d.confirm {
					ui.Text(c, locales.RedisDeleteConfirm()).FontSize(11.5).TextColor(theme.Warning).Wrap()
				}
				if d.kind == "string" && d.editMode {
					ui.TextArea(c, &d.editing).Lines(8, 16).FillWidth()
					if ui.Button(c, locales.Save()).Clicked() {
						a.redisKeysSave(d)
					}
				} else if d.kind == "string" {
					ui.TextArea(c, &d.editing).Lines(8, 16).FillWidth().Disabled(true)
				} else {
					ui.Scroll(c).Fill().Children(func() {
						ui.Text(c, d.value).FontSize(11.5).Selectable().Wrap()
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
