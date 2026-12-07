package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
	"github.com/PhilBoutros/badpod/internal/dashboard/hub"
	"github.com/PhilBoutros/badpod/internal/dashboard/pods"
)

func newServer(web fstest.MapFS) *Server {
	s := &Server{
		Hub:         hub.New(16),
		Pods:        pods.New(nil),
		Version:     func(context.Context) (string, error) { return "v1.37.0", nil },
		ClusterName: "minikube",
		Namespace:   "badpod-ns",
	}
	if web != nil {
		s.Web = fstest.MapFS(web)
	}
	return s
}

type sseMsg struct{ event, data string }

// readSSE returns a channel of parsed SSE messages from body.
func readSSE(body io.Reader) <-chan sseMsg {
	out := make(chan sseMsg, 16)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(body)
		var m sseMsg
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "event: "):
				m.event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				m.data = strings.TrimPrefix(line, "data: ")
			case line == "" && m.event != "":
				out <- m
				m = sseMsg{}
			}
		}
	}()
	return out
}

func next(t *testing.T, ch <-chan sseMsg, want string) sseMsg {
	t.Helper()
	for {
		select {
		case m, ok := <-ch:
			if !ok {
				t.Fatalf("stream closed while waiting for %q", want)
			}
			if m.event == want {
				return m
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %q", want)
		}
	}
}

func TestEventFlowsToStream(t *testing.T) {
	s := newServer(nil)
	ts := httptest.NewServer(s.Router())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	msgs := readSSE(resp.Body)

	var snap Snapshot
	if err := json.Unmarshal([]byte(next(t, msgs, SSESnapshot).data), &snap); err != nil {
		t.Fatal(err)
	}
	c := snap.Cluster
	if c.KubernetesVersion != "v1.37.0" || c.ClusterName != "minikube" || c.Namespace != "badpod-ns" ||
		c.Nodes != 0 || c.DashboardVersion == "" || len(snap.Pods) != 0 {
		t.Fatalf("unexpected snapshot %+v", snap)
	}

	body := `{"type":"heartbeat","pod":{"name":"badpod-1","node":"minikube","version":"v9"},` +
		`"bads":[{"name":"highCpu","displayName":"High CPU","kind":"timed","state":"bad","config":{"cpu":500}}]}`
	post, err := http.Post(ts.URL+"/api/events", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	post.Body.Close()
	if post.StatusCode != http.StatusAccepted {
		t.Fatalf("POST status %d", post.StatusCode)
	}

	var list []pods.Pod
	if err := json.Unmarshal([]byte(next(t, msgs, SSEPods).data), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Version != "v9" || len(list[0].Bads) != 1 ||
		list[0].Bads[0].State != "bad" || list[0].Bads[0].Config["cpu"] != float64(500) {
		t.Fatalf("unexpected pod list %+v", list)
	}

	// The node count follows the pods.
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/cluster", nil))
	var info ClusterInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.Nodes != 1 {
		t.Fatalf("nodes = %d, want 1", info.Nodes)
	}
}

func TestStreamEndsWhenHubCloses(t *testing.T) {
	s := newServer(nil)
	ts := httptest.NewServer(s.Router())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	msgs := readSSE(resp.Body)
	next(t, msgs, SSESnapshot)

	s.Hub.Close()
	select {
	case _, ok := <-msgs:
		if ok {
			t.Fatal("expected stream to end")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stream did not end after hub closed")
	}
}

func TestRejectsBadEvents(t *testing.T) {
	ts := httptest.NewServer(newServer(nil).Router())
	defer ts.Close()

	for name, body := range map[string]string{
		"not json":  `{`,
		"no type":   `{"pod":{"name":"p"}}`,
		"no pod":    `{"type":"hello"}`,
		"too large": `{"type":"hello","pod":{"name":"` + strings.Repeat("x", maxEventBytes) + `"}}`,
	} {
		resp, err := http.Post(ts.URL+"/api/events", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, resp.StatusCode)
		}
	}
}

func TestClusterReportsError(t *testing.T) {
	s := newServer(nil)
	s.Version = func(context.Context) (string, error) { return "", errors.New("not running in a Kubernetes cluster") }
	rec := httptest.NewRecorder()
	s.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/cluster", nil))

	var c ClusterInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	// The rest of the cluster info is still there.
	if c.KubernetesVersion != "" || c.Error == "" || c.ClusterName != "minikube" || c.DashboardVersion == "" {
		t.Fatalf("unexpected cluster info %+v", c)
	}
}

func TestFrontend(t *testing.T) {
	get := func(s *Server, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	if rec := get(newServer(nil), "/"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unbuilt frontend: status %d, want 503", rec.Code)
	}

	s := newServer(fstest.MapFS{
		"index.html":    {Data: []byte("<h1>dash</h1>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	})
	for path, want := range map[string]string{
		"/":              "<h1>dash</h1>",
		"/assets/app.js": "console.log(1)",
		"/some/route":    "<h1>dash</h1>", // falls back to index.html
	} {
		rec := get(s, path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: status %d body %q", path, rec.Code, rec.Body.String())
		}
	}
	if rec := get(s, "/api/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("/api/nope: status %d, want 404", rec.Code)
	}
	if rec := get(s, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("/healthz: status %d", rec.Code)
	}
}

// Pods are only added here, so every list a browser gets must have at least
// as many pods as the one before. Without publishMu an older list could be
// published after a newer one.
func TestPublishedPodListsNeverGoBackwards(t *testing.T) {
	s := newServer(nil)
	s.Hub = hub.New(4096)
	sub := s.Hub.Subscribe()

	const n = 200
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Pods.Record(events.Event{Type: events.Hello, Pod: events.PodInfo{Name: fmt.Sprintf("badpod-%d", i)}})
			s.PublishPods()
		}()
	}
	wg.Wait()

	last := 0
	for range n {
		m := <-sub.C
		var list []pods.Pod
		if err := json.Unmarshal(m.Data, &list); err != nil {
			t.Fatal(err)
		}
		if len(list) < last {
			t.Fatalf("got a list of %d pods after one of %d", len(list), last)
		}
		last = len(list)
	}
}
