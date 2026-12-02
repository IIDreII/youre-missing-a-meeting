package calendar

import (
	"testing"
	"time"
)

func TestExpandWeeklyRecurrence(t *testing.T) {
	data := loadTestdata(t, "recurring_weekly.ics")
	meetings, err := Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(meetings) < 2 {
		t.Fatalf("want >= 2 occurrences, got %d", len(meetings))
	}
	// All occurrences should share the same UID.
	uid := meetings[0].UID
	for _, m := range meetings {
		if m.UID != uid {
			t.Errorf("UID mismatch: %q vs %q", m.UID, uid)
		}
	}
}

func TestCancelledOccurrence(t *testing.T) {
	data := loadTestdata(t, "cancelled_occurrence.ics")
	meetings, err := Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	// One occurrence is cancelled and should be excluded.
	for _, m := range meetings {
		if m.Status == StatusCancelled {
			t.Errorf("cancelled occurrence leaked through: %v", m.Start)
		}
	}
}

func TestMovedOccurrence(t *testing.T) {
	data := loadTestdata(t, "moved_occurrence.ics")
	meetings, err := Parse(data, 0)
	if err != nil {
		t.Fatal(err)
	}
	// No duplicate start times.
	seen := map[time.Time]bool{}
	for _, m := range meetings {
		key := m.Start.UTC().Truncate(time.Second)
		if seen[key] {
			t.Errorf("duplicate occurrence at %v", m.Start)
		}
		seen[key] = true
	}
}

// expandMaster with an unparseable RRULE returns the master as a single event.
func TestExpandMaster_InvalidRRule(t *testing.T) {
	master := rawEvent{
		uid:     "bad-rrule@test",
		summary: "Bad RRule",
		rrule:   "FREQ=NOTAFREQ",
		start:   time.Now().Add(time.Hour),
		end:     time.Now().Add(2 * time.Hour),
	}
	result := expandMaster(master, time.Now().Add(-time.Hour), time.Now().Add(10*24*time.Hour))
	if len(result) != 1 {
		t.Fatalf("expected 1 event for invalid RRULE, got %d", len(result))
	}
	if result[0].uid != master.uid {
		t.Errorf("uid = %q, want %q", result[0].uid, master.uid)
	}
}

// expandRecurrences emits overrides whose master was not present in the feed.
func TestExpandRecurrences_OrphanOverride(t *testing.T) {
	start := time.Now().Add(time.Hour)
	orphan := rawEvent{
		uid:          "orphan@test",
		summary:      "Orphan Override",
		start:        start.Add(7 * 24 * time.Hour),
		end:          start.Add(7*24*time.Hour + time.Hour),
		recurrenceID: start,
	}
	result := expandRecurrences([]rawEvent{orphan})
	found := false
	for _, ev := range result {
		if ev.uid == "orphan@test" {
			found = true
		}
	}
	if !found {
		t.Error("orphan override should be included in expanded result")
	}
}

func TestDedup(t *testing.T) {
	t0 := mustParseTime(time.RFC3339, "2024-03-01T10:00:00Z")
	events := []rawEvent{
		{uid: "a", start: t0, sequence: 0},
		{uid: "a", start: t0, sequence: 1}, // higher sequence wins
		{uid: "b", start: t0},
	}
	dedup(&events)
	if len(events) != 2 {
		t.Fatalf("want 2 after dedup, got %d", len(events))
	}
	for _, e := range events {
		if e.uid == "a" && e.sequence != 1 {
			t.Error("wrong sequence kept for uid a")
		}
	}
}
