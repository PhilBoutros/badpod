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
#   build/APP/Dockerfile builds IMAGE. deploy/APP is rendered with Kustomize,
#   and its published image, pboutros/IMAGE:<tag>, is swapped for the local
#   build. BadPod's config is applied too: your own badpod-config.json in the
#   repo root (gitignored) if there is one, otherwise the example in
#   deploy/badpod/config.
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

  if [[ $app == badpod ]]; then
    # Config first, so a new pod never starts with the old one. The namespace
    # comes from the manifests, so make sure it exists before the ConfigMap.
    "${KUBECTL[@]}" create namespace "$NAMESPACE" --dry-run=client -o yaml \
      | "${KUBECTL[@]}" apply -f - >/dev/null
    if [[ -f badpod-config.json ]]; then
      echo "==> [$app] Applying your config, badpod-config.json"
      "${KUBECTL[@]}" -n "$NAMESPACE" create configmap badpod-config \
        --from-file=badpod-config.json --dry-run=client -o yaml \
        | "${KUBECTL[@]}" apply -f -
    else
      echo "==> [$app] Applying the example config, deploy/badpod/config"
      "${KUBECTL[@]}" apply -k deploy/badpod/config
    fi
  fi

  echo "==> [$app] Applying manifests"
  local rendered
  rendered=$("${KUBECTL[@]}" kustomize "deploy/$app" \
    | sed "s|image: pboutros/$image:[^[:space:]]*|image: $tag|")
  if ! grep -qF "image: $tag" <<<"$rendered"; then
    echo "error: deploy/$app has no pboutros/$image image to replace" >&2
    exit 1
  fi
  if [[ $app == dashboard ]]; then
    # The published manifest leaves the cluster name empty; this is Minikube.
    rendered=$(awk '{ print } /name: DASHBOARD_CLUSTER_NAME$/ {
      getline; sub(/value: .*/, "value: minikube"); print }' <<<"$rendered")
    if ! grep -A1 'name: DASHBOARD_CLUSTER_NAME$' <<<"$rendered" | grep -q 'value: minikube'; then
      echo "error: deploy/dashboard has no DASHBOARD_CLUSTER_NAME to set" >&2
      exit 1
    fi
  fi
  "${KUBECTL[@]}" apply -f - <<<"$rendered"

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
