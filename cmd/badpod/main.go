package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/bads"
	"github.com/PhilBoutros/badpod/internal/badpod/config"
	"github.com/PhilBoutros/badpod/internal/badpod/events"
	"github.com/PhilBoutros/badpod/internal/badpod/server"
	"github.com/PhilBoutros/badpod/internal/version"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const (
	DEBUG = "DEBUG"
	INFO  = "INFO"
	WARN  = "WARN"
	ERROR = "ERROR"
)

func init() {
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	config.AddConfigWatcher(onConfigChange)
}

func onConfigChange() {
	level, _ := config.GetString("general.logging.level", "INFO")
	log.Info().Msgf("Setting global logging level to %s", level)
	switch level {
	case DEBUG:
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	case INFO:
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	case WARN:
		zerolog.SetGlobalLevel(zerolog.WarnLevel)
	case ERROR:
		zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	default:
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}
}

func main() {

	log.Info().Msgf("Hello, BadPod! (%s)", version.Version)

	// Start dashboard events before the config is read, so they are ready
	// before any bad can fire. hello and heartbeat events carry the status of
	// every enabled bad.
	events.SetBadsProvider(bads.Snapshot)
	events.Start()
	events.Emit(events.Event{Type: events.Hello})

	config.ReadConfig()

	go server.ServerHttp()
	go bads.StartAll()

	// Kubernetes sends SIGTERM on rollouts, deletions and scale-downs.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)
	sig := <-quit

	events.EmitSync(events.Event{Type: events.Goodbye}, time.Second)
	log.Info().Msgf("Goodbye, BadPod! (%s)", sig)
}
