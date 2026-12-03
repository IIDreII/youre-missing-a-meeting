//go:build !linux && !darwin && !windows

package updater

// Install is not available on this platform.
func Install(string) (RelaunchFunc, error) {
	return nil, ErrUnsupported
}
