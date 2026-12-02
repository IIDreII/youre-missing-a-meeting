package tray

import (
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/engine"
)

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
