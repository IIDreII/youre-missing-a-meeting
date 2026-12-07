// Package placement moves the borderless tray popover next to the tray icon.
//
// Fyne has no API to position a window, and no tray icon coordinates, so each
// platform reads the pointer position at the moment of the tray click (which
// is over the icon) and moves the native window there, kept inside the
// monitor's work area. Where that is impossible (Wayland) the window stays
// where the window manager put it.
package placement

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

// margin keeps the popover off the screen edge and the taskbar.
const margin = 8

// rect is a screen rectangle in physical pixels.
type rect struct{ left, top, right, bottom int }

// Point is a position on the desktop in physical pixels, in the coordinate
// system the platform moves windows in.
type Point struct{ X, Y int }

// Anchor is where a window was placed next to: the pointer at the time and,
// where the platform reports one, the work area of the monitor it is on. It
// stays valid while the window's size changes, so the window can be put back
// against the same edge.
type Anchor struct {
	// Pointer is where the pointer was when the window was placed.
	Pointer Point
	work    rect
}

// capture_hook and place_hook are the per-platform steps, reached through
// variables so tests can stand in for the window system.
var (
	capture_hook = capture_native
	place_hook   = place_native
)

// anchor works out the popover's top-left corner from the pointer position
// and the work area (the monitor minus taskbars and menu bars). The tray is
// on whichever side of the work area the pointer is outside of; when the
// pointer is inside it (a tray tucked into a panel the OS does not reserve),
// the half of the screen it is in decides.
func anchor(px, py, w, h int, work rect) (x, y int) {
	clamp := func(v, lo, hi int) int {
		if hi < lo {
			return lo
		}
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	x = clamp(px-w/2, work.left+margin, work.right-w-margin)
	switch {
	case py >= work.bottom:
		y = work.bottom - h - margin
	case py < work.top:
		y = work.top + margin
	case px < work.left:
		x = work.left + margin
		y = py - h/2
	case px >= work.right:
		x = work.right - w - margin
		y = py - h/2
	case py > (work.top+work.bottom)/2:
		y = py - h - margin
	default:
		y = py + margin
	}
	// One taller than the work area keeps its top (and so its header) on
	// screen rather than the edge it hangs from.
	return x, clamp(y, work.top+margin, work.bottom-h-margin)
}

// NearPointer moves win next to the pointer and returns the anchor it was
// placed at, or nil where the platform cannot position windows. Call it on
// the Fyne goroutine after the window has been shown, so its native handle
// exists.
func NearPointer(win fyne.Window) *Anchor {
	var a *Anchor
	with_native(win, func(ctx any) {
		captured, ok := capture_hook(ctx)
		if !ok {
			return
		}
		place_hook(ctx, captured)
		a = &captured
	})
	return a
}

// AtAnchor moves win back to a after its size changed, so the edge it was
// placed against stays where it was. Like NearPointer it must run on the
// Fyne goroutine, after the resize.
func AtAnchor(win fyne.Window, a Anchor) {
	with_native(win, func(ctx any) { place_hook(ctx, a) })
}

// with_native runs fn with win's platform context, where it has one.
func with_native(win fyne.Window, fn func(ctx any)) {
	nw, ok := win.(driver.NativeWindow)
	if !ok {
		return
	}
	nw.RunNative(fn)
}
