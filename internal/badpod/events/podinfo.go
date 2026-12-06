package events

import (
	"net"
	"os"
	"strings"
)

// namespaceFile is where Kubernetes mounts the pod's namespace along with its
// service account token. Tests point it elsewhere.
var namespaceFile = "/var/run/secrets/kubernetes.io/serviceaccount/namespace"

// envOr returns the environment variable key if set, otherwise discover().
// The variables are optional overrides; Kubernetes doesn't need to pass them.
func envOr(key string, discover func() string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return discover()
}

// podName is the pod's hostname, which Kubernetes sets to the pod name
// (unless the pod sets spec.hostname or uses the host's network).
func podName() string {
	name, _ := os.Hostname()
	return name
}

// podNamespace reads the namespace from the mounted service account, or ""
// outside a cluster (or with automountServiceAccountToken: false).
func podNamespace() string {
	b, err := os.ReadFile(namespaceFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// podIP is the container's own address: the pod IP.
func podIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	return pickIP(addrs)
}

// pickIP returns the first global unicast address, preferring IPv4 (as
// status.podIP does on dual-stack clusters), or "" if there is none.
func pickIP(addrs []net.Addr) string {
	var v6 string
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok || !ipNet.IP.IsGlobalUnicast() {
			continue
		}
		if ip4 := ipNet.IP.To4(); ip4 != nil {
			return ip4.String()
		}
		if v6 == "" {
			v6 = ipNet.IP.String()
		}
	}
	return v6
}
