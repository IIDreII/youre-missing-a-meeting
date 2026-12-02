package config

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// errWriter always returns an error on Write.
type errWriter struct{}

func (e errWriter) Write(p []byte) (int, error) {
	return 0, errors.New("write error")
}

func TestWriteTo_Error(t *testing.T) {
	src := "KEY=value\n"
	ef, _ := parseEnvFile(strings.NewReader(src))

	err := ef.writeTo(errWriter{})
	if err == nil {
		t.Error("writeTo should return error when Write fails")
	}
}

func TestSaveSettingsToWriter_Error(t *testing.T) {
	ef := NewEnvFile()
	s := DefaultSettings()
	s.Calendars = []CalendarConfig{
		{URL: "https://example.com/cal.ics", ReminderMinutes: []int{5}},
	}

	err := SaveSettingsToWriter(ef, s, errWriter{})
	if err == nil {
		t.Error("SaveSettingsToWriter should return error when writer fails")
	}
}

func TestLoadSettingsFromReader_Error(t *testing.T) {
	// Use an errReader that returns an error mid-read.
	_, _, err := LoadSettingsFromReader(&errReader{})
	if err == nil {
		t.Error("LoadSettingsFromReader should return error on read failure")
	}
}

// errReader returns an error on Read.
type errReader struct{}

func (e *errReader) Read(p []byte) (int, error) {
	return 0, errors.New("read error")
}

func TestParseHeaders_Empty(t *testing.T) {
	h := parseHeaders("")
	if h != nil {
		t.Errorf("parseHeaders('') should return nil, got %v", h)
	}
}

func TestParseHeaders_NoColon(t *testing.T) {
	h := parseHeaders("bad-entry-no-colon")
	if len(h) != 0 {
		t.Errorf("parseHeaders with no colon should return empty/nil, got %v", h)
	}
}

func TestSaveAtomic_MissingDir(t *testing.T) {
	ef := NewEnvFile()
	// Try to save to a non-existent directory.
	err := ef.saveAtomic("/tmp/nonexistent-dir-xyz/subdir/.env")
	if err == nil {
		t.Error("saveAtomic to missing dir should fail")
	}
}

func TestLoadSettings_ReadError(t *testing.T) {
	// A file that exists but is a directory — os.Open succeeds but parseEnvFile will not error.
	// Instead we test the missing-file path returns no error.
	_, s, err := LoadSettings("/tmp/nonexistent-env-file-abc.env")
	if err != nil {
		t.Fatal("missing file should return default settings, not error")
	}
	if s.CheckIntervalSeconds <= 0 {
		t.Error("expected default settings for missing file")
	}
}

// LoadSettings returns an error when the file exists but is not readable.
func TestLoadSettings_PermissionError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not supported on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("KEY=value\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Errorf("restore .env permissions: %v", err)
		}
	})

	_, _, err := LoadSettings(path)
	if err == nil {
		t.Error("expected error for unreadable settings file")
	}
}

// saveAtomic fails when the directory is read-only (CreateTemp fails).
func TestSaveAtomic_ReadOnlyDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not supported on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Errorf("restore directory permissions: %v", err)
		}
	})

	ef := NewEnvFile()
	err := ef.saveAtomic(filepath.Join(dir, ".env"))
	if err == nil {
		t.Error("expected error saving to read-only directory")
	}
}

// Ensure the io.Writer interface is satisfied (compile check only).
var _ io.Writer = errWriter{}
