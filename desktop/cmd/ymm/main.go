package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/calendar"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/engine"
)

// version is set at build time by GoReleaser via -ldflags.
var version = "dev"

func main() {
	envPath := flag.String("env", "", "path to .env file (default: auto-detect)")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("ymm", version)
		return
	}

	path := *envPath
	if path == "" {
		var err error
		path, err = config.FindEnvFile()
		if err != nil {
			log.Fatalf("find .env: %v", err)
		}
	}

	_, settings, err := config.LoadSettings(path)
	if err != nil {
		log.Fatalf("load settings from %s: %v", path, err)
	}

	if errs := config.Validate(settings); len(errs) > 0 {
		fmt.Fprintln(os.Stderr, "Configuration errors:")
		for _, e := range errs {
			fmt.Fprintf(os.Stderr, "  - %v\n", e)
		}
		os.Exit(1)
	}

	stateDir, err := config.StateDir()
	if err != nil {
		log.Fatalf("state dir: %v", err)
	}
	if err = os.MkdirAll(stateDir, 0o700); err != nil {
		log.Fatalf("mkdir state dir: %v", err)
	}

	state, err := calendar.LoadState(stateDir)
	if err != nil {
		log.Fatalf("load state: %v", err)
	}

	e := engine.New(settings, state, nil)
	e.Start()
	log.Printf("ymm %s started (env: %s)", version, path)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig

	log.Println("shutting down...")
	e.Stop()
}
