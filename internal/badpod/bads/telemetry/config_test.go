package telemetry

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// cfgJSON parses a config as it would appear under "config" in
// badpod-config.json, with keys lower-cased as viper delivers them.
func cfgJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("bad test JSON: %v", err)
	}
	return lower(m).(map[string]any)
}

func lower(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range v {
			out[strings.ToLower(k)] = lower(x)
		}
		return out
	case []any:
		for i := range v {
			v[i] = lower(v[i])
		}
	}
	return v
}

const specExample = `{
	"endpoint": "http://otel-collector.observability.svc:4318",
	"exportInterval": "10s",
	"gauges": [
		{ "name": "app.queue.depth", "baselineMin": 0, "baselineMax": 5, "badMin": 500, "badMax": 1000 },
		{ "name": "app.cpu.temperature", "ratePerSecond": 100, "cardinality": 2000, "baselineMin": 40, "baselineMax": 50, "badMin": 90, "badMax": 100 }
	]
}`

func TestSpecExampleAndDefaults(t *testing.T) {
	cfg, err := ParseConfig(cfgJSON(t, specExample))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Protocol != ProtocolHTTP || cfg.Temporality != TemporalityCumulative || cfg.ExportInterval != 10*time.Second {
		t.Errorf("top-level settings %+v", cfg)
	}
	if got := cfg.MetricsURL(); got != "http://otel-collector.observability.svc:4318/v1/metrics" {
		t.Errorf("metrics URL %s", got)
	}
	q := cfg.Gauges[0]
	want := Gauge{Name: "app.queue.depth",
		Bad:      Mode{Rate: 10, Cardinality: 10, Min: 500, Max: 1000},
		Baseline: Mode{Rate: 1, Cardinality: 1, Min: 0, Max: 5}}
	if q != want {
		t.Errorf("gauge 0 %+v, want %+v", q, want)
	}
	if c := cfg.Gauges[1]; c.Bad.Rate != 100 || c.Bad.Cardinality != 2000 || c.Bad.Min != 90 {
		t.Errorf("gauge 1 %+v", c)
	}

	// Only a name: every default from the Spec.
	cfg, err = ParseConfig(cfgJSON(t, `{"endpoint": "https://c:4318/base/", "gauges": [{"name": "g"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ExportInterval != 60*time.Second {
		t.Errorf("default exportInterval %s", cfg.ExportInterval)
	}
	want = Gauge{Name: "g", Bad: Mode{10, 10, 80, 100}, Baseline: Mode{1, 1, 10, 20}}
	if cfg.Gauges[0] != want {
		t.Errorf("defaults %+v, want %+v", cfg.Gauges[0], want)
	}
	if got := cfg.MetricsURL(); got != "https://c:4318/base/v1/metrics" {
		t.Errorf("metrics URL with a base path: %s", got)
	}
}

func TestAcceptedEdgeValues(t *testing.T) {
	for _, c := range []string{
		`{"protocol": "grpc", "temporality": "delta", "exportInterval": "1s", "endpoint": "http://c:4317", "gauges": [{"name": "g"}]}`,
		`{"exportInterval": "10m", "endpoint": "http://c", "gauges": [{"name": "g", "badMin": 7, "badMax": 7}]}`,
		`{"endpoint": "http://c", "gauges": [{"name": "g", "baselineRatePerSecond": 0, "ratePerSecond": 0.5}]}`,
		`{"endpoint": "http://c", "gauges": [{"name": "a/b_c-d.e", "badMin": -1000000000000000, "badMax": 1000000000000000, "cardinality": 5000}]}`,
		`{"endpoint": "http://c", "gauges": [{"name": "g", "badMin": 5e2, "badMax": 1e3}]}`,
		// Exactly at the totals: 20,000 series, and 5,000 calls a second.
		`{"endpoint": "http://c", "gauges": [{"name": "a", "cardinality": 5000}, {"name": "b", "cardinality": 5000}, {"name": "c", "cardinality": 5000}, {"name": "d", "cardinality": 5000}]}`,
		`{"endpoint": "http://c", "gauges": [{"name": "a", "ratePerSecond": 1000}, {"name": "b", "ratePerSecond": 1000}, {"name": "c", "ratePerSecond": 1000}, {"name": "d", "ratePerSecond": 1000}, {"name": "e", "ratePerSecond": 1000}]}`,
	} {
		if _, err := ParseConfig(cfgJSON(t, c)); err != nil {
			t.Errorf("%s: %v", c, err)
		}
	}
}

// Every Misconfigured case in the Spec, each with the message it gives.
func TestMisconfigured(t *testing.T) {
	g := `"gauges": [{"name": "g"}]`
	e := `"endpoint": "http://c:4318"`
	for _, c := range []struct{ config, want string }{
		{`{"protocol": "udp", ` + e + `, ` + g + `}`, `"protocol" must be "http" or "grpc", got "udp"`},

		{`{` + g + `}`, `"endpoint" is required`},
		{`{"endpoint": "c:4318", ` + g + `}`, `"endpoint" must start with http:// or https://`},
		{`{"endpoint": "ftp://c", ` + g + `}`, `"endpoint" must start with http:// or https://`},
		{`{"endpoint": "http://", ` + g + `}`, `"endpoint" has no host`},
		{`{"endpoint": "http://%zz", ` + g + `}`, `"endpoint" isn't a valid URL`},
		{`{"endpoint": "http://user:secret@c", ` + g + `}`, `"endpoint" must not contain a username or password`},

		{`{"exportInterval": "500ms", ` + e + `, ` + g + `}`, `"exportInterval" must be between 1s and 10m, got "500ms"`},
		{`{"exportInterval": "11m", ` + e + `, ` + g + `}`, `"exportInterval" must be between 1s and 10m`},
		{`{"exportInterval": "soon", ` + e + `, ` + g + `}`, `"exportInterval" must be a duration like "10s", got "soon"`},

		{`{"temporality": "sometimes", ` + e + `, ` + g + `}`, `"temporality" must be "cumulative" or "delta"`},

		{`{` + e + `}`, `"gauges" must list at least one gauge`},
		{`{` + e + `, "gauges": []}`, `"gauges" must list at least one gauge`},
		{`{` + e + `, "gauges": {"name": "g"}}`, `"gauges" must be a list`},

		{`{` + e + `, "gauges": [{"ratePerSecond": 5}]}`, `gauges[0]: "name" is required`},
		{`{` + e + `, "gauges": [{"name": "9lives"}]}`, `gauges[0] ("9lives"): "name" must start with a letter`},
		{`{` + e + `, "gauges": [{"name": "has space"}]}`, `"name" must start with a letter`},
		{`{` + e + `, "gauges": [{"name": "g"}, {"name": "g"}]}`, `gauges[1] ("g"): "name" is the same as gauges[0]`},

		{`{` + e + `, "gauges": [{"name": "g"}, {"name": "app.cpu.temperature", "badMin": 100, "badMax": 90}]}`,
			`gauges[1] ("app.cpu.temperature"): "badMin" is greater than "badMax"`},
		{`{` + e + `, "gauges": [{"name": "g", "baselineMin": 30}]}`, `"baselineMin" is greater than "baselineMax"`},

		{`{` + e + `, "gauges": [{"name": "g", "badMin": 84.5}]}`, `"badMin" must be a whole number, got 84.5`},
		{`{` + e + `, "gauges": [{"name": "g", "baselineMax": 2e15}]}`, `"baselineMax" must be between -10^15 and 10^15`},
		{`{` + e + `, "gauges": [{"name": "g", "badMin": -2e15}]}`, `"badMin" must be between -10^15 and 10^15`},

		{`{` + e + `, "gauges": [{"name": "g", "ratePerSecond": -1}]}`, `"ratePerSecond" must be between 0 and 1000, got -1`},
		{`{` + e + `, "gauges": [{"name": "g", "baselineRatePerSecond": 1001}]}`, `"baselineRatePerSecond" must be between 0 and 1000`},
		{`{` + e + `, "gauges": [{"name": "g", "cardinality": 5001}]}`, `"cardinality" must be a whole number between 1 and 5000, got 5001`},
		{`{` + e + `, "gauges": [{"name": "g", "baselineCardinality": 0}]}`, `"baselineCardinality" must be a whole number between 1 and 5000`},
		{`{` + e + `, "gauges": [{"name": "g", "cardinality": 2.5}]}`, `"cardinality" must be a whole number`},

		{`{` + e + `, "gauges": [{"name": "a", "ratePerSecond": 1000}, {"name": "b", "ratePerSecond": 1000}, {"name": "c", "ratePerSecond": 1000}, {"name": "d", "ratePerSecond": 1000}, {"name": "e", "ratePerSecond": 1000}, {"name": "f", "ratePerSecond": 1}]}`,
			`the gauges' rates add up to 5001 calls a second; the most is 5000`},
		{`{` + e + `, "gauges": [{"name": "a", "baselineCardinality": 5000}, {"name": "b", "baselineCardinality": 5000}, {"name": "c", "baselineCardinality": 5000}, {"name": "d", "baselineCardinality": 5000}, {"name": "e", "baselineCardinality": 1}]}`,
			`the gauges' cardinalities add up to 20001 series; the most is 20000`},

		{`{` + e + `, ` + g + `, "colour": "red"}`, `"colour" isn't an Emit Telemetry setting`},
		{`{` + e + `, "gauges": [{"name": "g", "rate": 5}]}`, `gauges[0] ("g"): "rate" isn't an Emit Telemetry setting`},
		{`{` + e + `, "gauges": [{"name": "g", "ratePerSecond": "fast"}]}`, `"ratePerSecond" must be a number, got "fast"`},
		{`{"protocol": ["http"], ` + e + `, ` + g + `}`, `"protocol" has the wrong type`},
	} {
		_, err := ParseConfig(cfgJSON(t, c.config))
		if err == nil {
			t.Errorf("%s: accepted, want %q", c.config, c.want)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.config, err, c.want)
		}
	}
}

func TestEveryProblemIsReported(t *testing.T) {
	_, err := ParseConfig(cfgJSON(t, `{"protocol": "x", "temporality": "y",
		"gauges": [{"name": "g", "badMin": 1.5}, {"badMax": -1}]}`))
	if err == nil {
		t.Fatal("accepted")
	}
	for _, want := range []string{`"protocol"`, `"endpoint" is required`, `"temporality"`, `gauges[0] ("g"): "badMin" must be a whole number`,
		`gauges[1]: "name" is required`, `gauges[1]: "badMin" is greater than "badMax"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %q", want, err)
		}
	}
}

func TestPasswordNeverEchoed(t *testing.T) {
	_, err := ParseConfig(cfgJSON(t, `{"endpoint": "https://me:hunter2@c", "gauges": [{"name": "g"}]}`))
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("error %v", err)
	}
}

func TestSummary(t *testing.T) {
	gauges := cfgJSON(t, specExample)["gauges"]
	if got := Summary(gauges); got != "2: app.queue.depth, app.cpu.temperature" {
		t.Errorf("summary %q", got)
	}
	if got := Summary("not a list"); got != "not a list" {
		t.Errorf("summary of a non-list %v", got)
	}

	// 10,000 gauges: cut off at about 200 characters, and the whole status
	// stays far below the dashboard's 64 KiB limit.
	var many []any
	for i := range 10_000 {
		many = append(many, map[string]any{"name": "service.metric.number" + strings.Repeat("x", i%7)})
	}
	s := Summary(many).(string)
	if !strings.HasPrefix(s, "10000: service.metric.number") || !strings.HasSuffix(s, ", …") || len(s) > 210 {
		t.Errorf("summary of 10,000 gauges (%d bytes): %q", len(s), s)
	}
}

// The example shipped in both config files must stay valid.
func TestShippedConfigsAreValid(t *testing.T) {
	for _, path := range []string{"../../../../configs/badpod-config.json", "../../../../deploy/badpod/badpod.yaml"} {
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			// The image build copies only BadPod's code; CI and local runs check it.
			t.Skipf("%s isn't here", path)
		}
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if strings.HasSuffix(path, ".yaml") {
			start := strings.Index(text, "badpod-config.json: |")
			end := strings.Index(text, "\nkind: ConfigMap")
			if start < 0 || end < start {
				t.Fatalf("%s: no badpod-config.json in the ConfigMap", path)
			}
			text = text[start+len("badpod-config.json: |") : end]
		}
		var file struct {
			Bads map[string]struct {
				Config map[string]any `json:"config"`
			} `json:"bads"`
		}
		if err := json.Unmarshal([]byte(text), &file); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		et, ok := file.Bads["emitTelemetry"]
		if !ok {
			t.Fatalf("%s: no emitTelemetry", path)
		}
		if _, err := ParseConfig(lower(et.Config).(map[string]any)); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}
