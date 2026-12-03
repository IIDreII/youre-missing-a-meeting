package calendar

import (
	"strings"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

const declined_feed = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Google Inc//Google Calendar 70.9054//EN
X-WR-CALNAME:me@example.com
BEGIN:VEVENT
UID:said-no
DTSTART:20261203T150000Z
DTEND:20261203T160000Z
SUMMARY:Cabal Leads
ATTENDEE;CN=Me;PARTSTAT=DECLINED:mailto:Me@Example.com
ATTENDEE;CN=Sam;PARTSTAT=ACCEPTED:mailto:sam@example.com
END:VEVENT
BEGIN:VEVENT
UID:no-answer
DTSTART:20261203T151500Z
DTEND:20261203T153000Z
SUMMARY:Informal outbrief
ATTENDEE;CN=Me:mailto:me@example.com
END:VEVENT
END:VCALENDAR
`

func find_meeting(t *testing.T, all []Meeting, uid string) Meeting {
	t.Helper()
	for _, m := range all {
		if m.UID == uid {
			return m
		}
	}
	t.Fatalf("no meeting %q", uid)
	return Meeting{}
}

func TestDeclined_FromAttendeePartstat(t *testing.T) {
	all, err := Parse([]byte(declined_feed), 0)
	if err != nil {
		t.Fatal(err)
	}
	said_no := find_meeting(t, all, "said-no")
	no_answer := find_meeting(t, all, "no-answer")

	if !said_no.Declined("me@example.com") {
		t.Error("PARTSTAT=DECLINED must count as declined, whatever the address case")
	}
	if !said_no.Declined("") {
		t.Error("a blank address falls back to the feed's X-WR-CALNAME address")
	}
	if said_no.Declined("sam@example.com") {
		t.Error("Sam accepted")
	}
	if no_answer.Declined("me@example.com") {
		t.Error("no PARTSTAT means not answered, not declined")
	}
	if no_answer.Declined("nobody@example.com") {
		t.Error("an address the meeting does not list never declined it")
	}
}

func TestDeclined_NoOwnerNoAddress(t *testing.T) {
	m := Meeting{attendance: map[string]Response{"me@example.com": ResponseDeclined}}
	if m.Declined("") {
		t.Error("with no address and no feed owner nothing is declined")
	}
}

func TestPendingReminders_SkipsDeclined(t *testing.T) {
	all, err := Parse([]byte(declined_feed), 0)
	if err != nil {
		t.Fatal(err)
	}
	said_no := find_meeting(t, all, "said-no")
	now := said_no.Start.Add(-5 * time.Minute)
	never := func(string, int) bool { return false }
	settings := config.Settings{
		LateWindowMinutes: 10,
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{5}}},
	}

	if got := PendingReminders(all, now, settings, never); len(got) != 0 {
		t.Fatalf("the feed owner declined, so nothing is due, got %v", got)
	}
	// Sam accepted: with MyEmail set to Sam the meeting is reminded.
	settings.Calendars[0].MyEmail = "Sam@example.com"
	if got := PendingReminders(all, now, settings, never); len(got) != 1 {
		t.Fatalf("MyEmail picks whose answer counts, got %d", len(got))
	}
	settings.Calendars[0].MyEmail = "me@example.com"
	if got := PendingReminders(all, now, settings, never); len(got) != 0 {
		t.Fatalf("MyEmail declined, so nothing is due, got %v", got)
	}
}

func TestPendingReminders_ListsOverlaps(t *testing.T) {
	base := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	leads := Meeting{UID: "leads", Summary: "Cabal Leads", Start: base, End: base.Add(time.Hour)}
	outbrief := Meeting{UID: "outbrief", Summary: "Informal outbrief", Start: base.Add(15 * time.Minute), End: base.Add(30 * time.Minute)}
	lunch := Meeting{UID: "lunch", Summary: "Lunch", Start: base.Add(20 * time.Minute), End: base.Add(50 * time.Minute), ShowAs: ShowAsFree}
	settings := config.Settings{
		LateWindowMinutes: 2, // Cabal Leads started 10 min ago, so it is no longer due
		Calendars:         []config.CalendarConfig{{ReminderMinutes: []int{5}, SkipFree: true}},
	}
	never := func(string, int) bool { return false }

	got := PendingReminders([]Meeting{leads, outbrief, lunch}, outbrief.Start.Add(-5*time.Minute), settings, never)
	if len(got) != 1 || got[0].Meeting.UID != "outbrief" {
		t.Fatalf("want only the outbrief reminder, got %v", got)
	}
	if len(got[0].Overlaps) != 1 || got[0].Overlaps[0].UID != "leads" {
		t.Fatalf("overlaps = %v, want only Cabal Leads (free Lunch is skipped)", got[0].Overlaps)
	}
	if body := got[0].Body(); body != "Informal outbrief\nOverlaps Cabal Leads" {
		t.Errorf("Body() = %q", body)
	}
}

func TestReminder_OverlapNote_Many(t *testing.T) {
	r := Reminder{Overlaps: []Meeting{{Summary: "A"}, {Summary: "B"}, {Summary: "C"}}}
	if got := r.OverlapNote(); got != "Overlaps A and 2 more" {
		t.Errorf("OverlapNote() = %q", got)
	}
	if got := (Reminder{}).OverlapNote(); got != "" {
		t.Errorf("no overlaps gives no note, got %q", got)
	}
}

func TestGroupReminders_SameStartTogether(t *testing.T) {
	base := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	r := func(uid, name string, start time.Time) Reminder {
		return Reminder{Meeting: Meeting{UID: uid, Summary: name, Start: start, End: start.Add(time.Hour)}, MinutesBefore: 5}
	}
	leads := r("leads", "Cabal Leads", base)
	outbrief := r("outbrief", "Informal outbrief", base.Add(20*time.Second))
	later := r("later", "Later", base.Add(15*time.Minute))

	alerts := GroupReminders([]Reminder{leads, later, outbrief})
	if len(alerts) != 2 {
		t.Fatalf("want 2 alerts, got %d", len(alerts))
	}
	if len(alerts[0].Reminders) != 2 || len(alerts[1].Reminders) != 1 {
		t.Fatalf("grouping wrong: %v", alerts)
	}

	now := base.Add(-5 * time.Minute)
	if got := alerts[0].Title(now); got != "2 meetings in 5 min" {
		t.Errorf("Title = %q", got)
	}
	if got := alerts[0].Body(); got != "Cabal Leads\nInformal outbrief" {
		t.Errorf("Body = %q", got)
	}
	if got := alerts[0].Title(base); got != "2 meetings starting now" {
		t.Errorf("Title at start = %q", got)
	}
	if got := alerts[0].Title(base.Add(3 * time.Minute)); got != "2 meetings started 3 min ago" {
		t.Errorf("Title late = %q", got)
	}
	single := alerts[1]
	if single.Title(now) != later.Title(now) || single.Body() != later.Body() {
		t.Error("a single-reminder alert reads exactly like the reminder")
	}
	if strings.Contains(single.Body(), "\n") {
		t.Error("no overlap, no extra line")
	}
}
