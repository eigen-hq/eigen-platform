#!/usr/bin/env bash
# cell-remove leaves nothing (E-615), proven on a fresh Ubuntu 24.04 VM
# (Lima, local), not by cell-remove's own list: the machine is recorded
# before the installation (files, the contents of /etc, units, firewall,
# network links and addresses, users, packages, mounts, listeners), a cell
# is installed and an app volume is attached, cell-remove --purge --yes runs, and
# the machine must match its record again, once right after and once more
# after a restart (then also kernel modules, settings and AppArmor).
# What differs only by the machine's own life (logs, apt's lists, systemd's
# state) is named below with its reason; anything else fails.
#   test/vm/remove.sh [keep]   (keep: leave the VM running afterwards)
#   OPERATOR_IMAGE             the platform image to install, with digest
#                              (default: the published one of origin/main)
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
limactl=${LIMACTL:-$root/bin/lima/bin/limactl}
vm=cell-remove
log() { printf '\033[1m==> %s\033[0m\n' "$*"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
on() { "$limactl" shell --workdir / "$vm" "$@"; }
[ -x "$limactl" ] || { echo "missing $limactl, run: make lima" >&2; exit 1; }

if [ -z "${OPERATOR_IMAGE:-}" ]; then
  source "$root/deploy/versions.env"
  sha=$(git -C "$root" rev-parse origin/main)
  repo=${PLATFORM_IMAGE#ghcr.io/}
  tok=$(curl -fsS "https://ghcr.io/token?scope=repository:$repo:pull" | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])')
  digest=$(curl -fsSI -H "Authorization: Bearer $tok" -H 'Accept: application/vnd.oci.image.index.v1+json' \
    "https://ghcr.io/v2/$repo/manifests/$sha" | awk 'tolower($1) == "docker-content-digest:" {print $2}' | tr -d '\r') || true
  [ -n "$digest" ] || fail "no published image for origin/main ($sha)"
  OPERATOR_IMAGE=$PLATFORM_IMAGE:$sha@$digest
fi

"$limactl" delete -f "$vm" >/dev/null 2>&1 || true
log "a fresh VM: Ubuntu 24.04"
"$limactl" start --name="$vm" --tty=false --cpus=4 --memory=8 --disk=40 --mount-none template:ubuntu-24.04 >/dev/null
on sudo cloud-init status --wait >/dev/null || true
# Nothing changes the machine by itself while the test runs.
on sudo systemctl disable --now -q unattended-upgrades.service apt-daily.timer apt-daily-upgrade.timer
on sudo systemctl stop -q apt-daily.service apt-daily-upgrade.service 2>/dev/null || true

# The record of the machine: one file per kind in /var/tmp/record-<name>.
record=$(cat <<'EOF'
set -uo pipefail
d=/var/tmp/record-$1
rm -rf "$d" && mkdir -p "$d" && cd "$d" || exit 1
find / -xdev \( -path /proc -o -path /sys -o -path /dev -o -path /run -o -path /tmp -o -path /var/tmp \) -prune -o -print 2>/dev/null | sort >files
find /etc -xdev -type f -print0 | sort -z | xargs -0 sha256sum >etc
systemctl list-unit-files --no-legend --no-pager | awk '{print $1, $2}' | sort >units
nft list ruleset >nft 2>&1
{ iptables-save; ip6tables-save; } 2>&1 | grep -v '^#' >iptables
ip -o link | awk -F': ' '{sub(/@.*/, "", $2); print $2}' | sort >links
ip -o addr | awk '{print $2, $3, $4}' | sort >addrs
getent passwd | sort >passwd
getent group | sort >group
dpkg-query -W -f '${Package} ${Version} ${db:Status-Abbrev}\n' | sort >packages
findmnt -rn -o TARGET,FSTYPE | sort >mounts
ss -Hltun | awk '{print $1, $5}' | sort -u >listen
lsmod | awk 'NR > 1 {print $1}' | sort >modules
sort /sys/kernel/security/apparmor/profiles >apparmor
sysctl -a 2>/dev/null | grep -E '^(net\.core\.rmem_max|fs\.inotify\.|net\.ipv6\.conf\.[^.]+\.accept_ra|net\.ipv4\.ip_forward|net\.ipv6\.conf\.all\.forwarding) ' | sort >sysctl
EOF
)
take() { on sudo bash -c "$record" _ "$1"; }
# What differs by the machine's own life, not by the cell: its logs and
# journal, apt's lists and caches and dpkg's own books (packages are
# compared by name and version below), systemd's and other daemons'
# state and timestamps (fwupd's firmware list, from its own timer), the
# VM user's own files (Lima's buildkit), the shell history of the
# test's own commands, the backups useradd and
# userdel keep of the user files (the files themselves are compared), the
# login sessions of the test's commands, the random local ports the VM's
# own programs listen on after a start, and kernel modules that are no
# longer loaded (the cell can only add one). The firewall is compared rule
# by rule right after the removal: the empty chains iptables made stay
# until the restart, where all of it is compared.
noise='^[<>] /((var/log|var/cache|var/lib/apt|var/lib/dpkg|var/lib/systemd|var/lib/ubuntu-advantage|var/lib/update-notifier|var/lib/logrotate|var/lib/private|var/lib/sudo|var/lib/polkit-1|var/lib/cloud|var/backups|var/spool/rsyslog|var/lib/apport|var/crash|var/lib/snapd|var/lib/fwupd|snap)(/|$)|home/[^/]+/\.|root/\.(bash_history|lesshst|viminfo)$)|^[<>] [0-9a-f]{64}  /etc/(passwd|shadow|group|gshadow)-$|^[<>] session-[0-9]+\.scope |^[<>] tcp 127\.0\.0\.1:[0-9]{5}$'
compare() { # kinds...: differences between before and $tag
  local k out
  for k in "$@"; do
    out=$(on sudo diff "/var/tmp/record-before/$k" "/var/tmp/record-$tag/$k" | grep -E '^[<>]' | grep -Ev "$noise" |
      { case $k in modules) grep -Ev '^< ' ;; iptables) [ "$tag" != after ] && cat || grep -E '^[<>] -A ' ;; *) cat ;; esac; }) || true
    [ -z "$out" ] || { printf '%s differs:\n%s\n' "$k" "$out"; bad=1; }
  done
}

log "the machine before the cell"
take before

log "install the cell"
"$limactl" copy -r "$root/deploy" "$vm:/tmp/"
started=$(date +%s)
on sudo CELL_DOMAIN=cell.test OPERATOR_IMAGE="$OPERATOR_IMAGE" /tmp/deploy/install.sh
echo "installed in $(($(date +%s) - started))s"
on sudo rm -rf /tmp/deploy

log "an app volume attached, with data"
on sudo k3s kubectl apply -f - >/dev/null <<'EOF'
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: remove-test, namespace: default}
spec:
  accessModes: [ReadWriteOnce]
  resources: {requests: {storage: 1Gi}}
---
apiVersion: v1
kind: Pod
metadata: {name: remove-test, namespace: default}
spec:
  containers:
    - name: c
      image: busybox:1.37
      command: [sh, -c, "head -c 50000000 /dev/urandom > /data/f && sync && sleep 3600"]
      volumeMounts: [{name: d, mountPath: /data}]
  volumes: [{name: d, persistentVolumeClaim: {claimName: remove-test}}]
EOF
on sudo k3s kubectl wait pod/remove-test --for=condition=Ready --timeout=5m >/dev/null || fail "the app volume did not attach"
grep -q io.longhorn <<<"$(on sudo iscsiadm -m session)" || fail "no Longhorn session: the test would not prove that one goes"
echo "ok: attached over iSCSI"

log "cell-remove --check sees the cell"
if out=$(on sudo cell-remove --check); then fail "--check found nothing on a machine with a cell"; fi
echo "$out" | head -8

log "cell-remove --purge --yes"
started=$(date +%s)
on sudo cell-remove --purge --yes || fail "cell-remove did not end clean"
echo "removed in $(($(date +%s) - started))s"
on sh -c '! command -v cell-remove' || fail "cell-remove is still there"

log "the machine as it was"
bad=0 tag=after
take after
compare files etc units iptables links addrs passwd group packages mounts listen

log "and after a restart"
"$limactl" stop "$vm" >/dev/null
"$limactl" start "$vm" >/dev/null
tag=restarted
take restarted
compare files etc units nft iptables links addrs passwd group packages mounts listen modules apparmor sysctl
[ "$bad" = 0 ] || fail "the machine is not as it was before the cell (above)"
echo "ok: nothing of the cell is left"

[ "${1:-}" = keep ] || "$limactl" delete -f "$vm" >/dev/null
