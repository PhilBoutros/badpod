// Package events is how BadPod reports everything that happens. Every event
// type is listed in route.go, with a route that says whether it is logged, at
// what level, and whether it is sent to the dashboard.
//
// Logging (log.go) follows general.logging.level and works with or without a
// dashboard. Sending to the dashboard is best-effort over HTTP: it never
// blocks a bad, it is never affected by the log level, and it is switched off
// when BADPOD_DASHBOARD_URL is not set.
package events

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PhilBoutros/badpod/internal/version"

	"github.com/rs/zerolog/log"
)

const (
	EnvDashboardURL = "BADPOD_DASHBOARD_URL"
	EnvPodName      = "BADPOD_NAME"      // optional override
	EnvNamespace    = "BADPOD_NAMESPACE" // optional override
	EnvNodeName     = "BADPOD_NODE_NAME"
	EnvPodIP        = "BADPOD_POD_IP" // optional override

	eventsPath  = "/api/events"
	bufferSize  = 256
	sendTimeout = 2 * time.Second

	// A heartbeat goes out every heartbeatInterval, or every
	// heartbeatMinInterval while bad status keeps changing (see MarkChanged).
	heartbeatInterval    = 10 * time.Second
	heartbeatMinInterval = 1 * time.Second
)

// Bad states.
const (
	StateBad  = "bad"  // misbehaving now
	StateIdle = "idle" // enabled, waiting for its chance
	StateDone = "done" // hit a limit, or a startup bad that has finished
	// StateMisconfigured: the bad's config was rejected (see ConfigError), so
	// it is disabled.
	StateMisconfigured = "misconfigured"
)

// Bad kinds.
const (
	KindTimed   = "timed"   // bad for a duration, on an interval
	KindOneShot = "oneshot" // does one thing, on an interval
	KindStartup = "startup" // rolls its chance once, at startup
)

type PodInfo struct {
	Name      string    `json:"name"`
	Namespace string    `json:"namespace,omitempty"`
	Node      string    `json:"node,omitempty"`
	IP        string    `json:"ip,omitempty"`
	Version   string    `json:"version,omitempty"`
	StartedAt time.Time `json:"startedAt,omitzero"` // BadPod process start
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

	State       string         `json:"state,omitempty"` // StateBad, StateIdle, StateDone or StateMisconfigured
	ConfigError string         `json:"configError,omitempty"`
	Config      map[string]any `json:"config,omitempty"`
	LastStarted *time.Time     `json:"lastStarted,omitempty"`
	LastStopped *time.Time     `json:"lastStopped,omitempty"`

	// NextChance is when a waiting bad next rolls its chance. BadUntil is
	// when a bad that is misbehaving stops; a hit while it is already bad
	// moves it later.
	NextChance *time.Time `json:"nextChance,omitempty"`
	BadUntil   *time.Time `json:"badUntil,omitempty"`
}

type Event struct {
	Type     string    `json:"type"`
	Time     time.Time `json:"time"`
	Pod      PodInfo   `json:"pod"`
	Bad      *BadInfo  `json:"bad,omitempty"`
	ExitCode *int      `json:"exitCode,omitempty"`
	Reason   string    `json:"reason,omitempty"` // why BadPod is stopping (goodbye)

	// Bads is every enabled bad, sent with hello and heartbeat. nil means
	// "not included"; an empty list means no bads are enabled.
	Bads *[]BadInfo `json:"bads,omitempty"`

	// Log only, never sent. Level and Message are for bad.note; Fields are
	// extra log fields for any event.
	Level   Level          `json:"-"`
	Message string         `json:"-"`
	Fields  map[string]any `json:"-"`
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
	badsProvider  func() []BadInfo
	thisPod       PodInfo // for log lines, with or without a dashboard
	dashboardURL  string  // where events are sent, or ""

	// changed is set when any bad's status changes, so the next heartbeat
	// goes out early.
	changed atomic.Bool
)

// SetBadsProvider registers the function that lists every enabled bad. Its
// result is attached to hello and heartbeat events. Call it before Start.
func SetBadsProvider(f func() []BadInfo) {
	defaultMu.Lock()
	badsProvider = f
	defaultMu.Unlock()
}

// MarkChanged tells the sender that a bad's status changed, so a heartbeat
// carrying the new status is sent within heartbeatMinInterval.
func MarkChanged() { changed.Store(true) }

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

// Start works out this pod's details and, when BADPOD_DASHBOARD_URL is set,
// starts the sender and heartbeat goroutines.
func Start() {
	pod := PodInfo{
		// Name, namespace and IP are discovered (see podinfo.go); the
		// variables only override them. The node name can't be discovered
		// without the Kubernetes API, so it comes from the downward API.
		Name:      envOr(EnvPodName, podName),
		Namespace: envOr(EnvNamespace, podNamespace),
		Node:      os.Getenv(EnvNodeName),
		IP:        envOr(EnvPodIP, podIP),
		Version:   version.Version,
		StartedAt: time.Now().UTC(),
	}

	s := NewSender(os.Getenv(EnvDashboardURL), pod)

	defaultMu.Lock()
	thisPod = pod
	defaultSender = s
	if s != nil {
		dashboardURL = s.url
	}
	defaultMu.Unlock()

	if s != nil {
		go s.run()
		go s.heartbeat(heartbeatMinInterval, heartbeatInterval)
	}
}

func current() *Sender {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultSender
}

// Emit logs the event and, if its route says so, queues it for the dashboard
// without blocking.
func Emit(e Event) {
	if toDashboard(e) {
		current().Emit(e)
	}
}

// EmitSync logs the event and, if its route says so, sends it to the
// dashboard and waits, up to timeout. Use it just before the process exits.
func EmitSync(e Event, timeout time.Duration) {
	if toDashboard(e) {
		current().EmitSync(e, timeout)
	}
}

// toDashboard logs e and reports whether it goes to the dashboard.
func toDashboard(e Event) bool {
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	defaultMu.RLock()
	e.Pod = thisPod
	if e.Type == Hello && dashboardURL != "" {
		e.Fields = withField(e.Fields, "dashboard", dashboardURL)
	}
	defaultMu.RUnlock()
	logEvent(e)
	return routes[e.Type].dashboard
}

func withField(fields map[string]any, k string, v any) map[string]any {
	out := make(map[string]any, len(fields)+1)
	for fk, fv := range fields {
		out[fk] = fv
	}
	out[k] = v
	return out
}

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
	if e.Type == Hello || e.Type == Heartbeat {
		defaultMu.RLock()
		provider := badsProvider
		defaultMu.RUnlock()
		if provider != nil {
			bads := provider()
			e.Bads = &bads
		}
	}
	return e
}

func (s *Sender) run() {
	for e := range s.queue {
		s.post(context.Background(), e)
	}
}

// heartbeat sends a heartbeat every max, or after min when a bad's status
// changed since the last one.
func (s *Sender) heartbeat(min, max time.Duration) {
	t := time.NewTicker(min)
	defer t.Stop()
	last := time.Now()
	for now := range t.C {
		if changed.Swap(false) || now.Sub(last) >= max {
			s.Emit(Event{Type: Heartbeat})
			last = now
		}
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
