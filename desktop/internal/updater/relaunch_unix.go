//go:build linux || darwin

package updater

import (
	"os/exec"
	"syscall"
)

// start_detached starts name in its own session so it outlives this process.
func start_detached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
