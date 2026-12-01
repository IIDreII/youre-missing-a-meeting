//go:build windows

package autostart

import (
	"golang.org/x/sys/windows/registry"
)

const reg_run_key = `Software\Microsoft\Windows\CurrentVersion\Run`
const reg_app_name = "YoureM issingAMeeting"

// Set adds or removes the app from the Windows Run registry key.
func Set(enabled bool, exec_path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, reg_run_key, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enabled {
		err = k.DeleteValue(reg_app_name)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	return k.SetStringValue(reg_app_name, exec_path)
}

// IsEnabled reports whether the app is registered under the Run key.
func IsEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, reg_run_key, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetStringValue(reg_app_name)
	return err == nil
}
