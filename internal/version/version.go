// Package version holds the build version of BadPod and the dashboard.
package version

// Version is set at build time:
//
//	go build -ldflags "-X github.com/PhilBoutros/badpod/internal/version.Version=v1.2.3"
//
// The Dockerfiles take it from the VERSION build arg, which scripts/deploy.sh
// and CI fill from `git describe --tags --always --dirty`.
var   Version = "dev"
