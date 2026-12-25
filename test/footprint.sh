#!/usr/bin/env bash
# What a cell costs a machine (E-1110): this machine becomes a cell as a
# company gets it, and the test says how long that took and why, how much was
# downloaded, and what the cell uses of disk, memory and processor while
# nobody does anything. Everything goes into one JSON file.
#
#   sudo test/footprint.sh <image> <result.json>    on a fresh Ubuntu machine
#
# <image> is the platform image of this commit, by digest. SETTLE and WINDOW
# are the minutes the cell gets to come to rest and those it is watched for.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
image=${1:?usage: test/footprint.sh <image>@sha256:<digest> <result.json>}
result=${2:?usage: test/footprint.sh <image>@sha256:<digest> <result.json>}
[[ $image == *@sha256:* ]] || { echo "the image needs a digest" >&2; exit 1; }
[ "$(id -u)" -eq 0 ] || { echo "run as root" >&2; exit 1; }
work=$(mktemp -d)
used() { df -Pk /var/lib | awk 'NR == 2 {print $3}'; }
received() { awk -F'[: ]+' '$2 ~ /^(eth|ens|enp)/ {n += $3} END {print n + 0}' /proc/net/dev; }

used >"$work/disk-before"
received >"$work/net-before"
date +%s.%N >"$work/started"
CELL_DOMAIN=cell.test OPERATOR_IMAGE=$image "$root/deploy/install.sh" </dev/null |
  while IFS= read -r line; do printf '%s %s\n' "$EPOCHREALTIME" "$line"; echo "$line" >&2; done >"$work/output"
date +%s.%N >"$work/finished"
received >"$work/net-after"
used >"$work/disk-after"

export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
kubectl get events -A -o json >"$work/events"
kubectl get pods -A -o json >"$work/pods"
echo "installed; the cell gets ${SETTLE:-6} minutes to come to rest and is watched for ${WINDOW:-6}"
sleep $((${SETTLE:-6} * 60))
python3 -I "$root/test/footprint.py" "$work" $((${WINDOW:-6} * 60)) >"$result"
