package widgets

import (
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/ui/theme"
)

// Setting a value a widget already has must leave it alone; the popover sets
// the same values every second.
func TestSettersIgnoreUnchangedValues(t *testing.T) {
	test.NewTempApp(t)
	b := NewIconButton(theme.IconRefresh, func() {})
	b.SetBusy(false)
	b.SetBusy(true)
	b.SetBusy(true)
	if !b.Busy {
		t.Error("SetBusy")
	}
	txt := NewText("x")
	txt.SetToken(txt.Token)
	p := NewPanel(txt, theme.ColorAlertSoft, 4, 4, 4)
	p.SetFill(p.Fill)
	s := NewSidebarItem("Calendars", theme.IconCalendar, func() {})
	s.SetCurrent(false)
	si := NewSavedIndicator()
	si.SetState(si.State, si.Reason)
	si.SetState(SaveFailed, "disk full")
	si.SetState(SaveFailed, "disk full")
	if si.State != SaveFailed || si.Reason != "disk full" {
		t.Error("SetState")
	}
}
