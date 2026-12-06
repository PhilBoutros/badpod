package events

import (
	"net"
	"os"
	"strings"
	"time"

	"github.com/PhilBoutros/badpod/internal/version"
)

// Environment variables for the pod's details. Only the node name is needed;
// the others override what BadPod discovers for itself.
const (
	EnvPodName   = "BADPOD_NAME"      // optional override
	EnvNamespace = "BADPOD_NAMESPACE" // optional override
	EnvNodeName  = "BADPOD_NODE_NAME"
	EnvPodIP     = "BADPOD_POD_IP" // optional override
)

// PodInfo identifies the BadPod pod that sent an event.
type PodInfo struct {
	Name      string    `json:"name"`
	Namespace string    `json:"namespace,omitempty"`
	Node      string    `json:"node,omitempty"`
	IP        string    `json:"ip,omitempty"`
	Version   string    `json:"version,omitempty"`
	StartedAt time.Time `json:"startedAt,omitzero"` // BadPod process start
}

// discoverPod works out this pod's details. Name, namespace and IP are
// discovered, and the environment variables only override them. The node
// name can't be discovered without the Kubernetes API, so it comes from the
// downward API in BADPOD_NODE_NAME.
func discoverPod() PodInfo {
	return PodInfo{
		Name:      envOr(EnvPodName, podName),
		Namespace: envOr(EnvNamespace, podNamespace),
		Node:      os.Getenv(EnvNodeName),
		IP:        envOr(EnvPodIP, podIP),
		Version:   version.Version,
		StartedAt: time.Now().UTC(),
	}
}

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
