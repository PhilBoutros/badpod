// Package pods tracks which BadPod containers are alive, from the events they
// send: hello, heartbeat, goodbye, crashing and bad.*.
package pods

import (
	"sort"
	"sync"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

type Status string

const (
	Active     Status = "active"
	Stale      Status = "stale"      // no event for StaleAfter
	Crashed    Status = "crashed"    // a crash bad exited the process
	Terminated Status = "terminated" // the container got SIGTERM
)

// Timings for the sweeper.
const (
	StaleAfter            = 30 * time.Second
	RemoveStaleAfter      = 5 * time.Minute
	RemoveCrashedAfter    = 5 * time.Minute
	RemoveTerminatedAfter = 1 * time.Minute
)

// Pod is one BadPod pod as the dashboard sees it.
type Pod struct {
	Name       string           `json:"name"`
	Namespace  string           `json:"namespace,omitempty"`
	Node       string           `json:"node,omitempty"`
	IP         string           `json:"ip,omitempty"`
	Status     Status           `json:"status"`
	FirstSeen  time.Time        `json:"firstSeen"`
	LastSeen   time.Time        `json:"lastSeen"`
	Restarts   int              `json:"restarts"`
	ExitCode   *int             `json:"exitCode,omitempty"`
	ActiveBads []events.BadInfo `json:"activeBads"`

	helloSeen  bool
	statusAt   time.Time
	activeBads map[string]events.BadInfo
}

// Registry holds every known pod. It is safe for concurrent use.
type Registry struct {
	mu   sync.Mutex
	pods map[string]*Pod
	now  func() time.Time
}

// New returns an empty registry. now may be nil to use time.Now.
func New(now func() time.Time) *Registry {
	if now == nil {
		now = time.Now
	}
	return &Registry{pods: make(map[string]*Pod), now: now}
}

// Record updates the registry from one event and returns the pod's status
// afterwards. Events without a pod name are ignored and return "".
func (r *Registry) Record(e events.Event) Status {
	if e.Pod.Name == "" {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	p, ok := r.pods[e.Pod.Name]
	if !ok {
		p = &Pod{Name: e.Pod.Name, FirstSeen: now, activeBads: map[string]events.BadInfo{}}
		p.setStatus(Active, now)
		r.pods[e.Pod.Name] = p
	}
	p.LastSeen = now
	if e.Pod.Namespace != "" {
		p.Namespace = e.Pod.Namespace
	}
	if e.Pod.Node != "" {
		p.Node = e.Pod.Node
	}
	if e.Pod.IP != "" {
		p.IP = e.Pod.IP
	}

	// Events can arrive out of order around a crash or shutdown, so only
	// hello brings a crashed or terminated pod back to life.
	ended := p.Status == Crashed || p.Status == Terminated

	switch e.Type {
	case events.Hello:
		if p.helloSeen {
			p.Restarts++
		}
		p.helloSeen = true
		p.clearBads()
		p.setStatus(Active, now)
	case events.Goodbye:
		p.clearBads()
		p.setStatus(Terminated, now)
	case events.Crashing:
		p.clearBads()
		if e.ExitCode != nil {
			code := *e.ExitCode
			p.ExitCode = &code
		}
		p.setStatus(Crashed, now)
	case events.BadStarted, events.BadExtended:
		if !ended {
			if e.Bad != nil {
				p.activeBads[e.Bad.Name] = *e.Bad
			}
			p.setStatus(Active, now)
		}
	case events.BadStopped:
		if e.Bad != nil {
			delete(p.activeBads, e.Bad.Name)
		}
		if !ended {
			p.setStatus(Active, now)
		}
	default: // heartbeat and anything unknown
		if !ended {
			p.setStatus(Active, now)
		}
	}
	return p.Status
}

// Sweep marks quiet pods stale and removes old ones. It reports whether
// anything changed.
func (r *Registry) Sweep() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.now()
	changed := false
	for name, p := range r.pods {
		quiet := now.Sub(p.LastSeen)
		inStatus := now.Sub(p.statusAt)
		switch p.Status {
		case Active:
			if quiet >= StaleAfter {
				p.clearBads()
				p.setStatus(Stale, now)
				changed = true
			}
		case Stale:
			if inStatus >= RemoveStaleAfter {
				delete(r.pods, name)
				changed = true
			}
		case Crashed:
			if inStatus >= RemoveCrashedAfter {
				delete(r.pods, name)
				changed = true
			}
		case Terminated:
			if inStatus >= RemoveTerminatedAfter {
				delete(r.pods, name)
				changed = true
			}
		}
	}
	return changed
}

// List returns a copy of every pod, sorted by name.
func (r *Registry) List() []Pod {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]Pod, 0, len(r.pods))
	for _, p := range r.pods {
		c := *p
		c.ActiveBads = make([]events.BadInfo, 0, len(p.activeBads))
		for _, b := range p.activeBads {
			c.ActiveBads = append(c.ActiveBads, b)
		}
		sort.Slice(c.ActiveBads, func(i, j int) bool { return c.ActiveBads[i].Name < c.ActiveBads[j].Name })
		c.activeBads = nil
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (p *Pod) setStatus(s Status, now time.Time) {
	if p.Status != s {
		p.Status = s
		p.statusAt = now
	}
}

func (p *Pod) clearBads() {
	p.activeBads = map[string]events.BadInfo{}
}
