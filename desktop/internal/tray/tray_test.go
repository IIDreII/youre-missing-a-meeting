package tray

import (
	"testing"
	"unicode/utf8"

	"fyne.io/fyne/v2/test"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/engine"
)

func TestTruncate(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"Standup", 10, "Standup"},
		{"Quarterly planning review", 10, "Quarterly…"},
		{"Réunion d'équipe hebdomadaire", 10, "Réunion d…"},
		{"週次ミーティング定例会議です", 6, "週次ミーテ…"},
	}
	for _, c := range cases {
		got := truncate(c.in, c.max)
		if got != c.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("truncate(%q, %d) produced invalid UTF-8", c.in, c.max)
		}
	}
}

func TestPauseCarriesOverToReplacementEngine(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	first := engine.New(config.DefaultSettings(), nil, nil, "")
	m := New(a, first, func() {})

	m.TogglePause()
	if !first.Paused() {
		t.Fatal("pausing from the tray did not pause the engine")
	}

	second := engine.New(config.DefaultSettings(), nil, nil, "")
	m.SetEngine(second)
	if !second.Paused() {
		t.Error("replacement engine should inherit the paused state")
	}

	m.TogglePause()
	if second.Paused() {
		t.Error("resuming from the tray did not resume the current engine")
	}
	if !first.Paused() {
		t.Error("resume must go to the current engine, not the replaced one")
	}
}
