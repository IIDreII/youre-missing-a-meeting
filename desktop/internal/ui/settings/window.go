package settings

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/webhook"
)

// OnSaveFunc is called with new settings after the user clicks Save.
type OnSaveFunc func(config.Settings)

// state holds the in-memory editing state for the settings window.
type state struct {
	calendars []config.CalendarConfig
	webhooks  []config.WebhookConfig
	cfg       config.Settings
}

// Show opens the settings window (or focuses it if already open).
// on_save is called each time the user clicks Save.
// The returned window can be nil if Fyne cannot create one.
func Show(a fyne.App, cfg config.Settings, on_save OnSaveFunc) fyne.Window {
	win := a.NewWindow("Settings — You're Missing a Meeting")
	win.Resize(fyne.NewSize(620, 480))

	s := &state{
		calendars: append([]config.CalendarConfig{}, cfg.Calendars...),
		webhooks:  append([]config.WebhookConfig{}, cfg.Webhooks...),
		cfg:       cfg,
	}

	cal_scroll := container.NewVScroll(build_calendars_tab(win, s))
	cal_scroll.SetMinSize(fyne.NewSize(0, 300))

	wh_scroll := container.NewVScroll(build_webhooks_tab(win, s))
	wh_scroll.SetMinSize(fyne.NewSize(0, 300))

	tabs := container.NewAppTabs(
		container.NewTabItem("Calendars", cal_scroll),
		container.NewTabItem("Webhooks", wh_scroll),
		container.NewTabItemWithIcon("General", theme.SettingsIcon(), build_general_tab(a, s)),
	)

	save_btn := widget.NewButton("Save", func() {
		s.cfg.Calendars = s.calendars
		s.cfg.Webhooks = s.webhooks
		on_save(s.cfg)
		dialog.ShowInformation("Saved", "Settings saved successfully.", win)
	})
	save_btn.Importance = widget.HighImportance

	import_btn := widget.NewButton("Import .env…", func() {
		show_import_dialog(win, s, func() {
			win.Close()
			Show(a, s.cfg, on_save)
		})
	})

	export_btn := widget.NewButton("Export .env…", func() {
		show_export_dialog(win, s)
	})

	footer := container.NewHBox(import_btn, export_btn, widget.NewSeparator(), save_btn)
	content := container.NewBorder(nil, footer, nil, nil, tabs)
	win.SetContent(content)
	win.Show()
	return win
}

// ---- Calendars tab -------------------------------------------------------

func build_calendars_tab(win fyne.Window, s *state) *fyne.Container {
	box := container.NewVBox()

	var refresh func()
	refresh = func() {
		objects := make([]fyne.CanvasObject, 0, len(s.calendars)+1)
		for i := range s.calendars {
			i := i
			cal := s.calendars[i]
			name_label := widget.NewLabel(fmt.Sprintf("%d. %s", i+1, cal.Name))
			name_label.TextStyle = fyne.TextStyle{Bold: true}
			url_label := widget.NewLabel(mask_url(cal.URL))
			url_label.Wrapping = fyne.TextWrapWord
			detail := container.NewVBox(name_label, url_label)

			edit_btn := widget.NewButtonWithIcon("", theme.DocumentCreateIcon(), func() {
				show_calendar_dialog(win, &s.calendars[i], "Edit Calendar", refresh)
			})
			test_btn := widget.NewButtonWithIcon("", theme.ConfirmIcon(), func() {
				do_test_fetch(win, s.calendars[i].URL)
			})
			del_btn := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
				s.calendars = append(s.calendars[:i], s.calendars[i+1:]...)
				refresh()
			})
			btns := container.NewHBox(edit_btn, test_btn, del_btn)
			row := container.NewBorder(nil, nil, nil, btns, detail)
			objects = append(objects, row, widget.NewSeparator())
		}

		add_btn := widget.NewButtonWithIcon("Add Calendar", theme.ContentAddIcon(), func() {
			fresh := config.CalendarConfig{ReminderMinutes: []int{5}}
			s.calendars = append(s.calendars, fresh)
			last := len(s.calendars) - 1
			show_calendar_dialog(win, &s.calendars[last], "Add Calendar", func() {
				if s.calendars[last].URL == "" {
					s.calendars = s.calendars[:last]
				}
				refresh()
			})
		})
		objects = append(objects, add_btn)
		box.Objects = objects
		box.Refresh()
	}
	refresh()
	return box
}

func show_calendar_dialog(win fyne.Window, cal *config.CalendarConfig, title string, on_done func()) {
	url_entry := widget.NewEntry()
	url_entry.SetPlaceHolder("https://…")
	url_entry.SetText(cal.URL)

	name_entry := widget.NewEntry()
	name_entry.SetPlaceHolder("My Calendar")
	name_entry.SetText(cal.Name)

	reminder_entry := widget.NewEntry()
	reminder_entry.SetPlaceHolder("5, 15")
	reminder_entry.SetText(int_slice_to_str(cal.ReminderMinutes))

	skip_free := widget.NewCheck("Skip free/tentative meetings", nil)
	skip_free.SetChecked(cal.SkipFree)

	skip_all_day := widget.NewCheck("Skip all-day events", nil)
	skip_all_day.SetChecked(cal.SkipAllDay)

	bearer_entry := widget.NewPasswordEntry()
	bearer_entry.SetPlaceHolder("Bearer token (optional)")
	bearer_entry.SetText(cal.BearerToken)

	user_entry := widget.NewEntry()
	user_entry.SetPlaceHolder("Username (Basic Auth, optional)")
	user_entry.SetText(cal.Username)

	pass_entry := widget.NewPasswordEntry()
	pass_entry.SetPlaceHolder("Password (Basic Auth, optional)")
	pass_entry.SetText(cal.Password)

	items := []*widget.FormItem{
		widget.NewFormItem("URL", url_entry),
		widget.NewFormItem("Name", name_entry),
		widget.NewFormItem("Reminders (min)", reminder_entry),
		widget.NewFormItem("", skip_free),
		widget.NewFormItem("", skip_all_day),
		widget.NewFormItem("Bearer token", bearer_entry),
		widget.NewFormItem("Username", user_entry),
		widget.NewFormItem("Password", pass_entry),
	}

	dialog.ShowForm(title, "Save", "Cancel", items, func(ok bool) {
		if !ok {
			on_done()
			return
		}
		cal.URL = strings.TrimSpace(url_entry.Text)
		cal.Name = strings.TrimSpace(name_entry.Text)
		cal.ReminderMinutes = str_to_int_slice(reminder_entry.Text)
		if len(cal.ReminderMinutes) == 0 {
			cal.ReminderMinutes = []int{5}
		}
		cal.SkipFree = skip_free.Checked
		cal.SkipAllDay = skip_all_day.Checked
		cal.BearerToken = strings.TrimSpace(bearer_entry.Text)
		cal.Username = strings.TrimSpace(user_entry.Text)
		cal.Password = pass_entry.Text
		on_done()
	}, win)
}

func do_test_fetch(win fyne.Window, raw_url string) {
	prog := dialog.NewCustom("Testing…", "Cancel",
		widget.NewLabel("Fetching calendar, please wait…"), win)
	prog.Show()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		data, err := calendar.Fetch(ctx, raw_url, nil)
		if err != nil {
			prog.Hide()
			dialog.ShowError(fmt.Errorf("fetch failed: %v", err), win)
			return
		}
		meetings, err := calendar.Parse(data, 0)
		if err != nil {
			prog.Hide()
			dialog.ShowError(fmt.Errorf("parse failed: %v", err), win)
			return
		}

		now := time.Now()
		var lines []string
		count := 0
		for _, m := range meetings {
			if m.Start.After(now) {
				lines = append(lines, fmt.Sprintf("%s — %s", m.Start.Format("Jan 2 3:04 PM"), m.Summary))
				count++
				if count >= 5 {
					break
				}
			}
		}
		if len(lines) == 0 {
			lines = []string{"No upcoming meetings found."}
		}

		prog.Hide()
		dialog.ShowInformation(
			fmt.Sprintf("Test fetch (%d total events)", len(meetings)),
			strings.Join(lines, "\n"),
			win,
		)
	}()
}

// ---- Webhooks tab --------------------------------------------------------

func build_webhooks_tab(win fyne.Window, s *state) *fyne.Container {
	box := container.NewVBox()

	var refresh func()
	refresh = func() {
		objects := make([]fyne.CanvasObject, 0, len(s.webhooks)+1)
		for i := range s.webhooks {
			i := i
			wh := s.webhooks[i]
			name_label := widget.NewLabel(fmt.Sprintf("%d. %s", i+1, wh.Format))
			name_label.TextStyle = fyne.TextStyle{Bold: true}
			url_label := widget.NewLabel(mask_url(wh.URL))
			url_label.Wrapping = fyne.TextWrapWord
			detail := container.NewVBox(name_label, url_label)

			edit_btn := widget.NewButtonWithIcon("", theme.DocumentCreateIcon(), func() {
				show_webhook_dialog(win, &s.webhooks[i], "Edit Webhook", refresh)
			})
			test_btn := widget.NewButtonWithIcon("", theme.ConfirmIcon(), func() {
				do_test_webhook(win, s.webhooks[i])
			})
			del_btn := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
				s.webhooks = append(s.webhooks[:i], s.webhooks[i+1:]...)
				refresh()
			})
			btns := container.NewHBox(edit_btn, test_btn, del_btn)
			row := container.NewBorder(nil, nil, nil, btns, detail)
			objects = append(objects, row, widget.NewSeparator())
		}

		add_btn := widget.NewButtonWithIcon("Add Webhook", theme.ContentAddIcon(), func() {
			fresh := config.WebhookConfig{Format: config.FormatJSON}
			s.webhooks = append(s.webhooks, fresh)
			last := len(s.webhooks) - 1
			show_webhook_dialog(win, &s.webhooks[last], "Add Webhook", func() {
				if s.webhooks[last].URL == "" {
					s.webhooks = s.webhooks[:last]
				}
				refresh()
			})
		})
		objects = append(objects, add_btn)
		box.Objects = objects
		box.Refresh()
	}
	refresh()
	return box
}

func show_webhook_dialog(win fyne.Window, wh *config.WebhookConfig, title string, on_done func()) {
	url_entry := widget.NewEntry()
	url_entry.SetPlaceHolder("https://…")
	url_entry.SetText(wh.URL)

	format_sel := widget.NewSelect(
		[]string{string(config.FormatJSON), string(config.FormatDiscord), string(config.FormatSlack), string(config.FormatNtfy)},
		nil,
	)
	format_sel.SetSelected(string(wh.Format))

	headers_entry := widget.NewEntry()
	headers_entry.SetPlaceHolder("Authorization: Bearer token")
	headers_entry.SetText(format_headers_text(wh.Headers))

	cals_entry := widget.NewEntry()
	cals_entry.SetPlaceHolder("1, 2  (blank = all)")
	cals_entry.SetText(int_slice_to_str(wh.Calendars))

	items := []*widget.FormItem{
		widget.NewFormItem("URL", url_entry),
		widget.NewFormItem("Format", format_sel),
		widget.NewFormItem("Headers", headers_entry),
		widget.NewFormItem("Calendars", cals_entry),
	}

	dialog.ShowForm(title, "Save", "Cancel", items, func(ok bool) {
		if !ok {
			on_done()
			return
		}
		wh.URL = strings.TrimSpace(url_entry.Text)
		wh.Format = config.WebhookFormat(format_sel.Selected)
		wh.Headers = parse_headers_text(headers_entry.Text)
		wh.Calendars = str_to_int_slice(cals_entry.Text)
		on_done()
	}, win)
}

func do_test_webhook(win fyne.Window, wh config.WebhookConfig) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := webhook.SendTest(ctx, wh); err != nil {
			dialog.ShowError(fmt.Errorf("test webhook failed: %v", err), win)
			return
		}
		dialog.ShowInformation("Webhook test", "Test payload delivered successfully.", win)
	}()
}

// ---- General tab ---------------------------------------------------------

func build_general_tab(a fyne.App, s *state) *fyne.Container {
	tz_entry := widget.NewEntry()
	tz_entry.SetPlaceHolder("America/New_York")
	tz_entry.SetText(s.cfg.Timezone)
	tz_entry.OnChanged = func(v string) { s.cfg.Timezone = v }

	interval_entry := widget.NewEntry()
	interval_entry.SetText(strconv.Itoa(s.cfg.CheckIntervalSeconds))
	interval_entry.OnChanged = func(v string) {
		if n, err := strconv.Atoi(v); err == nil && n >= 10 {
			s.cfg.CheckIntervalSeconds = n
		}
	}

	late_window_entry := widget.NewEntry()
	late_window_entry.SetText(strconv.Itoa(s.cfg.LateWindowMinutes))
	late_window_entry.OnChanged = func(v string) {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			s.cfg.LateWindowMinutes = n
		}
	}

	desktop_check := widget.NewCheck("Enable desktop notifications", func(v bool) {
		s.cfg.DesktopNotifications = v
	})
	desktop_check.SetChecked(s.cfg.DesktopNotifications)

	login_check := widget.NewCheck("Start at login", func(v bool) {
		s.cfg.StartAtLogin = v
	})
	login_check.SetChecked(s.cfg.StartAtLogin)

	agenda_check := widget.NewCheck("Send daily meeting agenda", func(v bool) {
		s.cfg.DailyAgendaEnabled = v
	})
	agenda_check.SetChecked(s.cfg.DailyAgendaEnabled)

	agenda_time_entry := widget.NewEntry()
	agenda_time_entry.SetPlaceHolder("08:00")
	if s.cfg.DailyAgendaTime != "" {
		agenda_time_entry.SetText(s.cfg.DailyAgendaTime)
	}
	agenda_time_entry.OnChanged = func(v string) { s.cfg.DailyAgendaTime = v }

	test_btn := widget.NewButton("Send test notification", func() {
		a.SendNotification(&fyne.Notification{
			Title:   "You're Missing a Meeting",
			Content: "Notifications are working correctly.",
		})
	})

	form := widget.NewForm(
		widget.NewFormItem("Timezone", tz_entry),
		widget.NewFormItem("Check interval (s)", interval_entry),
		widget.NewFormItem("Late window (min)", late_window_entry),
		widget.NewFormItem("", desktop_check),
		widget.NewFormItem("", login_check),
		widget.NewFormItem("", agenda_check),
		widget.NewFormItem("Agenda time (HH:MM)", agenda_time_entry),
	)

	return container.NewVBox(form, test_btn)
}

// ---- Import / Export -----------------------------------------------------

func show_import_dialog(win fyne.Window, s *state, on_imported func()) {
	dlg := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
		if err != nil || rc == nil {
			return
		}
		defer rc.Close()

		data, err := io.ReadAll(rc)
		if err != nil {
			dialog.ShowError(fmt.Errorf("read .env: %v", err), win)
			return
		}

		// Write to a temp file so LoadSettings can re-read it.
		// We re-use a simple approach: parse inline.
		_, imported, err := config.LoadSettingsFromReader(bytes.NewReader(data))
		if err != nil {
			dialog.ShowError(fmt.Errorf("parse .env: %v", err), win)
			return
		}

		s.calendars = imported.Calendars
		s.webhooks = imported.Webhooks
		s.cfg = imported
		on_imported()
	}, win)
	dlg.Show()
}

func show_export_dialog(win fyne.Window, s *state) {
	dlg := dialog.NewFileSave(func(wc fyne.URIWriteCloser, err error) {
		if err != nil || wc == nil {
			return
		}
		defer wc.Close()

		s.cfg.Calendars = s.calendars
		s.cfg.Webhooks = s.webhooks
		ef := config.NewEnvFile()
		if err = config.SaveSettingsToWriter(ef, s.cfg, wc); err != nil {
			dialog.ShowError(fmt.Errorf("export .env: %v", err), win)
		}
	}, win)
	dlg.SetFileName(".env")
	dlg.Show()
}

// ---- Helpers -------------------------------------------------------------

// mask_url shows only scheme+host so URLs with tokens are not fully exposed.
func mask_url(raw string) string {
	if raw == "" {
		return "(none)"
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		if len(raw) > 40 {
			return raw[:38] + "…"
		}
		return raw
	}
	return u.Scheme + "://" + u.Host + "/…"
}

func int_slice_to_str(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}

func str_to_int_slice(s string) []int {
	var out []int
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if n, err := strconv.Atoi(part); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func format_headers_text(h map[string]string) string {
	if len(h) == 0 {
		return ""
	}
	parts := make([]string, 0, len(h))
	for k, v := range h {
		parts = append(parts, k+": "+v)
	}
	return strings.Join(parts, ", ")
}

func parse_headers_text(s string) map[string]string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	out := map[string]string{}
	for _, part := range strings.Split(s, ",") {
		idx := strings.IndexByte(part, ':')
		if idx < 0 {
			continue
		}
		k := strings.TrimSpace(part[:idx])
		v := strings.TrimSpace(part[idx+1:])
		if k != "" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
