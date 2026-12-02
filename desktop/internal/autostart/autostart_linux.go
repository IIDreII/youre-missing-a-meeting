//go:build linux

package autostart

import (
	"os"
	"path/filepath"
	"text/template"
)

const desktop_tmpl = `[Desktop Entry]
Type=Application
Name=You're Missing a Meeting
Exec={{.ExecPath}}
Hidden=false
NoDisplay=false
X-GNOME-Autostart-enabled=true
`

func desktop_path() string {
	cfg := os.Getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(cfg, "autostart", "ymm.desktop")
}

// Set writes or removes the XDG autostart .desktop entry.
func Set(enabled bool, exec_path string) error {
	path := desktop_path()
	if !enabled {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	t := template.Must(template.New("desktop").Parse(desktop_tmpl))
	return t.Execute(f, struct{ ExecPath string }{exec_path})
}

// IsEnabled reports whether the .desktop autostart entry exists.
func IsEnabled() bool {
	_, err := os.Stat(desktop_path())
	return err == nil
}

func autostart_file_path() string { return desktop_path() }
