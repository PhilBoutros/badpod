// Command dashboard receives events from BadPod pods and shows them in a
// browser through server-sent events.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/PhilBoutros/badpod/internal/dashboard/hub"
	"github.com/PhilBoutros/badpod/internal/dashboard/k8s"
	"github.com/PhilBoutros/badpod/internal/dashboard/pods"
	"github.com/PhilBoutros/badpod/internal/dashboard/server"
	"github.com/PhilBoutros/badpod/internal/version"
	dashboardweb "github.com/PhilBoutros/badpod/web/dashboard"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

const (
	defaultPort   = "8090"
	sweepInterval = 5 * time.Second
)

func main() {
	zerolog.SetGlobalLevel(zerolog.InfoLevel)
	if lvl, err := zerolog.ParseLevel(os.Getenv("DASHBOARD_LOG_LEVEL")); err == nil && lvl != zerolog.NoLevel {
		zerolog.SetGlobalLevel(lvl)
	}

	port := os.Getenv("DASHBOARD_PORT")
	if port == "" {
		port = defaultPort
	}

	s := &server.Server{
		Hub:     hub.New(hub.DefaultBuffer),
		Pods:    pods.New(nil),
		Version: k8s.ServerVersion,
		// The cluster name isn't available to a pod; the manifest sets it.
		ClusterName: os.Getenv("DASHBOARD_CLUSTER_NAME"),
		Namespace:   k8s.Namespace(),
		Web:         dashboardweb.FS(),
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	go sweep(ctx, s)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           s.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second, // lifted per request for SSE streams
	}

	go func() {
		log.Info().Msgf("BadPod dashboard %s listening for HTTP on port %s", version.Version, port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal().Err(err).Msg("HTTP server failed")
		}
	}()

	<-ctx.Done()
	log.Info().Msg("Shutting down BadPod dashboard")

	// End open SSE streams first, or Shutdown would wait on them.
	s.Hub.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Warn().Err(err).Msg("HTTP server did not shut down cleanly")
	}
}

// sweep marks quiet pods stale, removes old ones, and pushes any change to
// the browsers.
func sweep(ctx context.Context, s *server.Server) {
	t := time.NewTicker(sweepInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if s.Pods.Sweep() {
				s.PublishPods()
			}
		}
	}
}
