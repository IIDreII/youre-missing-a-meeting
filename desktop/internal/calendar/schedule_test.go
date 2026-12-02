package calendar

import (
	"fmt"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

func TestPendingRemindersBasic(t *testing.T) {
	now := mustParseTime(time.RFC3339, "2024-03-01T09:55:00Z")
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")

	meetings := []Meeting{
		{UID: "m1", Summary: "Standup", Start: start, End: start.Add(30 * time.Minute)},
	}
	settings := config.Settings{
		Calendars: []config.CalendarConfig{
			{ReminderMinutes: []int{5, 1}},
		},
		LateWindowMinutes: 10,
	}

	reminders := PendingReminders(meetings, now, settings, func(uid string, min int) bool { return false })
	if len(reminders) != 1 {
		t.Fatalf("want 1 reminder, got %d", len(reminders))
	}
	// The 5-min reminder is due now; the 1-min reminder is still 4 minutes away.
	if reminders[0].MinutesBefore != 5 {
		t.Errorf("MinutesBefore = %d, want 5", reminders[0].MinutesBefore)
	}
}

// Replays the E2E scenario: app starts 6 minutes before a meeting with
// reminders at 15, 5 and 1 minutes, polling every 10 seconds.
func TestPendingRemindersFireInOrderAndOnTime(t *testing.T) {
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")
	meetings := []Meeting{
		{UID: "m1", Summary: "Standup", Start: start, End: start.Add(30 * time.Minute)},
	}
	settings := config.Settings{
		Calendars:            []config.CalendarConfig{{ReminderMinutes: []int{15, 5, 1}}},
		LateWindowMinutes:    10,
		CheckIntervalSeconds: 10,
	}

	sent := map[string]bool{}
	type fired_reminder struct {
		minutes_before int
		at             time.Time
	}
	var fired []fired_reminder

	for now := start.Add(-6 * time.Minute); now.Before(start); now = now.Add(10 * time.Second) {
		reminders := PendingReminders(meetings, now, settings, func(uid string, min int) bool {
			return sent[uid+"::"+itoa(min)]
		})
		for _, r := range reminders {
			if now.Before(r.FireAt) {
				t.Errorf("%d-min reminder fired at %v, before its time %v", r.MinutesBefore, now, r.FireAt)
			}
			sent[r.Meeting.UID+"::"+itoa(r.MinutesBefore)] = true
			fired = append(fired, fired_reminder{minutes_before: r.MinutesBefore, at: now})
		}
	}

	want := []int{15, 5, 1}
	if len(fired) != len(want) {
		t.Fatalf("fired %d reminders %v, want %v", len(fired), fired, want)
	}
	for i, f := range fired {
		if f.minutes_before != want[i] {
			t.Errorf("reminder %d: got %d-min, want %d-min", i, f.minutes_before, want[i])
		}
	}
}

func TestPendingRemindersSupersededReminderDoesNotFire(t *testing.T) {
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")
	// Started 3 minutes before the meeting: both 15 and 5 have passed.
	now := start.Add(-3 * time.Minute)
	meetings := []Meeting{
		{UID: "m1", Start: start, End: start.Add(30 * time.Minute)},
	}
	settings := config.Settings{
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{15, 5}}},
		LateWindowMinutes: 15,
	}
	sent := map[string]bool{"m1::5": true}
	reminders := PendingReminders(meetings, now, settings, func(uid string, min int) bool {
		return sent[uid+"::"+itoa(min)]
	})
	if len(reminders) != 0 {
		t.Errorf("15-min reminder must not fire after the 5-min one was sent, got %+v", reminders)
	}
}

func TestPendingRemindersMissedBeyondLateWindow(t *testing.T) {
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")
	now := start.Add(-4 * time.Minute)
	meetings := []Meeting{
		{UID: "m1", Start: start, End: start.Add(30 * time.Minute)},
	}
	settings := config.Settings{
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{30}}},
		LateWindowMinutes: 10,
	}
	reminders := PendingReminders(meetings, now, settings, func(string, int) bool { return false })
	if len(reminders) != 0 {
		t.Errorf("30-min reminder is 26 minutes overdue, want 0 reminders, got %d", len(reminders))
	}
}

func TestPendingRemindersZeroLateWindowStillFiresOnTime(t *testing.T) {
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")
	now := start.Add(-5*time.Minute + 2*time.Second)
	meetings := []Meeting{
		{UID: "m1", Start: start, End: start.Add(30 * time.Minute)},
	}
	settings := config.Settings{
		Calendars:            []config.CalendarConfig{{ReminderMinutes: []int{5}}},
		LateWindowMinutes:    0,
		CheckIntervalSeconds: 60,
	}
	reminders := PendingReminders(meetings, now, settings, func(string, int) bool { return false })
	if len(reminders) != 1 {
		t.Errorf("reminder seen 2s after its time must fire with a zero late window, got %d", len(reminders))
	}
}

func TestPendingRemindersAlreadySent(t *testing.T) {
	now := mustParseTime(time.RFC3339, "2024-03-01T09:55:00Z")
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")

	meetings := []Meeting{
		{UID: "m1", Start: start, End: start.Add(30 * time.Minute)},
	}
	settings := config.Settings{
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{5}}},
		LateWindowMinutes: 10,
	}
	sent := map[string]bool{"m1::5": true}
	reminders := PendingReminders(meetings, now, settings, func(uid string, min int) bool {
		return sent[uid+"::"+itoa(min)]
	})
	if len(reminders) != 0 {
		t.Errorf("want 0 reminders (already sent), got %d", len(reminders))
	}
}

func TestPendingRemindersSkipFree(t *testing.T) {
	now := mustParseTime(time.RFC3339, "2024-03-01T09:55:00Z")
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")

	meetings := []Meeting{
		{UID: "m1", Start: start, End: start.Add(time.Hour), ShowAs: ShowAsFree},
	}
	settings := config.Settings{
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{5}, SkipFree: true}},
		LateWindowMinutes: 10,
	}
	reminders := PendingReminders(meetings, now, settings, func(string, int) bool { return false })
	if len(reminders) != 0 {
		t.Errorf("want 0 reminders for free event, got %d", len(reminders))
	}
}

func TestPendingRemindersPastStart(t *testing.T) {
	now := mustParseTime(time.RFC3339, "2024-03-01T10:05:00Z")
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")

	meetings := []Meeting{
		{UID: "m1", Start: start, End: start.Add(time.Hour)},
	}
	settings := config.Settings{
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{5}}},
		LateWindowMinutes: 10,
	}
	reminders := PendingReminders(meetings, now, settings, func(string, int) bool { return false })
	if len(reminders) != 0 {
		t.Errorf("want 0 reminders for past meeting, got %d", len(reminders))
	}
}

func TestReminderMinutesLeft(t *testing.T) {
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")
	r := Reminder{Meeting: Meeting{Start: start}, MinutesBefore: 15}
	cases := []struct {
		before time.Duration
		want   int
	}{
		{6 * time.Minute, 6},
		{5*time.Minute - 50*time.Millisecond, 5},
		{30 * time.Second, 1},
		{0, 0},
		{-time.Minute, 0},
	}
	for _, c := range cases {
		if got := r.MinutesLeft(start.Add(-c.before)); got != c.want {
			t.Errorf("MinutesLeft %v before start = %d, want %d", c.before, got, c.want)
		}
	}
}

func itoa(n int) string {
	return fmt.Sprintf("%d", n)
}
