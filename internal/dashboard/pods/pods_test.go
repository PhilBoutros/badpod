package pods

import (
	"testing"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTest() (*Registry, *clock) {
	c := &clock{t: time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)}
	return New(c.now), c
}

func ev(typ, pod string) events.Event {
	return events.Event{Type: typ, Pod: events.PodInfo{Name: pod, Node: "minikube"}}
}

func badEv(typ, pod, bad string) events.Event {
	e := ev(typ, pod)
	e.Bad = &events.BadInfo{Name: bad, DisplayName: bad}
	return e
}

func only(t *testing.T, r *Registry) Pod {
	t.Helper()
	l := r.List()
	if len(l) != 1 {
		t.Fatalf("want 1 pod, got %d: %+v", len(l), l)
	}
	return l[0]
}

func TestHelloRegistersAndRepeatHelloCountsRestart(t *testing.T) {
	r, _ := newTest()
	if s := r.Record(ev(events.Hello, "p1")); s != Active {
		t.Fatalf("status = %s", s)
	}
	if p := only(t, r); p.Restarts != 0 || p.Node != "minikube" {
		t.Fatalf("unexpected pod %+v", p)
	}
	r.Record(ev(events.Hello, "p1"))
	if p := only(t, r); p.Restarts != 1 {
		t.Fatalf("restarts = %d, want 1", p.Restarts)
	}
}

func TestHeartbeatBeforeHelloIsNotARestart(t *testing.T) {
	// The dashboard may start after the pod: first contact is a heartbeat.
	r, _ := newTest()
	r.Record(ev(events.Heartbeat, "p1"))
	r.Record(ev(events.Hello, "p1"))
	if p := only(t, r); p.Restarts != 0 {
		t.Fatalf("restarts = %d, want 0", p.Restarts)
	}
}

func TestActiveBadsTracked(t *testing.T) {
	r, _ := newTest()
	r.Record(badEv(events.BadStarted, "p1", "highCpu"))
	r.Record(badEv(events.BadStarted, "p1", "logError"))
	r.Record(badEv(events.BadExtended, "p1", "highCpu"))
	if p := only(t, r); len(p.ActiveBads) != 2 || p.ActiveBads[0].Name != "highCpu" {
		t.Fatalf("active bads = %+v", p.ActiveBads)
	}
	r.Record(badEv(events.BadStopped, "p1", "highCpu"))
	if p := only(t, r); len(p.ActiveBads) != 1 || p.ActiveBads[0].Name != "logError" {
		t.Fatalf("active bads = %+v", p.ActiveBads)
	}
}

func TestCrashThenRestart(t *testing.T) {
	r, _ := newTest()
	r.Record(ev(events.Hello, "p1"))
	r.Record(badEv(events.BadStarted, "p1", "highCpu"))

	crash := badEv(events.Crashing, "p1", "runtimeCrash")
	code := 44
	crash.ExitCode = &code
	if s := r.Record(crash); s != Crashed {
		t.Fatalf("status = %s, want crashed", s)
	}
	p := only(t, r)
	if p.ExitCode == nil || *p.ExitCode != 44 || len(p.ActiveBads) != 0 {
		t.Fatalf("unexpected crashed pod %+v", p)
	}

	// A late, out-of-order bad event must not revive a crashed pod.
	if s := r.Record(badEv(events.BadStarted, "p1", "highCpu")); s != Crashed {
		t.Fatalf("late bad event changed status to %s", s)
	}
	if s := r.Record(ev(events.Heartbeat, "p1")); s != Crashed {
		t.Fatalf("late heartbeat changed status to %s", s)
	}

	if s := r.Record(ev(events.Hello, "p1")); s != Active {
		t.Fatalf("status after restart = %s", s)
	}
	if p := only(t, r); p.Restarts != 1 || p.ExitCode == nil || *p.ExitCode != 44 {
		t.Fatalf("after restart: %+v", p)
	}
}

func TestGoodbyeTerminatesThenRemoved(t *testing.T) {
	r, c := newTest()
	r.Record(ev(events.Hello, "p1"))
	if s := r.Record(ev(events.Goodbye, "p1")); s != Terminated {
		t.Fatalf("status = %s", s)
	}
	c.advance(RemoveTerminatedAfter - time.Second)
	if r.Sweep() || len(r.List()) != 1 {
		t.Fatal("terminated pod removed too early")
	}
	c.advance(time.Second)
	if !r.Sweep() || len(r.List()) != 0 {
		t.Fatal("terminated pod not removed")
	}
}

func TestQuietPodGoesStaleThenRemoved(t *testing.T) {
	r, c := newTest()
	r.Record(ev(events.Hello, "p1"))
	r.Record(badEv(events.BadStarted, "p1", "highCpu"))

	c.advance(StaleAfter - time.Second)
	if r.Sweep() {
		t.Fatal("pod went stale too early")
	}
	c.advance(time.Second)
	if !r.Sweep() {
		t.Fatal("sweep reported no change")
	}
	if p := only(t, r); p.Status != Stale || len(p.ActiveBads) != 0 {
		t.Fatalf("want stale with no bads, got %+v", p)
	}

	// A heartbeat brings a stale pod back.
	if s := r.Record(ev(events.Heartbeat, "p1")); s != Active {
		t.Fatalf("heartbeat left status %s", s)
	}

	c.advance(StaleAfter)
	r.Sweep()
	c.advance(RemoveStaleAfter)
	if !r.Sweep() || len(r.List()) != 0 {
		t.Fatal("stale pod not removed")
	}
}

func TestCrashedPodRemovedWithoutRestart(t *testing.T) {
	r, c := newTest()
	r.Record(ev(events.Crashing, "p1"))
	c.advance(RemoveCrashedAfter)
	if !r.Sweep() || len(r.List()) != 0 {
		t.Fatal("crashed pod not removed")
	}
}

func TestEventWithoutPodNameIgnored(t *testing.T) {
	r, _ := newTest()
	if s := r.Record(ev(events.Hello, "")); s != "" {
		t.Fatalf("status = %q", s)
	}
	if len(r.List()) != 0 {
		t.Fatal("nameless pod registered")
	}
}
