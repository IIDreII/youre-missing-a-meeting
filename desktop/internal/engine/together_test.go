package engine

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

type captured_toast struct{ title, body string }

func together_reminders() (calendar.Reminder, calendar.Reminder) {
	start := time.Now().Add(5 * time.Minute)
	leads := calendar.Reminder{
		Meeting:       calendar.Meeting{UID: "leads", Summary: "Cabal Leads", Start: start, End: start.Add(time.Hour)},
		MinutesBefore: 5,
	}
	outbrief := calendar.Reminder{
		Meeting:       calendar.Meeting{UID: "outbrief", Summary: "Informal outbrief", Start: start, End: start.Add(15 * time.Minute)},
		MinutesBefore: 5,
	}
	return leads, outbrief
}

func TestDispatchAll_SameStartIsOneNotification(t *testing.T) {
	var toasts []captured_toast
	settings := test_settings()
	e := New(settings, test_state(t), func(title, body string) {
		toasts = append(toasts, captured_toast{title, body})
	}, "")

	leads, outbrief := together_reminders()
	e.dispatch_all(context.Background(), []calendar.Reminder{leads, outbrief})

	if len(toasts) != 1 {
		t.Fatalf("want one combined notification, got %d: %v", len(toasts), toasts)
	}
	if !strings.HasPrefix(toasts[0].title, "2 meetings in ") {
		t.Errorf("title = %q", toasts[0].title)
	}
	if toasts[0].body != "Cabal Leads\nInformal outbrief" {
		t.Errorf("body = %q", toasts[0].body)
	}
	for _, r := range []calendar.Reminder{leads, outbrief} {
		if !e.state.HasSent(r.Meeting.Key(), 5) {
			t.Errorf("%s not marked sent", r.Meeting.Summary)
		}
	}
}

func TestDispatchAll_MutedMeetingLeftOutOfGroup(t *testing.T) {
	var toasts []captured_toast
	settings := test_settings()
	settings.Calendars = append(settings.Calendars, config.CalendarConfig{URL: "http://b", ReminderMinutes: []int{5}, Muted: true})
	e := New(settings, test_state(t), func(title, body string) {
		toasts = append(toasts, captured_toast{title, body})
	}, "")

	leads, outbrief := together_reminders()
	leads.Meeting.CalendarIdx = 1
	e.dispatch_all(context.Background(), []calendar.Reminder{leads, outbrief})

	if len(toasts) != 1 || toasts[0].body != "Informal outbrief" {
		t.Fatalf("want only the unmuted meeting announced, got %v", toasts)
	}
	if !e.state.HasSent(leads.Meeting.Key(), 5) {
		t.Error("the muted reminder is still consumed")
	}
}

func TestDispatchAll_WebhooksTogether(t *testing.T) {
	var mu sync.Mutex
	got := map[string][]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got[r.URL.Path] = append(got[r.URL.Path], string(b))
		mu.Unlock()
	}))
	defer srv.Close()

	settings := test_settings()
	settings.DesktopNotifications = false
	settings.Webhooks = []config.WebhookConfig{
		{URL: srv.URL + "/slack", Format: config.FormatSlack},
		{URL: srv.URL + "/json", Format: config.FormatJSON},
	}
	e := New(settings, test_state(t), nil, "")

	leads, outbrief := together_reminders()
	leads.Overlaps = []calendar.Meeting{outbrief.Meeting}
	outbrief.Overlaps = []calendar.Meeting{leads.Meeting}
	e.dispatch_all(context.Background(), []calendar.Reminder{leads, outbrief})

	mu.Lock()
	defer mu.Unlock()
	if len(got["/slack"]) != 1 {
		t.Fatalf("slack wants one combined message, got %d", len(got["/slack"]))
	}
	var slack map[string]string
	if err := json.Unmarshal([]byte(got["/slack"][0]), &slack); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2 meetings in", "Cabal Leads", "Informal outbrief"} {
		if !strings.Contains(slack["text"], want) {
			t.Errorf("slack text lacks %q: %q", want, slack["text"])
		}
	}
	if len(got["/json"]) != 2 {
		t.Fatalf("json wants one payload per meeting, got %d", len(got["/json"]))
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(got["/json"][0]), &first); err != nil {
		t.Fatal(err)
	}
	overlaps, _ := first["overlaps"].([]any)
	if len(overlaps) != 1 || overlaps[0] != "Informal outbrief" {
		t.Errorf("json overlaps = %v", first["overlaps"])
	}
}

func TestDispatchAll_DifferentStartsStaySeparate(t *testing.T) {
	var toasts []captured_toast
	e := New(test_settings(), test_state(t), func(title, body string) {
		toasts = append(toasts, captured_toast{title, body})
	}, "")

	leads, outbrief := together_reminders()
	outbrief.Meeting.Start = leads.Meeting.Start.Add(15 * time.Minute)
	outbrief.Overlaps = []calendar.Meeting{leads.Meeting}
	e.dispatch_all(context.Background(), []calendar.Reminder{leads, outbrief})

	if len(toasts) != 2 {
		t.Fatalf("want two notifications, got %v", toasts)
	}
	if toasts[1].body != "Informal outbrief\nOverlaps Cabal Leads" {
		t.Errorf("second body = %q", toasts[1].body)
	}
}
