#!/usr/bin/env bash
# Build BadPod inside Minikube and roll it out to the cluster.
set -euo pipefail
cd "$(dirname "$0")/.."

# Unique tag per build so Kubernetes always rolls out the new image.
TAG="badpod:$(git rev-parse --short HEAD)-$(date +%s)"

echo "==> Building $TAG inside Minikube"
minikube image build -t "$TAG" -f build/badpod/Dockerfile .

# `minikube image build` can exit 0 when the build fails, so confirm the image
# exists before deploying a tag the cluster can't pull.
if ! minikube image ls | grep -qxF "docker.io/library/$TAG"; then
  echo "error: image $TAG was not built" >&2
  exit 1
fi

echo "==> Applying manifest"
sed "s|image: badpod:v1|image: $TAG|" deploy/badpod/badpod.yaml | kubectl apply -f -

echo "==> Waiting for rollout"
kubectl -n badpod-ns rollout status deploy/badpod-deployment --timeout=120s

echo "==> Removing old BadPod images from Minikube"
# Keep only the image just deployed. Untag by name with ctr (Minikube runs
# containerd): identical rebuilds share an image ID, and `minikube image rm`
# deletes by ID, which would also wipe the tag we just deployed.
CURRENT="docker.io/library/$TAG"
minikube ssh -- sudo ctr -n k8s.io images ls -q | tr -d '\r' \
  | grep -E '^docker\.io/library/badpod:' | grep -vxF "$CURRENT" \
  | while read -r img; do
      minikube ssh -- sudo ctr -n k8s.io images rm "$img" >/dev/null && echo "    removed $img"
    done || true
