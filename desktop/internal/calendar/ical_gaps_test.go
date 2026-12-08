package calendar

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixture reads a testdata file and fails, rather than skips, when it is
// missing: a test whose fixture is gone must not pass quietly. Line ends
// are normalised, since the checkout may hold LF or CRLF.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testdataDir(), name))
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return []byte(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

// parse_berlin is the readback of the #206 report: the feed is parsed for
// Europe/Berlin over a window from 20 October 2026 to 20 January 2027.
func parse_berlin(t *testing.T, data []byte) []Meeting {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skipf("no time zone data: %v", err)
	}
	from := time.Date(2026, time.October, 20, 0, 0, 0, 0, loc)
	until := time.Date(2027, time.January, 20, 0, 0, 0, 0, loc)
	meetings, err := ParseWindow(data, 0, loc, from, until)
	if err != nil {
		t.Fatal(err)
	}
	return meetings
}

// wall is a meeting time as local wall clock with its offset, so a test
// notices both the hour and the zone the clocks were in.
func wall(t time.Time) string { return t.Format("2006-01-02 15:04 -0700") }

// vevent wraps VEVENT lines, without line ends, in a calendar.
func vevent(lines ...string) []byte {
	all := append([]string{"BEGIN:VCALENDAR", "VERSION:2.0",
		"PRODID:-//Kit//Fictional all-day readback//EN", "BEGIN:VEVENT",
		"UID:fictional-1@kit.example.test", "DTSTAMP:20261206T000000Z",
		"SUMMARY:Fictional delivery window"}, lines...)
	return []byte(strings.Join(append(all, "END:VEVENT", "END:VCALENDAR"), "\r\n") + "\r\n")
}

var (
	jan10 = "DTSTART;VALUE=DATE:20270110"
	jan11 = "DTEND;VALUE=DATE:20270111"
)

// want_ranges fails unless meetings are exactly the all-day ranges given,
// each as "start|end" in wall-clock form.
func want_ranges(t *testing.T, meetings []Meeting, want ...string) {
	t.Helper()
	if len(meetings) != len(want) {
		t.Fatalf("%d events, want %d: %v", len(meetings), len(want), spans_of(meetings))
	}
	for i, m := range meetings {
		if got := wall(m.Start) + "|" + wall(m.End); got != want[i] {
			t.Errorf("event %d is %s, want %s", i, got, want[i])
		}
		if !m.IsAllDay {
			t.Errorf("event %d is not all-day", i)
		}
	}
}

func spans_of(meetings []Meeting) []string {
	out := make([]string, len(meetings))
	for i, m := range meetings {
		out[i] = wall(m.Start) + "|" + wall(m.End)
	}
	return out
}

// Controls for the fixtures below: an explicit end is honoured.
func TestICal206_AlldayExplicitEnd(t *testing.T) {
	base := strings.Replace(string(fixture(t, "rdate.ics")), "RDATE;VALUE=DATE:20270114\n", "", 1)
	if strings.Contains(base, "RDATE") {
		t.Fatal("rdate.ics no longer has the RDATE line these tests strip")
	}
	for _, tc := range []struct{ name, dtend, end string }{
		{"next day", jan11, "2027-01-11 00:00 +0100"},
		{"two days later", "DTEND;VALUE=DATE:20270112", "2027-01-12 00:00 +0100"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want_ranges(t, parse_berlin(t, []byte(strings.Replace(base, jan11, tc.dtend, 1))),
				"2027-01-10 00:00 +0100|"+tc.end)
		})
	}
}

// An all-day event with neither DTEND nor DURATION lasts one day (RFC 5545
// 3.6.1), not zero: at zero length it counted as over at midnight for the
// next meeting, change detection and snooze (#206).
func TestICal206_AlldayWithoutDtendLastsOneDay(t *testing.T) {
	want_ranges(t, parse_berlin(t, fixture(t, "allday_no_dtend.ics")),
		"2027-01-10 00:00 +0100|2027-01-11 00:00 +0100")
}

// RDATE lines name further occurrences of the event, as Apple Calendar
// writes them (#206).
func TestICal206_RdateAddsOccurrences(t *testing.T) {
	want_ranges(t, parse_berlin(t, fixture(t, "rdate.ics")),
		"2027-01-10 00:00 +0100|2027-01-11 00:00 +0100",
		"2027-01-14 00:00 +0100|2027-01-15 00:00 +0100")
}

// A recurring all-day event lasts whole days, so the occurrence on the day
// the clocks go back ends at midnight after 25 hours, not at 23:00 (#206).
func TestICal206_AlldaySeriesOnTheFallbackDay(t *testing.T) {
	want_ranges(t, parse_berlin(t, fixture(t, "allday_dst_fallback.ics")),
		"2026-10-24 00:00 +0200|2026-10-25 00:00 +0200",
		"2026-10-25 00:00 +0200|2026-10-26 00:00 +0100")
}

// A timed series keeps its length across the clock change.
func TestICal206_TimedSeriesKeepsItsLengthOnTheFallbackDay(t *testing.T) {
	ms := parse_berlin(t, vevent("DTSTART;TZID=Europe/Berlin:20261024T230000",
		"DTEND;TZID=Europe/Berlin:20261025T000000", "RRULE:FREQ=DAILY;COUNT=2"))
	if len(ms) != 2 {
		t.Fatalf("%d events, want 2: %v", len(ms), spans_of(ms))
	}
	if got, want := wall(ms[1].Start)+"|"+wall(ms[1].End), "2026-10-25 23:00 +0100|2026-10-26 00:00 +0100"; got != want {
		t.Errorf("second occurrence is %s, want %s", got, want)
	}
}

// RDATE in its other forms, and together with a rule.
func TestICal206_RdateForms(t *testing.T) {
	start9 := "DTSTART;TZID=Europe/Berlin:20270110T090000"
	end9 := "DTEND;TZID=Europe/Berlin:20270110T100000"
	for _, tc := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"equal to the start is not a duplicate", []string{jan10, jan11, "RDATE;VALUE=DATE:20270110"},
			[]string{"2027-01-10 00:00 +0100|2027-01-11 00:00 +0100"}},
		{"added to a rule", []string{jan10, jan11, "RRULE:FREQ=DAILY;COUNT=2", "RDATE;VALUE=DATE:20270114"},
			[]string{"2027-01-10 00:00 +0100|2027-01-11 00:00 +0100", "2027-01-11 00:00 +0100|2027-01-12 00:00 +0100",
				"2027-01-14 00:00 +0100|2027-01-15 00:00 +0100"}},
		{"removed by EXDATE", []string{jan10, jan11, "RDATE;VALUE=DATE:20270114,20270116", "EXDATE;VALUE=DATE:20270114"},
			[]string{"2027-01-10 00:00 +0100|2027-01-11 00:00 +0100", "2027-01-16 00:00 +0100|2027-01-17 00:00 +0100"}},
		{"date-time with a zone", []string{start9, end9, "RDATE;TZID=Europe/Berlin:20270114T090000"},
			[]string{"2027-01-10 09:00 +0100|2027-01-10 10:00 +0100", "2027-01-14 09:00 +0100|2027-01-14 10:00 +0100"}},
		{"a period stands for its start", []string{start9, end9, "RDATE;VALUE=PERIOD:20270114T090000/20270114T100000"},
			[]string{"2027-01-10 09:00 +0100|2027-01-10 10:00 +0100", "2027-01-14 09:00 +0100|2027-01-14 10:00 +0100"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ms := parse_berlin(t, vevent(tc.lines...))
			if len(ms) != len(tc.want) {
				t.Fatalf("%d events, want %d: %v", len(ms), len(tc.want), spans_of(ms))
			}
			for i, m := range ms {
				if got := wall(m.Start) + "|" + wall(m.End); got != tc.want[i] {
					t.Errorf("event %d is %s, want %s", i, got, tc.want[i])
				}
			}
		})
	}
}
