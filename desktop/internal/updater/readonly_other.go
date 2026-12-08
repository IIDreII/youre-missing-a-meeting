//go:build !unix

package updater

// is_read_only_fs is false where the platform has no read-only file system
// error of its own; permission errors are recognised everywhere.
func is_read_only_fs(error) bool {
	return false
}
