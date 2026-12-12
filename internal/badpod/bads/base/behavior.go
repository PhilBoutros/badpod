package base

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/go-viper/mapstructure/v2"

	"github.com/PhilBoutros/badpod/internal/badpod/decoding"
	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

// The settings each kind of bad accepts in badpod-config.json. A setting a
// kind doesn't list is rejected, and the bad is marked misconfigured.

// TimedBehavior configures a TimedBad: bad for Duration, rolled every Interval.
// Duration may be a range, picked from for each spell.
type TimedBehavior struct {
	Chance      int                         `mapstructure:"chance"`
	Interval    time.Duration               `mapstructure:"interval"`
	Duration    ranges.Range[time.Duration] `mapstructure:"duration"`
	BadLimit    int                         `mapstructure:"badLimit"`
	ChanceLimit int                         `mapstructure:"chanceLimit"`
	Config      map[string]any              `mapstructure:"config"`
}

// OneShotBehavior configures a OneShotBad: BeBad once per hit, rolled every
// Interval. There is no duration.
type OneShotBehavior struct {
	Chance      int            `mapstructure:"chance"`
	Interval    time.Duration  `mapstructure:"interval"`
	BadLimit    int            `mapstructure:"badLimit"`
	ChanceLimit int            `mapstructure:"chanceLimit"`
	Config      map[string]any `mapstructure:"config"`
}

// StartupBehavior configures a StartupBad: rolled once, bad for Duration.
type StartupBehavior struct {
	Chance   int                         `mapstructure:"chance"`
	Duration ranges.Range[time.Duration] `mapstructure:"duration"`
	Config   map[string]any              `mapstructure:"config"`
}

// StartupOneShotBehavior configures a one-shot StartupBad: rolled once, with
// no duration.
type StartupOneShotBehavior struct {
	Chance int            `mapstructure:"chance"`
	Config map[string]any `mapstructure:"config"`
}

// decode reads one bad's raw settings (as viper returns them) into target,
// rejecting settings target has no field for, then runs the value checks.
// kindLabel names the kind of bad in messages, e.g. "One-Shot".
// The error, if any, lists every problem in plain words.
func decode(raw any, target any, kindLabel string, check func() []string) error {
	dec, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		// The same conversions viper uses, plus a strict check for extra keys.
		DecodeHook: mapstructure.ComposeDecodeHookFunc(
			durationRangeHook,
			decoding.DurationHook,
			mapstructure.StringToSliceHookFunc(","),
		),
		WeaklyTypedInput: true,
		ErrorUnused:      true,
		Result:           target,
	})
	if err != nil {
		return err
	}
	var problems []string
	if err := dec.Decode(raw); err != nil {
		problems = explain(err, kindLabel)
	}
	if problems == nil {
		problems = check()
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(problems, "; "))
}

var durationRangeType = reflect.TypeOf(ranges.Range[time.Duration]{})

// durationRangeHook reads "duration": "10s" or a range, "10s-30s".
func durationRangeHook(_ reflect.Type, to reflect.Type, data any) (any, error) {
	if to != durationRangeType {
		return data, nil
	}
	r, err := ranges.Durations(data)
	if err != nil {
		return nil, fmt.Errorf("%w, got %s", err, ranges.Show(data))
	}
	return r, nil
}

// Value checks shared by the kinds.

func checkChance(chance int) []string {
	if chance < 0 || chance > 100 {
		return []string{fmt.Sprintf(`"chance" must be between 0 and 100, got %d`, chance)}
	}
	return nil
}

func checkLimit(name string, limit int) []string {
	if limit < 0 {
		return []string{fmt.Sprintf(`"%s" must be 0 (no limit) or more, got %d`, name, limit)}
	}
	return nil
}

// checkPositive requires a duration above 0 when the bad is enabled. For a
// range, its low end.
func checkPositive(name string, d time.Duration, chance int) []string {
	switch {
	case d < 0:
		return []string{fmt.Sprintf(`"%s" must be greater than 0, got "%s"`, name, d)}
	case d == 0 && chance > 0:
		return []string{fmt.Sprintf(`"%s" is required when "chance" is above 0`, name)}
	}
	return nil
}

func (b *TimedBehavior) check() []string {
	return join(checkChance(b.Chance), checkPositive("interval", b.Interval, b.Chance),
		checkPositive("duration", b.Duration.Min, b.Chance), checkLimit("badLimit", b.BadLimit),
		checkLimit("chanceLimit", b.ChanceLimit))
}

func (b *OneShotBehavior) check() []string {
	return join(checkChance(b.Chance), checkPositive("interval", b.Interval, b.Chance),
		checkLimit("badLimit", b.BadLimit), checkLimit("chanceLimit", b.ChanceLimit))
}

func (b *StartupBehavior) check() []string {
	return join(checkChance(b.Chance), checkPositive("duration", b.Duration.Min, b.Chance))
}

func (b *StartupOneShotBehavior) check() []string {
	return checkChance(b.Chance)
}

func join(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// Turning mapstructure errors into plain messages.

// knownSettings maps lower-case setting names (viper lower-cases keys) to
// how they are written in badpod-config.json.
var knownSettings = func() map[string]string {
	names := map[string]string{}
	for _, t := range []reflect.Type{reflect.TypeOf(TimedBehavior{}), reflect.TypeOf(OneShotBehavior{})} {
		for i := 0; i < t.NumField(); i++ {
			tag := t.Field(i).Tag.Get("mapstructure")
			names[strings.ToLower(tag)] = tag
		}
	}
	return names
}()

var (
	reInvalidKeys = regexp.MustCompile(`^has invalid keys: (.+)$`)
	reRange       = regexp.MustCompile(`^(?:must be|starts above) `)
)

func explain(err error, kindLabel string) []string {
	var out []string
	for _, f := range decoding.Faults(err) {
		out = append(out, explainOne(f, kindLabel)...)
	}
	return out
}

func explainOne(f decoding.Fault, kindLabel string) []string {
	var parse *mapstructure.ParseError
	var unconvertible *mapstructure.UnconvertibleTypeError
	msg := f.Err.Error()
	switch {
	case reInvalidKeys.MatchString(msg):
		var out []string
		for _, key := range strings.Split(reInvalidKeys.FindStringSubmatch(msg)[1], ", ") {
			if name, ok := knownSettings[strings.ToLower(key)]; ok {
				out = append(out, fmt.Sprintf(`"%s" isn't used by %s bads`, name, kindLabel))
			} else {
				out = append(out, fmt.Sprintf(`"%s" isn't a bad setting`, key))
			}
		}
		return out
	case strings.HasPrefix(msg, "expected a map"):
		return []string{"the bad's settings must be an object, like {\"chance\": 50}"}
	case reRange.MatchString(msg):
		return []string{fmt.Sprintf(`"%s" %s`, f.Name, msg)}
	case errors.As(f.Err, &parse):
		return []string{fmt.Sprintf(`"%s" must be %s, got %s`, f.Name, friendlyType(parse.Expected.Type()), ranges.Show(parse.Value))}
	case errors.As(f.Err, &unconvertible):
		if f.Name == "" {
			return []string{"the bad's settings must be an object, like {\"chance\": 50}"}
		}
		return []string{fmt.Sprintf(`"%s" must be %s, got %s`, f.Name, friendlyType(unconvertible.Expected.Type()), ranges.Show(unconvertible.Value))}
	case f.Name != "":
		return []string{fmt.Sprintf(`"%s" %s`, f.Name, msg)}
	}
	return []string{msg}
}

func friendlyType(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Int, reflect.Int64, reflect.Uint, reflect.Uint64:
		if t == reflect.TypeOf(time.Duration(0)) {
			return `a duration like "10s"`
		}
		return "a whole number"
	case reflect.Map:
		return "an object"
	default:
		return "a " + t.String()
	}
}
