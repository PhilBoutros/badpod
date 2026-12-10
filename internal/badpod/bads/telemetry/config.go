// Package telemetry is the Emit Telemetry bad's OpenTelemetry side: reading
// its config, the word list used for series, and the emitter that calls the
// SDK. Keeping it in its own package keeps the OpenTelemetry imports out of
// package bads.
package telemetry

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mitchellh/mapstructure"

	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

// Limits from the Spec.
const (
	maxGaugeRate = 1_000 // Record calls a second
	maxValue     = 1e15  // largest gauge value; none is below 0

	minExportInterval = time.Second
	maxExportInterval = 10 * time.Minute
)

// Protocols and temporalities.
const (
	ProtocolHTTP = "http"
	ProtocolGRPC = "grpc"

	TemporalityCumulative = "cumulative"
	TemporalityDelta      = "delta"
)

// Config is Emit Telemetry's checked config.
type Config struct {
	Protocol       string
	Endpoint       *url.URL
	ExportInterval time.Duration
	Temporality    string
	Gauge          Gauge
}

// Gauge is the gauge's checked settings.
type Gauge struct {
	Name     string
	Bad      Mode // while bad
	Baseline Mode // while not bad
}

// Mode is how the gauge is recorded while bad, or at baseline. Every call
// records a value picked from Min to Max, both ends included; they're equal
// when the config gives one value.
type Mode struct {
	Rate        float64 // Record calls a second
	Cardinality int     // how many words badpod.series uses
	Min, Max    int64   // value range, both ends included
}

// rawConfig is what the config map decodes into, with the Spec's defaults
// filled in first. Numbers are decoded as float64 so a decimal can be refused
// rather than silently truncated.
type rawConfig struct {
	Protocol              string        `mapstructure:"protocol"`
	Endpoint              string        `mapstructure:"endpoint"`
	ExportInterval        time.Duration `mapstructure:"exportInterval"`
	Temporality           string        `mapstructure:"temporality"`
	Name                  string        `mapstructure:"name"`
	RatePerSecond         float64       `mapstructure:"ratePerSecond"`
	Cardinality           float64       `mapstructure:"cardinality"`
	Value                 any           `mapstructure:"value"`
	BaselineRatePerSecond float64       `mapstructure:"baselineRatePerSecond"`
	BaselineCardinality   float64       `mapstructure:"baselineCardinality"`
	BaselineValue         any           `mapstructure:"baselineValue"`
}

func defaultConfig() rawConfig {
	return rawConfig{Protocol: ProtocolHTTP, ExportInterval: 60 * time.Second, Temporality: TemporalityCumulative,
		RatePerSecond: 10, Cardinality: 4, BaselineRatePerSecond: 1, BaselineCardinality: 4}
}

// settingNames maps lower-case keys (viper lower-cases them) to how they are
// written in badpod-config.json, for messages.
var settingNames = func() map[string]string {
	names := map[string]string{}
	t := reflect.TypeOf(rawConfig{})
	for i := range t.NumField() {
		tag := t.Field(i).Tag.Get("mapstructure")
		names[strings.ToLower(tag)] = tag
	}
	return names
}()

// ParseConfig reads and checks Emit Telemetry's config map. The error, if
// any, lists every problem in plain words.
func ParseConfig(raw map[string]any) (Config, error) {
	rc := defaultConfig()
	if err := decode(raw, &rc); err != nil {
		return Config{}, err
	}

	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	cfg := Config{
		Protocol:       strings.ToLower(strings.TrimSpace(rc.Protocol)),
		ExportInterval: rc.ExportInterval,
		Temporality:    strings.ToLower(strings.TrimSpace(rc.Temporality)),
	}
	if cfg.Protocol != ProtocolHTTP && cfg.Protocol != ProtocolGRPC {
		add(`"protocol" must be "http" or "grpc", got %q`, rc.Protocol)
	}
	if u, msg := checkEndpoint(rc.Endpoint); msg != "" {
		problems = append(problems, msg)
	} else {
		cfg.Endpoint = u
	}
	if cfg.ExportInterval < minExportInterval || cfg.ExportInterval > maxExportInterval {
		add(`"exportInterval" must be between 1s and 10m, got "%s"`, cfg.ExportInterval)
	}
	if cfg.Temporality != TemporalityCumulative && cfg.Temporality != TemporalityDelta {
		add(`"temporality" must be "cumulative" or "delta", got %q`, rc.Temporality)
	}
	cfg.Gauge = parseGauge(rc, add)

	if len(problems) > 0 {
		return Config{}, errors.New(strings.Join(problems, "; "))
	}
	return cfg, nil
}

// instrumentName is OpenTelemetry's rule for instrument names.
var instrumentName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_./-]{0,254}$`)

// parseGauge checks the gauge's settings, reporting problems to add.
func parseGauge(rg rawConfig, add func(format string, args ...any)) Gauge {
	g := Gauge{Name: strings.TrimSpace(rg.Name)}
	switch {
	case g.Name == "":
		add(`"name" is required`)
	case !instrumentName.MatchString(g.Name):
		add(`"name" must start with a letter and use only letters, digits, "_", ".", "/" and "-" (at most 255), got %q`, g.Name)
	}

	rate := func(key string, v float64) float64 {
		if v < 0 || v > maxGaugeRate {
			add(`"%s" must be between 0 and %d, got %v`, key, maxGaugeRate, v)
		}
		return v
	}
	cardinality := func(key string, v float64) int {
		if v != math.Trunc(v) || v < 1 || v > float64(maxCardinality) {
			add(`"%s" must be a whole number between 1 and %d, got %v`, key, maxCardinality, v)
		}
		return int(v)
	}
	// A value is a whole number, or a range of them like "500-1000".
	value := func(key string, raw any) ranges.Range[int64] {
		r, err := ranges.Ints(raw)
		switch {
		case errors.Is(err, ranges.ErrReversed):
			add(`"%s" %v, got %s`, key, err, ranges.Show(raw))
		case err != nil || r.Max > maxValue:
			add(`"%s" must be a whole number from 0 to 10^15, or a range like "500-1000", got %s`, key, ranges.Show(raw))
		}
		return r
	}

	// Defaulted here, not in defaultConfig: mapstructure would decode a
	// range string into a default's float64 and refuse it.
	if rg.Value == nil {
		rg.Value = 100.0
	}
	if rg.BaselineValue == nil {
		rg.BaselineValue = 10.0
	}
	bad := value("value", rg.Value)
	baseline := value("baselineValue", rg.BaselineValue)
	g.Bad = Mode{
		Rate:        rate("ratePerSecond", rg.RatePerSecond),
		Cardinality: cardinality("cardinality", rg.Cardinality),
		Min:         bad.Min,
		Max:         bad.Max,
	}
	g.Baseline = Mode{
		Rate:        rate("baselineRatePerSecond", rg.BaselineRatePerSecond),
		Cardinality: cardinality("baselineCardinality", rg.BaselineCardinality),
		Min:         baseline.Min,
		Max:         baseline.Max,
	}
	return g
}

// checkEndpoint parses the collector's URL. It isn't restricted to any hosts:
// the config is trusted (see the README).
func checkEndpoint(s string) (*url.URL, string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, `"endpoint" is required, for example "http://otel-collector.observability.svc:4318"`
	}
	u, err := url.Parse(s)
	switch {
	case err != nil:
		return nil, fmt.Sprintf(`"endpoint" isn't a valid URL: %q`, s)
	case u.Scheme != "http" && u.Scheme != "https":
		return nil, fmt.Sprintf(`"endpoint" must start with http:// or https://, got %q`, s)
	case u.Host == "" || u.Hostname() == "":
		return nil, fmt.Sprintf(`"endpoint" has no host: %q`, s)
	case u.User != nil:
		// Not echoed: the URL holds a password.
		return nil, `"endpoint" must not contain a username or password`
	}
	return u, ""
}

// MetricsURL is the URL an OTLP/HTTP export goes to: the endpoint's path,
// then /v1/metrics, as with OTEL_EXPORTER_OTLP_ENDPOINT.
func (c Config) MetricsURL() string {
	u := *c.Endpoint
	u.Path = strings.TrimRight(u.Path, "/") + "/v1/metrics"
	u.RawPath = ""
	return u.String()
}

// decode reads raw into target, refusing keys target has no field for.
func decode(raw any, target any) error {
	dec, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		DecodeHook:       mapstructure.StringToTimeDurationHookFunc(),
		WeaklyTypedInput: true,
		ErrorUnused:      true,
		Result:           target,
	})
	if err != nil {
		return err
	}
	if err := dec.Decode(raw); err != nil {
		return errors.New(strings.Join(explain(err), "; "))
	}
	return nil
}

var (
	reInvalidKeys = regexp.MustCompile(`^'.*' has invalid keys: (.+)$`)
	reDuration    = regexp.MustCompile(`^error decoding '(\w+)': time: invalid duration "(.*)"$`)
	reParse       = regexp.MustCompile(`^cannot parse '(\w+)' as (\w+): .*?"(.*)".*$`)
	reNotList     = regexp.MustCompile(`^'(\w+)': source data must be an array or slice, got (\w+)$`)
	reType        = regexp.MustCompile(`^'(\w+)' expected (?:type '([\w\[\]{} ]+)'|a (\w+)), got (?:unconvertible type '[^']*', value: '(.*)'|'(\w+)')$`)
)

// explain turns mapstructure's errors into plain messages naming settings as
// they are written in the config file.
func explain(err error) []string {
	var msErr *mapstructure.Error
	errs := []string{err.Error()}
	if errors.As(err, &msErr) {
		errs = msErr.Errors
	}
	var out []string
	for _, e := range errs {
		switch m := match(e); {
		case m.re == reInvalidKeys:
			keys := strings.Split(m.sub[1], ", ")
			sort.Strings(keys)
			for _, k := range keys {
				out = append(out, fmt.Sprintf(`"%s" isn't an Emit Telemetry setting`, k))
			}
		case m.re == reDuration:
			out = append(out, fmt.Sprintf(`"%s" must be a duration like "10s", got "%s"`, name(m.sub[1]), m.sub[2]))
		case m.re == reParse:
			out = append(out, fmt.Sprintf(`"%s" must be a number, got "%s"`, name(m.sub[1]), m.sub[3]))
		case m.re == reNotList:
			out = append(out, fmt.Sprintf(`"%s" must be a list`, name(m.sub[1])))
		case m.re == reType:
			out = append(out, fmt.Sprintf(`"%s" has the wrong type`, name(m.sub[1])))
		default:
			out = append(out, e)
		}
	}
	return out
}

type matched struct {
	re  *regexp.Regexp
	sub []string
}

func match(e string) matched {
	for _, re := range []*regexp.Regexp{reInvalidKeys, reDuration, reParse, reNotList, reType} {
		if sub := re.FindStringSubmatch(e); sub != nil {
			return matched{re, sub}
		}
	}
	return matched{}
}

func name(key string) string {
	if n, ok := settingNames[strings.ToLower(key)]; ok {
		return n
	}
	return key
}
