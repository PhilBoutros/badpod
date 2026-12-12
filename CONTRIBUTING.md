# Contributing to BadPod

Thanks for your interest in BadPod. This guide covers how the repository is laid out, how to build and test it, and how to try a change in a local cluster.

## Reporting bugs and suggesting changes
Use [GitHub issues](https://github.com/PhilBoutros/badpod/issues). For a bug, include the BadPod version (it's in the `hello` log line and on the dashboard), your `badpod-config.json`, and the log lines around the problem. For a larger change, such as a new bad, open an issue to discuss it before starting a pull request.

## Repository layout
```
cmd/badpod/                 BadPod entry point (main package)
cmd/dashboard/              Dashboard entry point
internal/badpod/            BadPod packages: bads, config, events, server
internal/dashboard/         Dashboard packages: hub (SSE), pods, k8s, server
web/dashboard/              Dashboard frontend (Svelte + Tailwind, embedded in the binary)
build/<app>/Dockerfile      One image per app (build context is the repo root); cross-compiles for linux/amd64 and linux/arm64
deploy/<app>/               Kubernetes manifests, as Kustomize bases
scripts/                    Development and release helpers
assets/                     Logos and other images
```
Each app follows the same pattern: `cmd/<app>`, `internal/<app>`, `build/<app>`, `deploy/<app>`.

## Building and testing
You need Go (the version in [go.mod](go.mod)) and, for the dashboard frontend, Node 24.

- Run the checks: `scripts/check.sh` runs gofmt, `go vet`, staticcheck (`go tool staticcheck`, pinned in `go.mod`), `go test -race ./...`, and `go test ./...` for the timing tests that skip themselves under `-race`.
- Run BadPod locally: `go run ./cmd/badpod` from the repo root. It listens on port 8088 and reads `badpod-config.json` from the repo root if there is one, otherwise the example config in `deploy/badpod/config/`. Put your own settings in the repo-root file: it's gitignored, so they stay out of commits.
- Run the dashboard locally: `go run ./cmd/dashboard` (port 8090, or set `DASHBOARD_PORT`). Point a local BadPod at it with `BADPOD_DASHBOARD_URL=http://localhost:8090`.
- Work on the frontend: `npm ci`, then `npm run dev` in `web/dashboard` for hot reload against a running dashboard. `npm run check` type-checks it, and `npm run build` updates the files the Go binary embeds.
- Work on the dashboard's design: `npm run mockup` in `web/dashboard`, then open `http://localhost:5173/mockup.html`. It renders the real dashboard components (`src/lib/components`, built with [Skeleton](https://www.skeleton.dev/)) with fake data from `src/mockup/fixtures.ts`, needs no backend, and reloads on save. It isn't part of the production build.

Both binaries are stamped with a version at build time from `git describe --tags --always` (for example `v1.0.2-9-g1a2b3c4-dirty`), passed as the `VERSION` build arg. `go run` shows `dev`.

## Trying a change in Minikube
These scripts are for development with [Minikube](https://minikube.sigs.k8s.io/), not for installing BadPod (see the README's [Quick start](README.md#quick-start) for that). They always use the `minikube` kubectl context, whatever your current context is.

- `scripts/deploy.sh <badpod|dashboard|all>` builds the images inside Minikube and rolls them out: it renders `deploy/<app>` with Kustomize, swaps in the local image, and for BadPod also applies its config: your repo-root `badpod-config.json` if there is one, otherwise the example from `deploy/badpod/config`. Each deploy replaces the live config, so put lasting test settings in that file rather than editing the ConfigMap. To reach BadPod on `localhost:8088` and the dashboard on `localhost:8090`, run `kubectl --context minikube -n badpod-ns port-forward svc/badpod-service 8088` and `... svc/badpod-dashboard 8090`, each in its own terminal.
- `scripts/fast-restarts.sh [2s]` shortens how long Minikube waits before restarting a crashed container (normally 10s, 20s, 40s and so on, up to 5 minutes), which helps when trying the crash bads. `minikube start` resets it, so run it again after; `--reset` restores the default.
- `scripts/scout.sh <badpod|dashboard|all>` scans the images deployed in Minikube with [Docker Scout](https://docs.docker.com/scout/). It needs the Scout CLI plugin ([releases](https://github.com/docker/scout-cli/releases)) and a `docker login` with a Docker Hub personal access token. Extra arguments go to `docker scout cves`, for example `scripts/scout.sh all --only-severity critical,high`.

If you use VS Code, `.vscode/` has tasks for these scripts and the frontend servers, and launch configurations to run BadPod and the dashboard in the debugger.

## Pull requests
- Keep each pull request to one change, with tests for new behavior.
- Run `scripts/check.sh` before pushing: it runs gofmt, `go vet`, staticcheck and the tests, as CI's `test` job does. For frontend changes, also run `npm run check` and `npm run build` in `web/dashboard`.
- Update the [README](README.md) when you change what users see: a bad's settings, the manifests or the logs.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/), for example `feat: add the Emit Telemetry bad` or `fix: race in config reload`.

CI runs the same checks as `scripts/check.sh` and govulncheck on every pull request, then builds both images for `linux/amd64` and `linux/arm64` and scans each with Docker Scout; an image with any critical vulnerability fails the build. The Dockerfiles' build stages run on the build machine's platform and cross-compile, so nothing added to them may assume it runs on the target platform.

## Releases
Releases are made by pushing a `v1.2.3` Git tag. CI then:
- builds, scans and pushes both images with the tags listed in the README's [Images and versions](README.md#images-and-versions)
- creates the GitHub release, with `badpod.yaml`, `badpod-config.yaml` and `dashboard.yaml` attached, pinned to that version (`scripts/release-manifests.sh <version> <dir>` renders the same files locally)

The manifests in `deploy/` name the newest release of the current major version, such as `pboutros/badpod:3`. Update them when the major version changes.

## License
By contributing, you agree that your contributions are licensed under the project's [Apache License 2.0](LICENSE).
