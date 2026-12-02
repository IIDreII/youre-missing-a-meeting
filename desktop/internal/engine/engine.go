package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/webhook"
)

// Status describes what the engine is currently doing.
type Status int

const (
	StatusIdle Status = iota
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
	settings      config.Settings
	state         *calendar.State
	notify        NotifyFunc
	statusMu      sync.RWMutex
	status        Status
	lastError     error
	meetings      []calendar.Meeting
	meetingsMu    sync.RWMutex
	cancel        context.CancelFunc
	done          chan struct{}
	snoozeMu      sync.Mutex
	snoozed       map[string]time.Time // uid → snooze until
	snooze_file   string               // path for persistent snooze state; "" = no persistence
	agendaSentDay int                  // day-of-year when daily agenda was last sent
	paused        atomic.Bool
	last_good     map[int][]calendar.Meeting // calendar index → last successful fetch; run goroutine only
}

// New creates an Engine. notify may be nil (desktop notifications will be skipped).
// snooze_file is the path to a JSON file used to persist snooze state across restarts;
// pass an empty string to disable persistence.
func New(settings config.Settings, state *calendar.State, notify NotifyFunc, snooze_file string) *Engine {
	e := &Engine{
		settings:    settings,
		state:       state,
		notify:      notify,
		done:        make(chan struct{}),
		snoozed:     make(map[string]time.Time),
		snooze_file: snooze_file,
		last_good:   make(map[int][]calendar.Meeting),
	}
	e.load_snooze()
	return e
}

// Start launches the background loop. Call Stop to shut it down cleanly.
func (e *Engine) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	go e.run(ctx)
	if e.settings.DailyAgendaEnabled && e.settings.DailyAgendaTime != "" {
		go e.run_daily_agenda(ctx)
	}
}

// SetPaused turns all alerts off or back on. Reminders that come due while
// paused are dropped rather than delivered on resume.
func (e *Engine) SetPaused(paused bool) {
	e.paused.Store(paused)
}

// Paused reports whether alerts are paused.
func (e *Engine) Paused() bool {
	return e.paused.Load()
}

// Snooze suppresses all reminders for uid until d has elapsed.
// If the reminder was not yet marked sent, it will re-fire after the snooze expires.
func (e *Engine) Snooze(uid string, d time.Duration) {
	e.snoozeMu.Lock()
	e.snoozed[uid] = time.Now().Add(d)
	e.snoozeMu.Unlock()
	e.save_snooze()
}

// load_snooze reads the snooze file and populates the in-memory map.
// Expired entries are silently discarded.
func (e *Engine) load_snooze() {
	if e.snooze_file == "" {
		return
	}
	data, err := os.ReadFile(e.snooze_file)
	if err != nil {
		return // missing file is normal on first run
	}
	var raw map[string]time.Time
	if err = json.Unmarshal(data, &raw); err != nil {
		log.Printf("snooze load: %v", err)
		return
	}
	now := time.Now()
	e.snoozeMu.Lock()
	for uid, until := range raw {
		if until.After(now) {
			e.snoozed[uid] = until
		}
	}
	e.snoozeMu.Unlock()
}

// save_snooze writes the current snooze map to disk, pruning expired entries.
func (e *Engine) save_snooze() {
	if e.snooze_file == "" {
		return
	}
	now := time.Now()
	e.snoozeMu.Lock()
	out := make(map[string]time.Time, len(e.snoozed))
	for uid, until := range e.snoozed {
		if until.After(now) {
			out[uid] = until
		}
	}
	e.snoozeMu.Unlock()

	data, err := json.Marshal(out)
	if err != nil {
		log.Printf("snooze marshal: %v", err)
		return
	}
	if err = os.WriteFile(e.snooze_file, data, 0o600); err != nil {
		log.Printf("snooze save: %v", err)
	}
}

// Stop shuts down the engine and waits for it to exit.
// It is a no-op on an engine that was never started.
func (e *Engine) Stop() {
	if e.cancel == nil {
		return
	}
	e.cancel()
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

	e.meetingsMu.Lock()
	e.meetings = meetings
	e.meetingsMu.Unlock()

	if err != nil {
		e.setStatus(StatusFetchFail, err)
	} else {
		e.setStatus(StatusOK, nil)
	}

	now := time.Now()
	reminders := calendar.PendingReminders(meetings, now, e.settings, e.state.HasSent)
	for _, r := range reminders {
		e.dispatch(ctx, r)
	}

	if err = e.state.Prune(); err != nil {
		log.Printf("state prune: %v", err)
	}
}

// fetchAll fetches every calendar. A calendar that fails falls back to its
// last successful fetch so one broken feed cannot silence the others; the
// returned error reports every failure.
func (e *Engine) fetchAll(ctx context.Context) ([]calendar.Meeting, error) {
	var all []calendar.Meeting
	var errs []error
	for i, cal := range e.settings.Calendars {
		meetings, err := fetch_calendar(ctx, i, cal)
		if err != nil {
			errs = append(errs, err)
			meetings = e.last_good[i]
		} else {
			e.last_good[i] = meetings
		}
		all = append(all, meetings...)
	}
	return all, errors.Join(errs...)
}

func fetch_calendar(ctx context.Context, idx int, cal config.CalendarConfig) ([]calendar.Meeting, error) {
	var auth *calendar.FetchAuth
	if cal.BearerToken != "" || cal.Username != "" {
		auth = &calendar.FetchAuth{
			BearerToken: cal.BearerToken,
			Username:    cal.Username,
			Password:    cal.Password,
		}
	}
	data, err := calendar.Fetch(ctx, cal.URL, auth)
	if err != nil {
		return nil, fmt.Errorf("calendar %d: fetch failed", idx+1)
	}
	meetings, err := calendar.Parse(data, idx)
	if err != nil {
		return nil, fmt.Errorf("calendar %d: parse failed: %w", idx+1, err)
	}
	return meetings, nil
}

func (e *Engine) dispatch(ctx context.Context, r calendar.Reminder) {
	if e.paused.Load() {
		if err := e.state.MarkSent(r.Meeting.UID, r.MinutesBefore); err != nil {
			log.Printf("mark sent: %v", err)
		}
		return
	}

	// Skip if snoozed; do NOT mark sent so the reminder re-fires after expiry.
	e.snoozeMu.Lock()
	snooze_until, is_snoozed := e.snoozed[r.Meeting.UID]
	e.snoozeMu.Unlock()
	if is_snoozed {
		if time.Now().Before(snooze_until) {
			return
		}
		e.snoozeMu.Lock()
		delete(e.snoozed, r.Meeting.UID)
		e.snoozeMu.Unlock()
	}

	// Desktop notification.
	if e.settings.DesktopNotifications && e.notify != nil {
		minutes_left := r.MinutesLeft(time.Now())
		title := fmt.Sprintf("Meeting in %d min", minutes_left)
		if minutes_left == 0 {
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

// run_daily_agenda sends a morning digest of today's meetings at the configured time.
func (e *Engine) run_daily_agenda(ctx context.Context) {
	for {
		fire_at := next_agenda_fire(time.Now(), e.settings.DailyAgendaTime)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(fire_at)):
		}

		// Guard against double-fire within the same day.
		if e.agendaSentDay == fire_at.YearDay() {
			continue
		}
		e.agendaSentDay = fire_at.YearDay()

		meetings := e.UpcomingMeetings()
		today := meetings_for_day(meetings, fire_at)
		if len(today) == 0 {
			continue
		}
		if e.notify != nil && e.settings.DesktopNotifications && !e.paused.Load() {
			e.notify("Your day at a glance", agenda_body(today))
		}
	}
}

// agenda_body builds the notification body for the daily agenda.
func agenda_body(today []calendar.Meeting) string {
	body := fmt.Sprintf("%d meeting(s) today", len(today))
	for i, m := range today {
		if i >= 5 {
			body += fmt.Sprintf("\n…and %d more", len(today)-5)
			break
		}
		body += fmt.Sprintf("\n%s — %s", m.Start.Format("3:04 PM"), m.Summary)
	}
	return body
}

// next_agenda_fire returns the next wall-clock time matching HH:MM (today or tomorrow).
func next_agenda_fire(now time.Time, hhmm string) time.Time {
	var h, m int
	if _, err := fmt.Sscanf(hhmm, "%d:%d", &h, &m); err != nil {
		h, m = 8, 0
	}
	candidate := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
	if candidate.Before(now) {
		candidate = candidate.Add(24 * time.Hour)
	}
	return candidate
}

// meetings_for_day returns meetings that start on the same calendar day as ref.
func meetings_for_day(all []calendar.Meeting, ref time.Time) []calendar.Meeting {
	var out []calendar.Meeting
	y, mo, d := ref.Date()
	for _, m := range all {
		my, mmo, md := m.Start.Date()
		if my == y && mmo == mo && md == d {
			out = append(out, m)
		}
	}
	return out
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
