// Package osdetect names the operating system of an SSH host from its
// identification banner and from /etc/os-release, for the host's icon.
package osdetect

import (
	"strings"
)

// Probe reads the kernel and the os-release ID in one command. It needs no
// privilege and writes a few bytes, so it is safe beside an open shell.
const Probe = `printf 'kernel=%s\n' "$(uname -s 2>/dev/null)"; if [ -r /etc/os-release ]; then . /etc/os-release; printf 'id=%s\n' "$ID"; fi`

// System is a canonical system name, as it is saved with a host. Empty is
// an unrecognized host.
type System string

// Classify reads the banner and the probe's output. A banner that names a
// system is a first guess; the probe's ID refines it. Linux without a
// known ID stays "linux", the default icon.
func Classify(banner, output string) System {
	banner = strings.ToLower(banner)
	var guess System
	switch {
	case strings.Contains(banner, "windows"), strings.Contains(banner, "win32-openssh"), strings.Contains(banner, "microsoft"):
		return "windows"
	case strings.Contains(banner, "darwin"), strings.Contains(banner, "macos"):
		return "macos"
	case strings.Contains(banner, "freebsd"):
		return "freebsd"
	case strings.Contains(banner, "ubuntu"):
		guess = "ubuntu"
	case strings.Contains(banner, "debian"):
		guess = "debian"
	}
	var kernel, id string
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch key {
		case "kernel":
			kernel = strings.ToLower(strings.TrimSpace(value))
		case "id":
			id = strings.ToLower(strings.Trim(strings.TrimSpace(value), `"'`))
		}
	}
	switch {
	case strings.HasPrefix(kernel, "darwin"):
		return "macos"
	case strings.HasPrefix(kernel, "freebsd"):
		return "freebsd"
	case strings.Contains(kernel, "mingw"), strings.Contains(kernel, "cygwin"), strings.Contains(kernel, "windows"):
		return "windows"
	}
	if system := byID(id); system != "" {
		return system
	}
	if strings.HasPrefix(kernel, "linux") {
		return "linux"
	}
	return guess
}

// byID maps the IDs of /etc/os-release to the names this client has an
// icon for. Derivatives without their own icon use their family's.
func byID(id string) System {
	switch id {
	case "ubuntu", "pop", "pop-os", "elementary", "zorin", "linuxmint", "kali", "deepin", "uos", "kylin":
		return "ubuntu"
	case "debian", "raspbian":
		return "debian"
	case "fedora":
		return "fedora"
	case "rhel", "redhat":
		return "redhat"
	case "centos":
		return "centos"
	case "rocky":
		return "rocky"
	case "almalinux", "alma":
		return "almalinux"
	case "opensuse", "opensuse-leap", "opensuse-tumbleweed", "opensuse-slowroll", "suse", "sles":
		return "opensuse"
	case "alpine":
		return "alpine"
	case "arch", "archarm", "manjaro", "endeavouros":
		return "arch"
	case "freebsd":
		return "freebsd"
	case "amzn", "amazonlinux":
		return "amazonlinux"
	case "ol", "oraclelinux":
		return "oraclelinux"
	case "mariner", "azurelinux":
		return "azurelinux"
	case "alinux", "aliyun", "alibabacloudlinux":
		return "alibabacloudlinux"
	case "tlinux", "tencentos":
		return "tencentos"
	}
	// A distribution whose ID has no icon of its own still gets a Linux
	// icon, as every SSH host did before this probe.
	for _, known := range []string{"linux", "gnu/linux"} {
		if id == known {
			return "linux"
		}
	}
	return ""
}

// Brand is the icon file for s: "" when the default host icon should be
// used instead.
func Brand(s System) string {
	switch s {
	case "ubuntu", "debian", "fedora", "redhat", "centos", "rocky",
		"opensuse", "alpine", "arch", "freebsd", "windows", "amazonlinux",
		"oraclelinux", "azurelinux", "alibabacloudlinux", "tencentos":
		return string(s)
	case "almalinux":
		return "alma"
	case "linux":
		return "linux"
	}
	return ""
}
