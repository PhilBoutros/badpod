package events

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestPodNamespace(t *testing.T) {
	old := namespaceFile
	t.Cleanup(func() { namespaceFile = old })

	namespaceFile = filepath.Join(t.TempDir(), "namespace")
	if got := podNamespace(); got != "" {
		t.Fatalf("missing file: got %q, want empty", got)
	}
	if err := os.WriteFile(namespaceFile, []byte("badpod-ns\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := podNamespace(); got != "badpod-ns" {
		t.Fatalf("got %q, want badpod-ns", got)
	}
}

func TestPickIP(t *testing.T) {
	cidr := func(s string) net.Addr {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		return n
	}
	cases := []struct {
		name  string
		addrs []net.Addr
		want  string
	}{
		{"pod IPv4", []net.Addr{cidr("127.0.0.1/8"), cidr("::1/128"), cidr("10.244.0.4/24")}, "10.244.0.4"},
		{"IPv4 preferred on dual stack", []net.Addr{cidr("fd00::4/64"), cidr("10.244.0.4/24")}, "10.244.0.4"},
		{"IPv6 only", []net.Addr{cidr("127.0.0.1/8"), cidr("fe80::1/64"), cidr("fd00::4/64")}, "fd00::4"},
		{"loopback only", []net.Addr{cidr("127.0.0.1/8"), cidr("::1/128")}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pickIP(tc.addrs); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEnvOverrides(t *testing.T) {
	t.Setenv(EnvPodIP, "1.2.3.4")
	if got := envOr(EnvPodIP, podIP); got != "1.2.3.4" {
		t.Fatalf("got %q, want the override", got)
	}
	t.Setenv(EnvPodIP, "")
	if got := envOr(EnvPodIP, func() string { return "discovered" }); got != "discovered" {
		t.Fatalf("got %q, want discovered", got)
	}
}

func TestDiscoverPod(t *testing.T) {
	t.Setenv(EnvPodName, "badpod-1")
	t.Setenv(EnvNamespace, "ns")
	t.Setenv(EnvNodeName, "node-1")
	t.Setenv(EnvPodIP, "10.0.0.7")
	p := discoverPod()
	if p.Name != "badpod-1" || p.Namespace != "ns" || p.Node != "node-1" || p.IP != "10.0.0.7" || p.StartedAt.IsZero() {
		t.Fatalf("discoverPod() = %+v", p)
	}

	// Without the overrides the name is the hostname.
	t.Setenv(EnvPodName, "")
	host, _ := os.Hostname()
	if got := discoverPod().Name; got != host {
		t.Fatalf("name = %q, want the hostname %q", got, host)
	}
}
