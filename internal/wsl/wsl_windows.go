//go:build windows

package wsl

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func executable() (string, error) {
	if path, err := exec.LookPath("wsl.exe"); err == nil {
		return path, nil
	}
	if root := os.Getenv("SystemRoot"); root != "" {
		path := filepath.Join(root, "System32", "wsl.exe")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", ErrUnsupported
}

// Distros lists the installed distributions, asking wsl.exe. It starts a
// process, so callers keep it off the window thread.
func Distros(ctx context.Context) []string {
	exe, err := executable()
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--list", "--quiet")
	cmd.Env = append(os.Environ(), "WSL_UTF8=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	return ParseList(out)
}

// Supported reports whether this system has WSL.
func Supported() bool {
	_, err := executable()
	return err == nil
}

// RunScript runs script in the distribution and returns what it prints,
// for the system monitor.
func RunScript(ctx context.Context, s Settings, script string) (string, error) {
	exe, err := executable()
	if err != nil {
		return "", err
	}
	args := []string{}
	if s.Distro != "" {
		if !ValidName(s.Distro) {
			return "", errors.New("wsl: invalid distribution name")
		}
		args = append(args, "-d", s.Distro)
	}
	if s.User != "" {
		if !ValidUser(s.User) {
			return "", errors.New("wsl: invalid user name")
		}
		args = append(args, "--user", s.User)
	}
	args = append(args, "--cd", "~", "-e", "/bin/sh", "-c", scriptLine(script), "sh")
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	return string(out), err
}
