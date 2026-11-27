package k8s

import (
	"os"
	"strings"
)

// Namespace returns the namespace this pod runs in, from its mounted service
// account, or "" when not running in a cluster.
func Namespace() string {
	b, err := os.ReadFile(serviceAccountDir + "/namespace")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
