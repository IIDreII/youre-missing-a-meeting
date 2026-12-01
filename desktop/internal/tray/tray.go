package tray

import (
	"fmt"
	"net/url"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/assets"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/engine"
)

// alert_duration is how long the tray icon stays in the alerted state
// after the last alert fires before reverting to the normal icon.
const alert_duration = 5 * time.Minute

// Manager owns the system-tray icon and menu.
// On non-desktop platforms (or when the driver does not support trays)
// all methods become no-ops so the app can still run.
type Manager struct {
	fyneApp       fyne.App
	deskApp       desktop.App // nil when tray is unavailable
	eng           *engine.Engine
	on_settings   func()
	mu            sync.Mutex
	paused        bool
	last_alert_at time.Time
}

// New creates a Manager, sets the tray icon and builds the initial menu.
func New(a fyne.App, eng *engine.Engine, on_settings func()) *Manager {
	m := &Manager{
		fyneApp:     a,
		eng:         eng,
		on_settings: on_settings,
	}
	if desk, ok := a.(desktop.App); ok {
		m.deskApp = desk
		desk.SetSystemTrayIcon(assets.IconNormal())
		m.refresh()
	}
	return m
}

// StartPeriodicUpdate refreshes the menu on a 30-second ticker.
func (m *Manager) StartPeriodicUpdate() {
	if m.deskApp == nil {
		return
	}
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for range t.C {
			m.refresh()
		}
	}()
}

// Update forces an immediate menu refresh. Safe to call from any goroutine.
func (m *Manager) Update() {
	if m.deskApp != nil {
		m.refresh()
	}
}

// IsPaused reports whether alerts are currently paused.
func (m *Manager) IsPaused() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.paused
}

// SetAlerted marks that an alert just fired, switching the tray icon to the
// alerted state for alert_duration before it reverts on the next refresh.
func (m *Manager) SetAlerted() {
	m.mu.Lock()
	m.last_alert_at = time.Now()
	m.mu.Unlock()
	m.refresh()
}

func (m *Manager) refresh() {
	if m.deskApp == nil {
		return
	}
	m.mu.Lock()
	is_paused := m.paused
	is_alerted := time.Since(m.last_alert_at) < alert_duration
	m.mu.Unlock()

	if is_alerted {
		m.deskApp.SetSystemTrayIcon(assets.IconAlerted())
	} else {
		m.deskApp.SetSystemTrayIcon(assets.IconNormal())
	}

	items := m.meeting_items()
	items = append(items, fyne.NewMenuItemSeparator())

	status, _ := m.eng.Status()
	status_item := fyne.NewMenuItem("Status: "+status.String(), nil)
	status_item.Disabled = true
	items = append(items, status_item)

	items = append(items, fyne.NewMenuItemSeparator())
	items = append(items, fyne.NewMenuItem("Settings…", m.on_settings))

	pause_label := "Pause alerts"
	if is_paused {
		pause_label = "Resume alerts"
	}
	items = append(items, fyne.NewMenuItem(pause_label, func() {
		m.mu.Lock()
		m.paused = !m.paused
		m.mu.Unlock()
		m.refresh()
	}))

	items = append(items, fyne.NewMenuItemSeparator())
	items = append(items, fyne.NewMenuItem("Quit", m.fyneApp.Quit))

	m.deskApp.SetSystemTrayMenu(fyne.NewMenu("", items...))
}

func (m *Manager) meeting_items() []*fyne.MenuItem {
	all := m.eng.UpcomingMeetings()
	now := time.Now()

	var upcoming []calendar.Meeting
	for _, meet := range all {
		if meet.Start.After(now) && meet.Start.Before(now.Add(24*time.Hour)) {
			upcoming = append(upcoming, meet)
		}
	}
	if len(upcoming) > 5 {
		upcoming = upcoming[:5]
	}

	if len(upcoming) == 0 {
		no_meetings := fyne.NewMenuItem("No upcoming meetings", nil)
		no_meetings.Disabled = true
		return []*fyne.MenuItem{no_meetings}
	}

	items := make([]*fyne.MenuItem, 0, len(upcoming))
	for _, meet := range upcoming {
		meet := meet
		label := meeting_label(meet, now)
		item := fyne.NewMenuItem(label, nil)
		if meet.JoinURL != "" {
			join_url := meet.JoinURL
			item.Action = func() { open_url(m.fyneApp, join_url) }
		} else {
			item.Disabled = true
		}
		items = append(items, item)
	}
	return items
}

func meeting_label(m calendar.Meeting, now time.Time) string {
	diff := m.Start.Sub(now)
	var when string
	if diff < time.Minute {
		when = "now"
	} else if diff < time.Hour {
		when = fmt.Sprintf("in %dm", int(diff.Minutes()))
	} else {
		when = m.Start.Format("3:04 PM")
	}
	name := m.Summary
	if len(name) > 30 {
		name = name[:28] + "…"
	}
	return fmt.Sprintf("%s — %s", when, name)
}

func open_url(a fyne.App, raw string) {
	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	_ = a.OpenURL(u)
}
