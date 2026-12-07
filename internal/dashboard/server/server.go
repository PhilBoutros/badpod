// Package server is the dashboard's HTTP API and static frontend host.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
	"github.com/PhilBoutros/badpod/internal/dashboard/hub"
	"github.com/PhilBoutros/badpod/internal/dashboard/pods"
	"github.com/PhilBoutros/badpod/internal/version"

	"github.com/gorilla/mux"
	"github.com/rs/zerolog/log"
)

const (
	maxEventBytes = 64 << 10
	pingInterval  = 15 * time.Second

	// SSE event names. The snapshot comes first on every stream; a pods
	// message follows every change.
	SSESnapshot = "snapshot"
	SSEPods     = "pods"
)

// VersionFunc returns the Kubernetes server version.
type VersionFunc func(ctx context.Context) (string, error)

// ClusterInfo is served at /api/cluster and inside the SSE snapshot.
type ClusterInfo struct {
	KubernetesVersion string `json:"kubernetesVersion,omitempty"`
	ClusterName       string `json:"clusterName,omitempty"`
	Namespace         string `json:"namespace,omitempty"`
	// Nodes is the number of distinct nodes the known BadPods run on. The
	// dashboard has no RBAC to list the cluster's real nodes.
	Nodes            int    `json:"nodes"`
	DashboardVersion string `json:"dashboardVersion"`
	Error            string `json:"error,omitempty"` // why the Kubernetes version is missing
}

// Snapshot is the first message on every SSE stream.
type Snapshot struct {
	Cluster ClusterInfo `json:"cluster"`
	Pods    []pods.Pod  `json:"pods"`
}

// Server wires the hub, pod list, version lookup and frontend together.
type Server struct {
	Hub         *hub.Hub
	Pods        *pods.Registry
	Version     VersionFunc
	ClusterName string // from DASHBOARD_CLUSTER_NAME
	Namespace   string // the dashboard's own namespace
	Web         fs.FS  // built frontend; may be empty

	// publishMu makes taking the pod list and publishing it one step, so
	// browsers never get an older list after a newer one. A new stream
	// subscribes and takes its snapshot under it too.
	publishMu sync.Mutex
}

// Router returns the dashboard's HTTP routes.
func (s *Server) Router() http.Handler {
	r := mux.NewRouter()

	// Handlers here must not wrap w: the SSE stream needs http.Flusher and
	// a per-request write deadline, both reached through the original writer.
	api := r.PathPrefix("/api").Subrouter()
	api.HandleFunc("/events", s.handleEvent).Methods(http.MethodPost)
	api.HandleFunc("/stream", s.handleStream).Methods(http.MethodGet)
	api.HandleFunc("/cluster", s.handleCluster).Methods(http.MethodGet)
	api.HandleFunc("/pods", s.handlePods).Methods(http.MethodGet)
	api.NotFoundHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Not Found", http.StatusNotFound)
	})

	r.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	}).Methods(http.MethodGet)

	r.PathPrefix("/").Handler(s.frontend()).Methods(http.MethodGet, http.MethodHead)
	return r
}

// PublishPods sends the current pod list to every browser.
func (s *Server) PublishPods() {
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	s.publish(SSEPods, s.Pods.List())
}

func (s *Server) handleEvent(w http.ResponseWriter, r *http.Request) {
	var e events.Event
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxEventBytes))
	if err := dec.Decode(&e); err != nil {
		http.Error(w, "invalid event: "+err.Error(), http.StatusBadRequest)
		return
	}
	if e.Type == "" || e.Pod.Name == "" {
		http.Error(w, "event needs a type and pod.name", http.StatusBadRequest)
		return
	}

	status := s.Pods.Record(e)
	log.Debug().Msgf("Event %s from %s (now %s)", e.Type, e.Pod.Name, status)

	s.PublishPods()
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	// Streams outlive the server's WriteTimeout, so lift it for this request.
	if err := rc.SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
		log.Warn().Err(err).Msg("Could not clear write deadline for SSE stream")
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// The cluster info can take a moment (the version lookup), so get it
	// first. Then subscribe and take the pod list together: every message
	// that follows is newer than the snapshot, and none falls in between.
	cluster := s.cluster(r.Context())
	s.publishMu.Lock()
	sub := s.Hub.Subscribe()
	list := s.Pods.List()
	s.publishMu.Unlock()
	defer s.Hub.Unsubscribe(sub)

	snap, _ := json.Marshal(Snapshot{Cluster: cluster, Pods: list})
	fmt.Fprint(w, "retry: 3000\n\n")
	writeSSE(w, SSESnapshot, snap)
	if err := rc.Flush(); err != nil {
		log.Warn().Err(err).Msg("SSE stream cannot flush")
		return
	}

	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case m, ok := <-sub.C:
			if !ok {
				return // hub closed: server shutting down
			}
			writeSSE(w, m.Event, m.Data)
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}

func (s *Server) handleCluster(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.cluster(r.Context()))
}

func (s *Server) handlePods(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.Pods.List())
}

func (s *Server) cluster(ctx context.Context) ClusterInfo {
	info := ClusterInfo{
		ClusterName:      s.ClusterName,
		Namespace:        s.Namespace,
		Nodes:            countNodes(s.Pods.List()),
		DashboardVersion: version.Version,
	}
	if s.Version == nil {
		info.Error = "no version source"
		return info
	}
	v, err := s.Version(ctx)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	info.KubernetesVersion = v
	return info
}

// countNodes returns how many distinct nodes the pods run on.
func countNodes(list []pods.Pod) int {
	nodes := map[string]bool{}
	for _, p := range list {
		if p.Node != "" {
			nodes[p.Node] = true
		}
	}
	return len(nodes)
}

func (s *Server) publish(event string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Error().Err(err).Msgf("Could not encode %s message", event)
		return
	}
	s.Hub.Publish(hub.Message{Event: event, Data: data})
}

// frontend serves the embedded app. Paths that aren't files fall back to
// index.html so client-side routes work.
func (s *Server) frontend() http.Handler {
	if s.Web == nil {
		return notBuilt()
	}
	if _, err := fs.Stat(s.Web, "index.html"); err != nil {
		return notBuilt()
	}
	files := http.FileServer(http.FS(s.Web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" {
			if info, err := fs.Stat(s.Web, name); err != nil || info.IsDir() {
				r = r.Clone(r.Context())
				r.URL.Path = "/"
			}
		}
		if r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

func notBuilt() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Dashboard frontend not built: run `npm run build` in web/dashboard.", http.StatusServiceUnavailable)
	})
}

func writeSSE(w http.ResponseWriter, event string, data []byte) {
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Error().Err(err).Msg("Could not write JSON response")
	}
}
