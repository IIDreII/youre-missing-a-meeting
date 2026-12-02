package config

import (
	"strings"
	"testing"
)

func TestApplySettingsToEnv_MultipleCalendarsAndWebhooks(t *testing.T) {
	ef := NewEnvFile()
	s := DefaultSettings()
	s.Calendars = []CalendarConfig{
		{URL: "https://cal1.example.com/cal.ics", ReminderMinutes: []int{5}},
		{URL: "https://cal2.example.com/cal.ics", ReminderMinutes: []int{10}, Name: "Work"},
	}
	s.Webhooks = []WebhookConfig{
		{URL: "https://hook1.example.com", Format: FormatJSON},
		{URL: "https://hook2.example.com", Format: FormatDiscord},
	}
	applySettingsToEnv(ef, s)

	if ef.get("OUTLOOK_ALERTS_CALENDAR_URL") != "https://cal1.example.com/cal.ics" {
		t.Error("calendar 1 URL not set")
	}
	if ef.get("OUTLOOK_ALERTS_CALENDAR_2_URL") != "https://cal2.example.com/cal.ics" {
		t.Error("calendar 2 URL not set")
	}
	if ef.get("OUTLOOK_ALERTS_WEBHOOK_URL") != "https://hook1.example.com" {
		t.Error("webhook 1 URL not set")
	}
	if ef.get("OUTLOOK_ALERTS_WEBHOOK_2_URL") != "https://hook2.example.com" {
		t.Error("webhook 2 URL not set")
	}
}

func TestApplySettingsToEnv_ClearsOldNumberedEntries(t *testing.T) {
	src := "OUTLOOK_ALERTS_CALENDAR_URL=https://cal1.example.com/cal.ics\n" +
		"OUTLOOK_ALERTS_REMINDER_MINUTES=5\n" +
		"OUTLOOK_ALERTS_CALENDAR_2_URL=https://old.example.com/cal.ics\n" +
		"OUTLOOK_ALERTS_CALENDAR_2_REMINDER_MINUTES=10\n"
	ef, s, _ := LoadSettingsFromReader(strings.NewReader(src))
	// Now shrink to 1 calendar — the _2_ keys should be cleared.
	s.Calendars = s.Calendars[:1]
	applySettingsToEnv(ef, s)

	if ef.get("OUTLOOK_ALERTS_CALENDAR_2_URL") != "" {
		t.Error("calendar 2 URL should have been cleared")
	}
}

func TestApplySettingsToEnv_AuthFields(t *testing.T) {
	ef := NewEnvFile()
	s := DefaultSettings()
	s.Calendars = []CalendarConfig{
		{
			URL:             "https://example.com/cal.ics",
			ReminderMinutes: []int{5},
			BearerToken:     "mytoken",
			Username:        "alice",
			Password:        "secret",
		},
	}
	applySettingsToEnv(ef, s)

	if ef.get("OUTLOOK_ALERTS_CALENDAR_BEARER_TOKEN") != "mytoken" {
		t.Errorf("bearer token not set, got %q", ef.get("OUTLOOK_ALERTS_CALENDAR_BEARER_TOKEN"))
	}
	if ef.get("OUTLOOK_ALERTS_CALENDAR_USERNAME") != "alice" {
		t.Errorf("username not set, got %q", ef.get("OUTLOOK_ALERTS_CALENDAR_USERNAME"))
	}
}

func TestApplySettingsToEnv_WebhookWithHeaders(t *testing.T) {
	ef := NewEnvFile()
	s := DefaultSettings()
	s.Calendars = []CalendarConfig{
		{URL: "https://example.com/cal.ics", ReminderMinutes: []int{5}},
	}
	s.Webhooks = []WebhookConfig{
		{
			URL:     "https://hook.example.com",
			Format:  FormatJSON,
			Headers: map[string]string{"X-Token": "abc"},
		},
	}
	applySettingsToEnv(ef, s)

	headers_val := ef.get("OUTLOOK_ALERTS_WEBHOOK_HEADERS")
	if !strings.Contains(headers_val, "X-Token") {
		t.Errorf("webhook headers not saved, got %q", headers_val)
	}
}

func TestSettingsFromEnv_AuthFields(t *testing.T) {
	src := "OUTLOOK_ALERTS_CALENDAR_URL=https://example.com/cal.ics\n" +
		"OUTLOOK_ALERTS_REMINDER_MINUTES=5\n" +
		"OUTLOOK_ALERTS_CALENDAR_BEARER_TOKEN=mytoken\n" +
		"OUTLOOK_ALERTS_CALENDAR_USERNAME=alice\n" +
		"OUTLOOK_ALERTS_CALENDAR_PASSWORD=secret\n"
	ef, _ := parseEnvFile(strings.NewReader(src))
	s := settingsFromEnv(ef)
	if len(s.Calendars) != 1 {
		t.Fatal("expected 1 calendar")
	}
	if s.Calendars[0].BearerToken != "mytoken" {
		t.Errorf("BearerToken = %q", s.Calendars[0].BearerToken)
	}
	if s.Calendars[0].Username != "alice" {
		t.Errorf("Username = %q", s.Calendars[0].Username)
	}
}

func TestParseFormat_AllValues(t *testing.T) {
	cases := []struct {
		in   string
		want WebhookFormat
	}{
		{"discord", FormatDiscord},
		{"slack", FormatSlack},
		{"ntfy", FormatNtfy},
		{"NTFY", FormatNtfy},
		{"json", FormatJSON},
		{"unknown", FormatJSON},
		{"", FormatJSON},
	}
	for _, c := range cases {
		got := parseFormat(c.in)
		if got != c.want {
			t.Errorf("parseFormat(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSettingsFromEnv_DailyAgenda(t *testing.T) {
	src := "OUTLOOK_ALERTS_CALENDAR_URL=https://example.com/cal.ics\n" +
		"OUTLOOK_ALERTS_REMINDER_MINUTES=5\n" +
		"OUTLOOK_ALERTS_DAILY_AGENDA=true\n" +
		"OUTLOOK_ALERTS_DAILY_AGENDA_TIME=8:30\n"
	ef, _ := parseEnvFile(strings.NewReader(src))
	s := settingsFromEnv(ef)
	if !s.DailyAgendaEnabled {
		t.Error("DailyAgendaEnabled should be true")
	}
	if s.DailyAgendaTime != "8:30" {
		t.Errorf("DailyAgendaTime = %q", s.DailyAgendaTime)
	}
}

func TestValidate_MultipleErrors(t *testing.T) {
	s := Settings{
		CheckIntervalSeconds: 5,
		LateWindowMinutes:    -1,
		Calendars: []CalendarConfig{
			{URL: "bad-url", ReminderMinutes: []int{-5}},
		},
	}
	errs := Validate(s)
	if len(errs) < 3 {
		t.Errorf("expected at least 3 errors, got %d: %v", len(errs), errs)
	}
}

func TestCalendarLabel_Second(t *testing.T) {
	if calendarLabel(1) != "calendar 2" {
		t.Errorf("calendarLabel(1) = %q", calendarLabel(1))
	}
}

func TestWebhookLabel_Second(t *testing.T) {
	if webhookLabel(1) != "webhook 2" {
		t.Errorf("webhookLabel(1) = %q", webhookLabel(1))
	}
}
