package calendar

import (
	"sort"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

// Default expansion window for Parse and ParseIn, whose callers name no
// window: wide enough for a settings preview or a test with fixed dates.
// The engine passes its own, much narrower, window to ParseWindow.
const (
	default_lookback = 365 * 24 * time.Hour // 1 year back
	default_horizon  = 90 * 24 * time.Hour  // 90 days ahead
)

// default_window is the expansion window Parse and ParseIn use at now.
func default_window(now time.Time) (from, until time.Time) {
	return now.Add(-default_lookback), now.Add(default_horizon)
}

// expandRecurrences takes the raw parsed events (which may include recurring
// master events and per-occurrence overrides) and returns a flat list of
// individual occurrences, deduplicated by UID+start-time. It expands within
// the default window around the current time.
func expandRecurrences(events []rawEvent) []rawEvent {
	from, until := default_window(time.Now())
	return expandRecurrencesIn(events, from, until)
}

// expandRecurrencesIn is expandRecurrences with an explicit window: it emits
// the occurrences that overlap [from, until], i.e. that end after from and
// start no later than until. Single events are passed through untouched.
func expandRecurrencesIn(events []rawEvent, from, until time.Time) []rawEvent {
	// Separate masters (they have an RRULE or RDATEs) from overrides (they
	// have a RECURRENCE-ID).
	type masterKey struct{ uid string }
	masters := map[masterKey]rawEvent{}
	overrides := map[string][]rawEvent{} // keyed by uid
	singles := []rawEvent{}

	for _, ev := range events {
		if !ev.recurrenceID.IsZero() {
			ev.original_start = ev.recurrenceID
			overrides[ev.uid] = append(overrides[ev.uid], ev)
			continue
		}
		if ev.rrule != "" || len(ev.rdates) > 0 {
			masters[masterKey{ev.uid}] = ev
			continue
		}
		singles = append(singles, ev)
	}

	var out []rawEvent
	out = append(out, singles...)

	// Expand each master.
	for _, master := range masters {
		// An occurrence that starts before from can still be running at
		// from, so the rule is expanded from one event length earlier.
		lo := from
		if d := master.end.Sub(master.start); d > 0 {
			lo = from.Add(-d)
		}
		inWindow := func(t time.Time) bool {
			return !t.Before(lo) && !t.After(until)
		}
		occurrences := expandMaster(master, lo, until)
		for _, occ := range occurrences {
			// Apply override if one exists for this start time.
			occ = applyOverride(occ, overrides[master.uid])
			out = append(out, occ)
		}

		// An occurrence originally scheduled outside the window but moved
		// into it (so that it overlaps the window) has no generated
		// occurrence to replace, so emit it as is (#98).
		// Overrides whose RECURRENCE-ID lies inside the window were either
		// swapped in above or point at an occurrence the rule does not
		// produce (e.g. one removed by EXDATE), so they are left alone.
		for _, ov := range overrides[master.uid] {
			if !inWindow(ov.recurrenceID) && !ov.start.After(until) && !ov.end.Before(from) {
				out = append(out, ov)
			}
		}
	}

	// Also emit overrides whose master we didn't see (edge case).
	seen := map[string]bool{}
	for _, ev := range masters {
		seen[ev.uid] = true
	}
	for uid, ovs := range overrides {
		if !seen[uid] {
			out = append(out, ovs...)
		}
	}

	dedup(&out)
	return out
}

func expandMaster(master rawEvent, from, until time.Time) []rawEvent {
	set := rrule.Set{}
	if master.rrule != "" {
		r, err := rrule.StrToRRule(master.rrule)
		if err != nil {
			// Treat unparseable RRULE as a single event.
			return []rawEvent{master}
		}
		r.DTStart(master.start)
		until_in_zone(r, master.rrule, master.start.Location())
		set.RRule(r)
	} else {
		// No rule: the event happens at its start and on each RDATE (#206).
		set.RDate(master.start)
	}
	for _, rdate := range master.rdates {
		set.RDate(rdate)
	}
	for _, exdt := range master.exdates {
		set.ExDate(exdt)
	}

	times := set.Between(from, until, true)
	duration := master.end.Sub(master.start)
	days := all_day_days(master)

	out := make([]rawEvent, 0, len(times))
	for _, t := range times {
		occ := master
		occ.start = t
		// An all-day occurrence ends at local midnight whole days later, so
		// the day the clocks go back is 25 hours long; adding a fixed
		// duration ended it at 23:00 (#206).
		if days > 0 {
			occ.end = t.AddDate(0, 0, days)
		} else {
			occ.end = t.Add(duration)
		}
		occ.original_start = t
		occ.rrule = "" // expanded occurrence is not itself recurring
		occ.rdates = nil
		occ.exdates = nil
		out = append(out, occ)
	}
	return out
}

// all_day_days is the length of an all-day master in whole days, or 0 for a
// timed event or one with no length, whose occurrences keep the master's
// duration. The loop is bounded so a corrupt end date cannot hold up a
// parse.
func all_day_days(master rawEvent) int {
	if !master.isAllDay || !master.end.After(master.start) {
		return 0
	}
	days := 1
	for day := master.start.AddDate(0, 0, 1); day.Before(master.end) && days < 3660; day = day.AddDate(0, 0, 1) {
		days++
	}
	return days
}

// until_in_zone re-reads a floating UNTIL in loc, the zone of the master
// event. StrToRRule takes every UNTIL as UTC, but without a Z it is
// floating: read as UTC, a date-only UNTIL fell before the local midnight
// of its own day everywhere west of UTC, so an all-day series lost its last
// occurrence there (#196). The date form stands for its whole day.
func until_in_zone(r *rrule.RRule, rule string, loc *time.Location) {
	value, ok := rule_part(rule, "UNTIL")
	if !ok || strings.HasSuffix(value, "Z") {
		return
	}
	if day, err := time.ParseInLocation("20060102", value, loc); err == nil {
		r.Until(day.AddDate(0, 0, 1).Add(-time.Second))
		return
	}
	if at, err := time.ParseInLocation("20060102T150405", value, loc); err == nil {
		r.Until(at)
	}
}

// rule_part returns the value of name in an RRULE such as
// "FREQ=DAILY;UNTIL=20261205".
func rule_part(rule, name string) (string, bool) {
	for _, part := range strings.Split(rule, ";") {
		key, value, found := strings.Cut(part, "=")
		if found && strings.EqualFold(strings.TrimSpace(key), name) {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

// applyOverride replaces occ with the matching override if one exists
// (matched by recurrenceID ≈ occ.start, within 1 second).
func applyOverride(occ rawEvent, overrides []rawEvent) rawEvent {
	for _, ov := range overrides {
		if abs(ov.recurrenceID.Sub(occ.start)) < time.Second {
			return ov
		}
	}
	return occ
}

// dedup removes exact UID+Start duplicates, keeping the highest Sequence. The
// result is ordered by start, then UID, so equal starts are stable across parses.
func dedup(events *[]rawEvent) {
	type key struct {
		uid   string
		start time.Time
	}
	best := map[key]rawEvent{}
	for _, ev := range *events {
		k := key{ev.uid, ev.start.UTC().Truncate(time.Second)}
		if existing, ok := best[k]; !ok || ev.sequence > existing.sequence {
			best[k] = ev
		}
	}
	out := make([]rawEvent, 0, len(best))
	for _, ev := range best {
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].start.Equal(out[j].start) {
			return out[i].start.Before(out[j].start)
		}
		return out[i].uid < out[j].uid
	})
	*events = out
}

func abs(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
