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
	// At T-5 only the 5-minute reminder is due; the 1-minute one must wait.
	if reminders[0].MinutesBefore != 5 {
		t.Errorf("MinutesBefore = %d, want 5", reminders[0].MinutesBefore)
	}
}

func TestPendingReminders_NotEarly(t *testing.T) {
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")
	meetings := []Meeting{{UID: "m1", Start: start, End: start.Add(30 * time.Minute)}}
	settings := config.Settings{
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{15}}},
		LateWindowMinutes: 10,
	}
	never := func(string, int) bool { return false }

	// The late window must not make a reminder fire ahead of its time.
	early := start.Add(-20 * time.Minute)
	if got := PendingReminders(meetings, early, settings, never); len(got) != 0 {
		t.Errorf("want 0 reminders 20 min before a 15-min reminder, got %d", len(got))
	}
	on_time := start.Add(-15 * time.Minute)
	if got := PendingReminders(meetings, on_time, settings, never); len(got) != 1 {
		t.Errorf("want 1 reminder exactly at fire time, got %d", len(got))
	}
}

func TestPendingReminders_ZeroMinuteFiresAtStart(t *testing.T) {
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")
	meetings := []Meeting{{UID: "m1", Start: start, End: start.Add(30 * time.Minute)}}
	settings := config.Settings{
		Calendars: []config.CalendarConfig{{ReminderMinutes: []int{0}}},
	}
	never := func(string, int) bool { return false }

	if got := PendingReminders(meetings, start.Add(-time.Second), settings, never); len(got) != 0 {
		t.Errorf("want 0 reminders before start, got %d", len(got))
	}
	// The engine wakes a few milliseconds after the fire time.
	got := PendingReminders(meetings, start.Add(20*time.Millisecond), settings, never)
	if len(got) != 1 {
		t.Fatalf("want 1 reminder at start, got %d", len(got))
	}
	if title := got[0].Title(start.Add(20 * time.Millisecond)); title != "Meeting starting now" {
		t.Errorf("title = %q", title)
	}
}

func TestPendingReminders_SupersededAndRecurring(t *testing.T) {
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")
	// Two occurrences of the same recurring event share a UID.
	meetings := []Meeting{
		{UID: "daily", Start: start, End: start.Add(30 * time.Minute)},
		{UID: "daily", Start: start.Add(24 * time.Hour), End: start.Add(24*time.Hour + 30*time.Minute)},
	}
	settings := config.Settings{
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{10, 5}}},
		LateWindowMinutes: 10,
	}
	sent := map[string]bool{}
	has_sent := func(key string, min int) bool { return sent[key+"::"+itoa(min)] }

	// Both reminders are overdue at T-3: one notification, the other superseded.
	got := PendingReminders(meetings, start.Add(-3*time.Minute), settings, has_sent)
	if len(got) != 1 || got[0].MinutesBefore != 5 || len(got[0].Superseded) != 1 || got[0].Superseded[0] != 10 {
		t.Fatalf("unexpected reminders: %+v", got)
	}
	if title := got[0].Title(start.Add(-3 * time.Minute)); title != "Meeting in 3 min" {
		t.Errorf("title = %q, want actual time remaining", title)
	}
	sent[got[0].Meeting.Key()+"::5"] = true
	sent[got[0].Meeting.Key()+"::10"] = true

	// The next day's occurrence must still remind even though day one was sent.
	got = PendingReminders(meetings, start.Add(24*time.Hour-5*time.Minute), settings, has_sent)
	if len(got) != 1 || !got[0].Meeting.Start.Equal(start.Add(24*time.Hour)) {
		t.Fatalf("second occurrence did not remind: %+v", got)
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
	sent := map[string]bool{meetings[0].Key() + "::5": true}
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
	now := mustParseTime(time.RFC3339, "2024-03-01T10:11:00Z")
	start := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")

	meetings := []Meeting{
		{UID: "m1", Start: start, End: start.Add(time.Hour)},
	}
	settings := config.Settings{
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{5}}},
		LateWindowMinutes: 10,
	}
	never := func(string, int) bool { return false }
	if reminders := PendingReminders(meetings, now, settings, never); len(reminders) != 0 {
		t.Errorf("want 0 reminders once the late window has passed, got %d", len(reminders))
	}

	// Inside the late window a missed reminder is still delivered.
	late := start.Add(5 * time.Minute)
	reminders := PendingReminders(meetings, late, settings, never)
	if len(reminders) != 1 {
		t.Fatalf("want 1 late reminder, got %d", len(reminders))
	}
	if title := reminders[0].Title(late); title != "Meeting started 5 min ago" {
		t.Errorf("title = %q", title)
	}
}

func itoa(n int) string {
	return fmt.Sprintf("%d", n)
}
