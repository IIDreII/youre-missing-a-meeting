package settings

import (
	"image/png"
	"os"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	w "github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/ui/widgets"
)

// text_right is the canvas x where t's text, as drawn, ends. A label that
// neither wraps nor truncates draws past its own bounds, so this measures
// the drawn string rather than the widget's size.
func text_right(t *w.Text) float32 {
	right := fyne.CurrentApp().Driver().AbsolutePositionForObject(t).X
	for _, o := range all_objects(t) {
		if c, ok := o.(*canvas.Text); ok {
			return right + fyne.MeasureText(c.Text, c.TextSize, c.TextStyle).Width
		}
	}
	return right
}

func find_text(root fyne.CanvasObject, s string) *w.Text {
	for _, o := range visible_objects(root) {
		if txt, ok := o.(*w.Text); ok && txt.Text == s {
			return txt
		}
	}
	return nil
}

// An expanded calendar at the default window size keeps every switch label
// (and caption) left of its switch. Set YMM_CAPTURE to a .png path to save
// the rendered window.
func TestCalendarEditor_SwitchLabelsFitLeftOfSwitch(t *testing.T) {
	a := new_themed_app()
	defer a.Quit()
	// A first run opens straight into an expanded new calendar.
	win := ShowWithExtras(a, config.DefaultSettings(), func(config.Settings) error { return nil }, Extras{})
	defer win.Close()
	win.Resize(fyne.NewSize(window_width, window_height))
	if p := os.Getenv("YMM_CAPTURE"); p != "" {
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, win.Canvas().Capture())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	rows := []struct{ label, caption string }{
		{"Skip meetings marked Free", ""},
		{"Skip all-day events", ""},
		{change_alerts_label, change_alerts_caption},
	}
	for _, r := range rows {
		sw := switch_after(win.Content(), r.label)
		if sw == nil {
			t.Fatalf("%q switch not found", r.label)
		}
		left := fyne.CurrentApp().Driver().AbsolutePositionForObject(sw).X
		for _, s := range []string{r.label, r.caption} {
			if s == "" {
				continue
			}
			text := find_text(win.Content(), s)
			if text == nil {
				t.Fatalf("%q not found", s)
			}
			if right := text_right(text); right > left {
				t.Errorf("%q runs under its switch: text ends at %.1f, switch starts at %.1f", s, right, left)
			}
			if !text.Ellipsis {
				t.Errorf("%q does not truncate", s)
			}
		}
	}
}

// chip_flow is the "Remind me before" chip row.
func chip_flow(root fyne.CanvasObject) *fyne.Container {
	for _, o := range visible_objects(root) {
		c, ok := o.(*fyne.Container)
		if !ok {
			continue
		}
		for _, child := range c.Objects {
			if chip, ok := child.(*w.Chip); ok && chip.Label == "0m" {
				return c
			}
		}
	}
	return nil
}

// used_height is how far down a container's laid-out children reach.
func used_height(c *fyne.Container) float32 {
	var bottom float32
	for _, o := range c.Objects {
		if o.Visible() && o.Position().Y+o.Size().Height > bottom {
			bottom = o.Position().Y + o.Size().Height
		}
	}
	return bottom
}

// Widening the window lets the reminder chips fit on fewer rows; the row
// must shrink with them instead of keeping the narrow layout's height.
func TestCalendarEditor_ChipRowFollowsWidth(t *testing.T) {
	a := new_themed_app()
	defer a.Quit()
	win := ShowWithExtras(a, config.DefaultSettings(), func(config.Settings) error { return nil }, Extras{})
	defer win.Close()
	for _, width := range []float32{window_width, 900, window_width} {
		win.Resize(fyne.NewSize(width, window_height))
		flow := chip_flow(win.Content())
		if flow == nil {
			t.Fatal("chip row not found")
		}
		if got, want := flow.Size().Height, used_height(flow); got != want {
			t.Errorf("at width %.0f the chip row is %.1f tall but its chips use %.1f", width, got, want)
		}
	}
}
