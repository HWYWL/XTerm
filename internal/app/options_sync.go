package app

import (
	"strings"

	"finallyshell/internal/cloudsync"
	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/internal/widgets"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// gistTokenURL opens GitHub's page for a new token with the gist scope.
const gistTokenURL = "https://github.com/settings/tokens/new?scopes=gist&description=XTerm%20sync"

// syncProviders are the Sync page's choices of where to sync.
var syncProviders = []choice[config.SyncProvider]{
	{config.SyncOff, locales.SyncOff},
	{config.SyncGist, locales.SyncGist},
	{config.SyncWebDAV, locales.SyncWebDAV},
	{config.SyncS3, locales.SyncS3},
	{config.SyncStorage, locales.SyncStorage},
}

// syncIntervals are the minutes automatic sync can wait between syncs.
var syncIntervals = []int{5, 15, 30, 60}

// syncStorageFields chooses a saved object storage connection, and the
// key its sync file has there.
func (a *App) syncStorageFields(s *config.SyncSettings) {
	var hosts []*config.Host
	var labels []string
	for _, h := range a.hosts.Live() {
		if h.IsObject() {
			hosts = append(hosts, h)
			labels = append(labels, h.Title())
		}
	}
	if len(hosts) == 0 {
		widgets.Muted(locales.SyncStorageNone()).Style(style.FontSize(12), style.Wrap(true))
		return
	}
	chosen := labels[0]
	for i, h := range hosts {
		if h.ID == s.StorageHost {
			chosen = labels[i]
		}
	}
	ui.Field(locales.SyncStorageHost(), func() {
		// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if selectInput(&chosen, labels).Style(style.Width(260)).Changed() {
			id := hosts[indexOfString(labels, chosen)].ID
			a.changeSettings(func() { a.settings.Sync.StorageHost = id })
			// The new connection's own password, not the last one's.
			a.sync.credFor, a.sync.credential, a.sync.loaded = "", "", false
		}
	}).Description(locales.SyncStorageHostHint())
	a.syncTextField(locales.SyncStorageKey(), "XTerm/", s.StorageKey,
		func(v string) { a.settings.Sync.StorageKey = v }).Description(locales.SyncStorageKeyHint())
}

// syncPage is Options › Sync: where to sync, its credentials, the sync
// password, what to include, when to sync, and syncing now.
func (a *App) syncPage() {
	c := ui.Current()
	s := a.settings.Sync
	ui.Column().Style(style.Gap(8)).Children(func() {
		widgets.Muted(locales.SyncIntro()).Style(style.FontSize(12))
	})
	if s.Provider != config.SyncOff {
		a.loadSyncSecrets()
		if !a.sync.stateLoaded {
			a.sync.state, a.sync.stateLoaded = config.LoadSyncState(), true
		}
	}
	ui.Form(func() {
		ui.Field(locales.SyncService(), func() {
			p := s.Provider
			if choiceSelect(locales.SyncService(), &p, syncProviders, nil) {
				a.changeSettings(func() { a.settings.Sync.Provider = p })
				a.sync.err, a.sync.done, a.sync.confirmReplace = nil, nil, false
			}
		})
		if s.Provider == config.SyncOff {
			return
		}
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch s.Provider {
		case config.SyncGist:
			a.syncCredentialField(locales.SyncGistToken(), locales.SyncGistTokenHint())
			ui.Field("", func() { ui.Link(locales.SyncGistNewToken(), gistTokenURL) })
			a.syncTextField(locales.SyncGistID(), locales.SyncGistIDPlaceholder(), s.GistID,
				func(v string) { a.settings.Sync.GistID = v }).Description(locales.SyncGistIDHint())
		case config.SyncWebDAV:
			a.syncTextField(locales.SyncWebDAVURL(), "https://dav.jianguoyun.com/dav/finallyshell/", s.WebDAVURL,
				func(v string) { a.settings.Sync.WebDAVURL = v })
			a.syncTextField(locales.SyncUser(), "", s.WebDAVUser, func(v string) { a.settings.Sync.WebDAVUser = v })
			a.syncCredentialField(locales.SyncWebDAVPassword(), locales.SyncWebDAVPasswordHint())
		case config.SyncS3:
			a.syncTextField(locales.SyncS3Endpoint(), "https://<account>.r2.cloudflarestorage.com", s.S3Endpoint,
				func(v string) { a.settings.Sync.S3Endpoint = v }).Description(locales.SyncS3EndpointHint())
			a.syncTextField(locales.SyncS3Region(), "us-east-1", s.S3Region, func(v string) { a.settings.Sync.S3Region = v })
			a.syncTextField(locales.SyncS3Bucket(), "", s.S3Bucket, func(v string) { a.settings.Sync.S3Bucket = v })
			a.syncTextField(locales.SyncS3Key(), cloudsync.FileName, s.S3Key, func(v string) { a.settings.Sync.S3Key = v })
			a.syncTextField(locales.SyncS3AccessKey(), "", s.S3AccessKeyID, func(v string) { a.settings.Sync.S3AccessKeyID = v })
			a.syncCredentialField(locales.SyncS3SecretKey(), "")
		case config.SyncStorage:
			a.syncStorageFields(&s)
		}
		ui.Field(locales.SyncPassword(), func() {
			a.syncSecretInput(locales.SyncPassword(), func() string { return a.sync.password }, a.setSyncPassword)
		}).Description(locales.SyncPasswordHint())
	})

	if s.Provider == config.SyncOff {
		return
	}
	ui.Column().Style(style.Gap(8), style.Padding(8, 0, 0, 0)).Children(func() {
		withPw := s.Passwords
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep withPw in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if checkbox(&withPw, locales.SyncIncludePasswords()).Changed() {
			a.changeSettings(func() { a.settings.Sync.Passwords = withPw })
		}
		widgets.Muted(locales.SyncIncludePasswordsHint()).Style(style.FontSize(12), style.PaddingStart(18))
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			auto := s.Auto
			// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep auto in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if checkbox(&auto, locales.SyncAutomatically()).Changed() {
				a.changeSettings(func() { a.settings.Sync.Auto = auto })
				a.sync.nextCheck = a.sync.lastTry // check at once
			}
			labels := make([]string, len(syncIntervals))
			chosen := ""
			for i, m := range syncIntervals {
				labels[i] = locales.SyncEveryMinutes(m)
				if m == s.IntervalOrDefault() {
					chosen = labels[i]
				}
			}
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if selectInput(&chosen, labels).Style(style.Width(160)).Label(locales.SyncAutomatically()).Disabled(!s.Auto).Changed() {
				for i, l := range labels {
					if l == chosen {
						m := syncIntervals[i]
						a.changeSettings(func() { a.settings.Sync.Interval = m })
					}
				}
			}
		})
		widgets.Muted(locales.SyncAutomaticallyHint()).Style(style.FontSize(12), style.PaddingStart(18))
	})

	ui.Column().Style(style.Gap(8), style.Padding(12, 0, 0, 0)).Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			ready := a.syncReady()
			ui.PrimaryButton(locales.SyncNow()).Disabled(!ready || a.sync.running).OnClick(func() {
				defer touch()

				a.startSync(false, c.Now())
			})
			a.syncStatus(ready)
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !a.sync.confirmReplace {
			ui.Row().Children(func() {
				// TODO(mygo 1.0): this handler changes a.sync.confirmReplace, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(locales.SyncReplaceRemote()).Disabled(!a.syncReady() || a.sync.running).OnClick(func() {
					defer touch()

					a.sync.confirmReplace = true
				})
			})
			return
		}
		widgets.Muted(locales.SyncReplaceRemoteConfirm())
		ui.Row().Style(style.Gap(8)).Children(func() {
			ui.Button(locales.SyncReplaceRemoteYes()).OnClick(func() {
				defer touch()

				a.startSync(true, c.Now())
			})
			ui.Button(locales.Cancel()).OnClick(func() {
				defer touch()

				a.sync.confirmReplace = false
			})
		})
	})
}

// syncStatus says what sync is doing, did last, or lacks.
func (a *App) syncStatus(ready bool) {
	st := &a.sync
	text, color := "", theme.TextMuted
	switch {
	case st.running:
		text = locales.SyncRunning()
	case st.err != nil:
		text, color = syncErrorText(st.err), theme.Danger
	case !ready && st.loaded:
		text = locales.SyncIncomplete()
	case st.done != nil || !st.state.At.IsZero():
		text = a.syncDoneText()
	}
	if text != "" {
		ui.Text(text).Style(style.TextColor(color), style.FontSize(12), style.Grow(1), style.MinWidth(0))
	}
}

// syncDoneText is what the last sync did, and when.
func (a *App) syncDoneText() string {
	st := &a.sync
	at := st.state.At.Local().Format("2006-01-02 15:04")
	var parts []string
	if r := st.done; r != nil {
		switch {
		case r.Created:
			parts = append(parts, locales.SyncCreated())
		case r.Changed && r.Uploaded:
			parts = append(parts, locales.SyncMerged())
		case r.Changed:
			parts = append(parts, locales.SyncDownloaded())
		case r.Uploaded:
			parts = append(parts, locales.SyncUploaded())
		default:
			parts = append(parts, locales.SyncUpToDate())
		}
		if r.Conflicts > 0 {
			parts = append(parts, locales.SyncConflicts(r.Conflicts))
		}
	}
	return strings.Join(append([]string{locales.SyncLastSynced(at)}, parts...), " · ")
}

// syncTextField is a field of the Sync page's settings, set with set as
// it is typed.
func (a *App) syncTextField(label, placeholder, value string, set func(string)) ui.Element {
	return ui.Field(label, func() {
		v := value
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if textInput(&v).Placeholder(placeholder).Style(style.Width(360)).Label(label).Changed() {
			a.changeSettings(func() { set(strings.TrimSpace(v)) })
		}
	})
}

// syncCredentialField is the provider's credential, kept in the
// credential store as it is typed.
func (a *App) syncCredentialField(label, hint string) {
	f := ui.Field(label, func() {
		a.syncSecretInput(label, func() string {
			if a.sync.credFor == a.settings.Sync.Provider {
				return a.sync.credential
			}
			return ""
		}, a.setSyncCredential)
	})
	if hint != "" {
		f.Description(hint)
	}
}

// syncSecretInput is a secret field with the eye that shows or hides it.
func (a *App) syncSecretInput(label string, value func() string, set func(string)) {
	show := a.sync.show[label]
	ui.Row().Style(style.Grow(1), style.Gap(6), style.Align(style.Center)).Children(func() {
		v := value()
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep v in a *ui.Signal and pass it
		field := textInput(&v).Style(style.Width(320)).Label(label)
		if !show {
			field.Password()
		}
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		if field.Changed() {
			set(strings.TrimSpace(v))
		}
		eye := ui.Box().Style(style.Width(26), style.Height(26), style.Align(style.Center), style.Justify(style.Center), style.Radius(4), style.NoShrink(true), style.Cursor(style.CursorPointer)).Label(locales.ShowPassword()).Tooltip(locales.ShowPassword())
		if show {
			eye.Label(locales.HidePassword()).Tooltip(locales.HidePassword())
		}
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if eye.Hovered() {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			eye.Background(theme.Text.Alpha(0.07))
		}
		eye.Children(func() {
			name := "eye"
			if show {
				name = "eye-off"
			}
			ui.Icon(icons.Get(name)).Style(style.FontSize(15), style.TextColor(theme.TextMuted))
		})
		// TODO(mygo 1.0): this handler changes a.sync.show, a.sync.show[label], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		eye.OnClick(func() {
			defer touch()

			if a.sync.show == nil {
				a.sync.show = map[string]bool{}
			}
			a.sync.show[label] = !show
			a.redraw()
		})
	})
}
