package bads

import (
	"testing"

	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

func TestExitCodes(t *testing.T) {
	for _, c := range []struct {
		config map[string]interface{}
		want   ranges.Range[int64]
	}{
		{nil, ranges.Of[int64](1)},
		{cfg{}, ranges.Of[int64](1)},
		{cfg{"exitcode": 44.0}, ranges.Of[int64](44)},
		{cfg{"exitCode": "44"}, ranges.Of[int64](44)},
		{cfg{"exitcode": "40-44"}, ranges.Range[int64]{Min: 40, Max: 44}},
		{cfg{"exitcode": 0.0}, ranges.Of[int64](0)},
		{cfg{"exitcode": "0-255"}, ranges.Range[int64]{Min: 0, Max: 255}},
	} {
		if got, err := exitCodes(c.config); err != nil || got != c.want {
			t.Errorf("%v: %v, %v; want %v", c.config, got, err, c.want)
		}
	}

	const malformed = `"exitCode" must be a whole number from 0 to 255, or a range like "1-5", got `
	for _, c := range []struct {
		config map[string]interface{}
		want   string
	}{
		{cfg{"exitcode": 256.0}, malformed + "256"},
		{cfg{"exitcode": "1-256"}, malformed + `"1-256"`},
		{cfg{"exitcode": -1.0}, malformed + "-1"},
		{cfg{"exitcode": "-1"}, malformed + `"-1"`},
		{cfg{"exitcode": 2.5}, malformed + "2.5"},
		{cfg{"exitcode": "crash"}, malformed + `"crash"`},
		{cfg{"exitcode": "5-1"}, `"exitCode" starts above where it ends, got "5-1"`},
	} {
		if _, err := exitCodes(c.config); err == nil || err.Error() != c.want {
			t.Errorf("%v: %v, want %q", c.config, err, c.want)
		}
	}
}
