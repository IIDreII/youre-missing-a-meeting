package calendar

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// StateFileName is the name of the sent-reminder log in the state directory.
const StateFileName = "state.json"

// statePruneAge is how long a sent reminder is kept. For an entry that
// knows its meeting's start it counts from the start, which is past the
// reminder's due time (start plus the late window, at most
// config.MaxLateWindowMinutes); for one that does not, from when it was sent.
const statePruneAge = 48 * time.Hour

// stateEntry tracks one sent reminder.
type stateEntry struct {
	SentAt time.Time `json:"sent_at"`
	// Start is when the meeting starts. Files written before it was
	// recorded hold only SentAt; such entries are kept by SentAt alone.
	Start time.Time `json:"start"`
}

// State tracks which reminders have already been delivered so a restart
// does not resend them.
type State struct {
	mu      sync.Mutex
	path    string
	entries map[string]stateEntry // key: uid::minutes
}

// LoadState reads (or creates) the state file at dir/state.json.
func LoadState(dir string) (*State, error) {
	s := &State{
		path:    filepath.Join(dir, StateFileName),
		entries: map[string]stateEntry{},
	}
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	if err = json.Unmarshal(data, &s.entries); err != nil {
		// Corrupt file: start fresh rather than crash.
		s.entries = map[string]stateEntry{}
	}
	s.prune(time.Now())
	return s, nil
}

// HasSent reports whether the reminder for uid at minutesBefore was already sent.
// Callers pass Meeting.Key() so each occurrence of a recurring event is tracked
// separately.
func (s *State) HasSent(uid string, minutesBefore int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.entries[stateKey(uid, minutesBefore)]
	return ok
}

// MarkSent records that the reminder for the occurrence key (Meeting.Key())
// of a meeting starting at start was sent at now, and flushes to disk.
func (s *State) MarkSent(key string, start time.Time, minutesBefore int, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[stateKey(key, minutesBefore)] = stateEntry{SentAt: now, Start: start}
	return s.save()
}

// Prune removes the entries whose reminder can no longer be due at now and
// saves.
func (s *State) Prune(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(now)
	return s.save()
}

// prune drops the entries whose reminder can no longer be due at now.
func (s *State) prune(now time.Time) {
	for k, v := range s.entries {
		// A reminder stays due until the late window after its meeting
		// starts, so an entry that knows the start is kept until
		// statePruneAge after it. Going by SentAt alone forgot a reminder
		// asked for more than two days ahead while it was still due, and
		// it fired a second time (#195).
		kept_from := v.Start
		if kept_from.IsZero() {
			kept_from = v.SentAt
		}
		if kept_from.Add(statePruneAge).Before(now) {
			delete(s.entries, k)
		}
	}
}

func (s *State) save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(s.entries)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err = os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func stateKey(uid string, minutesBefore int) string {
	return fmt.Sprintf("%s::%d", uid, minutesBefore)
}
