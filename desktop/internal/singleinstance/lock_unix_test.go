//go:build !windows

package singleinstance

import (
	"os"
	"path/filepath"
	"testing"
)

// A symlink planted at the lock path must not be followed.
func TestAcquire_RefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "victim")
	if err := os.Symlink(target, filepath.Join(dir, lock_file_name)); err != nil {
		t.Fatal(err)
	}
	release, err := Acquire(dir)
	if err == nil {
		release()
		t.Fatal("Acquire followed a symlink at the lock path")
	}
	if _, stat_err := os.Stat(target); !os.IsNotExist(stat_err) {
		t.Error("symlink target was created")
	}
}
