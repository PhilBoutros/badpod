#!/usr/bin/env bash
# Cap how long Minikube's kubelet waits before restarting a crashed container.
#
# Usage: scripts/fast-restarts.sh [PERIOD]    e.g. 2s (default), 10s, 300s
#        scripts/fast-restarts.sh --reset     back to the Kubernetes default
#
# Kubernetes normally waits 10s, 20s, 40s ... up to 5 minutes between restarts
# of a container that keeps crashing (CrashLoopBackOff). For BadPod's crash
# bads that makes demos slow. This sets the kubelet's
# crashLoopBackOff.maxContainerRestartPeriod (KubeletCrashLoopBackOffMax,
# beta and on by default since Kubernetes v1.35), which caps every wait,
# including the first.
#
# Minikube regenerates the kubelet config when the cluster starts, so run this
# again after `minikube start`.
set -euo pipefail

CONFIG=/var/lib/kubelet/config.yaml
PERIOD=${1:-2s}

if [[ $PERIOD == --reset ]]; then
  block='crashLoopBackOff: {}'
  echo "==> Restoring the default restart back-off"
elif [[ $PERIOD =~ ^[0-9]+(ms|s|m)$ ]]; then
  block="crashLoopBackOff:\n  maxContainerRestartPeriod: $PERIOD"
  echo "==> Capping the restart back-off at $PERIOD (allowed: 1s to 300s)"
else
  echo "usage: $0 [PERIOD like 2s | --reset]" >&2
  exit 2
fi

# Replace the crashLoopBackOff block, whether it's `{}` or an earlier setting
# from this script, keep a backup, and restart the kubelet. Running containers
# keep running; only the node agent restarts.
minikube ssh -- "set -e
  sudo cp -n $CONFIG $CONFIG.orig
  sudo sed -i -e '/^  maxContainerRestartPeriod:/d' -e 's/^crashLoopBackOff:.*$/$block/' $CONFIG
  sudo systemctl restart kubelet
  sleep 2
  systemctl is-active kubelet
  sudo grep -A1 '^crashLoopBackOff' $CONFIG"
