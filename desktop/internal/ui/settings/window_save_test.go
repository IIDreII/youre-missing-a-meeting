package settings

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

func find_button(t *testing.T, win fyne.Window, label string) *widget.Button {
	t.Helper()
	for _, o := range test.LaidOutObjects(win.Content()) {
		if b, ok := o.(*widget.Button); ok && b.Text == label {
			return b
		}
	}
	t.Fatalf("button %q not found", label)
	return nil
}

func TestSave_InvalidSettingsNotSaved(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	saved := false
	win := Show(a, config.DefaultSettings(), func(config.Settings) { saved = true })
	test.Tap(find_button(t, win, "Save"))

	if saved {
		t.Error("settings with no calendar must not be saved")
	}
}

func TestSave_ValidSettingsSaved(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	cfg := config.DefaultSettings()
	cfg.Calendars = []config.CalendarConfig{{URL: "https://example.com/cal.ics", ReminderMinutes: []int{5}}}
	saved := false
	win := Show(a, cfg, func(config.Settings) { saved = true })
	test.Tap(find_button(t, win, "Save"))

	if !saved {
		t.Error("valid settings were not saved")
	}
}
