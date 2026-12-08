package telemetry

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	"google.golang.org/grpc/credentials"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
)

const (
	tick            = 10 * time.Millisecond  // how often the loop makes the calls owed
	maxCatchUp      = 100 * time.Millisecond // a longer gap drops the calls beyond it
	shutdownTimeout = 2 * time.Second        // for the final export when stopping
	maxExportWait   = 30 * time.Second       // export timeout, retries included
	noteEvery       = 10 * time.Second       // at most one "fell behind" note this often
	maxGaugesListed = 50                     // more gauges than this: the summary gives only totals
	errorNoteEvery  = time.Minute            // at most one export failure note this often
	meterName       = "github.com/PhilBoutros/badpod/emitTelemetry"
)

// Notifier reports something only this bad knows, as a bad.note.
type Notifier interface {
	Note(level events.Level, msg string, fields map[string]any)
}

// Emitter records Emit Telemetry's gauges through the OpenTelemetry SDK. Its
// own goroutine owns the SDK; Apply, SetBad and Stop never block, so the bad's
// goroutine is never held up. Only the latest request of each kind matters.
type Emitter struct {
	notes Notifier

	mu      sync.Mutex
	want    wanted
	wake    chan struct{} // capacity 1: "the wanted state changed"
	running bool          // the goroutine has started

	// For tests: the random source and a hook called with each finished
	// export. Set them before the first Apply.
	rng      *rand.Rand
	onExport func(metricdata.ResourceMetrics, error)

	calls atomic.Int64 // Record calls made, ever (for tests)
}

type wanted struct {
	active  bool
	cfg     *Config
	version int // bumped by every Apply
	bad     bool
}

// NewEmitter returns an Emitter that reports notes to notes.
func NewEmitter(notes Notifier) *Emitter {
	return &Emitter{notes: notes, wake: make(chan struct{}, 1),
		rng: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))}
}

// Apply starts sending, or carries on with new settings. A config change
// replaces the SDK's provider, so the series start afresh. During a bad spell
// the new settings wait until it ends.
func (e *Emitter) Apply(cfg Config) {
	e.update(func(w *wanted) { w.active, w.cfg = true, &cfg; w.version++ })
}

// SetBad switches every gauge to its bad settings, or back to baseline.
func (e *Emitter) SetBad(bad bool) { e.update(func(w *wanted) { w.bad = bad }) }

// Stop stops all calls and shuts down the SDK, which sends one final export.
func (e *Emitter) Stop() { e.update(func(w *wanted) { w.active, w.bad = false, false }) }

// Calls is how many Record calls have been made, for tests.
func (e *Emitter) Calls() int64 { return e.calls.Load() }

func (e *Emitter) update(change func(*wanted)) {
	e.mu.Lock()
	change(&e.want)
	if !e.running {
		e.running = true
		go e.run()
	}
	e.mu.Unlock()
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *Emitter) current() wanted {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.want
}

// session is one provider with its gauges, from one Apply.
type session struct {
	cfg      Config
	version  int
	provider *sdkmetric.MeterProvider
	exporter *countingExporter
	gauges   []*gauge
	bad      bool
	stats    stats
}

type gauge struct {
	cfg  Gauge
	inst metric.Int64Gauge
	opts []metric.RecordOption // one per word, built once
	owed float64               // calls owed, carried between ticks
	mode Mode                  // the settings in use now
	made int64                 // calls since the last summary
}

type stats struct {
	dropped    int64
	lastBehind time.Time
}

func (e *Emitter) run() {
	var s *session
	ticker := time.NewTicker(tick)
	ticker.Stop()
	last := time.Now()

	for {
		select {
		case <-e.wake:
		case now := <-ticker.C:
			if s != nil {
				e.callsOwed(s, now.Sub(last))
			}
			last = now
			continue
		}

		w := e.current()
		switch {
		case !w.active:
			if s != nil {
				ticker.Stop()
				e.finish(s, "stopped")
				s = nil
			}
		case s == nil || (w.version != s.version && !s.bad):
			// Start, or apply new settings. During a bad spell (s.bad) they
			// wait: the spell keeps the settings it started with.
			if s != nil {
				e.finish(s, "settings changed")
			}
			var err error
			s, err = e.start(*w.cfg, w.version)
			if err != nil {
				e.notes.Note(events.LevelWarn, "couldn't start sending metrics", map[string]any{"error": err.Error()})
				ticker.Stop()
				continue
			}
			e.setMode(s, w.bad)
			last = time.Now()
			ticker.Reset(tick)
		}
		if s != nil && w.bad != s.bad {
			if !w.bad {
				e.summary(s, "bad spell ended")
			}
			e.setMode(s, w.bad)
			if !w.bad && w.version != s.version {
				// Settings that arrived during the spell apply now.
				e.finish(s, "settings changed")
				var err error
				if s, err = e.start(*w.cfg, w.version); err != nil {
					e.notes.Note(events.LevelWarn, "couldn't start sending metrics", map[string]any{"error": err.Error()})
					ticker.Stop()
					continue
				}
				e.setMode(s, false)
				last = time.Now()
			}
		}
	}
}

// callsOwed makes the Record calls owed for elapsed time, carrying fractions
// to the next tick. Gaps longer than maxCatchUp are dropped and reported.
func (e *Emitter) callsOwed(s *session, elapsed time.Duration) {
	if elapsed > maxCatchUp {
		lost := (elapsed - maxCatchUp).Seconds()
		for _, g := range s.gauges {
			s.stats.dropped += int64(g.mode.Rate * lost)
		}
		if now := time.Now(); now.Sub(s.stats.lastBehind) >= noteEvery {
			s.stats.lastBehind = now
			e.notes.Note(events.LevelWarn, "fell behind; some calls dropped",
				map[string]any{"droppedCalls": s.stats.dropped})
		}
		elapsed = maxCatchUp
	}
	secs := elapsed.Seconds()
	ctx := context.Background()
	for _, g := range s.gauges {
		g.owed += g.mode.Rate * secs
		n := int(g.owed)
		g.owed -= float64(n)
		for range n {
			g.inst.Record(ctx, pickValue(e.rng, g.mode.Min, g.mode.Max), g.opts[e.rng.IntN(g.mode.Cardinality)])
		}
		g.made += int64(n)
		e.calls.Add(int64(n))
	}
}

// pickValue returns a whole number from min to max, both included, each
// equally likely. The ±10^15 limit on values keeps max-min+1 well inside
// int64.
func pickValue(rng *rand.Rand, min, max int64) int64 {
	return min + rng.Int64N(max-min+1)
}

func (e *Emitter) setMode(s *session, bad bool) {
	s.bad = bad
	for _, g := range s.gauges {
		if bad {
			g.mode = g.cfg.Bad
		} else {
			g.mode = g.cfg.Baseline
		}
		g.owed = 0
	}
}

func (e *Emitter) start(cfg Config, version int) (*session, error) {
	exp, err := newExporter(cfg)
	if err != nil {
		return nil, err
	}
	res := podResource()
	counting := &countingExporter{Exporter: exp, resource: res, onExport: e.onExport}
	reader := sdkmetric.NewPeriodicReader(counting,
		sdkmetric.WithInterval(cfg.ExportInterval),
		sdkmetric.WithTimeout(exportTimeout(cfg)),
		// A positive size overrides OTEL_METRIC_EXPORT_MAX_BATCH_SIZE; this
		// one never splits an export.
		sdkmetric.WithMaxExportBatchSize(1<<30),
	)
	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(reader),
		sdkmetric.WithResource(res),
		// One more than the most series a gauge can have, so nothing ever
		// goes into the SDK's overflow series.
		sdkmetric.WithCardinalityLimit(maxCardinality+1),
		// Set explicitly, so OTEL_METRICS_EXEMPLAR_FILTER can't add exemplars.
		sdkmetric.WithExemplarFilter(exemplar.AlwaysOffFilter),
	)
	meter := provider.Meter(meterName)

	s := &session{cfg: cfg, version: version, provider: provider, exporter: counting}
	for _, gc := range cfg.Gauges {
		inst, err := meter.Int64Gauge(gc.Name)
		if err != nil {
			_ = provider.Shutdown(context.Background())
			return nil, fmt.Errorf("gauge %q: %w", gc.Name, err)
		}
		opts := wordOpts(max(gc.Bad.Cardinality, gc.Baseline.Cardinality))
		s.gauges = append(s.gauges, &gauge{cfg: gc, inst: inst, opts: opts})
	}
	e.notes.Note(events.LevelInfo, "sending metrics", map[string]any{
		"protocol": cfg.Protocol, "endpoint": cfg.Endpoint.Redacted(), "exportInterval": cfg.ExportInterval.String(),
		"temporality": cfg.Temporality, "gauges": len(cfg.Gauges),
	})
	return s, nil
}

// wordOpts returns a Record option for each of the first n words, each
// setting badpod.series. Building them once keeps Record calls to one
// allocation (WithAttributes would add three more).
func wordOpts(n int) []metric.RecordOption {
	opts := make([]metric.RecordOption, n)
	for i, w := range seriesWords(n) {
		opts[i] = metric.WithAttributeSet(attribute.NewSet(attribute.String("badpod.series", w)))
	}
	return opts
}

// finish reports the session's summary and shuts its provider down, which
// sends one final export. Calls have already stopped.
func (e *Emitter) finish(s *session, why string) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	_ = s.provider.Shutdown(ctx)
	e.summary(s, why)
}

// summary reports calls made since the last summary, per gauge and in total,
// with the exports sent and failed and the points they carried.
func (e *Emitter) summary(s *session, why string) {
	perGauge := map[string]int64{}
	var total int64
	for _, g := range s.gauges {
		perGauge[g.cfg.Name] = g.made
		total += g.made
		g.made = 0
	}
	sent, failed, points := s.exporter.take()
	fields := map[string]any{
		"reason": why, "calls": total, "droppedCalls": s.stats.dropped,
		"exportsSent": sent, "exportsFailed": failed, "pointsSent": points,
	}
	// Keep the log line a sensible size: there's no limit on gauges.
	if len(perGauge) <= maxGaugesListed {
		fields["callsPerGauge"] = perGauge
	}
	e.notes.Note(events.LevelInfo, "metrics summary", fields)
	s.stats.dropped = 0
}

func exportTimeout(cfg Config) time.Duration { return min(cfg.ExportInterval, maxExportWait) }

// newExporter builds the OTLP exporter with every setting given explicitly,
// so no OTEL_EXPORTER_OTLP_* variable can change where it sends, what it
// sends with, or how.
func newExporter(cfg Config) (sdkmetric.Exporter, error) {
	ctx := context.Background()
	timeout := exportTimeout(cfg)
	temporality := func(sdkmetric.InstrumentKind) metricdata.Temporality {
		if cfg.Temporality == TemporalityDelta {
			return metricdata.DeltaTemporality
		}
		return metricdata.CumulativeTemporality
	}
	secure := cfg.Endpoint.Scheme == "https"
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}

	switch cfg.Protocol {
	case ProtocolGRPC:
		opts := []otlpmetricgrpc.Option{
			otlpmetricgrpc.WithEndpoint(cfg.Endpoint.Host),
			otlpmetricgrpc.WithHeaders(map[string]string{}),
			otlpmetricgrpc.WithCompressor("none"),
			otlpmetricgrpc.WithTimeout(timeout),
			otlpmetricgrpc.WithRetry(otlpmetricgrpc.RetryConfig{Enabled: true,
				InitialInterval: time.Second, MaxInterval: 5 * time.Second, MaxElapsedTime: timeout}),
			otlpmetricgrpc.WithTemporalitySelector(temporality),
			otlpmetricgrpc.WithAggregationSelector(sdkmetric.DefaultAggregationSelector),
		}
		if secure {
			opts = append(opts, otlpmetricgrpc.WithTLSCredentials(credentials.NewTLS(tlsCfg)))
		} else {
			opts = append(opts, otlpmetricgrpc.WithInsecure())
		}
		return otlpmetricgrpc.New(ctx, opts...)
	default:
		path := strings.TrimRight(cfg.Endpoint.Path, "/") + "/v1/metrics"
		opts := []otlpmetrichttp.Option{
			otlpmetrichttp.WithEndpoint(cfg.Endpoint.Host),
			otlpmetrichttp.WithURLPath(path),
			otlpmetrichttp.WithHeaders(map[string]string{}),
			otlpmetrichttp.WithCompression(otlpmetrichttp.NoCompression),
			otlpmetrichttp.WithTimeout(timeout),
			otlpmetrichttp.WithRetry(otlpmetrichttp.RetryConfig{Enabled: true,
				InitialInterval: time.Second, MaxInterval: 5 * time.Second, MaxElapsedTime: timeout}),
			otlpmetrichttp.WithTemporalitySelector(temporality),
			otlpmetrichttp.WithAggregationSelector(sdkmetric.DefaultAggregationSelector),
		}
		if secure {
			opts = append(opts, otlpmetrichttp.WithTLSClientConfig(tlsCfg))
		} else {
			opts = append(opts, otlpmetrichttp.WithInsecure())
		}
		return otlpmetrichttp.New(ctx, opts...)
	}
}

// podResource is the resource every export carries. It is built from the
// pod's details only, never from OTEL_RESOURCE_ATTRIBUTES or OTEL_SERVICE_NAME
// (see countingExporter).
func podResource() *resource.Resource {
	pod := events.Pod()
	attrs := []attribute.KeyValue{
		attribute.String("service.name", "badpod"),
		attribute.Bool("badpod.synthetic", true),
	}
	for k, v := range map[string]string{"k8s.pod.name": pod.Name, "k8s.namespace.name": pod.Namespace, "k8s.node.name": pod.Node} {
		if v != "" {
			attrs = append(attrs, attribute.String(k, v))
		}
	}
	return resource.NewSchemaless(attrs...)
}

// countingExporter counts exports and the points they carry, for the summary.
// It also sets each export's resource: the SDK's WithResource always merges
// in OTEL_RESOURCE_ATTRIBUTES and OTEL_SERVICE_NAME, which the bad ignores.
type countingExporter struct {
	sdkmetric.Exporter
	resource *resource.Resource
	onExport func(metricdata.ResourceMetrics, error)

	sent, failed, points atomic.Int64
}

func (c *countingExporter) Export(ctx context.Context, rm *metricdata.ResourceMetrics) error {
	rm.Resource = c.resource
	err := c.Exporter.Export(ctx, rm)
	switch {
	case canceled(err):
		// Cut off by shutdown; the final export sends the same data.
	case err != nil:
		c.failed.Add(1)
	default:
		c.sent.Add(1)
		c.points.Add(int64(countPoints(rm)))
	}
	if c.onExport != nil {
		c.onExport(*rm, err)
	}
	return err
}

func (c *countingExporter) take() (sent, failed, points int64) {
	return c.sent.Swap(0), c.failed.Swap(0), c.points.Swap(0)
}

func countPoints(rm *metricdata.ResourceMetrics) int {
	n := 0
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if g, ok := m.Data.(metricdata.Gauge[int64]); ok {
				n += len(g.DataPoints)
			}
		}
	}
	return n
}

// errorNotes sends the SDK's own errors (failed exports among them) to the
// log as one WARN note a minute at most, instead of the SDK's default of
// printing each one. A failing collector never makes the bad misconfigured.
type errorNotes struct {
	notes Notifier
	last  atomic.Int64
	count atomic.Int64
}

func (h *errorNotes) Handle(err error) {
	if canceled(err) {
		return
	}
	n := h.count.Add(1)
	now := time.Now().UnixNano()
	last := h.last.Load()
	if now-last < int64(errorNoteEvery) || !h.last.CompareAndSwap(last, now) {
		return
	}
	h.count.Store(0)
	h.notes.Note(events.LevelWarn, "couldn't send metrics", map[string]any{"error": firstLine(err), "errors": n})
}

// canceled reports whether err comes from an export cut off by the
// provider's shutdown. Its own timeouts give context.DeadlineExceeded
// instead, so those are still reported.
func canceled(err error) bool {
	return errors.Is(err, context.Canceled) || (err != nil && strings.HasSuffix(err.Error(), "context canceled"))
}

func firstLine(err error) string {
	if err == nil {
		return ""
	}
	s, _, _ := strings.Cut(err.Error(), "\n")
	return s
}

var setErrorHandler sync.Once

// RouteSDKErrors sends the OpenTelemetry SDK's errors to notes. The SDK has
// one global error handler, so only the first call has an effect.
func RouteSDKErrors(notes Notifier) {
	setErrorHandler.Do(func() { otel.SetErrorHandler(&errorNotes{notes: notes}) })
}
