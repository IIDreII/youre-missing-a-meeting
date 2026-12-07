//go:build darwin && cgo

package placement

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

// ymm_mouse_location reports the pointer position in Cocoa screen
// coordinates, whose origin is the bottom-left of the main screen.
static void ymm_mouse_location(double *x, double *y) {
	NSPoint m = [NSEvent mouseLocation];
	*x = m.x;
	*y = m.y;
}

// ymm_place_near_pointer moves the window under the menu bar (or above the
// Dock) next to the point (mx, my): where the pointer was when the window was
// anchored, which may not be where it is now. Cocoa's origin is the
// bottom-left of the main screen, so "top" is the larger y.
static void ymm_place_near_pointer(uintptr_t handle, double mx, double my) {
	NSWindow *win = (NSWindow *)handle;
	NSPoint m = NSMakePoint(mx, my);
	NSScreen *screen = [NSScreen mainScreen];
	for (NSScreen *s in [NSScreen screens]) {
		if (NSMouseInRect(m, [s frame], NO)) {
			screen = s;
			break;
		}
	}
	NSRect vis = [screen visibleFrame];
	NSRect f = [win frame];
	CGFloat margin = 8;
	CGFloat x = m.x - f.size.width / 2;
	if (x > NSMaxX(vis) - f.size.width - margin) x = NSMaxX(vis) - f.size.width - margin;
	if (x < NSMinX(vis) + margin) x = NSMinX(vis) + margin;
	CGFloat top = NSMaxY(vis) - margin;
	if (m.y < NSMidY([screen frame])) {
		top = NSMinY(vis) + margin + f.size.height;
	}
	[win setHasShadow:YES];
	[win setFrameTopLeftPoint:NSMakePoint(x, top)];
}
*/
import "C"

import "fyne.io/fyne/v2/driver"

// capture_native remembers where the pointer is. The screen's visible frame
// is read again when placing, so it is not part of the anchor.
func capture_native(ctx any) (Anchor, bool) {
	mc, ok := ctx.(driver.MacWindowContext)
	if !ok || mc.NSWindow == 0 {
		return Anchor{}, false
	}
	var x, y C.double
	C.ymm_mouse_location(&x, &y)
	return Anchor{Pointer: Point{int(x), int(y)}}, true
}

// place_native moves the window next to the anchor's pointer, from the size
// it has now. It does not read the pointer again: it may have moved since
// the window was anchored.
func place_native(ctx any, a Anchor) {
	mc, ok := ctx.(driver.MacWindowContext)
	if !ok || mc.NSWindow == 0 {
		return
	}
	C.ymm_place_near_pointer(C.uintptr_t(mc.NSWindow), C.double(a.Pointer.X), C.double(a.Pointer.Y))
}
