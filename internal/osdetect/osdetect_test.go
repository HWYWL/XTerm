package osdetect

import "testing"

func TestClassify(t *testing.T) {
	tests := []struct {
		banner, output string
		want           System
	}{
		{"SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13", "", "ubuntu"},
		{"SSH-2.0-OpenSSH_9.2p1 Debian-2+deb12u3", "", "debian"},
		{"SSH-2.0-OpenSSH", "kernel=Linux\nid=rocky\n", "rocky"},
		{"SSH-2.0-OpenSSH", "kernel=Linux\nid=almalinux\n", "almalinux"},
		{"SSH-2.0-OpenSSH", "kernel=Linux\nid=opensuse-leap\n", "opensuse"},
		{"SSH-2.0-OpenSSH", "kernel=Linux\nid=alpine\n", "alpine"},
		{"SSH-2.0-OpenSSH", "kernel=Linux\nid=amzn\n", "amazonlinux"},
		{"SSH-2.0-OpenSSH", "kernel=Linux\nid=ol\n", "oraclelinux"},
		{"SSH-2.0-OpenSSH", "kernel=Linux\nid=alinux\n", "alibabacloudlinux"},
		{"SSH-2.0-OpenSSH", "kernel=Linux\nid=arch\n", "arch"},
		{"SSH-2.0-OpenSSH", "kernel=Linux\nid=weird\n", "linux"},
		{"SSH-2.0-OpenSSH_9.0 FreeBSD", "", "freebsd"},
		{"SSH-2.0-OpenSSH_for_Windows_9.5", "", "windows"},
		{"SSH-2.0-OpenSSH", "kernel=VMkernel\n", ""},
	}
	for _, tt := range tests {
		if got := Classify(tt.banner, tt.output); got != tt.want {
			t.Errorf("Classify(%q, %q) = %q, want %q", tt.banner, tt.output, got, tt.want)
		}
	}
}

func TestBrand(t *testing.T) {
	for _, s := range []System{"ubuntu", "debian", "fedora", "redhat", "centos", "rocky", "almalinux", "opensuse", "alpine", "arch", "freebsd", "windows", "amazonlinux", "oraclelinux", "azurelinux", "alibabacloudlinux", "tencentos"} {
		if Brand(s) == "" {
			t.Errorf("no brand for %s", s)
		}
	}
	if Brand("almalinux") != "alma" {
		t.Errorf("almalinux brand %q", Brand("almalinux"))
	}
	if Brand("unknown") != "" {
		t.Errorf("unknown brand %q", Brand("unknown"))
	}
}
