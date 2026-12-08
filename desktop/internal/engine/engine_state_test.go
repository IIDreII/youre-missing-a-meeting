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

// state_file_time is when dir/state.json was last written, or the zero time
// while there is no such file.
func state_file_time(t *testing.T, dir string) time.Time {
	t.Helper()
	fi, err := os.Stat(filepath.Join(dir, calendar.StateFileName))
	if os.IsNotExist(err) {
		return time.Time{}
	}
	if err != nil {
		t.Fatal(err)
	}
	return fi.ModTime()
}

// age_state_file dates state.json to a moment long past and returns that
// time. A rewrite dates it to now, whatever the clock's resolution, so a
// comparison with the returned time shows every write.
func age_state_file(t *testing.T, dir string) time.Time {
	t.Helper()
	long_past := time.Unix(0, 0)
	if err := os.Chtimes(filepath.Join(dir, calendar.StateFileName), long_past, long_past); err != nil {
		t.Fatal(err)
	}
	return state_file_time(t, dir)
}

// An idle machine must not have state.json rewritten on every check (#199):
// that was a write a minute, which wears SD cards and keeps antivirus busy.
func TestTick_IdleChecksDoNotRewriteState(t *testing.T) {
	start := time.Now().Add(5 * time.Minute) // its 5-minute reminder is due now
	f := new_feed(t, ics_of(event("idle", "Idle", start)))
	dir := t.TempDir()
	s, err := calendar.LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	var n notes
	e := New(change_settings(f.srv.URL), s, n.fn, "")

	e.tick(context.Background())
	if len(n.list) != 1 {
		t.Fatalf("want the reminder on the first check, got %v", n.list)
	}
	before := age_state_file(t, dir)

	for i := 0; i < 10; i++ {
		e.tick(context.Background())
	}

	if after := state_file_time(t, dir); !after.Equal(before) {
		t.Errorf("ten idle checks rewrote state.json: last written %v, want %v", after, before)
	}
}

// The less urgent reminders a dispatch covers are marked sent with it, or
// they would fire one after another on the following checks.
func TestDispatchAll_MarksSupersededMinutesSent(t *testing.T) {
	now := time.Now()
	start := now.Add(3 * time.Minute)
	meetings := []calendar.Meeting{{UID: "sup", Summary: "Standup", Start: start, End: start.Add(30 * time.Minute)}}
	settings := test_settings() // reminders at 5 and 10 minutes, both due now
	reminders := calendar.PendingReminders(meetings, now, settings, func(string, int) bool { return false })
	if len(reminders) != 1 || reminders[0].MinutesBefore != 5 || len(reminders[0].Superseded) != 1 {
		t.Fatalf("want the 5-minute reminder covering the 10-minute one, got %+v", reminders)
	}
	e := New(settings, test_state(t), func(string, string) {}, "")

	e.dispatch_all(context.Background(), reminders)

	for _, mins := range []int{5, 10} {
		if !e.state.HasSent(reminders[0].Meeting.Key(), mins) {
			t.Errorf("the %d-minute reminder was not marked sent with the check", mins)
		}
	}
	if got := calendar.PendingReminders(meetings, now, settings, e.state.HasSent); len(got) != 0 {
		t.Errorf("still due after the dispatch: %+v", got)
	}
}
