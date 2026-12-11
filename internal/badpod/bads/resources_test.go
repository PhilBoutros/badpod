package bads

import (
	"errors"
	"testing"
	"time"

	"github.com/PhilBoutros/badpod/internal/badpod/events"
	"github.com/PhilBoutros/badpod/internal/badpod/ranges"

	"github.com/spf13/viper"
)

// fakeEnv: CPU request 500m and limit 1000m; memory request 32Mi and limit
// 64Mi. Anything else is unset, and "BAD" holds a non-number.
func fakeEnv(vars map[string]int) func(string) (int, error) {
	return func(key string) (int, error) {
		if key == "BAD" {
			return 0, errors.New("not a number")
		}
		v, ok := vars[key]
		if !ok {
			return 0, ErrEmptyEnv
		}
		return v, nil
	}
}

var podEnv = fakeEnv(map[string]int{
	BADPOD_CPU_REQUEST:    500,
	BADPOD_CPU_LIMIT:      1000,
	BADPOD_MEMORY_REQUEST: 32 << 20,
	BADPOD_MEMORY_LIMIT:   64 << 20,
})

type targetCase struct {
	name    string
	config  map[string]interface{}
	want    int64               // a single amount
	wantR   ranges.Range[int64] // or a range
	wantErr string
}

// runTargetCases runs cases against a container that has limits, so they
// don't depend on the cgroup of the machine running them.
func runTargetCases(t *testing.T, rt resourceTarget, env func(string) (int, error), cases []targetCase) {
	t.Helper()
	rt.hasLimit = func() (bool, error) { return true, nil }
	runTargetCasesAs(t, rt, env, cases)
}

func runTargetCasesAs(t *testing.T, rt resourceTarget, env func(string) (int, error), cases []targetCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rt.resolve(tc.config, env)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("got %v, want error %q", got, tc.wantErr)
				}
				if err.Error() != tc.wantErr {
					t.Fatalf("error\n got: %s\nwant: %s", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			want := ranges.Of(tc.want)
			if tc.wantR.Max > 0 {
				want = tc.wantR
			}
			if got != want {
				t.Fatalf("got %v, want %v", got, want)
			}
		})
	}
}

type cfg = map[string]interface{}

func TestCpuTarget(t *testing.T) {
	const oneOf = `"cpu", "percentCpuRequest" or "percentCpuLimit"`
	runTargetCases(t, cpuTarget, podEnv, []targetCase{
		{name: "millicores string", config: cfg{"cpu": "500m"}, want: 500},
		{name: "cores string", config: cfg{"cpu": "0.5"}, want: 500},
		{name: "cores number", config: cfg{"cpu": 0.5}, want: 500},
		{name: "whole cores number", config: cfg{"cpu": float64(2)}, want: 2000},
		{name: "whole cores int", config: cfg{"cpu": 2}, want: 2000},
		{name: "one core string", config: cfg{"cpu": "1"}, want: 1000},
		{name: "top of range", config: cfg{"cpu": "10"}, want: 10000},
		{name: "bottom of range", config: cfg{"cpu": "1m"}, want: 1},
		{name: "keys as viper sends them", config: cfg{"percentcpurequest": float64(120)}, want: 600},
		{name: "percent of request", config: cfg{"percentCpuRequest": float64(120)}, want: 600},
		{name: "percent of limit", config: cfg{"percentCpuLimit": float64(40)}, want: 400},

		{name: "no config", config: nil, wantErr: "set one of " + oneOf},
		{name: "empty config", config: cfg{}, wantErr: "set one of " + oneOf},
		{name: "two keys", config: cfg{"cpu": "1", "percentCpuLimit": 50.0},
			wantErr: "set only one of " + oneOf + `, not both "cpu" and "percentCpuLimit"`},
		{name: "three keys", config: cfg{"cpu": "1", "percentCpuLimit": 50.0, "percentCpuRequest": 50.0},
			wantErr: "set only one of " + oneOf + ", not all three"},
		{name: "old units key", config: cfg{"cpu": 500.0, "cpuunits": "M"},
			wantErr: `"cpuUnits" is no longer used: give "cpu" in Kubernetes notation, like "500m" or "1.5", or use "percentCpuRequest" or "percentCpuLimit"`},
		{name: "unknown key", config: cfg{"cpu": "1", "foo": 1.0},
			wantErr: `"foo" isn't a High CPU setting; use one of ` + oneOf},
		{name: "not a quantity", config: cfg{"cpu": "500mb"},
			wantErr: `"cpu" must be a Kubernetes CPU amount like "500m" or "1.5", or a range like "500m-1500m", got "500mb"`},
		{name: "words", config: cfg{"cpu": "abc"},
			wantErr: `"cpu" must be a Kubernetes CPU amount like "500m" or "1.5", or a range like "500m-1500m", got "abc"`},
		{name: "bool", config: cfg{"cpu": true},
			wantErr: `"cpu" must be a Kubernetes CPU amount like "500m" or "1.5", or a range like "500m-1500m", got true`},
		{name: "too much", config: cfg{"cpu": "11"},
			wantErr: `the CPU target must be between 1m and 10 CPUs, got 11 CPUs from "11"`},
		{name: "zero", config: cfg{"cpu": "0"},
			wantErr: `the CPU target must be between 1m and 10 CPUs, got 0m from "0"`},
		{name: "negative", config: cfg{"cpu": "-500m"},
			wantErr: `"cpu" must be a Kubernetes CPU amount like "500m" or "1.5", or a range like "500m-1500m", got "-500m"`},
		{name: "negative number", config: cfg{"cpu": -0.5},
			wantErr: `the CPU target must be between 1m and 10 CPUs, got -500m from -0.5`},

		{name: "range", config: cfg{"cpu": "500m-1500m"}, wantR: ranges.Range[int64]{Min: 500, Max: 1500}},
		{name: "range, mixed units and spaces", config: cfg{"cpu": "500m - 2"}, wantR: ranges.Range[int64]{Min: 500, Max: 2000}},
		{name: "range of one amount", config: cfg{"cpu": "1-1"}, want: 1000},
		{name: "range reversed", config: cfg{"cpu": "1500m-500m"},
			wantErr: `"cpu" starts above where it ends, got "1500m-500m"`},
		{name: "range malformed", config: cfg{"cpu": "500m-"},
			wantErr: `"cpu" must be a Kubernetes CPU amount like "500m" or "1.5", or a range like "500m-1500m", got "500m-"`},
		{name: "range top too much", config: cfg{"cpu": "500m-11"},
			wantErr: `the CPU target must be between 1m and 10 CPUs, got 11 CPUs from "500m-11"`},
		{name: "range bottom too little", config: cfg{"cpu": "0-1"},
			wantErr: `the CPU target must be between 1m and 10 CPUs, got 0m from "0-1"`},
		{name: "percent too much", config: cfg{"percentCpuLimit": 1200.0},
			wantErr: `the CPU target must be between 1m and 10 CPUs, got 12 CPUs from "percentCpuLimit": 1200`},
		{name: "fractional percent", config: cfg{"percentCpuLimit": 50.5},
			wantErr: `"percentCpuLimit" must be a whole number of 1 or more, got 50.5`},
		{name: "percent string", config: cfg{"percentCpuLimit": "50%"},
			wantErr: `"percentCpuLimit" must be a whole number of 1 or more, got "50%"`},
		{name: "zero percent", config: cfg{"percentCpuRequest": 0.0},
			wantErr: `"percentCpuRequest" must be a whole number of 1 or more, got 0`},
	})

	runTargetCases(t, cpuTarget, fakeEnv(nil), []targetCase{
		{name: "request not set", config: cfg{"percentCpuRequest": 50.0},
			wantErr: `"percentCpuRequest" needs the Pod's CPU request in the BADPOD_CPU_REQUEST environment variable, which isn't set`},
		{name: "limit not set", config: cfg{"percentCpuLimit": 50.0},
			wantErr: `"percentCpuLimit" needs the Pod's CPU limit in the BADPOD_CPU_LIMIT environment variable, which isn't set`},
		{name: "absolute needs no env", config: cfg{"cpu": "250m"}, want: 250},
	})

	// A container with neither a request nor a limit: the Downward API
	// passes a 0 request and the node's allocatable CPU as the limit.
	noResources := fakeEnv(map[string]int{BADPOD_CPU_REQUEST: 0, BADPOD_CPU_LIMIT: 10_000})
	unlimited := cpuTarget
	unlimited.hasLimit = func() (bool, error) { return false, nil }
	runTargetCasesAs(t, unlimited, noResources, []targetCase{
		{name: "no request", config: cfg{"percentCpuRequest": 50.0},
			wantErr: `"percentCpuRequest" needs the Pod's CPU request, and the Pod has none: set resources.requests.cpu on the container, or use "cpu" instead`},
		{name: "no limit", config: cfg{"percentCpuLimit": 50.0},
			wantErr: `"percentCpuLimit" needs the Pod's CPU limit, and the Pod has none (Kubernetes passes the node's allocatable CPU instead): set resources.limits.cpu on the container, or use "cpu" or "percentCpuRequest" instead`},
		{name: "absolute still works", config: cfg{"cpu": "250m"}, want: 250},
	})

	// When the cgroup can't be read, the limit variable is used as before.
	unknown := cpuTarget
	unknown.hasLimit = func() (bool, error) { return false, errors.New("no cgroup") }
	runTargetCasesAs(t, unknown, podEnv, []targetCase{
		{name: "cgroup unreadable", config: cfg{"percentCpuLimit": 40.0}, want: 400},
	})
}

func TestMemoryTarget(t *testing.T) {
	const oneOf = `"memory", "percentMemoryRequest" or "percentMemoryLimit"`
	runTargetCases(t, memoryTarget, podEnv, []targetCase{
		{name: "mebibytes", config: cfg{"memory": "40Mi"}, want: 40 << 20},
		{name: "megabytes", config: cfg{"memory": "64M"}, want: 64_000_000},
		{name: "fractional gibibytes", config: cfg{"memory": "1.5Gi"}, want: 3 << 29},
		{name: "plain bytes number", config: cfg{"memory": float64(41943040)}, want: 41943040},
		{name: "top of range", config: cfg{"memory": "10Gi"}, want: 10 << 30},
		{name: "bottom of range", config: cfg{"memory": "1Mi"}, want: 1 << 20},
		{name: "percent of request", config: cfg{"percentMemoryRequest": 50.0}, want: 16 << 20},
		{name: "percent of limit", config: cfg{"percentMemoryLimit": 80.0}, want: 64 << 20 * 80 / 100},
		{name: "range", config: cfg{"memory": "40Mi-1Gi"}, wantR: ranges.Range[int64]{Min: 40 << 20, Max: 1 << 30}},
		{name: "range reversed", config: cfg{"memory": "200Mi-40Mi"},
			wantErr: `"memory" starts above where it ends, got "200Mi-40Mi"`},
		{name: "range top too much", config: cfg{"memory": "40Mi-11Gi"},
			wantErr: `the memory target must be between 1Mi and 10Gi, got 11Gi from "40Mi-11Gi"`},

		{name: "none", config: cfg{}, wantErr: "set one of " + oneOf},
		{name: "old units key", config: cfg{"memory": 40.0, "memoryunits": "MB"},
			wantErr: `"memoryUnits" is no longer used: give "memory" in Kubernetes notation, like "40Mi" or "1Gi", or use "percentMemoryRequest" or "percentMemoryLimit"`},
		{name: "MB isn't Kubernetes", config: cfg{"memory": "40MB"},
			wantErr: `"memory" must be a Kubernetes memory amount like "40Mi" or "1Gi", or a range like "40Mi-200Mi", got "40MB"`},
		{name: "milli slip", config: cfg{"memory": "40m"},
			wantErr: `the memory target must be between 1Mi and 10Gi, got 1 byte from "40m" ("m" means thousandths; megabytes are "M" or "Mi")`},
		{name: "plain number is bytes", config: cfg{"memory": 40.0},
			wantErr: `the memory target must be between 1Mi and 10Gi, got 40 bytes from 40`},
		{name: "too much", config: cfg{"memory": "11Gi"},
			wantErr: `the memory target must be between 1Mi and 10Gi, got 11Gi from "11Gi"`},
		{name: "percent too much", config: cfg{"percentMemoryLimit": 100000.0},
			wantErr: `the memory target must be between 1Mi and 10Gi, got 64000Mi from "percentMemoryLimit": 100000`},
	})

	runTargetCases(t, memoryTarget, fakeEnv(map[string]int{}), []targetCase{
		{name: "limit not set", config: cfg{"percentMemoryLimit": 80.0},
			wantErr: `"percentMemoryLimit" needs the Pod's memory limit in the BADPOD_MEMORY_LIMIT environment variable, which isn't set`},
	})

	// Neither a request nor a limit; 20974882816 is Minikube's allocatable
	// memory, which the Downward API passes as the limit.
	noResources := fakeEnv(map[string]int{BADPOD_MEMORY_REQUEST: 0, BADPOD_MEMORY_LIMIT: 20974882816})
	unlimited := memoryTarget
	unlimited.hasLimit = func() (bool, error) { return false, nil }
	runTargetCasesAs(t, unlimited, noResources, []targetCase{
		{name: "no request", config: cfg{"percentMemoryRequest": 50.0},
			wantErr: `"percentMemoryRequest" needs the Pod's memory request, and the Pod has none: set resources.requests.memory on the container, or use "memory" instead`},
		{name: "no limit", config: cfg{"percentMemoryLimit": 50.0},
			wantErr: `"percentMemoryLimit" needs the Pod's memory limit, and the Pod has none (Kubernetes passes the node's allocatable memory instead): set resources.limits.memory on the container, or use "memory" or "percentMemoryRequest" instead`},
	})
}

// A config left over from before (with "cpuUnits") makes High CPU
// Misconfigured, with the hint as its message.
func TestOldCpuUnitsShowsMisconfigured(t *testing.T) {
	fakeCgroup(t, map[string]string{"cpu.stat": "usage_usec 1\n"})
	viper.Set("bads.highCpu", map[string]interface{}{
		"chance": 50, "interval": "1h", "duration": "1s",
		"config": map[string]interface{}{"cpu": 500, "cpuUnits": "M"},
	})
	hc := Bads["highCpu"]
	go hc.Go()
	hc.Configure("bads.highCpu")
	t.Cleanup(func() {
		// Chance 0 hides it again for the other tests.
		viper.Set("bads.highCpu", map[string]interface{}{"chance": 0})
		hc.Configure("bads.highCpu")
		time.Sleep(50 * time.Millisecond)
	})

	want := `"cpuUnits" is no longer used: give "cpu" in Kubernetes notation, like "500m" or "1.5", or use "percentCpuRequest" or "percentCpuLimit"`
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, b := range Snapshot() {
			if b.Name == "highCpu" && b.State == events.StateMisconfigured {
				if b.ConfigError != want {
					t.Fatalf("configError = %q", b.ConfigError)
				}
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("highCpu not misconfigured; snapshot = %+v", Snapshot())
}
