package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindEnvFile_UsesSettingsDir(t *testing.T) {
	// Set XDG_CONFIG_HOME to a temp dir so FindEnvFile falls through to settings dir.
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	got, err := FindEnvFile()
	if err != nil {
		t.Fatal(err)
	}
	// Should end with the app dir + .env
	expected_suffix := filepath.Join(appName, envFileName)
	if !hasSuffix(got, expected_suffix) {
		t.Errorf("FindEnvFile() = %q, expected suffix %q", got, expected_suffix)
	}
	// Directory should have been created.
	app_dir := filepath.Join(dir, appName)
	if _, err = os.Stat(app_dir); err != nil {
		t.Errorf("settings dir not created: %v", err)
	}
}

func TestFindEnvFile_FindsExistingFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	// Create the .env file inside the settings dir.
	app_dir := filepath.Join(dir, appName)
	if err := os.MkdirAll(app_dir, 0o700); err != nil {
		t.Fatal(err)
	}
	env_path := filepath.Join(app_dir, envFileName)
	if err := os.WriteFile(env_path, []byte("# test\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := FindEnvFile()
	if err != nil {
		t.Fatal(err)
	}
	if got != env_path {
		t.Errorf("FindEnvFile() = %q, want %q", got, env_path)
	}
}

func TestStateDir_ReturnsDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	got, err := StateDir()
	if err != nil {
		t.Fatal(err)
	}
	if got == "" {
		t.Error("StateDir() should return non-empty path")
	}
}

// hasSuffix returns true when s ends with suffix (using path separator).
func hasSuffix(s, suffix string) bool {
	if len(s) < len(suffix) {
		return false
	}
	return s[len(s)-len(suffix):] == suffix
}
