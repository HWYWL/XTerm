package app

import (
	"finallyshell/internal/config"
	"finallyshell/internal/icons"
	"finallyshell/internal/osdetect"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// hostBrand is the logo that says what a host connects to — the protocol's
// distribution, or the cloud of the bucket — and the tint to draw a logo
// that is one color in, "" when the server's icon serves instead.
func hostBrand(h *config.Host) (name string, tint s.Color) {
	if h == nil {
		return "", s.Color{}
	}
	if h.IsObject() {
		switch h.ObjectProvider().ID {
		case config.ObjectAliyunOSS:
			return "alibabacloud", s.Color{}
		case config.ObjectTencentCOS:
			return "tencentcloud", s.Color{}
		case config.ObjectHuaweiOBS:
			return "huaweicloud", s.Color{}
		case config.ObjectQiniu:
			return "qiniu", s.Color{}
		case config.ObjectAWS:
			return "aws", s.Color{}
		case config.ObjectGCS:
			return "googlecloud", s.Color{}
		case config.ObjectAzure:
			return "azure", s.Color{}
		case config.ObjectMinIO:
			return "minio", s.RGBA(199, 46, 73, 1)
		}
		// RustFS, a directory: their logos are not ones an icon set has.
		return "", s.Color{}
	}
	switch {
	case h.Protocol == config.ProtocolTiDB:
		return "tidb", s.Hex("#e64b45")
	case h.Protocol == config.ProtocolOceanBase:
		return "oceanbase", s.Hex("#4aa3ff")
	case h.Protocol == config.ProtocolSQLServer:
		return "sqlserver", s.Color{}
	case h.Protocol == config.ProtocolOracle:
		return "oracle", s.Color{}
	case h.Protocol == config.ProtocolSQLite:
		return "sqlite", s.Hex("#7aa2f7")
	case h.Protocol == config.ProtocolPresto:
		return "presto", s.Hex("#dd00a1")
	case h.Protocol == config.ProtocolHive:
		return "hive", s.Hex("#fda429")
	case h.Protocol == config.ProtocolMongo:
		return "mongodb", s.Hex("#5fa54a")
	case h.IsMySQL():
		return "mysql", s.Hex("#6fb3e0")
	case h.IsPostgres():
		return "postgresql", s.Hex("#7aa2f7")
	case h.IsRedis():
		return "redis", s.Color{}
	case h.Protocol == "" || h.Protocol == config.ProtocolSSH:
		if brand := osdetect.Brand(osdetect.System(h.System)); brand != "" {
			return brand, s.Color{}
		}
		return "linux", s.Color{} // the default when the system is not known
	}
	return "", s.Color{}
}

// hostIcon draws what the host connects to, at size, in the row's color.
func (a *App) hostIcon(h *config.Host, size float32, color s.Color) {
	name, tint := hostBrand(h)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if name == "" {
		// A directory of this machine has no cloud's logo — a folder says
		// where it is — and a port or a Telnet server no vendor's: a cable
		// and a network do.
		glyph := "server"
		switch {
		case h != nil && h.IsObject():
			glyph = "folder"
		case h != nil && h.IsSFTP():
			glyph = "folder"
		case h != nil && h.IsSerial():
			glyph = "cable"
		case h != nil && h.IsTelnet():
			glyph = "network"
		case h != nil && h.IsADB():
			glyph = "plug"
		case h != nil && h.IsDesktop():
			glyph = "app-window"
		}
		// TODO(mygo 1.0): .TextColor(color.Alpha(0.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Icon(icons.Get(glyph)).Style(s.FontSize(size), s.TextColor(color.Alpha(0.75)))
		return
	}
	icon := ui.Icon(icons.Brand(name)).Style(s.FontSize(size))
	if tint.A > 0 {
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		icon.TextColor(tint)
	} else {
		// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
		icon.TextColor(color.Alpha(0.75))
	}
}
