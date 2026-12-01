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
	// Most urgent = 1 minute before (smallest MinutesBefore).
	if reminders[0].MinutesBefore != 1 {
		t.Errorf("MinutesBefore = %d, want 1", reminders[0].MinutesBefore)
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

func itoa(n int) string {
	return fmt.Sprintf("%d", n)
}
