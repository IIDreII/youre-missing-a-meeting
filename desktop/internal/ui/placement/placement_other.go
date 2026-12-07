//go:build !windows && !(darwin && cgo) && !(linux && !wayland && cgo)

package placement

// capture_native and place_native do nothing where windows cannot be
// positioned (Wayland): there is no anchor to come back to.
func capture_native(any) (Anchor, bool) { return Anchor{}, false }

func place_native(any, Anchor) {}
