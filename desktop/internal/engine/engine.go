package engine

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/webhook"
)

// Status describes what the engine is currently doing.
type Status int

const (
	StatusIdle    Status = iota
	StatusFetching
	StatusOK
	StatusFetchFail
)

func (s Status) String() string {
	switch s {
	case StatusFetching:
		return "fetching"
	case StatusOK:
		return "ok"
	case StatusFetchFail:
		return "fetch failed"
	default:
		return "idle"
	}
}

// NotifyFunc is called when the engine wants to show a desktop notification.
// Implementations should be non-blocking.
type NotifyFunc func(title, body string)

// Engine runs the calendar-fetch-and-remind loop in the background.
type Engine struct {
	settings     config.Settings
	state        *calendar.State
	notify       NotifyFunc
	statusMu     sync.RWMutex
	status       Status
	lastError    error
	meetings     []calendar.Meeting
	meetingsMu   sync.RWMutex
	cancel       context.CancelFunc
	done         chan struct{}
}

// New creates an Engine. notify may be nil (desktop notifications will be skipped).
func New(settings config.Settings, state *calendar.State, notify NotifyFunc) *Engine {
	return &Engine{
		settings: settings,
		state:    state,
		notify:   notify,
		done:     make(chan struct{}),
	}
}

// Start launches the background loop. Call Stop to shut it down cleanly.
func (e *Engine) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	go e.run(ctx)
}

// Stop shuts down the engine and waits for it to exit.
func (e *Engine) Stop() {
	if e.cancel != nil {
		e.cancel()
	}
	<-e.done
}

// Status returns the current engine status.
func (e *Engine) Status() (Status, error) {
	e.statusMu.RLock()
	defer e.statusMu.RUnlock()
	return e.status, e.lastError
}

// UpcomingMeetings returns a snapshot of the upcoming meetings.
func (e *Engine) UpcomingMeetings() []calendar.Meeting {
	e.meetingsMu.RLock()
	defer e.meetingsMu.RUnlock()
	out := make([]calendar.Meeting, len(e.meetings))
	copy(out, e.meetings)
	return out
}

// UpdateSettings replaces the running configuration.
func (e *Engine) UpdateSettings(s config.Settings) {
	e.settings = s
}

func (e *Engine) run(ctx context.Context) {
	defer close(e.done)

	// Run immediately on start, then on a timer.
	for {
		e.tick(ctx)

		meetings := e.UpcomingMeetings()
		next := calendar.NextCheckTime(meetings, time.Now(), e.settings)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
	}
}

func (e *Engine) tick(ctx context.Context) {
	e.setStatus(StatusFetching, nil)

	meetings, err := e.fetchAll(ctx)
	if err != nil {
		e.setStatus(StatusFetchFail, err)
		return
	}

	e.meetingsMu.Lock()
	e.meetings = meetings
	e.meetingsMu.Unlock()

	e.setStatus(StatusOK, nil)

	now := time.Now()
	reminders := calendar.PendingReminders(meetings, now, e.settings, e.state.HasSent)
	for _, r := range reminders {
		e.dispatch(ctx, r)
	}

	if err = e.state.Prune(); err != nil {
		log.Printf("state prune: %v", err)
	}
}

func (e *Engine) fetchAll(ctx context.Context) ([]calendar.Meeting, error) {
	var all []calendar.Meeting
	for i, cal := range e.settings.Calendars {
		data, err := calendar.Fetch(ctx, cal.URL)
		if err != nil {
			return nil, fmt.Errorf("calendar %d: fetch failed", i+1)
		}
		meetings, err := calendar.Parse(data, i)
		if err != nil {
			return nil, fmt.Errorf("calendar %d: parse failed: %w", i+1, err)
		}
		all = append(all, meetings...)
	}
	return all, nil
}

func (e *Engine) dispatch(ctx context.Context, r calendar.Reminder) {
	// Desktop notification.
	if e.settings.DesktopNotifications && e.notify != nil {
		title := fmt.Sprintf("Meeting in %d min", r.MinutesBefore)
		if r.MinutesBefore == 0 {
			title = "Meeting starting now"
		}
		e.notify(title, r.Meeting.Summary)
	}

	// Webhooks.
	for _, wh := range e.settings.Webhooks {
		if !webhookAppliesToCalendar(wh, r.Meeting.CalendarIdx) {
			continue
		}
		payload, err := webhook.Format(wh.Format, webhook.Payload{
			Reminder: r,
			Now:      time.Now(),
		})
		if err != nil {
			log.Printf("format webhook: %v", err)
			continue
		}
		if err = webhook.Send(ctx, wh, payload); err != nil {
			log.Printf("send webhook: %v", err)
		}
	}

	// Record after sending so a failure doesn't suppress future attempts.
	if err := e.state.MarkSent(r.Meeting.UID, r.MinutesBefore); err != nil {
		log.Printf("mark sent: %v", err)
	}
}

func (e *Engine) setStatus(s Status, err error) {
	e.statusMu.Lock()
	defer e.statusMu.Unlock()
	e.status = s
	e.lastError = err
}

// webhookAppliesToCalendar returns true when the webhook should fire for
// calendar calIdx (0-indexed). An empty Calendars list means "all".
func webhookAppliesToCalendar(wh config.WebhookConfig, calIdx int) bool {
	if len(wh.Calendars) == 0 {
		return true
	}
	for _, c := range wh.Calendars {
		if c-1 == calIdx { // wh.Calendars is 1-indexed
			return true
		}
	}
	return false
}
