package app

import (
	_ "embed"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"finallyshell/internal/icons"
	"finallyshell/locales"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// upstreamURL is the open source project XTerm is a secondary development
// of; aboutIntro names it, and the page links to it.
const upstreamURL = "https://github.com/TooonyChen/finallyshell"

// projectURL is this project's open source home, as the page links to it.
const projectURL = "https://github.com/HWYWL/XTerm"

// aboutLogo is the app's icon (docs/icon.svg), drawn at any size.
//
//go:embed logo.svg
var logoData []byte

var aboutLogo = ui.MustParseSVG(logoData)

// aboutPage is Options › About: what the app is, its build, its projects
// and its updates.
func (a *App) aboutPage() {
	st := a.plat.Updates()
	ui.Column().Style(style.Gap(14)).Children(func() {
		// The product card.
		ui.Column().Style(style.Padding(16), style.Radius(10), style.Background(theme.Surface), style.BorderWidth(1), style.BorderColor(theme.Border), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Image(aboutLogo).Style(style.Width(48), style.Height(48), style.NoShrink(true))
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(locales.AppTitle()).Style(style.FontWeight(style.Bold), style.FontSize(19))
					ui.Text(locales.AboutIntro()).Style(style.FontSize(12), style.TextColor(theme.TextMuted))
				})
			})
		})

		aboutSection(locales.AboutVersionInfo())
		ui.Column().Style(style.Padding(10), style.Radius(10), style.Background(theme.Surface), style.BorderWidth(1), style.BorderColor(theme.Border), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Gap(8)).Children(func() {
				aboutInfo("circle-arrow-down", locales.AboutVersion(), versionLabel(st.Version))
				aboutInfo("laptop", locales.AboutPlatform(), platformLabel())
			})
			ui.Row().Style(style.Gap(8)).Children(func() {
				aboutInfo("pencil", locales.AboutBuild(), buildLabel())
				aboutInfo("terminal", locales.AboutRuntime(), runtime.Version())
			})
		})

		aboutSection(locales.AboutProjects())
		ui.Row().Style(style.Gap(8), style.Align(style.Stretch)).Children(func() {
			a.aboutProject("terminal", locales.AboutSource(), "HWYWL/XTerm", projectURL)
			a.aboutProject("app-window", locales.AboutUpstream(), "TooonyChen/finallyshell", upstreamURL)
		})
	})
	a.updatesSection()
}

// aboutInfo is one cell of the version card: its icon and label over its
// value.
func aboutSection(title string) {
	ui.Text(title).Style(style.FontWeight(style.Bold), style.FontSize(12), style.Padding(4, 0, 0, 0))
}

func aboutInfo(icon, label, value string) {
	// TODO(mygo 1.0): .Background(theme.Background.Alpha(0.35)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3), style.Padding(14), style.Radius(8), style.Background(theme.Background.Alpha(0.35))).Children(func() {
		ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Icon(icons.Get(icon)).Style(style.FontSize(13), style.TextColor(theme.TextMuted))
			ui.Text(label).Style(style.FontSize(11), style.TextColor(theme.TextMuted))
		})
		ui.Text(value).Style(style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"))
	})
}

// aboutProject is a project card: its logo and name, and the link to its
// source.
func (a *App) aboutProject(icon, label, name, url string) {
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Padding(14), style.Radius(9), style.Background(theme.Surface), style.BorderWidth(1), style.BorderColor(theme.Border)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(26), style.Height(26), style.Radius(6), style.Background(theme.Surface), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(icons.Get(icon)).Style(style.FontSize(16))
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				ui.Text(label).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
				ui.Text(name).Style(style.FontSize(10.5), style.TextColor(theme.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
			ui.Icon(icons.Get("external-link")).Style(style.FontSize(12), style.TextColor(theme.TextMuted))
		})
		ui.Link(shortURL(url), url).Style(style.FontSize(10.5), style.SingleLine(true), style.Ellipsis("…"))
	})
}

// shortURL drops the scheme from a URL for the project cards.
func shortURL(url string) string {
	return strings.TrimPrefix(strings.TrimPrefix(url, "https://"), "http://")
}

// versionLabel is the running version, or that this is a development
// build.
func versionLabel(version string) string {
	if version == "" {
		return locales.AboutDevelopment()
	}
	return version
}

// platformLabel names the system and the processor the app runs on.
func platformLabel() string {
	os := runtime.GOOS
	switch os {
	case "windows":
		os = "Windows"
	case "darwin":
		os = "macOS"
	case "linux":
		os = "Linux"
	}
	arch := runtime.GOARCH
	switch arch {
	case "amd64":
		arch = "x86-64"
	case "386":
		arch = "x86"
	case "arm64":
		arch = "ARM64"
	case "arm":
		arch = "ARM"
	}
	return os + " · " + arch
}

// buildLabel is the commit and date Go recorded in the executable, or
// that it is a development build.
func buildLabel() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return locales.AboutDevelopment()
	}
	var revision, at string
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.time":
			at = s.Value
		}
	}
	if revision == "" {
		return locales.AboutDevelopment()
	}
	if len(revision) > 12 {
		revision = revision[:12]
	}
	if at != "" {
		if t, err := time.Parse(time.RFC3339, at); err == nil {
			revision += " · " + t.Format("2006-01-02")
		}
	}
	return strings.TrimSpace(revision)
}
