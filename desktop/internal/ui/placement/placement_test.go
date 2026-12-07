package placement

import (
	"testing"

	"fyne.io/fyne/v2"
)

func TestAnchor(t *testing.T) {
	screen := rect{0, 0, 1920, 1040} // work area above a 40 px bottom taskbar
	cases := []struct {
		name           string
		px, py         int
		work           rect
		want_x, want_y int
	}{
		{"bottom taskbar, tray at right", 1800, 1060, screen, 1920 - 360 - 8, 1040 - 500 - 8},
		{"bottom taskbar, centered on pointer", 1000, 1060, screen, 1000 - 180, 1040 - 500 - 8},
		{"top menu bar (macOS)", 1700, 10, rect{0, 25, 1440, 900}, 1440 - 360 - 8, 25 + 8},
		{"left taskbar", 20, 600, rect{48, 0, 1920, 1080}, 48 + 8, 600 - 250},
		{"right taskbar", 1900, 300, rect{0, 0, 1872, 1080}, 1872 - 360 - 8, 300 - 250},
		{"pointer inside work area, lower half", 1500, 1000, rect{0, 0, 1920, 1080}, 1500 - 180, 1000 - 500 - 8},
		{"pointer inside work area, upper half", 1500, 12, rect{0, 0, 1920, 1080}, 1500 - 180, 12 + 8},
	}
	for _, c := range cases {
		x, y := anchor(c.px, c.py, 360, 500, c.work)
		if x != c.want_x || y != c.want_y {
			t.Errorf("%s: got (%d,%d), want (%d,%d)", c.name, x, y, c.want_x, c.want_y)
		}
	}
}

// edge is the edge of the popover that stays put when its height changes.
type edge int

const (
	// edge_bottom is opened against the bottom of the work area, or above
	// the pointer inside it.
	edge_bottom edge = iota
	// edge_top is opened against the top of the work area, or below the
	// pointer inside it.
	edge_top
	// edge_centre is opened beside a side panel, level with the pointer.
	edge_centre
)

// anchored_cases is every edge a popover can open against: where the pointer
// was, the work area, and the edge that must stay where it was.
var anchored_cases = []struct {
	name   string
	px, py int
	work   rect
	steady edge
}{
	{"bottom taskbar", 1800, 1060, rect{0, 0, 1920, 1040}, edge_bottom},
	{"top panel", 1700, 10, rect{0, 25, 1440, 900}, edge_top},
	{"left panel", 20, 600, rect{48, 0, 1920, 1080}, edge_centre},
	{"right panel", 1900, 300, rect{0, 0, 1872, 1080}, edge_centre},
	{"pointer inside, lower half", 1500, 1000, rect{0, 0, 1920, 1080}, edge_bottom},
	{"pointer inside, upper half", 1500, 12, rect{0, 0, 1920, 1080}, edge_top},
}

func TestAnchor_HeightChangeKeepsAnchoredEdge(t *testing.T) {
	const opened = 500
	for _, c := range anchored_cases {
		t.Run(c.name, func(t *testing.T) {
			x0, y0 := anchor(c.px, c.py, 360, opened, c.work)
			for _, h := range []int{560, 410, opened, 333} { // grows, shrinks, back, odd
				x, y := anchor(c.px, c.py, 360, h, c.work)
				if x != x0 {
					t.Errorf("height %d: x = %d, want %d", h, x, x0)
				}
				switch c.steady {
				case edge_bottom:
					if y+h != y0+opened {
						t.Errorf("height %d: bottom edge = %d, want %d", h, y+h, y0+opened)
					}
				case edge_top:
					if y != y0 {
						t.Errorf("height %d: top edge = %d, want %d", h, y, y0)
					}
				case edge_centre:
					if y+h/2 != y0+opened/2 {
						t.Errorf("height %d: centre = %d, want %d", h, y+h/2, y0+opened/2)
					}
				}
				if y < c.work.top+margin || y+h > c.work.bottom-margin {
					t.Errorf("height %d: (%d to %d) leaves the work area", h, y, y+h)
				}
			}
		})
	}
}

func TestAnchor_TallerThanTheWorkAreaKeepsTopOnScreen(t *testing.T) {
	for _, c := range anchored_cases {
		t.Run(c.name, func(t *testing.T) {
			h := c.work.bottom - c.work.top + 100
			if _, y := anchor(c.px, c.py, 360, h, c.work); y != c.work.top+margin {
				t.Errorf("height %d: top = %d, want %d so the header stays on screen", h, y, c.work.top+margin)
			}
		})
	}
}

func TestAnchor_GrownPastTheRoomAboveThePointerIsClamped(t *testing.T) {
	// 600 px down a 1080 px screen is the lower half, so the popover opens
	// above the pointer, where 700 px no longer fit.
	work := rect{0, 0, 1920, 1080}
	if _, y := anchor(1500, 600, 360, 700, work); y != work.top+margin {
		t.Errorf("top = %d, want %d", y, work.top+margin)
	}
}

// fake_window hands placement a platform context with no window system
// behind it. The embedded fyne.Window is nil: placement calls nothing on it
// but RunNative.
type fake_window struct {
	fyne.Window
	ctx any
}

func (w *fake_window) RunNative(fn func(any)) { fn(w.ctx) }

// plain_window has no platform context, like the Fyne test driver's windows.
type plain_window struct{ fyne.Window }

// native_calls records what the per-platform steps were asked to do.
type native_calls struct {
	captures int
	ctxs     []any
	placed   []Anchor
}

// fake_native swaps the per-platform steps for recorders until the test
// ends. Every capture reports a and ok.
func fake_native(t *testing.T, a Anchor, ok bool) *native_calls {
	t.Helper()
	c := &native_calls{}
	capture_hook = func(ctx any) (Anchor, bool) {
		c.captures++
		c.ctxs = append(c.ctxs, ctx)
		return a, ok
	}
	place_hook = func(ctx any, at Anchor) {
		c.ctxs = append(c.ctxs, ctx)
		c.placed = append(c.placed, at)
	}
	t.Cleanup(func() { capture_hook, place_hook = capture_native, place_native })
	return c
}

func TestNearPointer_PlacesAtTheAnchorItCaptured(t *testing.T) {
	want := Anchor{Pointer: Point{1800, 1060}, work: rect{0, 0, 1920, 1040}}
	c := fake_native(t, want, true)
	ctx := &struct{}{}

	got := NearPointer(&fake_window{ctx: ctx})
	if got == nil || *got != want {
		t.Fatalf("NearPointer = %v, want %v", got, want)
	}
	if c.captures != 1 || len(c.placed) != 1 || c.placed[0] != want {
		t.Errorf("captures = %d, placed at %v; want one of each, at %v", c.captures, c.placed, want)
	}
	if len(c.ctxs) != 2 || c.ctxs[0] != ctx || c.ctxs[1] != ctx {
		t.Errorf("the platform steps ran with %v, want the window's context %v", c.ctxs, ctx)
	}
}

func TestNearPointer_NothingToAnchorTo(t *testing.T) {
	want := Anchor{Pointer: Point{1800, 1060}}
	t.Run("the window system reports no pointer", func(t *testing.T) {
		c := fake_native(t, want, false)
		if got := NearPointer(&fake_window{}); got != nil {
			t.Errorf("NearPointer = %v, want nil", got)
		}
		if len(c.placed) != 0 {
			t.Errorf("placed at %v without an anchor", c.placed)
		}
	})
	t.Run("the window has no platform context", func(t *testing.T) {
		c := fake_native(t, want, true)
		if got := NearPointer(plain_window{}); got != nil {
			t.Errorf("NearPointer = %v, want nil", got)
		}
		if c.captures != 0 || len(c.placed) != 0 {
			t.Errorf("captures = %d, placed at %v; want none", c.captures, c.placed)
		}
	})
}

func TestAtAnchor_PlacesWithoutCapturing(t *testing.T) {
	want := Anchor{Pointer: Point{1800, 1060}, work: rect{0, 0, 1920, 1040}}
	c := fake_native(t, Anchor{}, true)
	AtAnchor(&fake_window{}, want)
	if c.captures != 0 {
		t.Errorf("AtAnchor read the pointer %d times; it must use the stored anchor", c.captures)
	}
	if len(c.placed) != 1 || c.placed[0] != want {
		t.Errorf("placed at %v, want %v", c.placed, want)
	}

	c = fake_native(t, want, true)
	AtAnchor(plain_window{}, want)
	if c.captures != 0 || len(c.placed) != 0 {
		t.Errorf("a window without a platform context: captures = %d, placed at %v", c.captures, c.placed)
	}
}
