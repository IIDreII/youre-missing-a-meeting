package calendar

import (
	"testing"
	"time"
)

func TestMeeting_Duration(t *testing.T) {
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(45 * time.Minute)
	m := Meeting{Start: start, End: end}
	if m.Duration() != 45*time.Minute {
		t.Errorf("Duration() = %v, want 45m", m.Duration())
	}
}

func TestMeeting_Duration_Zero(t *testing.T) {
	now := time.Now()
	m := Meeting{Start: now, End: now}
	if m.Duration() != 0 {
		t.Errorf("Duration() should be 0 for same start/end, got %v", m.Duration())
	}
}

func TestResolveTimezone_Empty(t *testing.T) {
	loc := ResolveTimezone("", nil)
	if loc != time.UTC {
		t.Errorf("empty name should return UTC, got %v", loc)
	}
}

func TestResolveTimezone_IANA(t *testing.T) {
	loc := ResolveTimezone("America/New_York", nil)
	if loc == nil {
		t.Fatal("expected non-nil location")
	}
	if loc.String() != "America/New_York" {
		t.Errorf("expected America/New_York, got %q", loc.String())
	}
}

func TestResolveTimezone_WindowsName(t *testing.T) {
	// "Eastern Standard Time" is a Windows timezone name
	loc := ResolveTimezone("Eastern Standard Time", nil)
	if loc == nil {
		t.Fatal("expected non-nil location for Windows timezone")
	}
}

func TestResolveTimezone_FromVtimezones(t *testing.T) {
	custom := time.FixedZone("CustomTZ", 3600)
	vtimezones := map[string]*time.Location{"CustomTZ": custom}
	loc := ResolveTimezone("CustomTZ", vtimezones)
	if loc != custom {
		t.Errorf("expected custom timezone, got %v", loc)
	}
}

func TestResolveTimezone_FallbackUTC(t *testing.T) {
	loc := ResolveTimezone("Not/A/Real/Timezone", nil)
	if loc != time.UTC {
		t.Errorf("unknown timezone should fall back to UTC, got %v", loc)
	}
}
