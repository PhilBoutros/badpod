// Package ranges reads settings that take either one value or a range written
// "min-max", such as "10s-30s", "500m-1500m" or "1-5", and picks values from
// them. Values are never negative, so "-" only ever separates the two ends.
package ranges

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
)

// Range is a span of values, both ends included. Min equals Max for a single
// value.
type Range[T ~int64] struct {
	Min, Max T
}

// Of returns the range holding just v.
func Of[T ~int64](v T) Range[T] { return Range[T]{v, v} }

// IsSingle reports whether the range holds one value.
func (r Range[T]) IsSingle() bool { return r.Min == r.Max }

// Pick returns a value from the range, each equally likely.
func (r Range[T]) Pick() T { return r.PickStep(1) }

// PickStep returns a multiple of step from the range, each equally likely,
// such as a whole number of milliseconds. When no multiple of step falls in
// the range it returns Min.
func (r Range[T]) PickStep(step T) T {
	if r.IsSingle() {
		return r.Min
	}
	lo := (r.Min + step - 1) / step * step
	hi := r.Max / step * step
	if lo > hi {
		return r.Min
	}
	return lo + step*T(rand.Int64N(int64((hi-lo)/step)+1))
}

// Format writes the range with format for each end: "10s" for a single value,
// "10s-30s" for a range.
func (r Range[T]) Format(format func(T) string) string {
	if r.IsSingle() {
		return format(r.Min)
	}
	return format(r.Min) + "-" + format(r.Max)
}

// Errors from the parsers. Each reads after the setting's name, as in
// `"duration" must be a duration like "10s" or a range like "10s-30s"`.
var (
	ErrReversed = errors.New("starts above where it ends")
)

// Split splits a range string at its "-", trimming spaces around each end.
// isRange is false for a single value. ok is false when s has more than one
// "-", or an empty end, which includes any negative number.
func Split(s string) (lo, hi string, isRange, ok bool) {
	parts := strings.Split(strings.TrimSpace(s), "-")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" {
			return "", "", false, false
		}
	}
	switch len(parts) {
	case 1:
		return parts[0], parts[0], false, true
	case 2:
		return parts[0], parts[1], true, true
	}
	return "", "", false, false
}

// Durations reads a duration or a range of them: "10s", or "10s-1m".
func Durations(raw any) (Range[time.Duration], error) {
	malformed := errors.New(`must be a duration like "10s" or a range like "10s-30s"`)
	s, ok := raw.(string)
	if !ok {
		return Range[time.Duration]{}, malformed
	}
	lo, hi, _, ok := Split(s)
	if !ok {
		return Range[time.Duration]{}, malformed
	}
	var r Range[time.Duration]
	var err1, err2 error
	r.Min, err1 = time.ParseDuration(lo)
	r.Max, err2 = time.ParseDuration(hi)
	switch {
	case err1 != nil || err2 != nil || r.Min < 0:
		return Range[time.Duration]{}, malformed
	case r.Min > r.Max:
		return Range[time.Duration]{}, ErrReversed
	}
	return r, nil
}

// Ints reads a whole number of 0 or more, or a range of them: 3, "3", or
// "1-5". JSON numbers arrive as float64.
func Ints(raw any) (Range[int64], error) {
	malformed := errors.New(`must be a whole number of 0 or more, or a range like "1-5"`)
	switch v := raw.(type) {
	case float64:
		if v < 0 || v != math.Trunc(v) || v > math.MaxInt64/2 {
			return Range[int64]{}, malformed
		}
		return Of(int64(v)), nil
	case int:
		if v < 0 {
			return Range[int64]{}, malformed
		}
		return Of(int64(v)), nil
	case int64:
		if v < 0 {
			return Range[int64]{}, malformed
		}
		return Of(v), nil
	case string:
		lo, hi, _, ok := Split(v)
		if !ok {
			return Range[int64]{}, malformed
		}
		var r Range[int64]
		var err1, err2 error
		r.Min, err1 = strconv.ParseInt(lo, 10, 64)
		r.Max, err2 = strconv.ParseInt(hi, 10, 64)
		switch {
		case err1 != nil || err2 != nil || r.Min < 0:
			return Range[int64]{}, malformed
		case r.Min > r.Max:
			return Range[int64]{}, ErrReversed
		}
		return r, nil
	}
	return Range[int64]{}, malformed
}

// Quantities reads a Kubernetes amount or a range of them, "500m" or
// "500m-1.5", turning each end into a whole number with value (millicores or
// bytes). A JSON number, like 1.5, is a single amount, as in a Pod spec.
func Quantities(raw any, value func(resource.Quantity) int64) (Range[int64], error) {
	parse := func(x any) (int64, error) {
		b, err := json.Marshal(x)
		if err != nil {
			return 0, err
		}
		var q resource.Quantity
		if err := q.UnmarshalJSON(b); err != nil {
			return 0, err
		}
		return value(q), nil
	}
	malformed := errors.New("isn't an amount")
	switch v := raw.(type) {
	case float64, float32, int, int64, int32:
		n, err := parse(v)
		if err != nil {
			return Range[int64]{}, malformed
		}
		return Of(n), nil
	case string:
		lo, hi, _, ok := Split(v)
		if !ok {
			return Range[int64]{}, malformed
		}
		var r Range[int64]
		var err1, err2 error
		r.Min, err1 = parse(lo)
		r.Max, err2 = parse(hi)
		switch {
		case err1 != nil || err2 != nil:
			return Range[int64]{}, malformed
		case r.Min > r.Max:
			return Range[int64]{}, ErrReversed
		}
		return r, nil
	}
	return Range[int64]{}, malformed
}

// Show writes a raw setting for a message: strings quoted, numbers as is.
func Show(raw any) string {
	switch v := raw.(type) {
	case string:
		return fmt.Sprintf("%q", v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return fmt.Sprintf("%v", raw)
}
