package events

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewSenderDisabledWithoutURL(t *testing.T) {
	s := NewSender("  ", PodInfo{Name: "p"})
	if s != nil {
		t.Fatalf("expected nil sender for empty URL")
	}
	// A nil sender must accept events without panicking.
	s.Emit(Event{Type: Hello})
	s.EmitSync(Event{Type: Goodbye}, time.Millisecond)
}

func TestEmitDoesNotBlockWhenQueueFull(t *testing.T) {
	s := NewSender("http://127.0.0.1:1", PodInfo{Name: "p"})
	// No run() goroutine: nothing drains the queue.
	done := make(chan struct{})
	go func() {
		for i := 0; i < bufferSize*2; i++ {
			s.Emit(Event{Type: Heartbeat})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Emit blocked on a full queue")
	}
	if got := len(s.queue); got != bufferSize {
		t.Fatalf("queue length = %d, want %d", got, bufferSize)
	}
}

func TestEventReachesDashboard(t *testing.T) {
	got := make(chan Event, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != eventsPath {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var e Event
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
			t.Errorf("decode: %v", err)
		}
		got <- e
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	s := NewSender(srv.URL+"/", PodInfo{Name: "badpod-1", Namespace: "ns"})
	go s.run()
	s.Emit(Event{Type: BadStarted, Bad: &BadInfo{Name: "highCpu", Kind: "timed"}})

	select {
	case e := <-got:
		if e.Type != BadStarted || e.Pod.Name != "badpod-1" || e.Bad == nil || e.Bad.Name != "highCpu" {
			t.Fatalf("unexpected event: %+v", e)
		}
		if e.Time.IsZero() {
			t.Fatal("event time not set")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("event never reached the dashboard")
	}
}

func TestEmitSyncGivesUpAfterTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer srv.Close()
	defer close(release)

	s := NewSender(srv.URL, PodInfo{Name: "p"})
	start := time.Now()
	s.EmitSync(Event{Type: Goodbye}, 100*time.Millisecond)
	if d := time.Since(start); d > time.Second {
		t.Fatalf("EmitSync took %v, want about 100ms", d)
	}
}

func TestHelloAndHeartbeatCarryBads(t *testing.T) {
	s := NewSender("http://127.0.0.1:1", PodInfo{Name: "p", Version: "v1"})
	s.bads = func() []BadInfo { return []BadInfo{{Name: "highCpu", State: StateBad}} }
	for _, typ := range []string{Hello, Heartbeat} {
		e := s.withBads(s.stamp(Event{Type: typ}))
		if e.Bads == nil || len(*e.Bads) != 1 || (*e.Bads)[0].Name != "highCpu" {
			t.Fatalf("%s: bads = %v, want the snapshot", typ, e.Bads)
		}
		if e.Pod.Version != "v1" {
			t.Fatalf("%s: pod version = %q", typ, e.Pod.Version)
		}
	}
	if e := s.withBads(s.stamp(Event{Type: BadStarted})); e.Bads != nil {
		t.Fatalf("bad.started should not carry the snapshot, got %v", *e.Bads)
	}
}

func TestHeartbeatGoesEarlyAfterChange(t *testing.T) {
	s := NewSender("http://127.0.0.1:1", PodInfo{Name: "p"})
	changed.Store(false)
	go s.heartbeat(10*time.Millisecond, time.Hour)

	time.Sleep(50 * time.Millisecond)
	if n := len(s.queue); n != 0 {
		t.Fatalf("heartbeats without a change = %d, want 0", n)
	}
	MarkChanged()
	time.Sleep(50 * time.Millisecond)
	if n := len(s.queue); n != 1 {
		t.Fatalf("heartbeats after one change = %d, want 1", n)
	}
}

func TestQueuedHeartbeatCarriesStatusAtSendTime(t *testing.T) {
	got := make(chan Event, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e Event
		json.NewDecoder(r.Body).Decode(&e)
		got <- e
	}))
	defer srv.Close()

	var state atomic.Value
	state.Store(StateIdle)
	s := NewSender(srv.URL, PodInfo{Name: "p"})
	s.bads = func() []BadInfo { return []BadInfo{{Name: "testBad", State: state.Load().(string)}} }

	s.Emit(Event{Type: Heartbeat}) // queued while the bad is idle
	state.Store(StateBad)          // the bad starts before the heartbeat is sent
	go s.run()

	select {
	case e := <-got:
		if e.Bads == nil || (*e.Bads)[0].State != StateBad {
			t.Fatalf("heartbeat carried %+v, want the status when it was sent", e.Bads)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("heartbeat never sent")
	}
}
