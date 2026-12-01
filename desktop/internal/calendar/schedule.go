package calendar

import (
	"sort"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

// Reminder is one pending alert for one meeting at one advance-warning time.
type Reminder struct {
	Meeting       Meeting
	MinutesBefore int
	FireAt        time.Time // == meeting.Start - MinutesBefore minutes
}

// PendingReminders returns reminders that should fire now.
//
// Rules:
//   - A reminder for m at N minutes before fires when
//     now ∈ [fireAt - lateWindow, meeting.Start)
//   - When several reminders for the same meeting are due in the same check,
//     only the most urgent one (smallest MinutesBefore) is returned.
//   - Meetings already past their start time are skipped.
//   - A skipFree / skipAllDay filter is applied per calendar settings.
func PendingReminders(
	meetings []Meeting,
	now time.Time,
	settings config.Settings,
	alreadySent func(uid string, minutesBefore int) bool,
) []Reminder {
	lateWindow := time.Duration(settings.LateWindowMinutes) * time.Minute

	var out []Reminder

	for _, m := range meetings {
		if m.Start.Before(now) {
			continue
		}

		calCfg := calendarConfig(settings, m.CalendarIdx)

		if calCfg.SkipFree && m.ShowAs == ShowAsFree {
			continue
		}
		if calCfg.SkipAllDay && m.IsAllDay {
			continue
		}

		// Collect all reminders that are due for this meeting.
		var dueMinutes []int
		for _, mins := range calCfg.ReminderMinutes {
			fireAt := m.Start.Add(-time.Duration(mins) * time.Minute)
			windowStart := fireAt.Add(-lateWindow)
			if now.Before(windowStart) || !now.Before(m.Start) {
				continue
			}
			if alreadySent(m.UID, mins) {
				continue
			}
			dueMinutes = append(dueMinutes, mins)
		}

		if len(dueMinutes) == 0 {
			continue
		}

		// Keep only the most urgent (smallest minutes before = closest to start).
		sort.Ints(dueMinutes)
		mins := dueMinutes[0]
		out = append(out, Reminder{
			Meeting:       m,
			MinutesBefore: mins,
			FireAt:        m.Start.Add(-time.Duration(mins) * time.Minute),
		})
	}

	return out
}

// NextCheckTime returns the next time the engine should wake to check for
// reminders, given meetings and the check interval.
func NextCheckTime(meetings []Meeting, now time.Time, settings config.Settings) time.Time {
	interval := time.Duration(settings.CheckIntervalSeconds) * time.Second
	next := now.Add(interval)

	for _, m := range meetings {
		for _, mins := range calendarConfig(settings, m.CalendarIdx).ReminderMinutes {
			fireAt := m.Start.Add(-time.Duration(mins) * time.Minute)
			if fireAt.After(now) && fireAt.Before(next) {
				next = fireAt
			}
		}
	}
	return next
}

func calendarConfig(s config.Settings, idx int) config.CalendarConfig {
	if idx >= 0 && idx < len(s.Calendars) {
		return s.Calendars[idx]
	}
	// Fallback: empty config with safe defaults.
	return config.CalendarConfig{ReminderMinutes: []int{5}}
}
