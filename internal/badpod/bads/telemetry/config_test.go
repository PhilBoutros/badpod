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
	"name": "app.queue.depth",
	"ratePerSecond": 100,
	"cardinality": 2000,
	"value": 1000,
	"baselineValue": 5
}`

func TestSpecExampleAndDefaults(t *testing.T) {
	cfg, err := ParseConfig(cfgJSON(t, specExample))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Protocol != ProtocolHTTP || cfg.Temporality != TemporalityCumulative || cfg.ExportInterval != 10*time.Second {
		t.Errorf("connection settings %+v", cfg)
	}
	if got := cfg.MetricsURL(); got != "http://otel-collector.observability.svc:4318/v1/metrics" {
		t.Errorf("metrics URL %s", got)
	}
	// One value each: the range is that value at both ends.
	want := Gauge{Name: "app.queue.depth",
		Bad:      Mode{Rate: 100, Cardinality: 2000, Min: 1000, Max: 1000},
		Baseline: Mode{Rate: 1, Cardinality: 4, Min: 5, Max: 5}}
	if cfg.Gauge != want {
		t.Errorf("gauge %+v, want %+v", cfg.Gauge, want)
	}

	// Only a name: every default from the Spec.
	cfg, err = ParseConfig(cfgJSON(t, `{"endpoint": "https://c:4318/base/", "name": "g"}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ExportInterval != 60*time.Second {
		t.Errorf("default exportInterval %s", cfg.ExportInterval)
	}
	want = Gauge{Name: "g", Bad: Mode{10, 4, 100, 100}, Baseline: Mode{1, 4, 10, 10}}
	if cfg.Gauge != want {
		t.Errorf("defaults %+v, want %+v", cfg.Gauge, want)
	}
	if got := cfg.MetricsURL(); got != "https://c:4318/base/v1/metrics" {
		t.Errorf("metrics URL with a base path: %s", got)
	}
}

func TestAcceptedEdgeValues(t *testing.T) {
	for _, c := range []string{
		`{"protocol": "grpc", "temporality": "delta", "exportInterval": "1s", "endpoint": "http://c:4317", "name": "g"}`,
		`{"exportInterval": "10m", "endpoint": "http://c", "name": "g", "value": 7, "baselineValue": 7}`,
		`{"endpoint": "http://c", "name": "g", "baselineRatePerSecond": 0, "ratePerSecond": 0.5}`,
		`{"endpoint": "http://c", "name": "a/b_c-d.e", "value": 1000000000000000, "baselineValue": 0, "cardinality": 5000}`,
		`{"endpoint": "http://c", "name": "g", "value": "500-1000", "baselineValue": "0 - 5"}`,
		`{"endpoint": "http://c", "name": "g", "value": "1000", "baselineValue": "0-1000000000000000"}`,
		`{"endpoint": "http://c", "name": "g", "value": 1e3, "baselineValue": 0}`,
		`{"endpoint": "http://c", "name": "g", "ratePerSecond": 1000, "baselineRatePerSecond": 1000, "baselineCardinality": 5000}`,
	} {
		if _, err := ParseConfig(cfgJSON(t, c)); err != nil {
			t.Errorf("%s: %v", c, err)
		}
	}
}

// Every Misconfigured case in the Spec, each with the message it gives.
func TestMisconfigured(t *testing.T) {
	g := `"name": "g"`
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

		{`{` + e + `}`, `"name" is required`},
		{`{` + e + `, "name": "9lives"}`, `"name" must start with a letter`},
		{`{` + e + `, "name": "has space"}`, `"name" must start with a letter`},

		{`{` + e + `, ` + g + `, "value": 84.5}`, `"value" must be a whole number from 0 to 10^15, or a range like "500-1000", got 84.5`},
		{`{` + e + `, ` + g + `, "baselineValue": 2e15}`, `"baselineValue" must be a whole number from 0 to 10^15, or a range like "500-1000", got 2000000000000000`},
		{`{` + e + `, ` + g + `, "value": -5}`, `"value" must be a whole number from 0 to 10^15`},
		{`{` + e + `, ` + g + `, "value": "-5"}`, `"value" must be a whole number from 0 to 10^15`},
		{`{` + e + `, ` + g + `, "value": "-10-5"}`, `"value" must be a whole number from 0 to 10^15`},
		{`{` + e + `, ` + g + `, "value": "500-"}`, `"value" must be a whole number from 0 to 10^15, or a range like "500-1000", got "500-"`},
		{`{` + e + `, ` + g + `, "value": "5-2000000000000000"}`, `"value" must be a whole number from 0 to 10^15`},
		{`{` + e + `, ` + g + `, "value": "1000-500"}`, `"value" starts above where it ends, got "1000-500"`},

		{`{` + e + `, ` + g + `, "ratePerSecond": -1}`, `"ratePerSecond" must be between 0 and 1000, got -1`},
		{`{` + e + `, ` + g + `, "baselineRatePerSecond": 1001}`, `"baselineRatePerSecond" must be between 0 and 1000`},
		{`{` + e + `, ` + g + `, "cardinality": 5001}`, `"cardinality" must be a whole number between 1 and 5000, got 5001`},
		{`{` + e + `, ` + g + `, "baselineCardinality": 0}`, `"baselineCardinality" must be a whole number between 1 and 5000`},
		{`{` + e + `, ` + g + `, "cardinality": 2.5}`, `"cardinality" must be a whole number`},

		{`{` + e + `, ` + g + `, "colour": "red"}`, `"colour" isn't an Emit Telemetry setting`},
		// The old shape, a list of gauges, is just an unknown setting.
		{`{` + e + `, "gauges": [{"name": "g"}]}`, `"gauges" isn't an Emit Telemetry setting`},
		{`{` + e + `, ` + g + `, "min": 1, "max": 2}`, `"max" isn't an Emit Telemetry setting; "min" isn't an Emit Telemetry setting`},
		{`{` + e + `, ` + g + `, "ratePerSecond": "fast"}`, `"ratePerSecond" must be a number, got "fast"`},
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
	_, err := ParseConfig(cfgJSON(t, `{"protocol": "x", "temporality": "y", "value": 1.5, "cardinality": 0}`))
	if err == nil {
		t.Fatal("accepted")
	}
	for _, want := range []string{`"protocol"`, `"endpoint" is required`, `"temporality"`, `"name" is required`,
		`"value" must be a whole number`, `"cardinality" must be a whole number`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %q", want, err)
		}
	}
}

func TestValueRanges(t *testing.T) {
	cfg, err := ParseConfig(cfgJSON(t, `{"endpoint": "http://c", "name": "g", "value": "500-1000", "baselineValue": "3"}`))
	if err != nil {
		t.Fatal(err)
	}
	if b := cfg.Gauge.Bad; b.Min != 500 || b.Max != 1000 {
		t.Errorf("bad range %+v", b)
	}
	if b := cfg.Gauge.Baseline; b.Min != 3 || b.Max != 3 {
		t.Errorf("baseline %+v", b)
	}
}

func TestPasswordNeverEchoed(t *testing.T) {
	_, err := ParseConfig(cfgJSON(t, `{"endpoint": "https://me:hunter2@c", "name": "g"}`))
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("error %v", err)
	}
}

// The example config that installs ship with must stay valid.
func TestShippedConfigsAreValid(t *testing.T) {
	for _, path := range []string{"../../../../deploy/badpod/config/badpod-config.json"} {
		raw, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			// The image build copies only BadPod's code; CI and local runs check it.
			t.Skipf("%s isn't here", path)
		}
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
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
