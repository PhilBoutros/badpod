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
	"maps"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog/log"
)

const (
	EnvDashboardURL = "BADPOD_DASHBOARD_URL"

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

	// bads lists every enabled bad, for hello and heartbeat events. nil
	// means they carry no list.
	bads func() []BadInfo
}

// state is what Start sets up. It is never changed in place: Start stores a
// new one, and readers load it once per event.
type state struct {
	pod    PodInfo // for log lines, with or without a dashboard
	sender *Sender // nil when there's no dashboard
}

var (
	current atomic.Pointer[state]

	// changed is set when any bad's status changes, so the next heartbeat
	// goes out early.
	changed atomic.Bool
)

func init() { current.Store(&state{}) }

// Pod returns this pod's details, as Start discovered them. Before Start it
// is empty. Safe to call from any goroutine.
func Pod() PodInfo { return current.Load().pod }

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
// starts the sender and heartbeat goroutines. bads lists every enabled bad;
// hello and heartbeat events carry its result to the dashboard. Call Start
// once, before anything emits.
func Start(bads func() []BadInfo) {
	pod := discoverPod()
	s := NewSender(os.Getenv(EnvDashboardURL), pod)
	if s != nil {
		s.bads = bads
	}
	current.Store(&state{pod: pod, sender: s})

	if s != nil {
		go s.run()
		go s.heartbeat(heartbeatMinInterval, heartbeatInterval)
	}
}

// Emit logs the event and, if its route says so, queues it for the dashboard
// without blocking.
func Emit(e Event) {
	st := current.Load()
	if logAndRoute(st, e) {
		st.sender.Emit(e)
	}
}

// EmitSync logs the event and, if its route says so, sends it to the
// dashboard and waits, up to timeout. Use it just before the process exits.
func EmitSync(e Event, timeout time.Duration) {
	st := current.Load()
	if logAndRoute(st, e) {
		st.sender.EmitSync(e, timeout)
	}
}

// logAndRoute logs e and reports whether it goes to the dashboard.
func logAndRoute(st *state, e Event) bool {
	e.Pod = st.pod
	if e.Type == Hello && st.sender != nil {
		fields := make(map[string]any, len(e.Fields)+1)
		maps.Copy(fields, e.Fields)
		fields["dashboard"] = st.sender.url
		e.Fields = fields
	}
	logEvent(e)
	return routes[e.Type].dashboard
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
	s.post(ctx, s.withBads(s.stamp(e)))
}

// stamp sets the event's time and pod when it is emitted.
func (s *Sender) stamp(e Event) Event {
	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}
	e.Pod = s.pod
	return e
}

// withBads attaches the status of every enabled bad to hello and heartbeat.
// It runs as the event is sent, not when it is queued, so the list is at
// least as new as every event sent before it: a heartbeat queued just before
// a bad.started can't undo it on the dashboard.
func (s *Sender) withBads(e Event) Event {
	if (e.Type == Hello || e.Type == Heartbeat) && s.bads != nil {
		bads := s.bads()
		e.Bads = &bads
	}
	return e
}

func (s *Sender) run() {
	for e := range s.queue {
		s.post(context.Background(), s.withBads(e))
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
