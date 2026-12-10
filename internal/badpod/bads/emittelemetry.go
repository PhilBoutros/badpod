package bads

import (
	"github.com/PhilBoutros/badpod/internal/badpod/bads/base"
	"github.com/PhilBoutros/badpod/internal/badpod/bads/telemetry"
)

// emitTelemetry sends a generated gauge over OTLP. Unlike the other bads it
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
