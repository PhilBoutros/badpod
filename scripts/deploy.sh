#!/usr/bin/env bash
# Build images inside Minikube and roll them out to the cluster.
#
# Usage: scripts/deploy.sh <badpod|dashboard|all>
#   all deploys BadPod first (its manifest creates the namespace), then the
#   dashboard.
set -euo pipefail
cd "$(dirname "$0")/.."

NAMESPACE=badpod-ns

# Always Minikube's own context, whatever kubectl's current context is: the
# images only exist inside Minikube, and deploying anywhere else (a GKE
# cluster, say) would change that cluster with images it can't pull.
KUBECTL=(kubectl --context minikube)

# Version stamped into both binaries, e.g. v1.0.2-9-g1a2b3c4-dirty.
VERSION=$(git describe --tags --always --dirty)

# deploy APP IMAGE DEPLOYMENT
#   build/APP/Dockerfile builds IMAGE; deploy/APP/*.yaml uses IMAGE:v1 as the
#   placeholder that gets replaced with the unique tag.
deploy() {
  local app=$1 image=$2 deployment=$3

  # Unique tag per build so Kubernetes always rolls out the new image.
  local tag
  tag="$image:$(git rev-parse --short HEAD)-$(date +%s)"

  echo "==> [$app] Building $tag ($VERSION) inside Minikube"
  # Minikube runs containerd, so the build goes through BuildKit's buildctl,
  # which takes build args as `--opt build-arg:NAME=value`.
  minikube image build -t "$tag" -f "build/$app/Dockerfile" \
    --build-opt="opt=build-arg:VERSION=$VERSION" .

  # `minikube image build` can exit 0 when the build fails, so confirm the
  # image exists before deploying a tag the cluster can't pull.
  if ! minikube image ls | grep -qxF "docker.io/library/$tag"; then
    echo "error: image $tag was not built" >&2
    exit 1
  fi

  echo "==> [$app] Applying manifests"
  for manifest in deploy/"$app"/*.yaml; do
    sed "s|image: $image:v1|image: $tag|" "$manifest" | "${KUBECTL[@]}" apply -f -
  done

  echo "==> [$app] Waiting for rollout"
  "${KUBECTL[@]}" -n "$NAMESPACE" rollout status "deploy/$deployment" --timeout=120s

  echo "==> [$app] Removing old $image images from Minikube"
  # Keep only the image just deployed. Untag by name with ctr (Minikube runs
  # containerd): identical rebuilds share an image ID, and `minikube image rm`
  # deletes by ID, which would also wipe the tag we just deployed.
  local current="docker.io/library/$tag"
  minikube ssh -- sudo ctr -n k8s.io images ls -q | tr -d '\r' \
    | grep -E "^docker\.io/library/$image:" | grep -vxF "$current" \
    | while read -r img; do
        minikube ssh -- sudo ctr -n k8s.io images rm "$img" >/dev/null && echo "    removed $img"
      done || true
}

case "${1:-}" in
  badpod)    deploy badpod badpod badpod-deployment ;;
  dashboard) deploy dashboard badpod-dashboard badpod-dashboard ;;
  all)
    deploy badpod badpod badpod-deployment
    deploy dashboard badpod-dashboard badpod-dashboard
    ;;
  *)
    echo "usage: $0 <badpod|dashboard|all>" >&2
    exit 2
    ;;
esac
