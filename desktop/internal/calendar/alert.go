package calendar

import (
	"fmt"
	"strings"
	"time"
)

// Alert is what one notification announces: a single reminder, or several
// for meetings that start at the same minute and came due in the same check.
// Announcing those together keeps one toast from hiding another, and makes
// the clash obvious.
type Alert struct {
	Reminders []Reminder
}

// GroupReminders folds reminders whose meetings start at the same minute
// into one Alert each, keeping the order of first appearance.
func GroupReminders(reminders []Reminder) []Alert {
	var out []Alert
	index := map[int64]int{}
	for _, r := range reminders {
		minute := r.Meeting.Start.Truncate(time.Minute).Unix()
		if i, ok := index[minute]; ok {
			out[i].Reminders = append(out[i].Reminders, r)
			continue
		}
		index[minute] = len(out)
		out = append(out, Alert{Reminders: []Reminder{r}})
	}
	return out
}

// Title is the headline: a single reminder's own title, or for a group
// "2 meetings in 5 min", "2 meetings starting now" or "2 meetings started
// 3 min ago".
func (a Alert) Title(now time.Time) string {
	if len(a.Reminders) == 1 {
		return a.Reminders[0].Title(now)
	}
	start := a.Reminders[0].Meeting.Start
	until := start.Sub(now)
	n := len(a.Reminders)
	if until >= 30*time.Second {
		return fmt.Sprintf("%d meetings in %d min", n, MinutesUntil(start, now))
	}
	if until > -time.Minute {
		return fmt.Sprintf("%d meetings starting now", n)
	}
	return fmt.Sprintf("%d meetings started %d min ago", n, int(-until/time.Minute))
}

// Body is a single reminder's own body, or for a group one meeting title per
// line, so every one of them is visible.
func (a Alert) Body() string {
	if len(a.Reminders) == 1 {
		return a.Reminders[0].Body()
	}
	names := make([]string, len(a.Reminders))
	for i, r := range a.Reminders {
		names[i] = r.Meeting.Summary
	}
	return strings.Join(names, "\n")
}
