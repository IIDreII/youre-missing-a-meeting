package config

import (
	"os"
	"path/filepath"
	"runtime"
)

const envFileName = ".env"
const appName = "youre-missing-a-meeting"

// FindEnvFile returns the path to the .env file.
// Search order:
//  1. Next to the executable
//  2. Current working directory
//  3. OS user-settings directory (created if necessary)
func FindEnvFile() (string, error) {
	// 1. Next to the executable
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), envFileName)
		if _, err = os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	// 2. Current working directory
	if cwd, err := os.Getwd(); err == nil {
		candidate := filepath.Join(cwd, envFileName)
		if _, err = os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	// 3. OS settings dir (create it if needed)
	dir, err := settingsDir()
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, envFileName), nil
}

func settingsDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("APPDATA")
		if base == "" {
			base, _ = os.UserHomeDir()
		}
		return filepath.Join(base, appName), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", appName), nil
	default:
		cfg := os.Getenv("XDG_CONFIG_HOME")
		if cfg == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			cfg = filepath.Join(home, ".config")
		}
		return filepath.Join(cfg, appName), nil
	}
}

// StateDir returns the directory for persistent state (sent-reminder log).
// It is the same as settingsDir.
func StateDir() (string, error) {
	return settingsDir()
}
