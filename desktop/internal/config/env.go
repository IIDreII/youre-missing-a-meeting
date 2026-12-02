package config

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// envLine is one line from a .env file.
type envLine struct {
	raw   string // preserved verbatim (comments, blanks)
	key   string // non-empty only for KEY=VALUE lines
	value string
}

// EnvFile is a parsed .env file that preserves every line, including comments.
type EnvFile struct {
	lines []envLine
}

func parseEnvFile(r io.Reader) (*EnvFile, error) {
	f := &EnvFile{}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			f.lines = append(f.lines, envLine{raw: raw})
			continue
		}
		idx := strings.IndexByte(raw, '=')
		if idx < 0 {
			// not a key=value line; keep as-is
			f.lines = append(f.lines, envLine{raw: raw})
			continue
		}
		key := strings.TrimSpace(raw[:idx])
		val := raw[idx+1:]
		val = unquoteEnvValue(val)
		f.lines = append(f.lines, envLine{raw: raw, key: key, value: val})
	}
	return f, scanner.Err()
}

// unquoteEnvValue strips a single or double quote pair from a value. Inside
// double quotes it undoes the escaping applied by quoteEnvValue; any other
// backslash (e.g. a hand-written Windows path) is left alone.
func unquoteEnvValue(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 {
		if v[0] == '"' && v[len(v)-1] == '"' {
			return envUnescaper.Replace(v[1 : len(v)-1])
		}
		if v[0] == '\'' && v[len(v)-1] == '\'' {
			return v[1 : len(v)-1]
		}
	}
	return v
}

var (
	envEscaper   = strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	envUnescaper = strings.NewReplacer(`\\`, `\`, `\"`, `"`)
)

func (f *EnvFile) get(key string) string {
	for i := len(f.lines) - 1; i >= 0; i-- {
		if f.lines[i].key == key {
			return f.lines[i].value
		}
	}
	return ""
}

// set updates an existing key or appends a new one.
func (f *EnvFile) set(key, value string) {
	for i := range f.lines {
		if f.lines[i].key == key {
			f.lines[i].value = value
			f.lines[i].raw = key + "=" + quoteEnvValue(value)
			return
		}
	}
	f.lines = append(f.lines, envLine{
		raw:   key + "=" + quoteEnvValue(value),
		key:   key,
		value: value,
	})
}

// delete removes all lines with the given key.
func (f *EnvFile) delete(key string) {
	out := f.lines[:0]
	for _, l := range f.lines {
		if l.key != key {
			out = append(out, l)
		}
	}
	f.lines = out
}

func quoteEnvValue(v string) string {
	if strings.ContainsAny(v, " \t\"'\\#") {
		return `"` + envEscaper.Replace(v) + `"`
	}
	return v
}

func (f *EnvFile) writeTo(w io.Writer) error {
	for _, l := range f.lines {
		if _, err := fmt.Fprintln(w, l.raw); err != nil {
			return err
		}
	}
	return nil
}

// saveAtomic writes the file to a temp path in the same directory, then
// renames it over the destination so a crash mid-write cannot corrupt it.
func (f *EnvFile) saveAtomic(path string) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".env.tmp.*")
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName) // no-op if rename succeeded
	}()
	if err = f.writeTo(tmp); err != nil {
		return fmt.Errorf("write temp: %w", err)
	}
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("close temp: %w", err)
	}
	if err = os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}

// NewEnvFile returns an empty EnvFile for creating a .env from scratch.
func NewEnvFile() *EnvFile {
	return &EnvFile{}
}

// LoadSettingsFromReader parses an io.Reader as a .env file and returns
// a Settings value. Useful for importing a .env without a filesystem path.
func LoadSettingsFromReader(r io.Reader) (*EnvFile, Settings, error) {
	ef, err := parseEnvFile(r)
	if err != nil {
		return nil, Settings{}, err
	}
	return ef, settingsFromEnv(ef), nil
}

// SaveSettingsToWriter writes settings to w using ef for comment preservation.
func SaveSettingsToWriter(ef *EnvFile, s Settings, w io.Writer) error {
	applySettingsToEnv(ef, s)
	return ef.writeTo(w)
}

// LoadSettings reads path and builds a Settings from its values.
// Unknown keys are preserved for round-trip writes.
func LoadSettings(path string) (*EnvFile, Settings, error) {
	fh, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &EnvFile{}, DefaultSettings(), nil
		}
		return nil, Settings{}, err
	}
	defer fh.Close()

	ef, err := parseEnvFile(fh)
	if err != nil {
		return nil, Settings{}, err
	}
	s := settingsFromEnv(ef)
	return ef, s, nil
}

// SaveSettings writes settings back to path, preserving comments and
// unrecognised lines from ef.
func SaveSettings(ef *EnvFile, s Settings, path string) error {
	applySettingsToEnv(ef, s)
	return ef.saveAtomic(path)
}

// ---- mapping between Settings and env keys ----

func settingsFromEnv(ef *EnvFile) Settings {
	s := DefaultSettings()

	// First calendar/webhook use the OUTLOOK_ALERTS_ prefix directly.
	addCalendar := func(urlKey, nameKey, reminderKey, skipFreeKey, skipAllDayKey, bearerKey, userKey, passKey string) {
		url := ef.get(urlKey)
		if url == "" {
			return
		}
		c := CalendarConfig{
			URL:         url,
			Name:        ef.get(nameKey),
			SkipFree:    parseBool(ef.get(skipFreeKey)),
			SkipAllDay:  parseBool(ef.get(skipAllDayKey)),
			BearerToken: ef.get(bearerKey),
			Username:    ef.get(userKey),
			Password:    ef.get(passKey),
		}
		if rem := ef.get(reminderKey); rem != "" {
			c.ReminderMinutes = parseIntList(rem)
		} else {
			c.ReminderMinutes = []int{5}
		}
		s.Calendars = append(s.Calendars, c)
	}

	addWebhook := func(urlKey, fmtKey, headersKey, calsKey string) {
		url := ef.get(urlKey)
		if url == "" {
			return
		}
		w := WebhookConfig{
			URL:       url,
			Format:    parseFormat(ef.get(fmtKey)),
			Headers:   parseHeaders(ef.get(headersKey)),
			Calendars: parseIntList(ef.get(calsKey)),
		}
		s.Webhooks = append(s.Webhooks, w)
	}

	addCalendar(
		"OUTLOOK_ALERTS_CALENDAR_URL",
		"OUTLOOK_ALERTS_CALENDAR_NAME",
		"OUTLOOK_ALERTS_REMINDER_MINUTES",
		"OUTLOOK_ALERTS_SKIP_FREE",
		"OUTLOOK_ALERTS_SKIP_ALL_DAY",
		"OUTLOOK_ALERTS_CALENDAR_BEARER_TOKEN",
		"OUTLOOK_ALERTS_CALENDAR_USERNAME",
		"OUTLOOK_ALERTS_CALENDAR_PASSWORD",
	)
	addWebhook(
		"OUTLOOK_ALERTS_WEBHOOK_URL",
		"OUTLOOK_ALERTS_WEBHOOK_FORMAT",
		"OUTLOOK_ALERTS_WEBHOOK_HEADERS",
		"OUTLOOK_ALERTS_WEBHOOK_CALENDARS",
	)

	for n := 2; n <= 20; n++ {
		prefix := fmt.Sprintf("OUTLOOK_ALERTS_CALENDAR_%d_", n)
		addCalendar(
			prefix+"URL",
			prefix+"NAME",
			prefix+"REMINDER_MINUTES",
			prefix+"SKIP_FREE",
			prefix+"SKIP_ALL_DAY",
			prefix+"BEARER_TOKEN",
			prefix+"USERNAME",
			prefix+"PASSWORD",
		)
		wp := fmt.Sprintf("OUTLOOK_ALERTS_WEBHOOK_%d_", n)
		addWebhook(wp+"URL", wp+"FORMAT", wp+"HEADERS", wp+"CALENDARS")
	}

	if v := ef.get("OUTLOOK_ALERTS_TIMEZONE"); v != "" {
		s.Timezone = v
	}
	if v := ef.get("OUTLOOK_ALERTS_CHECK_INTERVAL"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			s.CheckIntervalSeconds = n
		}
	}
	if v := ef.get("OUTLOOK_ALERTS_LATE_WINDOW_MINUTES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			s.LateWindowMinutes = n
		}
	}
	if v := ef.get("OUTLOOK_ALERTS_DESKTOP_NOTIFICATIONS"); v != "" {
		s.DesktopNotifications = parseBool(v)
	}
	if v := ef.get("OUTLOOK_ALERTS_START_AT_LOGIN"); v != "" {
		s.StartAtLogin = parseBool(v)
	}
	if v := ef.get("OUTLOOK_ALERTS_DAILY_AGENDA"); v != "" {
		s.DailyAgendaEnabled = parseBool(v)
	}
	if v := ef.get("OUTLOOK_ALERTS_DAILY_AGENDA_TIME"); v != "" {
		s.DailyAgendaTime = v
	}
	return s
}

func applySettingsToEnv(ef *EnvFile, s Settings) {
	setOrDelete := func(key, value string) {
		if value == "" {
			ef.delete(key)
		} else {
			ef.set(key, value)
		}
	}

	writeCalendar := func(urlKey, nameKey, reminderKey, skipFreeKey, skipAllDayKey, bearerKey, userKey, passKey string, c CalendarConfig) {
		setOrDelete(urlKey, c.URL)
		setOrDelete(nameKey, c.Name)
		setOrDelete(reminderKey, formatIntList(c.ReminderMinutes))
		setOrDelete(skipFreeKey, formatBool(c.SkipFree))
		setOrDelete(skipAllDayKey, formatBool(c.SkipAllDay))
		setOrDelete(bearerKey, c.BearerToken)
		setOrDelete(userKey, c.Username)
		setOrDelete(passKey, c.Password)
	}

	writeWebhook := func(urlKey, fmtKey, headersKey, calsKey string, w WebhookConfig) {
		setOrDelete(urlKey, w.URL)
		setOrDelete(fmtKey, string(w.Format))
		setOrDelete(headersKey, formatHeaders(w.Headers))
		setOrDelete(calsKey, formatIntList(w.Calendars))
	}

	// Clear numbered entries that no longer exist before writing.
	for n := 2; n <= 20; n++ {
		cp := fmt.Sprintf("OUTLOOK_ALERTS_CALENDAR_%d_", n)
		wp := fmt.Sprintf("OUTLOOK_ALERTS_WEBHOOK_%d_", n)
		for _, suffix := range []string{"URL", "NAME", "REMINDER_MINUTES", "SKIP_FREE", "SKIP_ALL_DAY", "BEARER_TOKEN", "USERNAME", "PASSWORD"} {
			ef.delete(cp + suffix)
		}
		for _, suffix := range []string{"URL", "FORMAT", "HEADERS", "CALENDARS"} {
			ef.delete(wp + suffix)
		}
	}

	for i, c := range s.Calendars {
		if i == 0 {
			writeCalendar(
				"OUTLOOK_ALERTS_CALENDAR_URL",
				"OUTLOOK_ALERTS_CALENDAR_NAME",
				"OUTLOOK_ALERTS_REMINDER_MINUTES",
				"OUTLOOK_ALERTS_SKIP_FREE",
				"OUTLOOK_ALERTS_SKIP_ALL_DAY",
				"OUTLOOK_ALERTS_CALENDAR_BEARER_TOKEN",
				"OUTLOOK_ALERTS_CALENDAR_USERNAME",
				"OUTLOOK_ALERTS_CALENDAR_PASSWORD",
				c,
			)
		} else {
			p := fmt.Sprintf("OUTLOOK_ALERTS_CALENDAR_%d_", i+1)
			writeCalendar(p+"URL", p+"NAME", p+"REMINDER_MINUTES", p+"SKIP_FREE", p+"SKIP_ALL_DAY",
				p+"BEARER_TOKEN", p+"USERNAME", p+"PASSWORD", c)
		}
	}

	for i, w := range s.Webhooks {
		if i == 0 {
			writeWebhook(
				"OUTLOOK_ALERTS_WEBHOOK_URL",
				"OUTLOOK_ALERTS_WEBHOOK_FORMAT",
				"OUTLOOK_ALERTS_WEBHOOK_HEADERS",
				"OUTLOOK_ALERTS_WEBHOOK_CALENDARS",
				w,
			)
		} else {
			p := fmt.Sprintf("OUTLOOK_ALERTS_WEBHOOK_%d_", i+1)
			writeWebhook(p+"URL", p+"FORMAT", p+"HEADERS", p+"CALENDARS", w)
		}
	}

	setOrDelete("OUTLOOK_ALERTS_TIMEZONE", s.Timezone)
	ef.set("OUTLOOK_ALERTS_CHECK_INTERVAL", strconv.Itoa(s.CheckIntervalSeconds))
	ef.set("OUTLOOK_ALERTS_LATE_WINDOW_MINUTES", strconv.Itoa(s.LateWindowMinutes))
	ef.set("OUTLOOK_ALERTS_DESKTOP_NOTIFICATIONS", formatBool(s.DesktopNotifications))
	ef.set("OUTLOOK_ALERTS_START_AT_LOGIN", formatBool(s.StartAtLogin))
	ef.set("OUTLOOK_ALERTS_DAILY_AGENDA", formatBool(s.DailyAgendaEnabled))
	setOrDelete("OUTLOOK_ALERTS_DAILY_AGENDA_TIME", s.DailyAgendaTime)
}

// ---- parse helpers ----

func parseBool(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "true" || v == "1" || v == "yes"
}

func formatBool(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func parseIntList(v string) []int {
	var out []int
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if n, err := strconv.Atoi(part); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func formatIntList(list []int) string {
	parts := make([]string, len(list))
	for i, n := range list {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}

func parseFormat(v string) WebhookFormat {
	switch WebhookFormat(strings.ToLower(strings.TrimSpace(v))) {
	case FormatDiscord:
		return FormatDiscord
	case FormatSlack:
		return FormatSlack
	case FormatNtfy:
		return FormatNtfy
	default:
		return FormatJSON
	}
}

// parseHeaders parses "Header-Name: value, Header-Name2: value2".
func parseHeaders(v string) map[string]string {
	if v == "" {
		return nil
	}
	out := map[string]string{}
	for _, part := range strings.Split(v, ",") {
		idx := strings.IndexByte(part, ':')
		if idx < 0 {
			continue
		}
		k := strings.TrimSpace(part[:idx])
		val := strings.TrimSpace(part[idx+1:])
		if k != "" {
			out[k] = val
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func formatHeaders(h map[string]string) string {
	if len(h) == 0 {
		return ""
	}
	parts := make([]string, 0, len(h))
	for k, v := range h {
		parts = append(parts, k+": "+v)
	}
	return strings.Join(parts, ", ")
}
