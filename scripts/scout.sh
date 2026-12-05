#!/usr/bin/env bash
# Scan the images currently deployed in Minikube with Docker Scout.
#
# Usage: scripts/scout.sh <badpod|dashboard|all> [docker scout cves options]
#   e.g. scripts/scout.sh all --only-severity critical,high
#
# Needs the Scout CLI plugin and a one-time `docker login` with a Docker Hub
# personal access token. The images live in Minikube's containerd, not the
# local Docker daemon, so each one is exported to a tarball and scanned from
# there.
set -euo pipefail
cd "$(dirname "$0")/.."

NAMESPACE=badpod-ns

if ! docker scout version >/dev/null 2>&1; then
  echo "error: Docker Scout is not installed (see README: Scanning images)" >&2
  exit 1
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# scan APP DEPLOYMENT [options...]
scan() {
  local app=$1 deployment=$2
  shift 2

  local image
  image=$(kubectl --context minikube -n "$NAMESPACE" get "deploy/$deployment" \
    -o jsonpath='{.spec.template.spec.containers[0].image}')

  echo "==> [$app] Exporting $image from Minikube"
  minikube image save "$image" "$tmp/$app.tar"

  echo "==> [$app] Scanning $image"
  docker scout cves "archive://$tmp/$app.tar" "$@"
}

target=${1:-}
shift || true

status=0
case "$target" in
  badpod)    scan badpod badpod-deployment "$@" || status=$? ;;
  dashboard) scan dashboard badpod-dashboard "$@" || status=$? ;;
  all)
    scan badpod badpod-deployment "$@" || status=$?
    scan dashboard badpod-dashboard "$@" || status=$?
    ;;
  *)
    echo "usage: $0 <badpod|dashboard|all> [docker scout cves options]" >&2
    exit 2
    ;;
esac
exit "$status"
