package calendar

import (
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

// Reminder is one pending alert for one meeting at one advance-warning time.
type Reminder struct {
	Meeting       Meeting
	MinutesBefore int
	FireAt        time.Time // == meeting.Start - MinutesBefore minutes
}

// MinutesLeft returns the whole minutes from now until the meeting starts,
// rounded up, so a reminder delivered late states the real time remaining.
func (r Reminder) MinutesLeft(now time.Time) int {
	left := r.Meeting.Start.Sub(now)
	if left <= 0 {
		return 0
	}
	return int((left + time.Minute - 1) / time.Minute)
}

// PendingReminders returns reminders that should fire now.
//
// Rules:
//   - Only the most recently passed reminder for a meeting is a candidate,
//     so a reminder never fires before its time and a superseded reminder
//     never fires after a more urgent one.
//   - The candidate fires while now ∈ [fireAt, fireAt + grace) and before the
//     meeting starts, where grace is the larger of the late window and the
//     check interval (a reminder seen within one poll is on time, not missed).
//   - A skipFree / skipAllDay filter is applied per calendar settings.
func PendingReminders(
	meetings []Meeting,
	now time.Time,
	settings config.Settings,
	alreadySent func(uid string, minutesBefore int) bool,
) []Reminder {
	grace := time.Duration(settings.LateWindowMinutes) * time.Minute
	check_interval := time.Duration(settings.CheckIntervalSeconds) * time.Second
	if check_interval > grace {
		grace = check_interval
	}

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

		latest_mins := -1
		for _, mins := range calCfg.ReminderMinutes {
			fire_at := m.Start.Add(-time.Duration(mins) * time.Minute)
			if now.Before(fire_at) {
				continue
			}
			if latest_mins < 0 || mins < latest_mins {
				latest_mins = mins
			}
		}
		if latest_mins < 0 {
			continue
		}

		fire_at := m.Start.Add(-time.Duration(latest_mins) * time.Minute)
		if !now.Before(fire_at.Add(grace)) {
			continue
		}
		if alreadySent(m.UID, latest_mins) {
			continue
		}
		out = append(out, Reminder{
			Meeting:       m,
			MinutesBefore: latest_mins,
			FireAt:        fire_at,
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
