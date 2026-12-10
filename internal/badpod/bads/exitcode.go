package bads

import (
	"errors"
	"fmt"
	"strings"

	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

const maxExitCode = 255 // the most a Linux process can exit with

// exitCodes reads the crash bads' "exitCode": a whole number from 0 to 255,
// or a range of them like "1-5". Without one, the bad exits with 1.
func exitCodes(config map[string]interface{}) (ranges.Range[int64], error) {
	var raw any
	found := false
	for k, v := range config {
		if strings.EqualFold(k, "exitCode") {
			raw, found = v, true
		}
	}
	if !found {
		return ranges.Of[int64](1), nil
	}
	r, err := ranges.Ints(raw)
	switch {
	case errors.Is(err, ranges.ErrReversed):
		return r, fmt.Errorf(`"exitCode" %v, got %s`, err, ranges.Show(raw))
	case err != nil || r.Max > maxExitCode:
		return r, fmt.Errorf(`"exitCode" must be a whole number from 0 to %d, or a range like "1-5", got %s`,
			maxExitCode, ranges.Show(raw))
	}
	return r, nil
}
