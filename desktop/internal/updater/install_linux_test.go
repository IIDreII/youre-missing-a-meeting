//go:build linux

package updater

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInstall_Linux(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "ymm")
	_ = os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	old := executable
	t.Cleanup(func() { executable = old })
	executable = func() (string, error) { return exe, nil }

	relaunch, err := Install(tar_gz(t, map[string]string{"ymm": "#!/bin/sh\nexit 0\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if err = relaunch(); err != nil {
		t.Errorf("relaunch: %v", err)
	}

	if _, err = Install(tar_gz(t, map[string]string{"other": "x"})); err == nil {
		t.Error("bad archive should fail")
	}
	executable = func() (string, error) { return "", errors.New("no exe") }
	if _, err = Install("unused"); err == nil {
		t.Error("executable error should be returned")
	}
	if _, err = running_executable(); err != nil {
		t.Errorf("running_executable: %v", err)
	}
}

func TestStartDetached_MissingProgram(t *testing.T) {
	if err := start_detached(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("missing program should fail")
	}
}
