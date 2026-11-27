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
	return stateEv(typ, pod, bad, events.StateBad)
}

func stateEv(typ, pod, bad, state string) events.Event {
	e := ev(typ, pod)
	e.Bad = &events.BadInfo{Name: bad, DisplayName: bad, State: state}
	return e
}

// snapEv is a hello or heartbeat carrying a snapshot of enabled bads.
func snapEv(typ, pod string, bads ...events.BadInfo) events.Event {
	e := ev(typ, pod)
	e.Bads = &bads
	return e
}

func names(p Pod) []string {
	out := []string{}
	for _, b := range p.Bads {
		out = append(out, b.Name+":"+b.State)
	}
	return out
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

func TestBadEventsUpdateOneBad(t *testing.T) {
	r, _ := newTest()
	r.Record(badEv(events.BadStarted, "p1", "logError"))
	r.Record(badEv(events.BadStarted, "p1", "highCpu"))
	r.Record(badEv(events.BadExtended, "p1", "highCpu"))
	if got := names(only(t, r)); len(got) != 2 || got[0] != "highCpu:bad" || got[1] != "logError:bad" {
		t.Fatalf("bads = %v", got)
	}
	// Stopping keeps the bad listed, with its new state.
	r.Record(stateEv(events.BadStopped, "p1", "highCpu", events.StateIdle))
	if got := names(only(t, r)); len(got) != 2 || got[0] != "highCpu:idle" {
		t.Fatalf("bads after stop = %v", got)
	}
}

func TestSnapshotReplacesBads(t *testing.T) {
	r, _ := newTest()
	r.Record(snapEv(events.Hello, "p1",
		events.BadInfo{Name: "testBad", State: events.StateIdle},
		events.BadInfo{Name: "highCpu", State: events.StateBad}))
	if got := names(only(t, r)); len(got) != 2 || got[0] != "highCpu:bad" || got[1] != "testBad:idle" {
		t.Fatalf("bads after hello = %v", got)
	}

	// A heartbeat without a snapshot leaves the list alone.
	r.Record(ev(events.Heartbeat, "p1"))
	if got := names(only(t, r)); len(got) != 2 {
		t.Fatalf("bads after plain heartbeat = %v", got)
	}

	// A heartbeat with a snapshot replaces it; an empty snapshot clears it.
	r.Record(snapEv(events.Heartbeat, "p1", events.BadInfo{Name: "logError", State: events.StateDone}))
	if got := names(only(t, r)); len(got) != 1 || got[0] != "logError:done" {
		t.Fatalf("bads after heartbeat = %v", got)
	}
	r.Record(snapEv(events.Heartbeat, "p1"))
	if p := only(t, r); p.Bads == nil || len(p.Bads) != 0 {
		t.Fatalf("bads after empty snapshot = %v", p.Bads)
	}
}

func TestPodVersionAndStartTime(t *testing.T) {
	r, c := newTest()
	e := ev(events.Hello, "p1")
	e.Pod.Version, e.Pod.StartedAt = "v1.2.3", c.t.Add(-time.Minute)
	r.Record(e)
	r.Record(ev(events.Heartbeat, "p1")) // fields left empty must not clear them
	if p := only(t, r); p.Version != "v1.2.3" || !p.StartedAt.Equal(c.t.Add(-time.Minute)) {
		t.Fatalf("version/startedAt = %q / %v", p.Version, p.StartedAt)
	}
}

func TestCrashThenRestart(t *testing.T) {
	r, _ := newTest()
	r.Record(ev(events.Hello, "p1"))
	r.Record(badEv(events.BadStarted, "p1", "highCpu"))

	crash := stateEv(events.Crashing, "p1", "runtimeCrash", events.StateDone)
	code := 44
	crash.ExitCode = &code
	if s := r.Record(crash); s != Crashed {
		t.Fatalf("status = %s, want crashed", s)
	}
	p := only(t, r)
	if p.ExitCode == nil || *p.ExitCode != 44 {
		t.Fatalf("unexpected crashed pod %+v", p)
	}
	// The crashed pod keeps its bads, with the crash bad that ended it.
	if got := names(p); len(got) != 2 || got[0] != "highCpu:bad" || got[1] != "runtimeCrash:done" {
		t.Fatalf("bads after crash = %v", got)
	}

	// A late, out-of-order bad event must not revive a crashed pod.
	if s := r.Record(badEv(events.BadStarted, "p1", "highCpu")); s != Crashed {
		t.Fatalf("late bad event changed status to %s", s)
	}
	if s := r.Record(snapEv(events.Heartbeat, "p1")); s != Crashed {
		t.Fatalf("late heartbeat changed status to %s", s)
	}
	if got := names(only(t, r)); len(got) != 2 {
		t.Fatalf("late heartbeat replaced a crashed pod's bads: %v", got)
	}

	if s := r.Record(snapEv(events.Hello, "p1", events.BadInfo{Name: "runtimeCrash", State: events.StateIdle})); s != Active {
		t.Fatalf("status after restart = %s", s)
	}
	p = only(t, r)
	if p.Restarts != 1 || p.ExitCode == nil || *p.ExitCode != 44 {
		t.Fatalf("after restart: %+v", p)
	}
	if got := names(p); len(got) != 1 || got[0] != "runtimeCrash:idle" {
		t.Fatalf("restart hello did not replace bads: %v", got)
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
	if p := only(t, r); p.Status != Stale || len(p.Bads) != 1 {
		t.Fatalf("want stale keeping its last known bads, got %+v", p)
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

func TestBadFiredUpdatesOneBad(t *testing.T) {
	r, _ := newTest()
	r.Record(snapEv(events.Hello, "p1", events.BadInfo{Name: "logError", Kind: events.KindOneShot, State: events.StateIdle}))
	fired := stateEv(events.BadFired, "p1", "logError", events.StateIdle)
	fired.Bad.BadCount = 1
	r.Record(fired)
	if p := only(t, r); len(p.Bads) != 1 || p.Bads[0].BadCount != 1 {
		t.Fatalf("bads after bad.fired = %+v", p.Bads)
	}
}
