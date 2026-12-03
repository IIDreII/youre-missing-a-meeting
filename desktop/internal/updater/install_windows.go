//go:build windows

package updater

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Install checks the downloaded installer. The returned func starts it once
// the app has quit, so it can replace ymm.exe; Windows asks for permission
// (UAC) because the app is installed under Program Files.
func Install(path string) (RelaunchFunc, error) {
	if !strings.EqualFold(filepath.Ext(path), ".exe") {
		return nil, errors.New("the download is not an installer")
	}
	return func() error {
		verb, err := windows.UTF16PtrFromString("open")
		if err != nil {
			return err
		}
		file, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return err
		}
		dir, err := windows.UTF16PtrFromString(filepath.Dir(path))
		if err != nil {
			return err
		}
		return windows.ShellExecute(0, verb, file, nil, dir, windows.SW_SHOWNORMAL)
	}, nil
}
