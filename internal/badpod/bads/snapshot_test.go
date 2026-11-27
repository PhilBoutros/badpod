package bads

import (
	"testing"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"

	"github.com/spf13/viper"
)

func TestSnapshotListsEnabledAndMisconfiguredBads(t *testing.T) {
	viper.Set("bads.testBad", map[string]interface{}{"chance": 50, "interval": "1h", "duration": "1s"})
	viper.Set("bads.delayReady", map[string]interface{}{"chance": 0, "duration": "1s"})
	// logError is one-shot: duration isn't allowed.
	viper.Set("bads.logError", map[string]interface{}{"chance": 10, "interval": "3s", "duration": "5s"})

	for _, name := range []string{"testBad", "delayReady", "logError"} {
		go Bads[name].Go()
		Bads[name].Configure("bads." + name)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		snap := Snapshot()
		if len(snap) == 2 && snap[0].Name == "logError" && snap[1].Name == "testBad" &&
			snap[0].State == events.StateMisconfigured && snap[1].State == events.StateIdle {
			if snap[0].ConfigError != `"duration" isn't used by One-Shot bads` {
				t.Fatalf("logError config error = %q", snap[0].ConfigError)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("snapshot = %+v, want misconfigured logError and idle testBad", Snapshot())
}
