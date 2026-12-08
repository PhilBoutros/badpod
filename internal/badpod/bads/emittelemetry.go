package bads

import (
	"maps"

	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"github.com/PhilBoutros/badpod/internal/badpod/bads/telemetry"
)

// emitTelemetry sends generated gauges over OTLP. Unlike the other bads it
// works whenever it's enabled: baseline metrics while waiting, bad ones while
// bad. See the README's Emit Telemetry section.
type emitTelemetry struct {
	base.TimedBad
	emitter *telemetry.Emitter
	cfg     telemetry.Config // the latest settings Verify accepted
}

func init() {
	et := &emitTelemetry{TimedBad: base.NewTimedBad("emitTelemetry", "Emit Telemetry")}
	et.emitter = telemetry.NewEmitter(et)
	addBad(et)
}

func (et *emitTelemetry) Go() {
	telemetry.RouteSDKErrors(et)
	et.TimedBad.Go(et)
}

// Verify checks the config; the base calls it only while chance is above 0.
func (et *emitTelemetry) Verify() error {
	cfg, err := telemetry.ParseConfig(et.Config)
	if err != nil {
		return err
	}
	et.cfg = cfg
	return nil
}

// Active starts or stops sending, baseline included. See base.ActiveActor.
func (et *emitTelemetry) Active(on bool) {
	if on {
		et.emitter.Apply(et.cfg)
	} else {
		et.emitter.Stop()
	}
}

func (et *emitTelemetry) BeBad()  { et.emitter.SetBad(true) }
func (et *emitTelemetry) BeGood() { et.emitter.SetBad(false) }

// StatusConfig reports the gauges as a short summary, so a long list can't
// make the dashboard's heartbeat too large. See base.StatusConfigActor.
func (et *emitTelemetry) StatusConfig(config map[string]any) map[string]any {
	out := maps.Clone(config)
	if g, ok := out["gauges"]; ok {
		out["gauges"] = telemetry.Summary(g)
	}
	return out
}
