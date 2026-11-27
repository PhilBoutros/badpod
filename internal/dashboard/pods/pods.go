// Package pods tracks which BadPod containers are alive, and the status of
// their enabled bads, from the events they send: hello, heartbeat, goodbye,
// crashing and bad.*.
package pods

import (
	"slices"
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
	Name      string    `json:"name"`
	Namespace string    `json:"namespace,omitempty"`
	Node      string    `json:"node,omitempty"`
	IP        string    `json:"ip,omitempty"`
	Version   string    `json:"version,omitempty"`
	StartedAt time.Time `json:"startedAt,omitzero"` // container start, as BadPod reports it
	Status    Status    `json:"status"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
	Restarts  int       `json:"restarts"`
	ExitCode  *int      `json:"exitCode,omitempty"`

	// Bads is every enabled bad, sorted by name. hello and heartbeat replace
	// the list; bad.* and crashing update one entry. A crashed, terminated or
	// stale pod keeps its last known bads.
	Bads []events.BadInfo `json:"bads"`

	helloSeen bool
	statusAt  time.Time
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
		p = &Pod{Name: e.Pod.Name, FirstSeen: now, Bads: []events.BadInfo{}}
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
	if e.Pod.Version != "" {
		p.Version = e.Pod.Version
	}
	if !e.Pod.StartedAt.IsZero() {
		p.StartedAt = e.Pod.StartedAt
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
		p.setBads(e.Bads)
		p.setStatus(Active, now)
	case events.Goodbye:
		p.setStatus(Terminated, now)
	case events.Crashing:
		p.updateBad(e.Bad)
		if e.ExitCode != nil {
			code := *e.ExitCode
			p.ExitCode = &code
		}
		p.setStatus(Crashed, now)
	case events.BadStarted, events.BadExtended, events.BadStopped, events.BadFired:
		if !ended {
			p.updateBad(e.Bad)
			p.setStatus(Active, now)
		}
	default: // heartbeat and anything unknown
		if !ended {
			if e.Bads != nil {
				p.setBads(e.Bads)
			}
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
		c.Bads = append([]events.BadInfo{}, p.Bads...)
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

// setBads replaces the bad list with a snapshot. nil clears it.
func (p *Pod) setBads(snapshot *[]events.BadInfo) {
	if snapshot == nil {
		p.Bads = []events.BadInfo{}
		return
	}
	p.Bads = append([]events.BadInfo{}, (*snapshot)...)
	sort.Slice(p.Bads, func(i, j int) bool { return p.Bads[i].Name < p.Bads[j].Name })
}

// updateBad replaces one bad in the list, or adds it, keeping the list sorted.
func (p *Pod) updateBad(b *events.BadInfo) {
	if b == nil {
		return
	}
	i := sort.Search(len(p.Bads), func(i int) bool { return p.Bads[i].Name >= b.Name })
	if i < len(p.Bads) && p.Bads[i].Name == b.Name {
		p.Bads[i] = *b
		return
	}
	p.Bads = slices.Insert(p.Bads, i, *b)
}
