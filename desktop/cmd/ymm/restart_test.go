package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
)

func TestEngineSettingsChanged(t *testing.T) {
	a := config.DefaultSettings()
	a.Calendars = []config.CalendarConfig{{URL: "https://x", ReminderMinutes: []int{5}}}
	b := a
	b.StartAtLogin = true
	if engine_settings_changed(a, b) {
		t.Error("start at login does not concern the engine")
	}
	b.Calendars = []config.CalendarConfig{{URL: "https://x", ReminderMinutes: []int{10}}}
	if !engine_settings_changed(a, b) {
		t.Error("reminder minutes concern the engine")
	}
}

func TestCoalescerRunsOnceAfterTheLastTrigger(t *testing.T) {
	var runs atomic.Int32
	done := make(chan struct{}, 4)
	c := &coalescer{delay: 50 * time.Millisecond, run: func() { runs.Add(1); done <- struct{}{} }}
	for i := 0; i < 5; i++ {
		c.trigger()
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("never ran")
	}
	time.Sleep(100 * time.Millisecond)
	if runs.Load() != 1 {
		t.Errorf("ran %d times, want 1", runs.Load())
	}
}
