//go:build !windows

package wsl

import "context"

func executable() (string, error) { return "", ErrUnsupported }

// Distros lists nothing where WSL is not installed.
func Distros(context.Context) []string { return nil }

// Supported reports whether this system has WSL.
func Supported() bool { return false }

// RunScript is not available where WSL is not installed.
func RunScript(context.Context, Settings, string) (string, error) { return "", ErrUnsupported }
