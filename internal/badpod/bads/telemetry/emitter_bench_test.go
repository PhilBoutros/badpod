package telemetry

import (
	"context"
	"math/rand/v2"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

// Picking a value must cost next to nothing next to the SDK's Record call.
func BenchmarkPickValue(b *testing.B) {
	rng := rand.New(rand.NewPCG(1, 2))
	var sink int64
	b.ReportAllocs()
	for b.Loop() {
		sink += pickValue(rng, -1e15, 1e15)
	}
	_ = sink
}

// One Record call as the emitter makes it, on a provider that already holds
// 5,000 series.
func BenchmarkRecord(b *testing.B) {
	s, e := sessionForBench(b, 1000, maxCardinality)
	g := s.gauge
	ctx := context.Background()
	for _, o := range g.opts { // every series present
		g.inst.Record(ctx, 1, o)
	}
	b.ReportAllocs()
	for b.Loop() {
		g.inst.Record(ctx, pickValue(e.rng, 0, 100), g.opts[e.rng.IntN(len(g.opts))])
	}
}

// One 10 ms tick at the cap, 1,000 calls a second on 5,000 series: 10 calls.
// Target: under 1 ms, a tenth of the tick.
func BenchmarkTick(b *testing.B) {
	s, e := sessionForBench(b, maxGaugeRate, maxCardinality)
	b.ReportAllocs()
	for b.Loop() {
		e.callsOwed(s, tick)
	}
}

// sessionForBench builds a session with a gauge at rate calls a second and
// cardinality words, on a provider with a manual reader that never exports.
func sessionForBench(tb testing.TB, rate float64, cardinality int) (*session, *Emitter) {
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewManualReader()),
		sdkmetric.WithCardinalityLimit(maxCardinality+1))
	tb.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	meter := provider.Meter("bench")
	inst, err := meter.Int64Gauge("g")
	if err != nil {
		tb.Fatal(err)
	}
	mode := Mode{Rate: rate, Cardinality: min(cardinality, maxCardinality), Min: 0, Max: 1e15}
	s := &session{provider: provider, gauge: &gauge{cfg: Gauge{Name: "g", Bad: mode, Baseline: mode},
		inst: inst, opts: wordOpts(mode.Cardinality), mode: mode}}
	return s, NewEmitter(&notes{})
}
