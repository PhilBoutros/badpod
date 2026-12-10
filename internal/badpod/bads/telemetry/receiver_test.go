package telemetry

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	colmetricpb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	metricpb "go.opentelemetry.io/proto/otlp/metrics/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

// export is one OTLP export as a receiver got it.
type export struct {
	at       time.Time
	resource map[string]string
	headers  http.Header // HTTP only
	// points maps gauge name to its data points: badpod.series word → value.
	points map[string]map[string]int64
}

// receiver collects the exports sent to it, over HTTP or gRPC.
type receiver struct {
	colmetricpb.UnimplementedMetricsServiceServer

	mu      sync.Mutex
	exports []export
	paths   []string
	added   chan struct{}
	url     string
}

func newReceiver() *receiver { return &receiver{added: make(chan struct{}, 1000)} }

// httpReceiver serves OTLP/HTTP; its URL is the endpoint to configure.
func httpReceiver(t *testing.T) *receiver {
	r := newReceiver()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		var msg colmetricpb.ExportMetricsServiceRequest
		if err := proto.Unmarshal(body, &msg); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		r.mu.Lock()
		r.paths = append(r.paths, req.URL.Path)
		r.mu.Unlock()
		r.add(&msg, req.Header.Clone())
		out, _ := proto.Marshal(&colmetricpb.ExportMetricsServiceResponse{})
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.Write(out)
	}))
	t.Cleanup(srv.Close)
	r.url = srv.URL
	return r
}

// grpcReceiver serves OTLP/gRPC.
func grpcReceiver(t *testing.T) *receiver {
	r := newReceiver()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	colmetricpb.RegisterMetricsServiceServer(srv, r)
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)
	r.url = "http://" + lis.Addr().String()
	return r
}

func (r *receiver) Export(_ context.Context, msg *colmetricpb.ExportMetricsServiceRequest) (*colmetricpb.ExportMetricsServiceResponse, error) {
	r.add(msg, nil)
	return &colmetricpb.ExportMetricsServiceResponse{}, nil
}

func (r *receiver) add(msg *colmetricpb.ExportMetricsServiceRequest, h http.Header) {
	e := export{at: time.Now(), resource: map[string]string{}, headers: h, points: map[string]map[string]int64{}}
	for _, rm := range msg.ResourceMetrics {
		for _, kv := range rm.GetResource().GetAttributes() {
			v := kv.GetValue()
			switch {
			case v.GetStringValue() != "":
				e.resource[kv.Key] = v.GetStringValue()
			case v.GetBoolValue():
				e.resource[kv.Key] = "true"
			}
		}
		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				pts := e.points[m.Name]
				if pts == nil {
					pts = map[string]int64{}
					e.points[m.Name] = pts
				}
				for _, dp := range gaugePoints(m) {
					word := ""
					for _, a := range dp.Attributes {
						if a.Key == "badpod.series" {
							word = a.GetValue().GetStringValue()
						}
					}
					pts[word] = dp.GetAsInt()
				}
			}
		}
	}
	r.mu.Lock()
	r.exports = append(r.exports, e)
	r.mu.Unlock()
	r.added <- struct{}{}
}

func gaugePoints(m *metricpb.Metric) []*metricpb.NumberDataPoint {
	if g := m.GetGauge(); g != nil {
		return g.DataPoints
	}
	return nil
}

// all returns a copy of the exports so far.
func (r *receiver) all() []export {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]export(nil), r.exports...)
}

func (r *receiver) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.exports)
}

// waitFor waits up to d for an export after the first `after` exports that
// ok accepts, and returns it.
func (r *receiver) waitFor(t *testing.T, after int, d time.Duration, what string, ok func(export) bool) export {
	t.Helper()
	deadline := time.After(d)
	for {
		all := r.all()
		for _, e := range all[min(after, len(all)):] {
			if ok(e) {
				return e
			}
		}
		select {
		case <-r.added:
		case <-deadline:
			t.Fatalf("no export with %s within %s; got %d exports", what, d, len(all))
		}
	}
}

func (r *receiver) endpoint(t *testing.T) *url.URL {
	u, err := url.Parse(r.url)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// logs collects bad.log events.
type logs struct {
	mu  sync.Mutex
	got []logLine
}

type logLine struct {
	level  events.Level
	msg    string
	fields map[string]any
}

func (n *logs) Log(level events.Level, msg string, fields map[string]any) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.got = append(n.got, logLine{level, msg, fields})
}

func (n *logs) find(msg string) []logLine {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []logLine
	for _, x := range n.got {
		if x.msg == msg {
			out = append(out, x)
		}
	}
	return out
}
