package app

import (
	_ "embed"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"finallyshell/internal/icons"
	"finallyshell/locales"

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
func (a *App) aboutPage(c *ui.Context) {
	st := a.plat.Updates()
	ui.Column(c).Gap(14).Children(func() {
		// The product card.
		ui.Column(c).Padding(16).Radius(10).Background(theme.Surface).Border(1, theme.Border).Gap(8).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Image(c, aboutLogo).Size(48, 48).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, locales.AppTitle()).Bold().FontSize(19)
					ui.Text(c, locales.AboutIntro()).FontSize(12).TextColor(theme.TextMuted).Wrap()
				})
			})
		})

		aboutSection(c, locales.AboutVersionInfo())
		ui.Column(c).Padding(10).Radius(10).Background(theme.Surface).Border(1, theme.Border).Gap(8).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				aboutInfo(c, "circle-arrow-down", locales.AboutVersion(), versionLabel(st.Version))
				aboutInfo(c, "laptop", locales.AboutPlatform(), platformLabel())
			})
			ui.Row(c).Gap(8).Children(func() {
				aboutInfo(c, "pencil", locales.AboutBuild(), buildLabel())
				aboutInfo(c, "terminal", locales.AboutRuntime(), runtime.Version())
			})
		})

		aboutSection(c, locales.AboutProjects())
		ui.Row(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
			a.aboutProject(c, "terminal", locales.AboutSource(), "HWYWL/XTerm", projectURL)
			a.aboutProject(c, "app-window", locales.AboutUpstream(), "TooonyChen/finallyshell", upstreamURL)
		})
	})
	a.updatesSection(c)
}

// aboutInfo is one cell of the version card: its icon and label over its
// value.
func aboutSection(c *ui.Context, title string) {
	ui.Text(c, title).Bold().FontSize(12).Padding(4, 0, 0, 0)
}

func aboutInfo(c *ui.Context, icon, label, value string) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(3).Padding(14).Radius(8).
		Background(theme.Background.Alpha(0.35)).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.Get(icon)).FontSize(13).TextColor(theme.TextMuted)
			ui.Text(c, label).FontSize(11).TextColor(theme.TextMuted)
		})
		ui.Text(c, value).FontSize(12).SingleLine().Ellipsis("…")
	})
}

// aboutProject is a project card: its logo and name, and the link to its
// source.
func (a *App) aboutProject(c *ui.Context, icon, label, name, url string) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(8).Padding(14).Radius(9).
		Background(theme.Surface).Border(1, theme.Border).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(26, 26).Radius(6).Background(theme.Surface).Center().Children(func() {
				ui.Icon(c, icons.Get(icon)).FontSize(16)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, label).FontSize(12).Bold().SingleLine()
				ui.Text(c, name).FontSize(10.5).TextColor(theme.TextMuted).SingleLine().Ellipsis("…")
			})
			ui.Icon(c, icons.Get("external-link")).FontSize(12).TextColor(theme.TextMuted)
		})
		ui.Link(c, shortURL(url), url).FontSize(10.5).SingleLine().Ellipsis("…")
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
