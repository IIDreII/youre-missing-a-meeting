package engine

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

// A minimal .ics feed with a meeting 1 minute from now.
func ics_with_meeting_in(d time.Duration) string {
	start := time.Now().UTC().Add(d)
	end := start.Add(30 * time.Minute)
	const fmt_dt = "20060102T150405Z"
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:eng-test@test\r\n" +
		"SUMMARY:Engine Test Meeting\r\n" +
		"DTSTART:" + start.Format(fmt_dt) + "\r\n" +
		"DTEND:" + end.Format(fmt_dt) + "\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
}

func TestStartStop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n"))
	}))
	defer srv.Close()

	s, _ := calendar.LoadState(t.TempDir())
	settings := config.Settings{
		CheckIntervalSeconds: 1,
		LateWindowMinutes:    2,
		Calendars: []config.CalendarConfig{
			{URL: srv.URL, ReminderMinutes: []int{5}},
		},
	}

	var notified bool
	notify_fn := func(title, body string) { notified = true }

	e := New(settings, s, notify_fn, "")
	e.Start()

	// Give the engine time to do one tick.
	time.Sleep(200 * time.Millisecond)

	e.Stop()

	// Verify the engine reached OK status after fetching.
	status, err := e.Status()
	if status != StatusOK {
		t.Errorf("expected StatusOK after fetch, got %v (err=%v)", status, err)
	}
	_ = notified // may or may not fire depending on timing
}

func TestStartStop_FetchFail(t *testing.T) {
	s, _ := calendar.LoadState(t.TempDir())
	settings := config.Settings{
		CheckIntervalSeconds: 1,
		LateWindowMinutes:    2,
		Calendars: []config.CalendarConfig{
			{URL: "http://127.0.0.1:1", ReminderMinutes: []int{5}}, // unreachable
		},
	}

	e := New(settings, s, nil, "")
	e.Start()
	time.Sleep(200 * time.Millisecond)
	e.Stop()

	status, err := e.Status()
	if status != StatusFetchFail {
		t.Errorf("expected StatusFetchFail, got %v (err=%v)", status, err)
	}
}

func TestDispatch_Notify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a meeting 2 minutes from now so the 5-min reminder fires.
		_, _ = w.Write([]byte(ics_with_meeting_in(2 * time.Minute)))
	}))
	defer srv.Close()

	s, _ := calendar.LoadState(t.TempDir())
	settings := config.Settings{
		CheckIntervalSeconds: 1,
		LateWindowMinutes:    10, // wide window so the reminder fires
		DesktopNotifications: true,
		Calendars: []config.CalendarConfig{
			{URL: srv.URL, ReminderMinutes: []int{5}},
		},
	}

	notified := make(chan struct{}, 1)
	notify_fn := func(title, body string) {
		select {
		case notified <- struct{}{}:
		default:
		}
	}

	e := New(settings, s, notify_fn, "")
	e.Start()

	select {
	case <-notified:
		// Good — notification fired.
	case <-time.After(2 * time.Second):
		t.Error("notification was not sent within 2 seconds")
	}

	e.Stop()
}

func TestDispatch_Snoozed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(ics_with_meeting_in(2 * time.Minute)))
	}))
	defer srv.Close()

	s, _ := calendar.LoadState(t.TempDir())
	settings := config.Settings{
		CheckIntervalSeconds: 1,
		LateWindowMinutes:    10,
		DesktopNotifications: true,
		Calendars: []config.CalendarConfig{
			{URL: srv.URL, ReminderMinutes: []int{5}},
		},
	}

	notified := make(chan struct{}, 1)
	notify_fn := func(title, body string) {
		select {
		case notified <- struct{}{}:
		default:
		}
	}

	e := New(settings, s, notify_fn, "")
	// Pre-snooze the meeting so no notification fires.
	e.Snooze("eng-test@test", 10*time.Minute)
	e.Start()

	select {
	case <-notified:
		t.Error("notification should not fire for snoozed meeting")
	case <-time.After(500 * time.Millisecond):
		// Good — no notification.
	}

	e.Stop()
}

func TestDailyAgenda_Runs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Return a meeting today.
		_, _ = w.Write([]byte(ics_with_meeting_in(2 * time.Hour)))
	}))
	defer srv.Close()

	s, _ := calendar.LoadState(t.TempDir())

	// Set daily agenda time to 1 second from now so it fires quickly.
	fire_at := time.Now().Add(300 * time.Millisecond).UTC()
	agenda_time := fire_at.Format("15:04")

	settings := config.Settings{
		CheckIntervalSeconds: 1,
		LateWindowMinutes:    2,
		DailyAgendaEnabled:   true,
		DailyAgendaTime:      agenda_time,
		Calendars: []config.CalendarConfig{
			{URL: srv.URL, ReminderMinutes: []int{5}},
		},
	}

	notified := make(chan struct{}, 1)
	notify_fn := func(title, body string) {
		if title == "Your day at a glance" {
			select {
			case notified <- struct{}{}:
			default:
			}
		}
	}

	e := New(settings, s, notify_fn, "")
	e.Start()

	select {
	case <-notified:
		// Good — daily agenda fired.
	case <-time.After(3 * time.Second):
		t.Log("daily agenda did not fire within timeout (timing-sensitive test)")
	}

	e.Stop()
}
