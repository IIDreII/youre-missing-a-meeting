package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/autostart"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/engine"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/singleinstance"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/tray"
	uisettings "github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/ui/settings"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/updater"
)

// version is set at build time by GoReleaser via -ldflags.
var version = "dev"

func main() {
	env_flag := flag.String("env", "", "path to .env file (default: auto-detect)")
	show_version := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *show_version {
		fmt.Println("ymm", version)
		return
	}

	release, activations, err := singleinstance.Acquire()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v; opened its settings window\n", err)
		os.Exit(1)
	}
	defer release()

	env_path := *env_flag
	if env_path == "" {
		found, find_err := config.FindEnvFile()
		if find_err == nil {
			env_path = found
		}
	}

	var ef *config.EnvFile
	var cfg config.Settings

	if env_path != "" {
		raw_ef, loaded_cfg, load_err := config.LoadSettings(env_path)
		if load_err != nil {
			log.Fatalf("load settings from %s: %v", env_path, load_err)
		}
		ef = raw_ef
		cfg = loaded_cfg
	} else {
		ef = config.NewEnvFile()
		cfg = config.DefaultSettings()
	}

	state_dir, err := config.StateDir()
	if err != nil {
		log.Fatalf("state dir: %v", err)
	}
	if err = os.MkdirAll(state_dir, 0o700); err != nil {
		log.Fatalf("mkdir state dir: %v", err)
	}

	state, err := calendar.LoadState(state_dir)
	if err != nil {
		log.Fatalf("load state: %v", err)
	}

	a := app.NewWithID("com.dirtybirthdaycake.ymm")

	var settings_win fyne.Window
	var tray_mgr *tray.Manager

	notify_fn := func(title, body string) {
		if tray_mgr != nil {
			tray_mgr.SetAlerted()
		}
		// A panic here would kill the engine goroutine and with it the app.
		defer func() {
			if r := recover(); r != nil {
				log.Printf("desktop notification failed: %v", r)
			}
		}()
		a.SendNotification(&fyne.Notification{
			Title:   title,
			Content: body,
		})
	}

	snooze_file := filepath.Join(state_dir, "snooze.json")
	eng := engine.New(cfg, state, notify_fn, snooze_file)

	exec_path, exec_err := os.Executable()

	on_save := func(new_cfg config.Settings) {
		if env_path == "" {
			env_path = filepath.Join(state_dir, ".env")
		}
		if save_err := config.SaveSettings(ef, new_cfg, env_path); save_err != nil {
			log.Printf("save settings: %v", save_err)
		}
		if exec_err == nil {
			if as_err := autostart.Set(new_cfg.StartAtLogin, exec_path); as_err != nil {
				log.Printf("autostart: %v", as_err)
			}
		}
		cfg = new_cfg
		eng.Stop()
		eng = engine.New(new_cfg, state, notify_fn, snooze_file)
		if tray_mgr != nil {
			tray_mgr.SetEngine(eng)
		}
		if errs := config.Validate(new_cfg); len(errs) == 0 {
			eng.Start()
		}
	}

	on_settings := func() {
		if settings_win != nil {
			settings_win.Show()
			settings_win.RequestFocus()
			return
		}
		settings_win = uisettings.Show(a, cfg, on_save)
		settings_win.SetOnClosed(func() { settings_win = nil })
	}

	tray_mgr = tray.New(a, eng, on_settings)
	tray_mgr.StartPeriodicUpdate()

	go func() {
		for range activations {
			fyne.Do(on_settings)
		}
	}()

	// Background update checker: waits 15 s then polls every 24 h.
	go func() {
		time.Sleep(15 * time.Second)
		for {
			tag, err := updater.LatestTag()
			if err == nil && updater.IsNewer(tag, version) {
				tray_mgr.SetUpdateAvailable(tag)
			}
			time.Sleep(24 * time.Hour)
		}
	}()

	// Start engine only if config is valid; otherwise prompt for settings.
	validation_errs := config.Validate(cfg)
	if len(validation_errs) == 0 {
		eng.Start()
	} else {
		log.Printf("ymm %s: config invalid, opening settings: %v", version, errors.Join(validation_errs...))
		on_settings()
	}

	a.Run()

	eng.Stop()
}
