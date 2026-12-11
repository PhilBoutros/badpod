package bads

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The container's own CPU and memory usage, and whether it has limits, read
// from its cgroup. Nodes use
// either cgroup v2 (one unified hierarchy, e.g. Minikube and current
// distributions) or the older cgroup v1 (one directory per controller); both
// are tried, v2 first.

// cgroupRoot is where the container's cgroup is mounted. Tests point it at a
// temporary directory.
var cgroupRoot = "/sys/fs/cgroup"

// getCurrentMemory returns the container's current memory usage in bytes.
func getCurrentMemory() (int, error) {
	v2, err2 := getFileInt(filepath.Join(cgroupRoot, "memory.current"))
	if err2 == nil {
		return v2, nil
	}
	v1, err1 := getFileInt(filepath.Join(cgroupRoot, "memory", "memory.usage_in_bytes"))
	if err1 == nil {
		return v1, nil
	}
	return 0, cgroupError("memory usage", err2, err1)
}

// getCpuUsage returns the container's total CPU time used, in nanoseconds.
func getCpuUsage() (int, error) {
	usec, err2 := readCPUStatUsage(filepath.Join(cgroupRoot, "cpu.stat"))
	if err2 == nil {
		return usec * 1000, nil
	}
	ns, err1 := getFileInt(filepath.Join(cgroupRoot, "cpuacct", "cpuacct.usage"))
	if err1 != nil {
		// Some v1 systems mount cpu and cpuacct together.
		ns, err1 = getFileInt(filepath.Join(cgroupRoot, "cpu,cpuacct", "cpuacct.usage"))
	}
	if err1 == nil {
		return ns, nil
	}
	return 0, cgroupError("CPU usage", err2, err1)
}

// readCPUStatUsage returns the usage_usec value from a cgroup v2 cpu.stat file.
func readCPUStatUsage(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if v, ok := strings.CutPrefix(s.Text(), "usage_usec "); ok {
			return strconv.Atoi(strings.TrimSpace(v))
		}
	}
	if err := s.Err(); err != nil {
		return 0, err
	}
	return 0, errors.New("no usage_usec line")
}

// cgroupHasMemoryLimit reports whether the container has a memory limit. It
// matters because, without one, the Downward API passes the node's
// allocatable memory as BADPOD_MEMORY_LIMIT.
func cgroupHasMemoryLimit() (bool, error) {
	data, err2 := os.ReadFile(filepath.Join(cgroupRoot, "memory.max"))
	if err2 == nil {
		return strings.TrimSpace(string(data)) != "max", nil
	}
	// v1 has no "max": an unlimited cgroup holds the largest page-aligned
	// int64, 9223372036854771712, so anything from 2^62 up means none.
	v1, err1 := getFileInt(filepath.Join(cgroupRoot, "memory", "memory.limit_in_bytes"))
	if err1 == nil {
		return v1 < 1<<62, nil
	}
	return false, cgroupError("memory limit", err2, err1)
}

// cgroupHasCPULimit reports whether the container has a CPU limit. Without
// one, the Downward API passes the node's allocatable CPU as BADPOD_CPU_LIMIT.
func cgroupHasCPULimit() (bool, error) {
	// v2's cpu.max is "<quota> <period>", with "max" for no quota.
	data, err2 := os.ReadFile(filepath.Join(cgroupRoot, "cpu.max"))
	if err2 == nil {
		quota, _, _ := strings.Cut(strings.TrimSpace(string(data)), " ")
		return quota != "max", nil
	}
	// v1's quota is -1 for none.
	quota, err1 := getFileInt(filepath.Join(cgroupRoot, "cpu", "cpu.cfs_quota_us"))
	if err1 != nil {
		quota, err1 = getFileInt(filepath.Join(cgroupRoot, "cpu,cpuacct", "cpu.cfs_quota_us"))
	}
	if err1 == nil {
		return quota != -1, nil
	}
	return false, cgroupError("CPU limit", err2, err1)
}

func cgroupError(what string, v2, v1 error) error {
	return fmt.Errorf("can't read the container's %s from cgroup v2 (%v) or cgroup v1 (%v)", what, v2, v1)
}

// getFileInt reads a file holding one integer, such as a cgroup counter.
func getFileInt(name string) (int, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(data)))
}
