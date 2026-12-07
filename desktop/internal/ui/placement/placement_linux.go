//go:build linux && !wayland && cgo

package placement

/*
#cgo pkg-config: x11
#include <X11/Xlib.h>

// ymm_pointer_and_screen reports the pointer position and the size of the
// screen it is on. Returns 0 on failure.
static int ymm_pointer_and_screen(int *px, int *py, int *sw, int *sh) {
	Display *d = XOpenDisplay(NULL);
	if (!d) return 0;
	Window root = DefaultRootWindow(d), child;
	int wx, wy;
	unsigned int mask;
	int ok = XQueryPointer(d, root, &root, &child, px, py, &wx, &wy, &mask);
	*sw = DisplayWidth(d, DefaultScreen(d));
	*sh = DisplayHeight(d, DefaultScreen(d));
	XCloseDisplay(d);
	return ok;
}

static void ymm_move(unsigned long win, int x, int y) {
	Display *d = XOpenDisplay(NULL);
	if (!d) return;
	XMoveWindow(d, (Window)win, x, y);
	XFlush(d);
	XCloseDisplay(d);
}

static void ymm_size(unsigned long win, int *w, int *h) {
	Display *d = XOpenDisplay(NULL);
	if (!d) return;
	XWindowAttributes attrs;
	if (XGetWindowAttributes(d, (Window)win, &attrs)) {
		*w = attrs.width;
		*h = attrs.height;
	}
	XCloseDisplay(d);
}
*/
import "C"

import "fyne.io/fyne/v2/driver"

// linux_panel is the height assumed for a desktop panel that the work area
// does not report (X11 has no portable per-monitor work area).
const linux_panel = 32

// capture_native remembers where the pointer is and the work area that
// implies.
func capture_native(ctx any) (Anchor, bool) {
	xc, ok := ctx.(driver.X11WindowContext)
	if !ok || xc.WindowHandle == 0 {
		return Anchor{}, false
	}
	var px, py, sw, sh C.int
	if C.ymm_pointer_and_screen(&px, &py, &sw, &sh) == 0 {
		return Anchor{}, false
	}
	// Treat a pointer within a panel's height of the edge as being on that
	// panel, so the popover sits beside it rather than over it.
	work := rect{0, 0, int(sw), int(sh)}
	if int(py) >= int(sh)-linux_panel {
		work.bottom = int(sh) - linux_panel
	} else if int(py) < linux_panel {
		work.top = linux_panel
	}
	return Anchor{Pointer: Point{int(px), int(py)}, work: work}, true
}

// place_native moves the window next to the anchor's pointer, from the size
// it has now. It does not read the pointer again: it may have moved since
// the window was anchored.
func place_native(ctx any, a Anchor) {
	xc, ok := ctx.(driver.X11WindowContext)
	if !ok || xc.WindowHandle == 0 {
		return
	}
	var w, h C.int
	C.ymm_size(C.ulong(xc.WindowHandle), &w, &h)
	if w == 0 || h == 0 {
		return
	}
	x, y := anchor(a.Pointer.X, a.Pointer.Y, int(w), int(h), a.work)
	C.ymm_move(C.ulong(xc.WindowHandle), C.int(x), C.int(y))
}
