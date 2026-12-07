package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

// long_lead_settings has one calendar whose only reminder is three days
// ahead of the meeting. Change alerts are off: the tests count reminders.
func long_lead_settings(url string) config.Settings {
	return config.Settings{
		CheckIntervalSeconds: 60,
		LateWindowMinutes:    10,
		DesktopNotifications: true,
		Calendars:            []config.CalendarConfig{{URL: url, ReminderMinutes: []int{4320}, NoChangeAlerts: true}},
	}
}

// A reminder asked for further ahead than the sent log keeps entries must
// not fire again once its entry is 48 hours old (#195). The log records the
// meeting start, so a restart two days after the reminder still knows it
// was sent.
func TestTick_LongLeadReminderNotRepeatedAfterRestart(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	start := now.Add(23 * time.Hour) // the 4320-minute reminder fell due 49 hours ago
	f := new_feed(t, ics_of(event("far", "Offsite", start)))
	dir := t.TempDir()
	key := fmt.Sprintf("far@%d", start.Unix())
	seed := fmt.Sprintf(`{%q:{"sent_at":%q,"start":%q}}`,
		key+"::4320", now.Add(-49*time.Hour).Format(time.RFC3339), start.Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(dir, calendar.StateFileName), []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := calendar.LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	var n notes
	e := New(long_lead_settings(f.srv.URL), s, n.fn, "")

	e.tick(context.Background())

	if len(n.list) != 0 {
		t.Errorf("a reminder sent 49 hours ago was repeated: %v", n.list)
	}
}

// The engine's own clock passing the 48-hour mark between two checks must
// not make it forget the reminder it just sent: one alert from the due time
// until the meeting, then none (#195).
func TestTick_LongLeadReminderFiresOnce(t *testing.T) {
	t0 := time.Date(2026, time.March, 2, 9, 0, 0, 0, time.UTC)
	start := t0.Add(72 * time.Hour) // the 4320-minute reminder is due at t0
	f := new_feed(t, ics_of(event("far", "Offsite", start)))
	clock := &wake_clock{now: t0}
	var n notes
	e := New(long_lead_settings(f.srv.URL), test_state(t), n.fn, "")
	e.now_fn = clock.Now

	e.tick(context.Background())
	for elapsed := 11 * time.Hour; elapsed < 72*time.Hour; elapsed += 11 * time.Hour {
		clock.advance(11 * time.Hour)
		e.tick(context.Background())
	}

	if len(n.list) != 1 || n.list[0] != "Meeting in 4320 min: Offsite" {
		t.Errorf("want exactly one alert, at the due time, got %v", n.list)
	}
}
