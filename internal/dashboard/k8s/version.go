// Package k8s reads information from the Kubernetes API server using the
// pod's mounted service account, without pulling in client-go.
package k8s

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	serviceAccountDir = "/var/run/secrets/kubernetes.io/serviceaccount"
	cacheTTL          = 10 * time.Minute
	requestTimeout    = 3 * time.Second
)

// ErrNotInCluster is returned when the process isn't running in a pod.
var ErrNotInCluster = errors.New("not running in a Kubernetes cluster")

var (
	mu       sync.Mutex
	cached   string
	cachedAt time.Time
)

// ServerVersion returns the API server's gitVersion, such as "v1.37.0".
// Every service account may read /version (through the default
// system:public-info-viewer role), so no extra RBAC is needed.
// Successful answers are cached for 10 minutes.
func ServerVersion(ctx context.Context) (string, error) {
	mu.Lock()
	defer mu.Unlock()

	if cached != "" && time.Since(cachedAt) < cacheTTL {
		return cached, nil
	}

	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return "", ErrNotInCluster
	}

	client, err := newClient()
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+net.JoinHostPort(host, port)+"/version", nil)
	if err != nil {
		return "", err
	}
	// /version doesn't require a token, but send it when one is mounted.
	if token, err := os.ReadFile(serviceAccountDir + "/token"); err == nil {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API server returned %s", resp.Status)
	}

	var body struct {
		GitVersion string `json:"gitVersion"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	if body.GitVersion == "" {
		return "", errors.New("API server returned no gitVersion")
	}

	cached, cachedAt = body.GitVersion, time.Now()
	return cached, nil
}

func newClient() (*http.Client, error) {
	ca, err := os.ReadFile(serviceAccountDir + "/ca.crt")
	if err != nil {
		return nil, fmt.Errorf("reading service account CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("service account CA contains no certificates")
	}
	return &http.Client{
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}},
	}, nil
}
