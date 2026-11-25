// Package events sends BadPod lifecycle and bad-behavior events to the
// dashboard over HTTP. Sending is best-effort: it never blocks a bad, and it
// is switched off entirely when BADPOD_DASHBOARD_URL is not set.
package events

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog/log"
)

// Event types.
const (
	Hello       = "hello"
	Heartbeat   = "heartbeat"
	Goodbye     = "goodbye"
	Crashing    = "crashing"
	BadStarted  = "bad.started"
	BadExtended = "bad.extended"
	BadStopped  = "bad.stopped"
)

const (
	EnvDashboardURL = "BADPOD_DASHBOARD_URL"
	EnvPodName      = "BADPOD_NAME"
	EnvNamespace    = "BADPOD_NAMESPACE"
	EnvNodeName     = "BADPOD_NODE_NAME"
	EnvPodIP        = "BADPOD_POD_IP"

	eventsPath        = "/api/events"
	bufferSize        = 256
	sendTimeout       = 2 * time.Second
	heartbeatInterval = 10 * time.Second
)

type PodInfo struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
	Node      string `json:"node,omitempty"`
	IP        string `json:"ip,omitempty"`
}

type BadInfo struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Kind        string `json:"kind"`
	Chance      int    `json:"chance"`
	Interval    string `json:"interval,omitempty"`
	Duration    string `json:"duration,omitempty"`
	BadCount    int    `json:"badCount"`
	BadLimit    int    `json:"badLimit"`
	ChanceCount int    `json:"chanceCount"`
	ChanceLimit int    `json:"chanceLimit"`
}

type Event struct {
	Type     string    `json:"type"`
	Time     time.Time `json:"time"`
	Pod      PodInfo   `json:"pod"`
	Bad      *BadInfo  `json:"bad,omitempty"`
	ExitCode *int      `json:"exitCode,omitempty"`
}

// Sender posts events to one dashboard URL.
type Sender struct {
	url    string
	pod    PodInfo
	client *http.Client
	queue  chan Event
}

var (
	defaultMu     sync.RWMutex
	defaultSender *Sender
)

// NewSender returns a Sender posting to baseURL, or nil when baseURL is empty.
func NewSender(baseURL string, pod PodInfo) *Sender {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil
	}
	return &Sender{
		url:    baseURL + eventsPath,
		pod:    pod,
		client: &http.Client{Timeout: sendTimeout},
		queue:  make(chan Event, bufferSize),
	}
}

// Start configures the package-level sender from the environment and starts
// the sender and heartbeat goroutines. It does nothing when
// BADPOD_DASHBOARD_URL is unset.
func Start() {
	pod := PodInfo{
		Name:      os.Getenv(EnvPodName),
		Namespace: os.Getenv(EnvNamespace),
		Node:      os.Getenv(EnvNodeName),
		IP:        os.Getenv(EnvPodIP),
	}
	if pod.Name == "" {
		pod.Name, _ = os.Hostname()
	}

	s := NewSender(os.Getenv(EnvDashboardURL), pod)
	if s == nil {
		log.Debug().Msgf("%s not set, dashboard events disabled", EnvDashboardURL)
		return
	}

	defaultMu.Lock()
	defaultSender = s
	defaultMu.Unlock()

	go s.run()
	go s.heartbeat(heartbeatInterval)
	log.Info().Msgf("Sending dashboard events to %s", s.url)
}

func current() *Sender {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultSender
}

// Emit queues an event on the package-level sender without blocking.
func Emit(e Event) { current().Emit(e) }

// EmitSync sends an event on the package-level sender and waits for it, up to
// timeout. Use it just before the process exits.
func EmitSync(e Event, timeout time.Duration) { current().EmitSync(e, timeout) }

// Emit queues an event without blocking. If the queue is full the event is
// dropped. A nil Sender ignores events.
func (s *Sender) Emit(e Event) {
	if s == nil {
		return
	}
	select {
	case s.queue <- s.stamp(e):
	default:
		log.Debug().Msgf("Dashboard event queue full, dropped %s event", e.Type)
	}
}

// EmitSync sends an event immediately and waits for the result, up to timeout.
func (s *Sender) EmitSync(e Event, timeout time.Duration) {
	if s == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	s.post(ctx, s.stamp(e))
}

func (s *Sender) stamp(e Event) Event {
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	e.Pod = s.pod
	return e
}

func (s *Sender) run() {
	for e := range s.queue {
		s.post(context.Background(), e)
	}
}

func (s *Sender) heartbeat(every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for range t.C {
		s.Emit(Event{Type: Heartbeat})
	}
}

func (s *Sender) post(ctx context.Context, e Event) {
	body, err := json.Marshal(e)
	if err != nil {
		log.Debug().Err(err).Msgf("Could not encode %s event", e.Type)
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		log.Debug().Err(err).Msgf("Could not build %s event request", e.Type)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		log.Debug().Err(err).Msgf("Could not send %s event to dashboard", e.Type)
		return
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		log.Debug().Msgf("Dashboard rejected %s event: %s", e.Type, resp.Status)
	}
}
