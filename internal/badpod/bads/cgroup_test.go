package bads

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeCgroup points cgroupRoot at a temp dir holding the given files.
func fakeCgroup(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := cgroupRoot
	cgroupRoot = dir
	t.Cleanup(func() { cgroupRoot = old })
}

func TestCgroupV2(t *testing.T) {
	fakeCgroup(t, map[string]string{
		"memory.current": "6328320\n",
		"cpu.stat":       "usage_usec 1500000\nuser_usec 1000000\nsystem_usec 500000\n",
	})
	if mem, err := getCurrentMemory(); err != nil || mem != 6328320 {
		t.Fatalf("memory = %d, %v", mem, err)
	}
	if cpu, err := getCpuUsage(); err != nil || cpu != 1_500_000_000 {
		t.Fatalf("cpu = %d ns, %v; want 1.5s in ns", cpu, err)
	}
}

func TestCgroupV1(t *testing.T) {
	fakeCgroup(t, map[string]string{
		"memory/memory.usage_in_bytes": "1048576\n",
		"cpuacct/cpuacct.usage":        "2000000000\n",
	})
	if mem, err := getCurrentMemory(); err != nil || mem != 1048576 {
		t.Fatalf("memory = %d, %v", mem, err)
	}
	if cpu, err := getCpuUsage(); err != nil || cpu != 2_000_000_000 {
		t.Fatalf("cpu = %d, %v", cpu, err)
	}
}

func TestCgroupV1CombinedCPUMount(t *testing.T) {
	fakeCgroup(t, map[string]string{"cpu,cpuacct/cpuacct.usage": "42\n"})
	if cpu, err := getCpuUsage(); err != nil || cpu != 42 {
		t.Fatalf("cpu = %d, %v", cpu, err)
	}
}

func TestNoCgroupDisablesCPUAndMemoryBads(t *testing.T) {
	fakeCgroup(t, nil)

	if _, err := getCurrentMemory(); err == nil || !strings.Contains(err.Error(), "cgroup v2") || !strings.Contains(err.Error(), "cgroup v1") {
		t.Fatalf("memory error = %v", err)
	}

	// Verify fails before looking at the bads' config, so the dashboard
	// shows them as misconfigured with the reason.
	if err := Bads["highCpu"].(*highCpu).Verify(); err == nil || !strings.Contains(err.Error(), "CPU usage") {
		t.Fatalf("highCpu Verify = %v", err)
	}
	if err := Bads["highMemory"].(*highMemory).Verify(); err == nil || !strings.Contains(err.Error(), "memory usage") {
		t.Fatalf("highMemory Verify = %v", err)
	}
}

func TestCgroupLimits(t *testing.T) {
	cases := []struct {
		name           string
		files          map[string]string
		memory, cpu    bool
		memErr, cpuErr bool
	}{
		{name: "v2 limited", files: map[string]string{"memory.max": "67108864\n", "cpu.max": "100000 100000\n"}, memory: true, cpu: true},
		{name: "v2 unlimited", files: map[string]string{"memory.max": "max\n", "cpu.max": "max 100000\n"}},
		{name: "v1 limited", files: map[string]string{"memory/memory.limit_in_bytes": "67108864\n", "cpu/cpu.cfs_quota_us": "100000\n"}, memory: true, cpu: true},
		{name: "v1 unlimited", files: map[string]string{"memory/memory.limit_in_bytes": "9223372036854771712\n", "cpu/cpu.cfs_quota_us": "-1\n"}},
		{name: "v1 cpu,cpuacct", files: map[string]string{"memory/memory.limit_in_bytes": "67108864\n", "cpu,cpuacct/cpu.cfs_quota_us": "50000\n"}, memory: true, cpu: true},
		{name: "unreadable", files: map[string]string{}, memErr: true, cpuErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fakeCgroup(t, tc.files)
			mem, err := cgroupHasMemoryLimit()
			if (err != nil) != tc.memErr || (err == nil && mem != tc.memory) {
				t.Errorf("memory limit = %v, %v; want %v (error %v)", mem, err, tc.memory, tc.memErr)
			}
			cpu, err := cgroupHasCPULimit()
			if (err != nil) != tc.cpuErr || (err == nil && cpu != tc.cpu) {
				t.Errorf("CPU limit = %v, %v; want %v (error %v)", cpu, err, tc.cpu, tc.cpuErr)
			}
		})
	}
}
