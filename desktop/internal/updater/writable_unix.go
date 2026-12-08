//go:build unix

package updater

import "os"

// dir_writable reports whether an update could be unpacked in dir, by doing
// what the install does: create a staging folder there and remove it. A
// permissions check alone would miss a read-only volume (#210).
func dir_writable(dir string) error {
	probe, err := os.MkdirTemp(dir, ".ymm-update-")
	if err != nil {
		return not_writable(err)
	}
	return os.RemoveAll(probe)
}
