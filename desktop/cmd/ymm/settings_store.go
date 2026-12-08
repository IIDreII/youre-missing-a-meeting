package main

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"sync"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

// settings_store owns the settings in memory and the settings file.
type settings_store struct {
	// write is the only seam; tests make it slow or failing.
	write func(ef *config.EnvFile, s config.Settings, path string) error

	mu        sync.Mutex
	ef        *config.EnvFile
	cfg       config.Settings
	path      string // the settings file; "" until the first write picks one
	state_dir string
}

// new_settings_store takes the settings loaded at start-up. env_path is ""
// when no .env was found; the first write then creates <state_dir>/.env.
func new_settings_store(ef *config.EnvFile, cfg config.Settings, env_path, state_dir string) *settings_store {
	return &settings_store{
		write:     config.SaveSettings,
		ef:        ef,
		cfg:       cfg,
		path:      env_path,
		state_dir: state_dir,
	}
}

// settings returns the current settings.
func (st *settings_store) settings() config.Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.cfg
}

// calendars returns a copy of the calendar list, for the tray.
func (st *settings_store) calendars() []config.CalendarConfig {
	return append([]config.CalendarConfig(nil), st.settings().Calendars...)
}

// is_muted reports whether the calendar with feed url is muted.
func (st *settings_store) is_muted(url string) bool {
	for _, c := range st.settings().Calendars {
		if c.URL == url {
			return c.Muted
		}
	}
	return false
}

// save writes edited to the settings file and makes it the current
// settings, returning the settings before and after for the caller's
// post-save side effects. One mutex covers the mute merge, the write and
// the install: a mute from the popover made while this runs waits for it,
// so neither path can put the other's change back (#201).
func (st *settings_store) save(edited config.Settings) (old_cfg, new_cfg config.Settings, err error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	new_cfg = edited
	new_cfg.Calendars = keep_mute(edited.Calendars, st.cfg.Calendars)
	if errs := config.Validate(new_cfg); len(errs) > 0 {
		return config.Settings{}, config.Settings{}, errors.Join(errs...)
	}
	path := st.file_path()
	if err = st.write(st.ef, new_cfg, path); err != nil {
		log.Printf("save settings: %v", err)
		return config.Settings{}, config.Settings{}, fmt.Errorf("could not write %s: %w", path, err)
	}
	old_cfg = st.cfg
	st.cfg = new_cfg
	return old_cfg, new_cfg, nil
}

// set_mute persists a mute from the tray, under the same mutex as save. The
// engine is muted before this runs, so the mute is installed even when the
// file cannot be written; the next save writes it.
func (st *settings_store) set_mute(idx int, muted bool) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if idx < 0 || idx >= len(st.cfg.Calendars) {
		return nil
	}
	// Copy before writing: the engine's settings share the old slice.
	new_cfg := st.cfg
	new_cfg.Calendars = append([]config.CalendarConfig(nil), st.cfg.Calendars...)
	new_cfg.Calendars[idx].Muted = muted
	st.cfg = new_cfg
	path := st.file_path()
	if err := st.write(st.ef, new_cfg, path); err != nil {
		log.Printf("save mute: %v", err)
		return err
	}
	return nil
}

// file_path is the settings file, chosen once. Call with mu held.
func (st *settings_store) file_path() string {
	if st.path == "" {
		st.path = filepath.Join(st.state_dir, ".env")
	}
	return st.path
}
