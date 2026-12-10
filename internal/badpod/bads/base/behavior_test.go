package base

import (
	"strings"
	"testing"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

// raw builds settings the way viper returns them: lower-case keys, JSON types.
func raw(kv ...any) map[string]interface{} {
	m := map[string]interface{}{}
	for i := 0; i < len(kv); i += 2 {
		m[strings.ToLower(kv[i].(string))] = kv[i+1]
	}
	return m
}

func TestDecodeValidSettings(t *testing.T) {
	var tb TimedBehavior
	err := decode(raw("chance", 50.0, "interval", "10s", "duration", "1m", "badLimit", 2.0, "chanceLimit", 3.0,
		"config", map[string]interface{}{"cpu": 500.0}), &tb, "Timed", tb.check)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Chance != 50 || tb.Interval != 10*time.Second || tb.Duration != ranges.Of(time.Minute) || tb.BadLimit != 2 ||
		tb.ChanceLimit != 3 || tb.Config["cpu"] != 500.0 {
		t.Fatalf("decoded %+v", tb)
	}

	var sb StartupOneShotBehavior
	if err := decode(raw("chance", 10.0, "config", map[string]interface{}{"exitcode": 22.0}), &sb, "one-shot Startup", sb.check); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeRejectsSettingsTheKindDoesntUse(t *testing.T) {
	cases := []struct {
		name  string
		check func() error
		want  string
	}{
		{"duration on one-shot", func() error {
			var b OneShotBehavior
			return decode(raw("chance", 10.0, "interval", "3s", "duration", "5s"), &b, "One-Shot", b.check)
		}, `"duration" isn't used by One-Shot bads`},
		{"interval and limits on startup", func() error {
			var b StartupBehavior
			return decode(raw("chance", 10.0, "duration", "5s", "interval", "1s", "badLimit", 1.0), &b, "Startup", b.check)
		}, `"badLimit" isn't used by Startup bads; "interval" isn't used by Startup bads`},
		{"duration on startupCrash", func() error {
			var b StartupOneShotBehavior
			return decode(raw("chance", 10.0, "duration", "5s"), &b, "one-shot Startup", b.check)
		}, `"duration" isn't used by one-shot Startup bads`},
		{"typo", func() error {
			var b TimedBehavior
			return decode(raw("chance", 10.0, "interval", "1s", "duration", "1s", "chanse", 5.0), &b, "Timed", b.check)
		}, `"chanse" isn't a bad setting`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.check()
			if err == nil || err.Error() != tc.want {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestDecodeRejectsBadValues(t *testing.T) {
	cases := []struct {
		name string
		in   map[string]interface{}
		want string
	}{
		{"chance too high", raw("chance", 150.0, "interval", "1s", "duration", "1s"), `"chance" must be between 0 and 100, got 150`},
		{"interval not a duration", raw("chance", 10.0, "interval", "ten", "duration", "1s"), `"interval" must be a duration like "10s", got "ten"`},
		{"missing interval", raw("chance", 10.0, "duration", "1s"), `"interval" is required when "chance" is above 0`},
		{"chance not a number", raw("chance", "lots", "interval", "1s", "duration", "1s"), `"chance" must be a whole number, got "lots"`},
		{"negative limit", raw("chance", 10.0, "interval", "1s", "duration", "1s", "badLimit", -1.0), `"badLimit" must be 0 (no limit) or more, got -1`},
		{"duration not a duration", raw("chance", 10.0, "interval", "1s", "duration", "soon"),
			`"duration" must be a duration like "10s" or a range like "10s-30s", got "soon"`},
		{"duration range reversed", raw("chance", 10.0, "interval", "1s", "duration", "30s-10s"),
			`"duration" starts above where it ends, got "30s-10s"`},
		{"duration range malformed", raw("chance", 10.0, "interval", "1s", "duration", "10s-"),
			`"duration" must be a duration like "10s" or a range like "10s-30s", got "10s-"`},
		{"duration range starting at 0", raw("chance", 10.0, "interval", "1s", "duration", "0s-10s"),
			`"duration" is required when "chance" is above 0`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b TimedBehavior
			err := decode(tc.in, &b, "Timed", b.check)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}

	// A duration range, for Timed and Startup bads.
	var tr TimedBehavior
	if err := decode(raw("chance", 10.0, "interval", "1s", "duration", "10s - 30s"), &tr, "Timed", tr.check); err != nil ||
		tr.Duration != (ranges.Range[time.Duration]{Min: 10 * time.Second, Max: 30 * time.Second}) {
		t.Fatalf("timed range: %v, %v", tr.Duration, err)
	}
	var sr StartupBehavior
	if err := decode(raw("chance", 10.0, "duration", "1s-2s"), &sr, "Startup", sr.check); err != nil ||
		sr.Duration != (ranges.Range[time.Duration]{Min: time.Second, Max: 2 * time.Second}) {
		t.Fatalf("startup range: %v, %v", sr.Duration, err)
	}

	// Chance 0 needs no interval or duration: the bad is just off.
	var b TimedBehavior
	if err := decode(raw("chance", 0.0), &b, "Timed", b.check); err != nil {
		t.Fatalf("chance 0: %v", err)
	}
	// Settings that aren't an object.
	if err := decode(5.0, &b, "Timed", b.check); err == nil || !strings.Contains(err.Error(), "must be an object") {
		t.Fatalf("non-object settings: %v", err)
	}
}
