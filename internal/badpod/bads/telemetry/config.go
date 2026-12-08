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
)

// Limits from the Spec.
const (
	maxGaugeRate   = 1_000  // Record calls a second, per gauge
	maxTotalRate   = 5_000  // Record calls a second, all gauges together
	maxTotalSeries = 20_000 // badpod.series values, all gauges together
	maxValue       = 1e15   // largest gauge value, either sign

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
	Gauges         []Gauge
}

// Gauge is one gauge's checked settings.
type Gauge struct {
	Name     string
	Bad      Mode // while bad
	Baseline Mode // while not bad
}

// Mode is how a gauge is recorded while bad, or at baseline.
type Mode struct {
	Rate        float64 // Record calls a second
	Cardinality int     // how many words badpod.series uses
	Min, Max    int64   // value range, both ends included
}

// rawConfig and rawGauge are what the config map decodes into, with the
// Spec's defaults filled in first. Range values are decoded as float64 so a
// decimal can be refused rather than silently truncated.
type rawConfig struct {
	Protocol       string           `mapstructure:"protocol"`
	Endpoint       string           `mapstructure:"endpoint"`
	ExportInterval time.Duration    `mapstructure:"exportInterval"`
	Temporality    string           `mapstructure:"temporality"`
	Gauges         []map[string]any `mapstructure:"gauges"`
}

type rawGauge struct {
	Name                  string  `mapstructure:"name"`
	RatePerSecond         float64 `mapstructure:"ratePerSecond"`
	Cardinality           float64 `mapstructure:"cardinality"`
	BaselineRatePerSecond float64 `mapstructure:"baselineRatePerSecond"`
	BaselineCardinality   float64 `mapstructure:"baselineCardinality"`
	BadMin                float64 `mapstructure:"badMin"`
	BadMax                float64 `mapstructure:"badMax"`
	BaselineMin           float64 `mapstructure:"baselineMin"`
	BaselineMax           float64 `mapstructure:"baselineMax"`
}

func defaultConfig() rawConfig {
	return rawConfig{Protocol: ProtocolHTTP, ExportInterval: 60 * time.Second, Temporality: TemporalityCumulative}
}

func defaultGauge() rawGauge {
	return rawGauge{RatePerSecond: 10, Cardinality: 10, BaselineRatePerSecond: 1, BaselineCardinality: 1,
		BadMin: 80, BadMax: 100, BaselineMin: 10, BaselineMax: 20}
}

// settingNames maps lower-case keys (viper lower-cases them) to how they are
// written in badpod-config.json, for messages.
var settingNames = func() map[string]string {
	names := map[string]string{}
	for _, t := range []reflect.Type{reflect.TypeOf(rawConfig{}), reflect.TypeOf(rawGauge{})} {
		for i := range t.NumField() {
			tag := t.Field(i).Tag.Get("mapstructure")
			names[strings.ToLower(tag)] = tag
		}
	}
	return names
}()

// ParseConfig reads and checks Emit Telemetry's config map. The error, if
// any, lists every problem in plain words; problems with one gauge start with
// gauges[i] ("name").
func ParseConfig(raw map[string]any) (Config, error) {
	// mapstructure would quietly turn a single object into a one-gauge list.
	for k, v := range raw {
		if _, isList := v.([]any); strings.EqualFold(k, "gauges") && !isList {
			return Config{}, errors.New(`"gauges" must be a list, like [{"name": "app.queue.depth"}]`)
		}
	}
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

	if len(rc.Gauges) == 0 {
		add(`"gauges" must list at least one gauge`)
	}
	var rate, baseRate float64
	var series, baseSeries int
	names := map[string]int{}
	for i, rawG := range rc.Gauges {
		g, gProblems := parseGauge(rawG)
		at := fmt.Sprintf("gauges[%d]", i)
		if g.Name != "" {
			at += fmt.Sprintf(" (%q)", g.Name)
			if first, dup := names[g.Name]; dup {
				gProblems = append(gProblems, fmt.Sprintf(`"name" is the same as gauges[%d]`, first))
			} else {
				names[g.Name] = i
			}
		}
		for _, p := range gProblems {
			add("%s: %s", at, p)
		}
		cfg.Gauges = append(cfg.Gauges, g)
		rate += g.Bad.Rate
		baseRate += g.Baseline.Rate
		series += g.Bad.Cardinality
		baseSeries += g.Baseline.Cardinality
	}
	if r := math.Max(rate, baseRate); r > maxTotalRate {
		add(`the gauges' rates add up to %v calls a second; the most is %d`, r, maxTotalRate)
	}
	if s := max(series, baseSeries); s > maxTotalSeries {
		add(`the gauges' cardinalities add up to %d series; the most is %d`, s, maxTotalSeries)
	}

	if len(problems) > 0 {
		return Config{}, errors.New(strings.Join(problems, "; "))
	}
	return cfg, nil
}

// instrumentName is OpenTelemetry's rule for instrument names.
var instrumentName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_./-]{0,254}$`)

func parseGauge(raw map[string]any) (Gauge, []string) {
	rg := defaultGauge()
	if err := decode(raw, &rg); err != nil {
		return Gauge{Name: nameOf(raw)}, []string{err.Error()}
	}
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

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
	value := func(key string, v float64) int64 {
		switch {
		case v != math.Trunc(v):
			add(`"%s" must be a whole number, got %v`, key, v)
		case math.Abs(v) > maxValue:
			add(`"%s" must be between -10^15 and 10^15, got %v`, key, v)
		}
		return int64(v)
	}

	g.Bad = Mode{
		Rate:        rate("ratePerSecond", rg.RatePerSecond),
		Cardinality: cardinality("cardinality", rg.Cardinality),
		Min:         value("badMin", rg.BadMin),
		Max:         value("badMax", rg.BadMax),
	}
	g.Baseline = Mode{
		Rate:        rate("baselineRatePerSecond", rg.BaselineRatePerSecond),
		Cardinality: cardinality("baselineCardinality", rg.BaselineCardinality),
		Min:         value("baselineMin", rg.BaselineMin),
		Max:         value("baselineMax", rg.BaselineMax),
	}
	if rg.BadMin > rg.BadMax {
		add(`"badMin" is greater than "badMax"`)
	}
	if rg.BaselineMin > rg.BaselineMax {
		add(`"baselineMin" is greater than "baselineMax"`)
	}
	return g, problems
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

// Summary describes gauges in a few words for the bad's status: the count and
// the first names, cut off at about 200 characters. It never fails: a value
// that isn't a list of gauges is returned as it is.
func Summary(gauges any) any {
	list, ok := gauges.([]any)
	if !ok {
		return gauges
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d:", len(list))
	for i, g := range list {
		name := "?"
		if m, ok := g.(map[string]any); ok {
			name = nameOf(m)
		}
		sep := " "
		if i > 0 {
			sep = ", "
		}
		if b.Len()+len(sep)+len(name) > 200 {
			b.WriteString(", …")
			break
		}
		b.WriteString(sep + name)
	}
	return b.String()
}

func nameOf(m map[string]any) string {
	for k, v := range m {
		if strings.EqualFold(k, "name") {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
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
