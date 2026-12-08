//go:build unix

package updater

import (
	"errors"
	"syscall"
)

// is_read_only_fs reports whether err is a write to a read-only file
// system. That is how macOS answers for an app that was run from a disk
// image or translocated by Gatekeeper, and it is not a permission error
// (#210).
func is_read_only_fs(err error) bool {
	return errors.Is(err, syscall.EROFS)
}
