//go:build !darwin && !linux && !windows

package autostart

func Set(_ bool, _ string) error  { return nil }
func IsEnabled() bool             { return false }
func autostart_file_path() string { return "" }
