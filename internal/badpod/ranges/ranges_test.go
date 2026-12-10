package ranges

import (
	"errors"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
)

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		in             string
		lo, hi         string
		isRange, valid bool
	}{
		{"10s", "10s", "10s", false, true},
		{" 10s ", "10s", "10s", false, true},
		{"10s-30s", "10s", "30s", true, true},
		{"10s - 30s", "10s", "30s", true, true},
		{"-5", "", "", false, false},
		{"-10-5", "", "", false, false},
		{"10s-", "", "", false, false},
		{"-", "", "", false, false},
		{"1-2-3", "", "", false, false},
		{"", "", "", false, false},
	} {
		lo, hi, isRange, ok := Split(c.in)
		if lo != c.lo || hi != c.hi || isRange != c.isRange || ok != c.valid {
			t.Errorf("Split(%q) = %q, %q, %v, %v", c.in, lo, hi, isRange, ok)
		}
	}
}

func TestDurations(t *testing.T) {
	for in, want := range map[string]Range[time.Duration]{
		"10s":        Of(10 * time.Second),
		"10s-30s":    {10 * time.Second, 30 * time.Second},
		"1m30s-2m":   {90 * time.Second, 2 * time.Minute},
		"10s-10s":    Of(10 * time.Second),
		"500ms - 1s": {500 * time.Millisecond, time.Second},
	} {
		if got, err := Durations(in); err != nil || got != want {
			t.Errorf("Durations(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []any{"soon", "10s-", "-10s", "10s-soon", "1-2-3s", 10.0, nil} {
		if _, err := Durations(in); err == nil || errors.Is(err, ErrReversed) {
			t.Errorf("Durations(%v): %v, want malformed", in, err)
		}
	}
	if _, err := Durations("30s-10s"); !errors.Is(err, ErrReversed) {
		t.Errorf("reversed: %v", err)
	}
}

func TestInts(t *testing.T) {
	for _, c := range []struct {
		in   any
		want Range[int64]
	}{
		{3.0, Of[int64](3)}, {0.0, Of[int64](0)}, {"3", Of[int64](3)}, {"1-5", Range[int64]{1, 5}},
		{" 500 - 1000 ", Range[int64]{500, 1000}}, {7, Of[int64](7)},
	} {
		if got, err := Ints(c.in); err != nil || got != c.want {
			t.Errorf("Ints(%v) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	for _, in := range []any{-5.0, "-5", "-10-5", 2.5, "2.5", "one", "1-", true, nil} {
		if _, err := Ints(in); err == nil || errors.Is(err, ErrReversed) {
			t.Errorf("Ints(%v): %v, want malformed", in, err)
		}
	}
	if _, err := Ints("5-1"); !errors.Is(err, ErrReversed) {
		t.Errorf("reversed: %v", err)
	}
}

func TestQuantities(t *testing.T) {
	milli := func(q resource.Quantity) int64 { return q.MilliValue() }
	bytes := func(q resource.Quantity) int64 { return q.Value() }
	for _, c := range []struct {
		in    any
		value func(resource.Quantity) int64
		want  Range[int64]
	}{
		{"500m", milli, Of[int64](500)},
		{1.5, milli, Of[int64](1500)},
		{"500m-1.5", milli, Range[int64]{500, 1500}},
		{"40Mi-1Gi", bytes, Range[int64]{40 << 20, 1 << 30}},
	} {
		if got, err := Quantities(c.in, c.value); err != nil || got != c.want {
			t.Errorf("Quantities(%v) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	for _, in := range []any{"lots", "-1", "40Mi-", "1-2-3", true} {
		if _, err := Quantities(in, bytes); err == nil || errors.Is(err, ErrReversed) {
			t.Errorf("Quantities(%v): %v, want malformed", in, err)
		}
	}
	if _, err := Quantities("1Gi-40Mi", bytes); !errors.Is(err, ErrReversed) {
		t.Errorf("reversed: %v", err)
	}
}

func TestPickStaysInsideAndReachesBothEnds(t *testing.T) {
	r := Range[int64]{5, 7}
	seen := map[int64]bool{}
	for range 1000 {
		v := r.Pick()
		if v < 5 || v > 7 {
			t.Fatalf("picked %d from 5-7", v)
		}
		seen[v] = true
	}
	if len(seen) != 3 {
		t.Errorf("5-7 gave only %v", seen)
	}
	if v := Of[int64](9).Pick(); v != 9 {
		t.Errorf("single value picked %d", v)
	}
}

func TestPickStep(t *testing.T) {
	r := Range[time.Duration]{10 * time.Second, 30 * time.Second}
	for range 1000 {
		d := r.PickStep(time.Millisecond)
		if d < r.Min || d > r.Max || d%time.Millisecond != 0 {
			t.Fatalf("picked %s", d)
		}
	}
	// No whole millisecond inside: the low end.
	tiny := Range[time.Duration]{1100 * time.Microsecond, 1900 * time.Microsecond}
	if d := tiny.PickStep(time.Millisecond); d != tiny.Min {
		t.Errorf("picked %s", d)
	}
}

func TestFormat(t *testing.T) {
	s := func(d time.Duration) string { return d.String() }
	if got := Of(10 * time.Second).Format(s); got != "10s" {
		t.Error(got)
	}
	if got := (Range[time.Duration]{10 * time.Second, time.Minute}).Format(s); got != "10s-1m0s" {
		t.Error(got)
	}
}
