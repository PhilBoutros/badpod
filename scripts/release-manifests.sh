#!/usr/bin/env bash
# Render the manifests a GitHub release attaches, with images pinned to one
# version. CI runs it for every v* tag; run it locally to check the output.
#
# Usage: scripts/release-manifests.sh <version> <output dir>
#   e.g. scripts/release-manifests.sh 2.3.0 dist
#
# Writes badpod.yaml (Namespace, Deployment, Service), badpod-config.yaml (the
# example config) and dashboard.yaml.
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:?usage: $0 <version> <output dir>}
out=${2:?usage: $0 <version> <output dir>}
mkdir -p "$out"

# render SOURCE FILE HEADER [IMAGE]: Kustomize SOURCE into FILE, pinning
# pboutros/IMAGE to this version.
render() {
  local source=$1 file=$2 header=$3 image=${4:-}
  {
    printf '# BadPod %s: %s\n# Rendered from %s in github.com/PhilBoutros/badpod.\n' \
      "$version" "$header" "$source"
    if [[ -n $image ]]; then
      kubectl kustomize "$source" \
        | sed "s|image: pboutros/$image:[^[:space:]]*|image: pboutros/$image:$version|"
    else
      kubectl kustomize "$source"
    fi
  } >"$out/$file"
  if [[ -n $image ]] && ! grep -qF "image: pboutros/$image:$version" "$out/$file"; then
    echo "error: $source has no pboutros/$image image to pin" >&2
    exit 1
  fi
  echo "wrote $out/$file"
}

render deploy/badpod badpod.yaml \
  "Namespace, Deployment and Service. Apply it to install or upgrade; it never changes your config." badpod
render deploy/badpod/config badpod-config.yaml \
  "the example config, as the badpod-config ConfigMap. Apply it once, when installing; after that it's yours to edit."
render deploy/dashboard dashboard.yaml \
  "the dashboard. Apply it after badpod.yaml, which creates the badpod-ns namespace." badpod-dashboard
