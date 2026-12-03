//go:build linux

package updater

import (
	"os"
	"path/filepath"
)

// Install replaces the running binary with the one in the downloaded
// archive. The returned func starts the new binary once the app has quit.
func Install(path string) (RelaunchFunc, error) {
	exe, err := executable()
	if err != nil {
		return nil, err
	}
	if err = replace_binary(path, exe); err != nil {
		return nil, err
	}
	args := append([]string(nil), os.Args[1:]...)
	return func() error { return start_detached(exe, args...) }, nil
}

// executable finds the running binary; tests point it elsewhere.
var executable = running_executable

func running_executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}
