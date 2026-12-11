package bads

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/PhilBoutros/badpod/internal/badpod/ranges"
)

// resourceTarget describes how High CPU and High Memory read their target
// from their config: exactly one of an absolute amount in Kubernetes notation
// (parsed by Kubernetes' own resource package), or a range of them, or a
// whole percent of the Pod's request or limit.
type resourceTarget struct {
	badName    string // "High CPU", for messages
	what       string // "CPU" or "memory", for messages
	amountKey  string // "cpu"
	requestKey string // "percentCpuRequest"
	limitKey   string // "percentCpuLimit"
	unitsKey   string // "cpuUnits": the old key, which gets a hint
	example    string // `"500m" or "1.5"`
	rangeEx    string // `"500m-1500m"`
	requestEnv string // environment variable holding the Pod's request
	limitEnv   string // environment variable holding the Pod's limit

	// hasLimit reports whether the container has a limit for this resource.
	// Without one, the limit environment variable holds the node's
	// allocatable amount instead, so a percent of it is refused.
	hasLimit func() (bool, error)

	// value turns a parsed amount into the target's unit (millicores or
	// bytes). The request and limit environment variables are in that unit too.
	value    func(resource.Quantity) int64
	min, max int64
	format   func(int64) string
	// hint optionally explains a likely slip for an amount that's out of range.
	hint func(raw interface{}) string
}

var cpuTarget = resourceTarget{
	badName:    "High CPU",
	what:       "CPU",
	amountKey:  "cpu",
	requestKey: "percentCpuRequest",
	limitKey:   "percentCpuLimit",
	unitsKey:   "cpuUnits",
	example:    `"500m" or "1.5"`,
	rangeEx:    `"500m-1500m"`,
	requestEnv: BADPOD_CPU_REQUEST,
	limitEnv:   BADPOD_CPU_LIMIT,
	hasLimit:   cgroupHasCPULimit,
	value:      func(q resource.Quantity) int64 { return q.MilliValue() },
	min:        1,
	max:        10_000,
	format:     formatMillicores,
}

var memoryTarget = resourceTarget{
	badName:    "High Memory",
	what:       "memory",
	amountKey:  "memory",
	requestKey: "percentMemoryRequest",
	limitKey:   "percentMemoryLimit",
	unitsKey:   "memoryUnits",
	example:    `"40Mi" or "1Gi"`,
	rangeEx:    `"40Mi-200Mi"`,
	requestEnv: BADPOD_MEMORY_REQUEST,
	limitEnv:   BADPOD_MEMORY_LIMIT,
	hasLimit:   cgroupHasMemoryLimit,
	value:      func(q resource.Quantity) int64 { return q.Value() },
	min:        1 << 20,  // 1Mi
	max:        10 << 30, // 10Gi
	format:     formatBytes,
	hint: func(raw interface{}) string {
		if s, ok := raw.(string); ok && strings.HasSuffix(s, "m") {
			return ` ("m" means thousandths; megabytes are "M" or "Mi")`
		}
		return ""
	},
}

// resolve checks the config and works out the target, a range when the
// amount is one. env reads an integer environment variable; it's only called
// when a percent key needs it.
func (rt resourceTarget) resolve(config map[string]interface{}, env func(string) (int, error)) (ranges.Range[int64], error) {
	var none ranges.Range[int64]
	// Viper delivers keys lower-case; tests may not.
	lower := make(map[string]interface{}, len(config))
	for k, v := range config {
		lower[strings.ToLower(k)] = v
	}
	keys := []string{rt.amountKey, rt.requestKey, rt.limitKey}
	oneOf := fmt.Sprintf("%q, %q or %q", rt.amountKey, rt.requestKey, rt.limitKey)

	// 1. Only known keys.
	var problems []string
	for _, k := range sortedKeys(lower) {
		switch {
		case k == strings.ToLower(rt.amountKey) || k == strings.ToLower(rt.requestKey) || k == strings.ToLower(rt.limitKey):
		case k == strings.ToLower(rt.unitsKey):
			problems = append(problems, fmt.Sprintf("%q is no longer used: give %q in Kubernetes notation, like %s, or use %q or %q",
				rt.unitsKey, rt.amountKey, rt.example, rt.requestKey, rt.limitKey))
		default:
			problems = append(problems, fmt.Sprintf("%q isn't a %s setting; use one of %s", k, rt.badName, oneOf))
		}
	}
	if len(problems) > 0 {
		return none, errors.New(strings.Join(problems, "; "))
	}

	// 2. Exactly one amount.
	var set []string
	for _, k := range keys {
		if _, ok := lower[strings.ToLower(k)]; ok {
			set = append(set, k)
		}
	}
	switch len(set) {
	case 0:
		return none, fmt.Errorf("set one of %s", oneOf)
	case 2:
		return none, fmt.Errorf("set only one of %s, not both %q and %q", oneOf, set[0], set[1])
	case 3:
		return none, fmt.Errorf("set only one of %s, not all three", oneOf)
	}
	key := set[0]
	raw := lower[strings.ToLower(key)]

	// 3 and 4. A valid value, and the request or limit when a percent needs it.
	var target ranges.Range[int64]
	var source string
	if key == rt.amountKey {
		r, err := ranges.Quantities(raw, rt.value)
		if errors.Is(err, ranges.ErrReversed) {
			return none, fmt.Errorf("%q %v, got %s", key, err, ranges.Show(raw))
		}
		if err != nil {
			return none, fmt.Errorf("%q must be a Kubernetes %s amount like %s, or a range like %s, got %s",
				key, rt.what, rt.example, rt.rangeEx, ranges.Show(raw))
		}
		target = r
		source = ranges.Show(raw)
	} else {
		pct, ok := wholePercent(raw)
		if !ok {
			return none, fmt.Errorf("%q must be a whole number of 1 or more, got %s", key, ranges.Show(raw))
		}
		envName, which := rt.requestEnv, "request"
		if key == rt.limitKey {
			envName, which = rt.limitEnv, "limit"
		}
		base, err := env(envName)
		if errors.Is(err, ErrEmptyEnv) {
			return none, fmt.Errorf("%q needs the Pod's %s %s in the %s environment variable, which isn't set", key, rt.what, which, envName)
		}
		if err != nil {
			return none, fmt.Errorf("%q needs the Pod's %s %s, but the %s environment variable couldn't be read: %v", key, rt.what, which, envName, err)
		}
		// With neither a request nor a limit, the request is 0. (A limit
		// alone makes Kubernetes default the request to it.)
		if which == "request" && base == 0 {
			return none, fmt.Errorf("%q needs the Pod's %s request, and the Pod has none: set resources.requests.%s on the container, or use %q instead",
				key, rt.what, rt.amountKey, rt.amountKey)
		}
		// Without a limit the variable holds the node's allocatable amount,
		// which the Downward API can't tell from a real limit; the cgroup can.
		// If it can't be read, go on with the variable.
		if which == "limit" && rt.hasLimit != nil {
			if limited, err := rt.hasLimit(); err == nil && !limited {
				return none, fmt.Errorf("%q needs the Pod's %s limit, and the Pod has none (Kubernetes passes the node's allocatable %s instead): set resources.limits.%s on the container, or use %q or %q instead",
					key, rt.what, rt.what, rt.amountKey, rt.amountKey, rt.requestKey)
			}
		}
		target = ranges.Of(int64(base) * pct / 100)
		source = fmt.Sprintf("%q: %d", key, pct)
	}

	// 5. A sensible amount, whichever key was used; for a range, both ends.
	for _, v := range []int64{target.Min, target.Max} {
		if v < rt.min || v > rt.max {
			hint := ""
			if rt.hint != nil && key == rt.amountKey {
				hint = rt.hint(raw)
			}
			return none, fmt.Errorf("the %s target must be between %s and %s, got %s from %s%s",
				rt.what, rt.format(rt.min), rt.format(rt.max), rt.format(v), source, hint)
		}
	}
	return target, nil
}

// wholePercent accepts a whole number of 1 or more (JSON numbers arrive as
// float64).
func wholePercent(raw interface{}) (int64, bool) {
	var f float64
	switch v := raw.(type) {
	case float64:
		f = v
	case int:
		f = float64(v)
	case int64:
		f = float64(v)
	default:
		return 0, false
	}
	if f < 1 || f != math.Trunc(f) || f > math.MaxInt32 {
		return 0, false
	}
	return int64(f), true
}

func sortedKeys(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// formatMillicores: 500 → "500m", 2000 → "2 CPUs", 1000 → "1 CPU".
func formatMillicores(m int64) string {
	switch {
	case m == 1000:
		return "1 CPU"
	case m != 0 && m%1000 == 0:
		return fmt.Sprintf("%d CPUs", m/1000)
	default:
		return fmt.Sprintf("%dm", m)
	}
}

// formatBytes: 41943040 → "40Mi", 1 → "1 byte", 1000 → "1000 bytes".
func formatBytes(b int64) string {
	s := resource.NewQuantity(b, resource.BinarySI).String()
	if strings.TrimLeft(s, "-0123456789") != "" {
		return s
	}
	if b == 1 {
		return "1 byte"
	}
	return s + " bytes"
}

// ErrEmptyEnv is getEnvInt's error for a variable that isn't set.
var ErrEmptyEnv = errors.New("empty environment variable")

// getEnvInt reads an integer environment variable, such as the Pod's CPU
// limit in BADPOD_CPU_LIMIT.
func getEnvInt(key string) (int, error) {
	e := os.Getenv(key)
	if e == "" {
		return 0, ErrEmptyEnv
	}
	return strconv.Atoi(e)
}
