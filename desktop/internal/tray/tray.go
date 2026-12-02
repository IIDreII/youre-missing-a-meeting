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
	fyneApp        fyne.App
	deskApp        desktop.App // nil when tray is unavailable
	on_settings    func()
	mu             sync.Mutex
	eng            *engine.Engine
	paused         bool
	last_alert_at  time.Time
	update_version string // non-empty when a newer release is available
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

// SetEngine points the tray at a replacement engine (e.g. after settings
// are saved) and carries the current pause state over to it.
func (m *Manager) SetEngine(eng *engine.Engine) {
	m.mu.Lock()
	m.eng = eng
	paused := m.paused
	m.mu.Unlock()
	eng.SetPaused(paused)
	m.refresh()
}

// IsPaused reports whether alerts are currently paused.
func (m *Manager) IsPaused() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.paused
}

// TogglePause pauses or resumes all alerts.
func (m *Manager) TogglePause() {
	m.mu.Lock()
	m.paused = !m.paused
	paused := m.paused
	eng := m.eng
	m.mu.Unlock()
	eng.SetPaused(paused)
	m.refresh()
}

// SetAlerted marks that an alert just fired, switching the tray icon to the
// alerted state for alert_duration before it reverts on the next refresh.
func (m *Manager) SetAlerted() {
	m.mu.Lock()
	m.last_alert_at = time.Now()
	m.mu.Unlock()
	m.refresh()
}

// SetUpdateAvailable stores a newer release version string and refreshes the
// menu so an "Update available" item appears.
func (m *Manager) SetUpdateAvailable(version string) {
	m.mu.Lock()
	m.update_version = version
	m.mu.Unlock()
	m.refresh()
}

func (m *Manager) refresh() {
	if m.deskApp == nil {
		return
	}
	m.mu.Lock()
	eng := m.eng
	is_paused := m.paused
	is_alerted := time.Since(m.last_alert_at) < alert_duration
	update_ver := m.update_version
	m.mu.Unlock()

	icon := assets.IconNormal()
	if is_alerted {
		icon = assets.IconAlerted()
	}

	header := next_meeting_header(eng.UpcomingMeetings(), time.Now())
	header.Disabled = true
	items := []*fyne.MenuItem{header, fyne.NewMenuItemSeparator()}
	items = append(items, m.meeting_items(eng)...)
	items = append(items, fyne.NewMenuItemSeparator())

	status, _ := eng.Status()
	status_item := fyne.NewMenuItem("Status: "+status.String(), nil)
	status_item.Disabled = true
	items = append(items, status_item)

	if update_ver != "" {
		upd_item := fyne.NewMenuItem("Update available: "+update_ver, func() {
			open_url(m.fyneApp, "https://github.com/dirtybirthdaycake/youre-missing-a-meeting/releases/latest")
		})
		items = append(items, upd_item)
	}

	items = append(items, fyne.NewMenuItemSeparator())
	items = append(items, fyne.NewMenuItem("Settings…", m.on_settings))

	pause_label := "Pause alerts"
	if is_paused {
		pause_label = "Resume alerts"
	}
	items = append(items, fyne.NewMenuItem(pause_label, m.TogglePause))

	items = append(items, fyne.NewMenuItemSeparator())
	items = append(items, fyne.NewMenuItem("Quit", m.fyneApp.Quit))

	menu := fyne.NewMenu("", items...)
	// refresh runs from tickers and engine callbacks as well as the UI thread.
	fyne.Do(func() {
		m.deskApp.SetSystemTrayIcon(icon)
		m.deskApp.SetSystemTrayMenu(menu)
	})
}

func (m *Manager) meeting_items(eng *engine.Engine) []*fyne.MenuItem {
	all := eng.UpcomingMeetings()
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
		if conflicts(meet, upcoming) {
			label = "[!] " + label
		}

		// When a join URL is present, clicking the top-level item opens it directly.
		var top_action func()
		if meet.JoinURL != "" {
			join_url := meet.JoinURL
			top_action = func() { open_url(m.fyneApp, join_url) }
		}
		item := fyne.NewMenuItem(label, top_action)

		// Build child menu: open link (if available) + snooze options.
		var children []*fyne.MenuItem
		if meet.JoinURL != "" {
			join_url := meet.JoinURL
			children = append(children, fyne.NewMenuItem("Open meeting", func() {
				open_url(m.fyneApp, join_url)
			}))
			children = append(children, fyne.NewMenuItemSeparator())
		}
		uid := meet.UID
		children = append(children,
			fyne.NewMenuItem("Snooze 5 min", func() { eng.Snooze(uid, 5*time.Minute) }),
			fyne.NewMenuItem("Snooze 10 min", func() { eng.Snooze(uid, 10*time.Minute) }),
			fyne.NewMenuItem("Snooze 30 min", func() { eng.Snooze(uid, 30*time.Minute) }),
		)
		item.ChildMenu = fyne.NewMenu("", children...)
		items = append(items, item)
	}
	return items
}

// conflicts reports whether m overlaps with any other meeting in the list.
func conflicts(m calendar.Meeting, all []calendar.Meeting) bool {
	for _, other := range all {
		if other.UID == m.UID {
			continue
		}
		if m.Start.Before(other.End) && other.Start.Before(m.End) {
			return true
		}
	}
	return false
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
	return fmt.Sprintf("%s — %s", when, truncate(m.Summary, 30))
}

// truncate shortens s to at most max_len characters, ending in "…" when cut.
func truncate(s string, max_len int) string {
	runes := []rune(s)
	if len(runes) <= max_len {
		return s
	}
	return string(runes[:max_len-1]) + "…"
}

func open_url(a fyne.App, raw string) {
	u, err := url.Parse(raw)
	if err != nil {
		return
	}
	_ = a.OpenURL(u)
}

// next_meeting_header returns a disabled label item showing the soonest
// upcoming meeting within the next 24 hours, or "No upcoming meetings".
func next_meeting_header(all []calendar.Meeting, now time.Time) *fyne.MenuItem {
	var soonest *calendar.Meeting
	for i := range all {
		m := &all[i]
		if m.Start.Before(now) || m.Start.After(now.Add(24*time.Hour)) {
			continue
		}
		if soonest == nil || m.Start.Before(soonest.Start) {
			soonest = m
		}
	}
	if soonest == nil {
		return fyne.NewMenuItem("No upcoming meetings", nil)
	}
	diff := soonest.Start.Sub(now)
	var when string
	if diff < time.Minute {
		when = "now"
	} else if diff < time.Hour {
		when = fmt.Sprintf("in %dm", int(diff.Minutes()))
	} else {
		when = soonest.Start.Format("3:04 PM")
	}
	return fyne.NewMenuItem(fmt.Sprintf("Next: %s (%s)", truncate(soonest.Summary, 28), when), nil)
}
