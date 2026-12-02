package calendar

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestLoadState_NewDir(t *testing.T) {
	dir := t.TempDir()
	s, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s == nil {
		t.Fatal("expected non-nil state")
	}
}

func TestLoadState_MissingFile(t *testing.T) {
	dir := t.TempDir()
	s, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.HasSent("uid", 5) {
		t.Error("fresh state should have no sent entries")
	}
}

func TestMarkSent_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, _ := LoadState(dir)

	if err := s.MarkSent("uid1", 5); err != nil {
		t.Fatal(err)
	}
	if !s.HasSent("uid1", 5) {
		t.Error("expected HasSent true after MarkSent")
	}
	if s.HasSent("uid1", 10) {
		t.Error("different minutesBefore should not be marked")
	}
	if s.HasSent("uid2", 5) {
		t.Error("different uid should not be marked")
	}
}

func TestMarkSent_Persistence(t *testing.T) {
	dir := t.TempDir()
	s, _ := LoadState(dir)
	if err := s.MarkSent("uid1", 5); err != nil {
		t.Fatal(err)
	}

	// Reload from disk.
	s2, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !s2.HasSent("uid1", 5) {
		t.Error("state not persisted across reload")
	}
}

func TestPrune_RemovesOldEntries(t *testing.T) {
	dir := t.TempDir()
	s, _ := LoadState(dir)
	_ = s.MarkSent("old", 5)

	// Artificially age the entry beyond statePruneAge.
	s.mu.Lock()
	s.entries[stateKey("old", 5)] = stateEntry{SentAt: time.Now().Add(-statePruneAge - time.Hour)}
	s.mu.Unlock()

	if err := s.Prune(); err != nil {
		t.Fatal(err)
	}
	if s.HasSent("old", 5) {
		t.Error("old entry should have been pruned")
	}
}

func TestPrune_KeepsRecentEntries(t *testing.T) {
	dir := t.TempDir()
	s, _ := LoadState(dir)
	_ = s.MarkSent("recent", 5)

	if err := s.Prune(); err != nil {
		t.Fatal(err)
	}
	if !s.HasSent("recent", 5) {
		t.Error("recent entry should not be pruned")
	}
}

func TestLoadState_CorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/state.json"
	if err := os.WriteFile(path, []byte("not json {{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadState(dir)
	if err != nil {
		t.Fatal("corrupt state should not return error, got:", err)
	}
	if s.HasSent("any", 5) {
		t.Error("corrupt state should start empty")
	}
}

// save() should return an error when the target directory is not writable.
func TestState_Save_ReadOnlyDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not supported on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("root ignores chmod restrictions")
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

	s := &State{
		path:    dir + "/state.json",
		entries: map[string]stateEntry{stateKey("x", 5): {SentAt: time.Now()}},
	}
	if err := s.save(); err == nil {
		t.Error("expected error saving to read-only directory")
	}
}

// LoadState returns an error when the file exists but is not readable.
func TestLoadState_UnreadableFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not supported on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("root ignores chmod restrictions")
	}
	dir := t.TempDir()
	path := dir + "/state.json"
	if err := os.WriteFile(path, []byte("{}"), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Errorf("restore state file permissions: %v", err)
		}
	})

	_, err := LoadState(dir)
	if err == nil {
		t.Error("expected error for unreadable state file")
	}
}

func TestStateKey(t *testing.T) {
	k := stateKey("my-uid", 10)
	if k != "my-uid::10" {
		t.Errorf("unexpected key: %q", k)
	}
}

func TestLoadState_PrunesOnLoad(t *testing.T) {
	dir := t.TempDir()
	s, _ := LoadState(dir)
	_ = s.MarkSent("old", 5)

	s.mu.Lock()
	s.entries[stateKey("old", 5)] = stateEntry{SentAt: time.Now().Add(-statePruneAge - time.Hour)}
	s.mu.Unlock()
	_ = s.save()

	s2, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s2.HasSent("old", 5) {
		t.Error("old entry should be pruned on load")
	}
}

// TestState_SaveError_UnwritablePath verifies that save() surfaces an error
// when the path is under a file (not a directory), making MkdirAll fail.
func TestState_SaveError_UnwritablePath(t *testing.T) {
	dir := t.TempDir()

	// Create a regular file where the state subdirectory would need to go.
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Point the state path inside the file (treating it as a dir) so MkdirAll fails.
	s := &State{
		path:    filepath.Join(blocker, "state.json"),
		entries: map[string]stateEntry{},
	}

	if err := s.save(); err == nil {
		t.Error("expected error saving to unwritable path, got nil")
	}
}

// TestState_SaveError_WriteFileFails verifies that save() surfaces an error
// when the tmp file cannot be written (path under a read-only directory).
func TestState_SaveError_WriteFileFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not supported on Windows")
	}
	if os.Getuid() == 0 {
		t.Skip("running as root: permission checks are bypassed, test not meaningful")
	}

	dir := t.TempDir()
	state_dir := filepath.Join(dir, "state")
	if err := os.MkdirAll(state_dir, 0o700); err != nil {
		t.Fatal(err)
	}

	s := &State{
		path:    filepath.Join(state_dir, "state.json"),
		entries: map[string]stateEntry{},
	}

	// Make the directory read-only so WriteFile fails on the .tmp file.
	if err := os.Chmod(state_dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(state_dir, 0o700) })

	if err := s.save(); err == nil {
		t.Error("expected error when write is blocked by permissions, got nil")
	}
}
