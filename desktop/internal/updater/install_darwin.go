//go:build darwin

package updater

import (
	"os"
	"path/filepath"
)

// Install swaps the running .app bundle for the downloaded one. The
// returned func opens the new bundle once the app has quit.
func Install(path string) (RelaunchFunc, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if resolved, resolve_err := filepath.EvalSymlinks(exe); resolve_err == nil {
		exe = resolved
	}
	bundle := bundle_of(exe)
	if bundle == "" {
		return nil, ErrUnsupported
	}
	if err = replace_bundle(path, bundle); err != nil {
		return nil, err
	}
	return func() error { return start_detached("/usr/bin/open", "-n", bundle) }, nil
}

// check_writable reports whether the app bundle can be replaced: the new
// bundle is unpacked next to it and swapped in (#210).
func check_writable() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, resolve_err := filepath.EvalSymlinks(exe); resolve_err == nil {
		exe = resolved
	}
	bundle := bundle_of(exe)
	if bundle == "" {
		return ErrUnsupported
	}
	return dir_writable(filepath.Dir(bundle))
}
