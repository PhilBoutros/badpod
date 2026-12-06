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

	"github.com/rs/zerolog"
)

func init() {
	// The default until the config sets it (config applies
	// general.logging.level before anything else reads the config).
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
}

func main() {
	// Start events before the config is read, so they are ready before any
	// bad can fire. Every event is logged; hello and heartbeat also carry the
	// status of every enabled bad to the dashboard.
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

	events.EmitSync(events.Event{Type: events.Goodbye, Reason: sig.String()}, time.Second)
}
