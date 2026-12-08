package telemetry

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

// testConfig is one gauge sent to r every 100 ms (shorter than ParseConfig
// allows, to keep tests quick).
func testConfig(t *testing.T, r *receiver, protocol, temporality string, g Gauge) Config {
	return Config{Protocol: protocol, Endpoint: r.endpoint(t), ExportInterval: 100 * time.Millisecond,
		Temporality: temporality, Gauges: []Gauge{g}}
}

var queue = Gauge{Name: "app.queue.depth",
	Bad:      Mode{Rate: 200, Cardinality: 4, Min: 500, Max: 1000},
	Baseline: Mode{Rate: 50, Cardinality: 1, Min: 0, Max: 5}}

// inRange reports whether every point of gauge name is from words[:n] and
// between lo and hi.
func inRange(e export, name string, n int, lo, hi int64) bool {
	pts := e.points[name]
	if len(pts) == 0 {
		return false
	}
	allowed := map[string]bool{}
	for _, w := range seriesWords(n) {
		allowed[w] = true
	}
	for w, v := range pts {
		if !allowed[w] || v < lo || v > hi {
			return false
		}
	}
	return true
}

func TestBaselineBadAndBackOverBothProtocols(t *testing.T) {
	for _, protocol := range []string{ProtocolHTTP, ProtocolGRPC} {
		t.Run(protocol, func(t *testing.T) {
			r := httpReceiver(t)
			if protocol == ProtocolGRPC {
				r = grpcReceiver(t)
			}
			n := &notes{}
			e := NewEmitter(n)
			e.Apply(testConfig(t, r, protocol, TemporalityDelta, queue))
			defer e.Stop()

			base := r.waitFor(t, 0, 3*time.Second, "baseline points", func(x export) bool {
				return inRange(x, "app.queue.depth", 1, 0, 5)
			})
			if base.resource["service.name"] != "badpod" || base.resource["badpod.synthetic"] != "true" {
				t.Errorf("resource %v", base.resource)
			}

			e.SetBad(true)
			after := r.count()
			r.waitFor(t, after, 3*time.Second, "all four bad words, bad values", func(x export) bool {
				return len(x.points["app.queue.depth"]) == 4 && inRange(x, "app.queue.depth", 4, 500, 1000)
			})

			e.SetBad(false)
			after = r.count()
			r.waitFor(t, after+1, 3*time.Second, "baseline again", func(x export) bool {
				return len(x.points["app.queue.depth"]) == 1 && inRange(x, "app.queue.depth", 1, 0, 5)
			})
			if s := n.find("metrics summary"); len(s) == 0 || s[0].fields["reason"] != "bad spell ended" {
				t.Errorf("no summary at the end of the spell: %+v", s)
			}
			if protocol == ProtocolHTTP {
				r.mu.Lock()
				path := r.paths[0]
				r.mu.Unlock()
				if path != "/v1/metrics" {
					t.Errorf("path %s", path)
				}
			}
		})
	}
}

// With cumulative temporality the SDK keeps every series it has seen, so the
// four bad words keep being exported after the spell; with delta only the
// words recorded since the last export are.
func TestTemporality(t *testing.T) {
	for _, c := range []struct {
		temporality string
		want        int
	}{{TemporalityCumulative, 4}, {TemporalityDelta, 1}} {
		t.Run(c.temporality, func(t *testing.T) {
			r := httpReceiver(t)
			e := NewEmitter(&notes{})
			e.Apply(testConfig(t, r, ProtocolHTTP, c.temporality, queue))
			defer e.Stop()
			e.SetBad(true)
			r.waitFor(t, 0, 3*time.Second, "four series", func(x export) bool { return len(x.points["app.queue.depth"]) == 4 })
			e.SetBad(false)
			after := r.count()
			// Skip the export that may hold the end of the spell.
			r.waitFor(t, after+2, 3*time.Second, "baseline", func(x export) bool {
				return len(x.points["app.queue.depth"]) == c.want
			})
		})
	}
}

func TestRateIsTheRecordCallRate(t *testing.T) {
	r := httpReceiver(t)
	e := NewEmitter(&notes{})
	g := queue
	g.Baseline.Rate = 300
	e.Apply(testConfig(t, r, ProtocolHTTP, TemporalityDelta, g))
	defer e.Stop()
	time.Sleep(200 * time.Millisecond) // let it start
	start := e.Calls()
	time.Sleep(time.Second)
	got := e.Calls() - start
	if got < 250 || got > 350 {
		t.Errorf("%d Record calls in 1s, want about 300", got)
	}
}

func TestFractionalRatesCarryOver(t *testing.T) {
	r := httpReceiver(t)
	e := NewEmitter(&notes{})
	g := queue
	g.Baseline.Rate = 5 // half a call a tick at most: needs the carry
	e.Apply(testConfig(t, r, ProtocolHTTP, TemporalityDelta, g))
	defer e.Stop()
	time.Sleep(1100 * time.Millisecond)
	if got := e.Calls(); got < 3 || got > 7 {
		t.Errorf("%d calls in about 1s at 5 a second", got)
	}
}

func TestZeroBaselineRateSendsNoPoints(t *testing.T) {
	r := httpReceiver(t)
	e := NewEmitter(&notes{})
	g := queue
	g.Baseline.Rate = 0
	e.Apply(testConfig(t, r, ProtocolHTTP, TemporalityDelta, g))
	time.Sleep(400 * time.Millisecond)
	if e.Calls() != 0 {
		t.Errorf("%d calls at rate 0", e.Calls())
	}
	e.SetBad(true)
	r.waitFor(t, 0, 3*time.Second, "bad points", func(x export) bool { return len(x.points["app.queue.depth"]) > 0 })
	e.Stop()
}

func TestStopSendsAFinalExportThenNothing(t *testing.T) {
	r := httpReceiver(t)
	n := &notes{}
	e := NewEmitter(n)
	cfg := testConfig(t, r, ProtocolHTTP, TemporalityDelta, queue)
	cfg.ExportInterval = time.Hour // only the final export can arrive
	e.Apply(cfg)
	time.Sleep(300 * time.Millisecond)
	stopped := time.Now()
	e.Stop()
	r.waitFor(t, 0, 3*time.Second, "the final export", func(x export) bool { return len(x.points["app.queue.depth"]) == 1 })
	waitNote(t, n, "metrics summary", "stopped")
	if d := time.Since(stopped); d > 2*time.Second {
		t.Errorf("stopping took %s, want under 2s", d)
	}

	calls, exports := e.Calls(), r.count()
	time.Sleep(300 * time.Millisecond)
	if e.Calls() != calls || r.count() != exports {
		t.Errorf("still sending after Stop: calls %d→%d, exports %d→%d", calls, e.Calls(), exports, r.count())
	}
}

func TestNewSettingsWaitForTheSpellToEnd(t *testing.T) {
	r := httpReceiver(t)
	e := NewEmitter(&notes{})
	e.Apply(testConfig(t, r, ProtocolHTTP, TemporalityDelta, queue))
	defer e.Stop()
	e.SetBad(true)
	r.waitFor(t, 0, 3*time.Second, "bad points", func(x export) bool { return len(x.points["app.queue.depth"]) > 0 })

	renamed := queue
	renamed.Name = "app.queue.renamed"
	e.Apply(testConfig(t, r, ProtocolHTTP, TemporalityDelta, renamed))
	time.Sleep(300 * time.Millisecond)
	for _, x := range r.all() {
		if len(x.points["app.queue.renamed"]) > 0 {
			t.Fatal("new settings applied during the spell")
		}
	}
	e.SetBad(false)
	r.waitFor(t, 0, 3*time.Second, "the new gauge at baseline", func(x export) bool {
		return inRange(x, "app.queue.renamed", 1, 0, 5)
	})
}

func TestNewSettingsApplyAtOnceOutsideASpell(t *testing.T) {
	r := httpReceiver(t)
	n := &notes{}
	e := NewEmitter(n)
	e.Apply(testConfig(t, r, ProtocolHTTP, TemporalityDelta, queue))
	defer e.Stop()
	r.waitFor(t, 0, 3*time.Second, "baseline", func(x export) bool { return len(x.points["app.queue.depth"]) > 0 })
	g := queue
	g.Baseline.Min, g.Baseline.Max = 42, 42
	e.Apply(testConfig(t, r, ProtocolHTTP, TemporalityDelta, g))
	r.waitFor(t, 0, 3*time.Second, "the new range", func(x export) bool { return inRange(x, "app.queue.depth", 1, 42, 42) })
	waitNote(t, n, "metrics summary", "settings changed")
}

// No OTEL_* variable changes where it sends, how, or the resource.
func TestOTELVariablesAreIgnored(t *testing.T) {
	r := httpReceiver(t)
	for k, v := range map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT":         "http://127.0.0.1:1",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "http://127.0.0.1:1/x",
		"OTEL_EXPORTER_OTLP_HEADERS":          "x-sneaky=1",
		"OTEL_EXPORTER_OTLP_COMPRESSION":      "gzip",
		"OTEL_EXPORTER_OTLP_INSECURE":         "false",
		"OTEL_SERVICE_NAME":                   "not-badpod",
		"OTEL_RESOURCE_ATTRIBUTES":            "extra=1",
		"OTEL_METRICS_EXEMPLAR_FILTER":        "always_on",
		"OTEL_METRIC_EXPORT_INTERVAL":         "3600000",
	} {
		t.Setenv(k, v)
	}
	e := NewEmitter(&notes{})
	e.Apply(testConfig(t, r, ProtocolHTTP, TemporalityDelta, queue))
	defer e.Stop()
	x := r.waitFor(t, 0, 3*time.Second, "an export", func(x export) bool { return len(x.points) > 0 })
	if x.resource["service.name"] != "badpod" || x.resource["extra"] != "" {
		t.Errorf("resource %v", x.resource)
	}
	if x.headers.Get("x-sneaky") != "" || x.headers.Get("Content-Encoding") == "gzip" {
		t.Errorf("headers %v", x.headers)
	}
}

func TestUnreachableCollectorKeepsGoing(t *testing.T) {
	var failed atomic.Int64
	e := NewEmitter(&notes{})
	e.onExport = func(_ metricdata.ResourceMetrics, err error) {
		if err != nil {
			failed.Add(1)
		}
	}
	u, _ := url.Parse("http://127.0.0.1:1")
	e.Apply(Config{Protocol: ProtocolHTTP, Endpoint: u, ExportInterval: 100 * time.Millisecond,
		Temporality: TemporalityDelta, Gauges: []Gauge{queue}})
	defer e.Stop()
	deadline := time.Now().Add(3 * time.Second)
	for failed.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if failed.Load() == 0 {
		t.Fatal("no failed export")
	}
	calls := e.Calls()
	time.Sleep(200 * time.Millisecond)
	if e.Calls() <= calls {
		t.Error("calls stopped after a failed export")
	}
}

func TestSDKErrorsAreRateLimitedNotes(t *testing.T) {
	n := &notes{}
	h := &errorNotes{notes: n}
	for range 100 {
		h.Handle(errors.New("connection refused\nmore detail"))
	}
	h.Handle(fmt.Errorf("failed to upload metrics: %w", context.Canceled))
	got := n.find("couldn't send metrics")
	if len(got) != 1 || got[0].level != events.LevelWarn || got[0].fields["error"] != "connection refused" {
		t.Errorf("notes %+v", got)
	}
}

func TestPickValueIsInclusive(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 100 {
		if v := pickValue(rng, 7, 7); v != 7 {
			t.Fatalf("pickValue(7, 7) = %d", v)
		}
	}
	five, six := false, false
	for range 1000 {
		switch pickValue(rng, 5, 6) {
		case 5:
			five = true
		case 6:
			six = true
		default:
			t.Fatal("outside 5..6")
		}
	}
	if !five || !six {
		t.Errorf("5..6 gave 5: %v, 6: %v", five, six)
	}
	// 0..10: every value about 10,000 times in 110,000, within 5%.
	seen := map[int64]int{}
	for range 110_000 {
		seen[pickValue(rng, 0, 10)]++
	}
	if len(seen) != 11 {
		t.Errorf("values outside 0..10, or some missing: %v", seen)
	}
	for v := int64(0); v <= 10; v++ {
		if seen[v] < 9500 || seen[v] > 10500 {
			t.Errorf("%d picked %d times of 110,000, want 10,000 ± 5%%", v, seen[v])
		}
	}
	for range 1000 {
		if v := pickValue(rng, -1e15, 1e15); v < -1e15 || v > 1e15 {
			t.Fatalf("%d outside ±10^15", v)
		}
	}
}

func TestExportsEveryInterval(t *testing.T) {
	r := httpReceiver(t)
	e := NewEmitter(&notes{})
	cfg := testConfig(t, r, ProtocolHTTP, TemporalityDelta, queue)
	cfg.ExportInterval = time.Second
	e.Apply(cfg)
	defer e.Stop()
	r.waitFor(t, 3, 6*time.Second, "four exports", func(export) bool { return true })
	all := r.all()
	for i := 1; i < 4; i++ {
		if gap := all[i].at.Sub(all[i-1].at); gap < 800*time.Millisecond || gap > 1200*time.Millisecond {
			t.Errorf("export %d came %s after the one before, want about 1s", i, gap)
		}
	}
}

// Our code adds no allocations to a call: the one there is is the SDK's.
func TestOneCallAllocatesOnlyInTheSDK(t *testing.T) {
	s, e := sessionForBench(t, 1, 1000, maxCardinality)
	g := s.gauges[0]
	for _, o := range g.opts { // every series present, as in a running bad
		g.inst.Record(context.Background(), 1, o)
	}
	allocs := testing.AllocsPerRun(1000, func() {
		g.owed = 0.999 // plus 1µs at 1,000 a second: exactly one call owed
		e.callsOwed(s, time.Microsecond)
	})
	if allocs > 1 {
		t.Errorf("%v allocations a call, want at most 1", allocs)
	}
}

// At the 5,000 calls a second cap the loop keeps up: within 2% and nothing
// dropped. The race detector slows everything about ten times, so it's skipped
// there.
func TestKeepsUpAtTheCap(t *testing.T) {
	if raceEnabled || testing.Short() {
		t.Skip("timing test: not under -race or -short")
	}
	r := httpReceiver(t)
	n := &notes{}
	e := NewEmitter(n)
	cfg := testConfig(t, r, ProtocolHTTP, TemporalityDelta, queue)
	cfg.ExportInterval = time.Second
	cfg.Gauges = nil
	for i := range 5 {
		cfg.Gauges = append(cfg.Gauges, Gauge{Name: fmt.Sprintf("g%d", i),
			Baseline: Mode{Rate: 1000, Cardinality: 4000, Min: 0, Max: 1e15}, Bad: Mode{Rate: 1, Cardinality: 1}})
	}
	e.Apply(cfg)
	time.Sleep(300 * time.Millisecond)
	start := e.Calls()
	time.Sleep(3 * time.Second)
	got := e.Calls() - start
	e.Stop()
	if got < 14_700 || got > 15_300 {
		t.Errorf("%d calls in 3s, want 15,000 ± 2%%", got)
	}
	if behind := n.find("fell behind; some calls dropped"); len(behind) > 0 {
		t.Errorf("dropped calls: %v", behind[0].fields)
	}
}

func waitNote(t *testing.T, n *notes, msg, reason string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, x := range n.find(msg) {
			if x.fields["reason"] == reason {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	var got []string
	for _, x := range n.find(msg) {
		got = append(got, x.fields["reason"].(string))
	}
	t.Fatalf("no %q note with reason %q; got %s", msg, reason, strings.Join(got, ", "))
}
