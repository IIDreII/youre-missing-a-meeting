package calendar

import (
	"testing"
	"time"
)

// all_day_until_ics is an all-day series ending on 5 December, in the form
// Google writes: a date-only DTSTART and a date-only UNTIL.
func all_day_until_ics() []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\nUID:until@test\r\nSUMMARY:Festival\r\n" +
		"DTSTART;VALUE=DATE:20261201\r\nDTEND;VALUE=DATE:20261202\r\n" +
		"RRULE:FREQ=DAILY;UNTIL=20261205\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
}

func load_zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skipf("no time zone data for %s: %v", name, err)
	}
	return loc
}

// An all-day series with an end date keeps its last occurrence in every
// zone (#196). A UNTIL without Z is floating: read as UTC, 5 December fell
// before the local midnight of that day everywhere west of UTC.
func TestParseWindow_AllDaySeriesKeepsItsLastDay(t *testing.T) {
	data := all_day_until_ics()
	from := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2027, time.January, 31, 0, 0, 0, 0, time.UTC)

	for _, zone := range []string{"America/Los_Angeles", "America/Sao_Paulo", "UTC", "Asia/Tokyo"} {
		t.Run(zone, func(t *testing.T) {
			loc := load_zone(t, zone)
			meetings, err := ParseWindow(data, 0, loc, from, until)
			if err != nil {
				t.Fatal(err)
			}
			if len(meetings) != 5 {
				t.Fatalf("%d occurrences, want 5 (1 to 5 December): %v", len(meetings), starts_of(meetings))
			}
			for i, m := range meetings {
				if want := time.Date(2026, time.December, 1+i, 0, 0, 0, 0, loc); !m.Start.Equal(want) {
					t.Errorf("occurrence %d starts %v, want %v", i, m.Start, want)
				}
			}
		})
	}
}

// A floating date-time UNTIL belongs to the zone of a DTSTART that names
// one (#196).
func TestParseWindow_TzidStartWithFloatingUntilKeepsLastDay(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\nUID:tzuntil@test\r\nSUMMARY:Standup\r\n" +
		"DTSTART;TZID=America/Los_Angeles:20261201T090000\r\n" +
		"DTEND;TZID=America/Los_Angeles:20261201T093000\r\n" +
		"RRULE:FREQ=DAILY;UNTIL=20261205T090000\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	loc := load_zone(t, "America/Los_Angeles")
	from := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2027, time.January, 31, 0, 0, 0, 0, time.UTC)

	meetings, err := ParseWindow(data, 0, loc, from, until)
	if err != nil {
		t.Fatal(err)
	}
	if len(meetings) != 5 {
		t.Fatalf("%d occurrences, want 5 (1 to 5 December): %v", len(meetings), starts_of(meetings))
	}
	if last := meetings[4].Start; last.Hour() != 9 || last.Day() != 5 {
		t.Errorf("last occurrence %v, want 5 December at 09:00", last)
	}
}

// A UNTIL in UTC keeps its meaning: it is not floating, so the zone of the
// event does not move it.
func TestParseWindow_UtcUntilIsNotMoved(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\nUID:utcz@test\r\nSUMMARY:Festival\r\n" +
		"DTSTART;VALUE=DATE:20261201\r\nDTEND;VALUE=DATE:20261202\r\n" +
		"RRULE:FREQ=DAILY;UNTIL=20261205T080000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	loc := load_zone(t, "America/Los_Angeles")
	from := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2027, time.January, 31, 0, 0, 0, 0, time.UTC)

	// 08:00Z is midnight on 5 December in Los Angeles: the last day is
	// included, a day later would not be.
	meetings, err := ParseWindow(data, 0, loc, from, until)
	if err != nil {
		t.Fatal(err)
	}
	if len(meetings) != 5 {
		t.Fatalf("%d occurrences, want 5: %v", len(meetings), starts_of(meetings))
	}
}

func starts_of(meetings []Meeting) []string {
	out := make([]string, len(meetings))
	for i, m := range meetings {
		out[i] = m.Start.Format(time.RFC3339)
	}
	return out
}
