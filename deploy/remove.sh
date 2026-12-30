#!/usr/bin/env bash
# Takes the cell off a machine and leaves nothing of it (E-615): Kubernetes,
# the apps' data, the cell's services, firewall rules, kernel settings,
# packages it added and its files. Functions only: node.sh writes them into
# /usr/local/sbin/cell-remove on every machine (remove_script), so a machine
# holds the way to remove the cell as long as it holds the cell. A machine
# an admin removes (E-352) runs it; a company that leaves runs it on each
# machine, the joined ones first and the server last.
#
# On the server it ends the cell one of three ways (E-1430):
#
#   cell-remove                  says what there is, asks which way, proves it
#   cell-remove --keep-data      everything stops and goes but the data, which
#                                stays on this machine: the installation
#                                command goes on with it, a newer release too
#   cell-remove --purge          the data on this machine goes as well; the
#                                backups stay at their target
#   cell-remove --purge-backups  the backups, the exports and the copies in
#                                other places go first, then all of the above
#   cell-remove --yes            with one of them: without asking. Alone it
#                                keeps the data of a server; a joined machine
#                                is no cell by itself and keeps nothing
#   cell-remove --check          only says what of the cell is still here
#   cell-remove --json           for programs, with any of these: asks nothing
#                                and ends with one line of JSON (remove_json)
#
# REMOVE_ROOT moves the files it looks at, for lib_test.sh.

# remove_paths prints the files and folders the cell puts on a machine, as
# globs: get.sh, install.sh and node.sh, k3s, Longhorn and the sandbox.
remove_paths() {
  printf '%s\n' /opt/cell /opt/cell.old '/opt/cell.*' /etc/cell /var/lib/cell '/var/log/cell-install.log*' '/run/cell-*' \
    '/etc/systemd/system/cell-*' '/usr/local/sbin/cell-*' /usr/local/lib/cell-sandbox /etc/cell-sensor /run/containerd/runsc \
    /usr/local/bin/flux '/etc/sysctl.d/90-cell-*' '/etc/modules-load.d/cell-*' /etc/apparmor.d/cell-runc \
    /var/lib/longhorn /var/lib/rancher /etc/rancher /var/lib/kubelet /run/k3s /run/flannel /var/lib/cni \
    '/usr/local/bin/k3s*' '/etc/systemd/system/k3s*' '/var/lib/cell-*' /usr/libexec/kubernetes /root/.kube/cache /.kube \
    '/etc/systemd/system/kubepods.slice.d/50-cell-*' \
    /var/log/pods /var/log/containers
}

# remove_kept prints what of remove_paths stays while the data does: the
# release with the way back to the one before, the settings, the state of
# Kubernetes, the volumes and this program. When the data goes too, only this
# program and its notes on the cell's packages and users stay, until nothing
# else is left (REMOVE_LAST): else it could not run again.
remove_kept() {
  if [ -z "${REMOVE_KEEP:-}" ]; then
    [ -z "${REMOVE_LAST:-}" ] || printf '%s\n' /usr/local/sbin/cell-remove /var/lib/cell/packages /var/lib/cell/users
    return 0
  fi
  printf '%s\n' /opt/cell '/opt/cell.*' /etc/cell /var/lib/cell /etc/rancher /var/lib/rancher/k3s/server /var/lib/rancher/k3s/storage \
    /var/lib/longhorn /usr/local/sbin/cell-remove
}

# remove_found <path> prints the path when it is there and may go. Of a
# folder that holds something that stays, it prints what lies beside that.
remove_found() {
  local p=${1#"${REMOVE_ROOT:-}"} k f
  [ -n "$p" ] || return 0
  [ -e "$1" ] || [ -L "$1" ] || return 0
  while read -r k; do
    # shellcheck disable=SC2053 # a glob on purpose
    [[ $p != $k ]] || return 0
    if [[ $k == "$p"/* ]]; then
      find "$1" -mindepth 1 -maxdepth 1 | while read -r f; do remove_found "$f"; done
      return 0
    fi
  done < <(remove_kept)
  printf '%s\n' "$1"
}

# remove_lines prints the lines the cell added to files it shares with the
# system: "<file> <extended regex>".
remove_lines() {
  printf '%s\n' '/etc/iscsi/iscsid.conf ^node\.session\.reopen_max = 150$' '/etc/multipath.conf ^# cell: longhorn$'
}

# remove_mounts prints the mounts below the folders of k3s, Longhorn and
# the sandbox. A disk of its own under what stays, stays mounted.
remove_mounts() {
  local m k
  findmnt -rn -o TARGET 2>/dev/null | grep -E '^/(var/lib/(kubelet|rancher|longhorn)|run/(k3s|netns/cni-|containerd/runsc))' | while read -r m; do
    while read -r k; do
      # shellcheck disable=SC2053 # a glob on purpose
      [[ $m != $k && $m != $k/* && $k != "$m"/* ]] || continue 2
    done < <(remove_kept)
    printf '%s\n' "$m"
  done
}

# remove_files <path or glob> deletes what it names, but no folder that still
# has something mounted in it: deleting would go on into that, and it may be
# someone else's disk or share (E-1116). remove_leftovers names what stayed.
remove_files() {
  local p mounts
  mounts=$(findmnt -rn -o TARGET) || return 0
  # shellcheck disable=SC2086 # a glob on purpose
  for p in $1; do remove_found "$p"; done | while read -r p; do
    awk -v p="$p" '$0 == p || index($0, p "/") == 1 {found = 1} END {exit !found}' <<<"$mounts" || rm -rf "$p"
  done
}

# remove_orphan_mount: nfs-common is gone, its mount of /run/rpc_pipefs is
# not.
remove_orphan_mount() {
  [ ! -e /usr/lib/systemd/system-generators/rpc-pipefs-generator ] && mountpoint -q /run/rpc_pipefs 2>/dev/null
}

# remove_leftovers prints one line for each thing of the cell still on the
# machine, nothing once it is clean. It looks at files everywhere, and with
# REMOVE_ROOT unset at the running system too.
remove_leftovers() {
  local root=${REMOVE_ROOT:-} p f re
  while read -r p; do
    # shellcheck disable=SC2086 # a glob on purpose
    for f in $root$p; do remove_found "$f"; done | while read -r f; do echo "file ${f#"$root"}"; done
  done < <(remove_paths)
  # k3s links its tools into /usr/local/bin; a link left to nothing is its.
  for f in kubectl crictl ctr; do [ -L "$root/usr/local/bin/$f" ] && [ ! -e "$root/usr/local/bin/$f" ] && echo "file /usr/local/bin/$f"; done
  [ ! -L "$root/etc/apparmor.d/disable/runc" ] || echo "file /etc/apparmor.d/disable/runc"
  while read -r f re; do grep -Eq "$re" "$root$f" 2>/dev/null && echo "line in $f"; done < <(remove_lines)
  for f in rpcbind.service rpcbind.socket; do [ "$(readlink "$root/etc/systemd/system/$f" 2>/dev/null)" = /dev/null ] && echo "masked $f"; done
  [ -z "$root" ] || return 0
  # Not the units that run node.sh or this: they end by themselves. Nor one
  # that is stopped and whose file is gone: systemd lists its name until it
  # tidies up, a moment later.
  systemctl list-units --all --plain --no-legend 'cell-*' 'k3s*' 2>/dev/null | awk '$1 !~ /^cell-(leave|node-update|end)\./ && !($2 == "not-found" && $3 == "inactive") {print "unit " $1}'
  nft list tables 2>/dev/null | awk '$3 ~ /^cell_(relay|conns|services)$/ {print "firewall table " $2 " " $3}'
  # Read to the end: with grep -q the writer dies of a closed pipe, and pipefail
  # then says there is nothing.
  { iptables-save; ip6tables-save || true; } 2>/dev/null | grep -E -- '-j (KUBE-|CNI-|FLANNEL)|^:(KUBE-|CNI-|FLANNEL)' >/dev/null && echo "firewall rules of Kubernetes"
  ip -o link show 2>/dev/null | awk -F': ' '$2 ~ /^(cni0|flannel|kube-)/ {sub(/@.*/, "", $2); print "network link " $2}'
  remove_mounts | sed 's/^/mount /'
  remove_orphan_mount && echo "mount /run/rpc_pipefs"
  [ -z "$(remove_processes)" ] || echo "processes of k3s"
  iscsiadm -m session 2>/dev/null | grep -q 'iqn.2019-10.io.longhorn' && echo "storage sessions of Longhorn"
  [ -z "${REMOVE_IP6:-}" ] || ! ip -6 addr show dev lo 2>/dev/null | grep -qF " ${REMOVE_IP6%/*}/" || echo "address $REMOVE_IP6 on lo"
  [ ! -s "${REMOVE_USERS_FILE:-/nonexistent}" ] || while read -r p; do
    getent passwd "$p" >/dev/null && echo "user $p"
  done <"$REMOVE_USERS_FILE"
  [ ! -s "${REMOVE_PACKAGES_FILE:-/nonexistent}" ] || while read -r p; do
    dpkg-query -W -f '${Status}\n' "$p" 2>/dev/null | grep -q ' installed$' && echo "package $p"
  done <"$REMOVE_PACKAGES_FILE"
  return 0
}

# remove_role says what the machine is to the cell: server, joined or none.
remove_role() {
  if [ -e /etc/systemd/system/k3s.service ] || [ -e /usr/local/bin/k3s-uninstall.sh ]; then echo server
  elif [ -e /etc/systemd/system/k3s-agent.service ] || [ -e /usr/local/bin/k3s-agent-uninstall.sh ]; then echo joined
  else echo none; fi
}

# remove_processes prints the processes that run a program of k3s or of the
# sandbox, by the program itself, also one whose file is gone already.
remove_processes() {
  local f
  for f in /proc/[0-9]*; do
    [[ $(readlink "$f/exe" 2>/dev/null) =~ ${1:-^/(var/lib/rancher|usr/local/bin/k3s|usr/local/lib/cell-sandbox)} ]] && echo "${f#/proc/}"
  done
  return 0
}

# remove_stop ends what of those still runs. k3s's own script knows only its
# own containerd's processes, not the sandbox's: one that stayed kept k3s's
# unit alive as well (found by lifecycle-test).
remove_stop() {
  local end=$((SECONDS + 20)) pids
  while pids=$(remove_processes "$@") && [ -n "$pids" ] && [ "$SECONDS" -lt "$end" ]; do
    # shellcheck disable=SC2086 # one process a word
    kill -9 $pids 2>/dev/null
    sleep 0.5
  done
}

# remove_purgeable prints the packages the cell added whose purge takes
# nothing else: one that software of the machine's own came to need stays.
remove_purgeable() {
  local p
  while read -r p; do
    apt-get -s purge "$p" 2>/dev/null | awk -v list="$REMOVE_PACKAGES_FILE" '
      BEGIN { while ((getline l <list) > 0) ours[l] = 1 }
      $1 == "Purg" || $1 == "Remv" { sub(/:.*/, "", $2); if (!($2 in ours)) other = 1 }
      END { exit other }' && echo "$p"
  done <"$REMOVE_PACKAGES_FILE"
  return 0
}

# remove_settle stops the server with nothing half written, for data that
# stays: Kubernetes first, so it starts nothing again, then every container
# but the storage's, which has to take what the others write last.
remove_settle() {
  local end=$((SECONDS + 60)) f pids storage
  storage=$(for f in /var/log/pods/longhorn-system_*; do echo "${f##*_}"; done | tr - _ | paste -sd'|')
  systemctl stop k3s >/dev/null 2>&1
  rest() {
    find /sys/fs/cgroup/kubepods* -name cgroup.procs 2>/dev/null | while read -r f; do
      tr - _ <<<"$f" | grep -Eq "pod(${storage:-none})" || cat "$f" 2>/dev/null
    done
  }
  pids=$(rest)
  # shellcheck disable=SC2086 # one process a word
  [ -z "$pids" ] || kill $pids 2>/dev/null
  while [ -n "$(rest)" ] && [ "$SECONDS" -lt "$end" ]; do sleep 1; done
  unset -f rest
  sync
  # The volumes close while their storage still answers.
  findmnt -rn -o TARGET 2>/dev/null | grep '^/var/lib/kubelet/' | sort -r | while read -r f; do timeout 20 umount "$f" 2>/dev/null; done
  sync
}

# remove_run takes everything off, in the order that keeps each step from
# hanging on the one before: the cell's own services, Kubernetes with its
# containers, mounts and network, Longhorn's sessions and data, the system's
# settings, the packages the cell added, the files.
remove_run() {
  # Not the units that run node.sh or this (E-352): they end by themselves.
  local u sid f
  for u in cell-watchdog.timer cell-watchdog.service cell-address.timer cell-address.service cell-update.timer cell-update.service cell-planned.service \
    cell-relay-guard.service cell-conn-guard.service cell-service-guard.service cell-apparmor.service cell-ipv6.service; do
    systemctl disable --now "$u" >/dev/null 2>&1
  done
  nft delete table inet cell_relay 2>/dev/null
  nft delete table inet cell_conns 2>/dev/null
  nft delete table inet cell_services 2>/dev/null
  if [ -n "${REMOVE_KEEP:-}" ]; then
    # Not its uninstall script, which deletes the data.
    remove_settle
    [ ! -x /usr/local/bin/k3s-killall.sh ] || /usr/local/bin/k3s-killall.sh >/dev/null 2>&1
    systemctl disable k3s >/dev/null 2>&1
  elif [ -x /usr/local/bin/k3s-uninstall.sh ]; then /usr/local/bin/k3s-uninstall.sh >/dev/null 2>&1
  elif [ -x /usr/local/bin/k3s-agent-uninstall.sh ]; then /usr/local/bin/k3s-agent-uninstall.sh >/dev/null 2>&1; fi
  remove_stop
  systemctl stop kubepods.slice >/dev/null 2>&1
  # Longhorn's targets died with its pods: their sessions go, so no device
  # waits for them.
  for sid in $(iscsiadm -m session 2>/dev/null | awk '/iqn\.2019-10\.io\.longhorn/ {gsub(/[][]/, "", $2); print $2}'); do
    timeout 30 iscsiadm -m session -r "$sid" -u >/dev/null 2>&1
  done
  iscsiadm -m node 2>/dev/null | awk '/iqn\.2019-10\.io\.longhorn/ {print $2}' | sort -u |
    while read -r f; do iscsiadm -m node -T "$f" -o delete >/dev/null 2>&1; done
  # AppArmor gets its own profile of runc back (node.sh name_k3s_runc).
  if [ -f /etc/apparmor.d/cell-runc ]; then
    apparmor_parser -R /etc/apparmor.d/cell-runc >/dev/null 2>&1
    rm -f /etc/apparmor.d/cell-runc
    [ ! -L /etc/apparmor.d/disable/runc ] || rm -f /etc/apparmor.d/disable/runc
    [ ! -f /etc/apparmor.d/runc ] || apparmor_parser -r /etc/apparmor.d/runc >/dev/null 2>&1
  fi
  [ -z "${REMOVE_IP6:-}" ] || ip -6 addr del "$REMOVE_IP6" dev lo 2>/dev/null
  # /etc/iscsi as it was before the cell (its settings, the machine's
  # initiator name, no records of Longhorn's targets), and iscsid too.
  if [ -d /var/lib/cell/iscsi/etc ]; then
    rm -rf /etc/iscsi && cp -a /var/lib/cell/iscsi/etc /etc/iscsi
    [ "$(cat /var/lib/cell/iscsi/enabled)" = enabled ] || systemctl disable --now iscsid.service >/dev/null 2>&1
  else
    sed -i -E '/^node\.session\.reopen_max = 150$/d' /etc/iscsi/iscsid.conf 2>/dev/null
  fi
  if grep -q '^# cell: longhorn$' /etc/multipath.conf 2>/dev/null; then
    sed -i '/^# cell: longhorn$/,/^}$/d' /etc/multipath.conf
    [ -s /etc/multipath.conf ] || rm -f /etc/multipath.conf
    ! systemctl is-active -q multipathd || systemctl restart multipathd
  fi
  for u in rpcbind.service rpcbind.socket; do
    [ "$(readlink "/etc/systemd/system/$u")" != /dev/null ] || systemctl unmask -q "$u"
  done
  if [ -s "${REMOVE_PACKAGES_FILE:-/nonexistent}" ]; then
    f=$(remove_purgeable)
    REMOVE_KEPT=$(comm -23 "$REMOVE_PACKAGES_FILE" <(echo "$f") | paste -sd' ')
    printf '%s' "${f:+$f$'\n'}" >"$REMOVE_PACKAGES_FILE"
    # shellcheck disable=SC2046 # one package a line
    DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 purge -yq $(cat "$REMOVE_PACKAGES_FILE") >/dev/null 2>&1
  fi
  # nfs-common's mount outlives its purge.
  ! remove_orphan_mount || umount /run/rpc_pipefs
  # The users those packages made (rpcbind's, nfs-common's) stay on a purge.
  [ ! -s "${REMOVE_USERS_FILE:-/nonexistent}" ] || while read -r u; do userdel "$u" >/dev/null 2>&1; done <"$REMOVE_USERS_FILE"
  # The next installation notes anew what the machine had before it.
  rm -rf /var/lib/cell/iscsi
  # Volumes on a disk of their own: unmounting it alone would leave them there.
  if [ -z "${REMOVE_KEEP:-}" ] && mountpoint -q /var/lib/longhorn 2>/dev/null; then
    rm -rf /var/lib/longhorn/replicas /var/lib/longhorn/engine-binaries /var/lib/longhorn/longhorn-disk.cfg /var/lib/longhorn/unix-domain-socket
  fi
  # What the sandbox left mounted (its empty network namespace) first.
  remove_mounts | sort -r | while read -r f; do umount -l "$f"; done
  while read -r f; do remove_files "$f"; done < <(remove_paths)
  for f in kubectl crictl ctr; do [ ! -L "/usr/local/bin/$f" ] || [ -e "/usr/local/bin/$f" ] || rm -f "/usr/local/bin/$f"; done
  # The sandbox's state folder was the only one there (sensor.yaml).
  rmdir /run/containerd /root/.kube /etc/systemd/system/kubepods.slice.d 2>/dev/null
  systemctl daemon-reload
  systemctl reset-failed >/dev/null 2>&1
  # The settings the cell raised go when the machine starts next; now it
  # reads the system's own again.
  sysctl -q --system >/dev/null 2>&1
  return 0
}

# remove_last takes what a removal needed until nothing was left. The next
# installation notes anew what the machine had before it.
remove_last() {
  REMOVE_LAST=''
  rm -f "${REMOVE_ROOT:-}/var/lib/cell/packages" "${REMOVE_ROOT:-}/var/lib/cell/users"
  [ -z "${REMOVE_KEEP:-}" ] || return 0
  rm -f "${REMOVE_ROOT:-}/usr/local/sbin/cell-remove"
  rmdir "${REMOVE_ROOT:-}/var/lib/cell" 2>/dev/null || true
}

# remove_domain prints the cell's domain, from its settings.
remove_domain() {
  { sed -n "s/^CELL_NAMES_DOMAIN=//p" /etc/cell/names.env; sed -n 's/^CELL_DOMAIN=//p' /etc/cell/install.env; } 2>/dev/null | tr -d "'\"" | grep -m1 .
}

# remove_kube asks the cell's Kubernetes, in the platform's namespace.
remove_kube() { KUBECONFIG=/etc/rancher/k3s/k3s.yaml k3s kubectl -n cell-system --request-timeout=30s "$@"; }

# remove_secret <secret> <key> prints a value of a Secret.
remove_secret() { remove_kube get secret "$1" --ignore-not-found -o "jsonpath={.data.${2//./\\.}}" | base64 -d; }

# remove_note keeps with the data what the way back needs once nothing here
# can be asked: since when it waits, the k3s that wrote it, and where the
# backups are.
remove_note() {
  # A run that goes on after one that stopped: it has asked already.
  [ -x /usr/local/bin/k3s ] || [ ! -s /etc/cell/kept ] || return 0
  local at=${REMOVE_ROOT:-}/etc/cell joined
  joined=$(remove_kube get nodes -l '!node-role.kubernetes.io/control-plane' -o 'jsonpath={.items[*].metadata.name}' 2>/dev/null)
  # An order to end it from before this moment ended with it: the cell-end pod
  # (base/node-update.yaml) reads this when the cell is back.
  date +%s >"$at/ended" &&
    printf 'SINCE=%s\nK3S=%s\nBACKUPS=%s\nJOINED=%s\nSHEET=%s\n' "$(date -u '+%F %H:%M UTC')" "$(k3s --version 2>/dev/null | awk 'NR == 1 {print $3}')" "$(remove_where)" "$joined" "$(remove_sheet)" >"$at/kept.new" &&
    sync "$at/ended" "$at/kept.new" && mv "$at/kept.new" "$at/kept" && sync "$at" && grep -q '^SINCE=.' "$at/kept"
}
# remove_where prints where the cell's backups lie, nothing without any.
remove_where() {
  local root
  root=$(remove_secret backup-target root 2>/dev/null)
  [ -z "$root" ] || printf '%s/%s\n' "$(remove_secret backup-target rclone.conf 2>/dev/null | sed -nE 's/^(endpoint|host|url) *= *//p' | head -n 1)" "$root"
}
# remove_sheet prints when the emergency sheet was last made, nothing when
# nobody ever did.
remove_sheet() { remove_kube get configmap backup-settings --ignore-not-found -o 'jsonpath={.data.sheetAt}' 2>/dev/null | cut -c1-10; }
# remove_moved is the day this cell came here from another server, "" for one
# that began here. Whoever wants to delete the old server is on the new one then.
remove_moved() { remove_kube get configmap cell-move-in --ignore-not-found -o 'jsonpath={.data.asked}' 2>/dev/null | cut -c1-10; }

# remove_key shows a person at the terminal what opens the backups: on their
# screen alone, whatever takes this program's output.
remove_key() {
  local key
  key=$(remove_secret backup-target password 2>/dev/null)
  [ -n "$key" ] || { printf '\n  The cell does not tell its key now.\n\n'; return 1; }
  printf '\n  Keep this outside the server. Whoever has it can read every backup.\n\n  Place   %s\n  Key     %s\n\n' "$(remove_where)" "$key" >/dev/tty
}
remove_noted() { sed -n "s/^$1=//p" /etc/cell/kept 2>/dev/null; }

# remove_told [reason] [words] takes back what the console ordered
# (ConfigMap cell-end, internal/api/ending.go), with why nothing came of it:
# data that stays must not start again with an order to end the cell.
remove_told() {
  local patch mode
  mode=$(remove_kube get configmap cell-end --ignore-not-found -o 'jsonpath={.data.mode}') &&
    remove_kube label node --all node-restriction.kubernetes.io/cell-end- >/dev/null || return 1
  [ -n "$mode" ] || return 0
  patch=$(python3 -c 'import json, sys; print(json.dumps({"data": {"mode": None, "due": None, "failed": sys.argv[1] or None, "raw": sys.argv[2] or None}}))' "${1:-}" "${2:-}") &&
    remove_kube patch configmap cell-end --type merge -p "$patch" >/dev/null
}

# remove_wipe runs rclone where the backup gateway did and deletes one folder
# of a storage, then looks whether it is empty: "remote:folder" of the
# configuration on stdin. A storage that keeps old versions gives them up too.
# shellcheck disable=SC2016 # it runs in the pod
remove_wipe() {
  remove_kube exec -i deploy/backup-gateway --request-timeout=0 -- sh -c '
    set -u
    conf=$(mktemp) && cat >"$conf" && export RCLONE_CONFIG="$conf" RCLONE_RETRIES=5 || exit 1
    at=$1 folder=${1#*:}
    case $folder in "" | / | . | ..  | */.. | ../* | */../*) echo "no folder: $at" >&2; exit 1 ;; esac
    old=""
    ! grep -Eq "^type *= *s3" "$conf" || old=1
    # Whether nothing is left there: a folder that is not there is empty, any
    # other error says nothing.
    none() { [ -z "$(rclone lsf -R --files-only "$@" "$at" 2>"$conf.err" | head -n 1)" ] && { [ ! -s "$conf.err" ] || grep -q "directory not found" "$conf.err"; }; }
    # Some storages know no versions and say so.
    gone() { none && { [ -z "$old" ] || none --s3-versions || grep -qi "not *implemented" "$conf.err"; }; }
    # A storage whose disk is away shows no folder either: what the cell made
    # there itself has to be there before anything counts as gone. An object
    # storage has no folders of its own.
    [ -n "$old" ] || rclone lsf --max-depth 1 "$2" >/dev/null 2>"$conf.err" || { echo "the storage does not show the folder of the backups" >&2; tail -n 1 "$conf.err" >&2; exit 1; }
    for try in 1 2 3; do
      ! gone || exit 0
      rclone purge "$at" 2>"$conf.why"
      [ -z "$old" ] || rclone backend cleanup-hidden "$at" 2>>"$conf.why"
      sleep "$try"
    done
    ! gone || exit 0
    tail -n 3 "$conf.why" "$conf.err" >&2
    exit 1' _ "$1" "$2"
}

# remove_holds <folder> says who writes to a folder of the storage whose
# rclone configuration is on stdin: ours, other, or nothing where it cannot be
# read (E-1785).
# shellcheck disable=SC2016 # it runs in the pod
remove_holds() {
  remove_kube exec -i deployment/backup-gateway -c rclone --request-timeout=150s -- sh -c '
    cat >/tmp/held.conf; RCLONE_CONFIG=/tmp/held.conf HOLD_ROOT=$1 sh /proxy/hold' _ "$1" 2>/dev/null
}

# remove_answers <domain> tells whether a cell answers at its address.
remove_answers() {
  local _
  [ -n "$1" ] || return 1
  for _ in 1 2 3; do
    [ "$(curl -sk --max-time 10 "https://api.$1/healthz" 2>/dev/null)" != ok ] || return 0
    sleep "${REMOVE_PAUSE:-5}"
  done
  return 1
}

# remove_elsewhere <domain> tells whether the cell's address leads to another
# server, while this one still runs: the naming service gave the name to it,
# or it leads to an address that is not this cell's and nothing answers there.
# One that answers may be this cell behind a proxy: that shows once it stands
# still. What cannot be asked counts as elsewhere.
remove_elsewhere() {
  local held ours at
  held=$(remove_kube get configmap cell-names-address --ignore-not-found -o 'jsonpath={.data.held}') || return 0
  [ -z "$held" ] || return 0
  at=$(getent ahosts "api.$1" 2>/dev/null | awk '{print $1}' | sort -u)
  [ -n "$at" ] || return 1
  ours=$(remove_kube get configmap cell-config -o 'jsonpath={.data}') || return 0
  ours+=" $(ip -o addr show 2>/dev/null | awk '{sub(/\/.*/, "", $4); print "\"" $4 "\""}' | paste -sd' ')"
  while read -r at; do [[ $ours != *"\"$at\""* ]] || return 1; done <<<"$at"
  ! remove_answers "$1"
}

# remove_exports <folder> <domain> prints the folders in it that hold an export
# of the cell of that domain, with the rclone configuration on stdin.
remove_exports() {
  local out
  out=$(remove_kube exec -i deploy/backup-gateway --request-timeout=0 -- sh -c '
    conf=$(mktemp) && cat >"$conf" && export RCLONE_CONFIG="$conf" || exit 1
    rclone lsf --dirs-only "target:$1" 2>"$conf.err" || grep -q "directory not found" "$conf.err" || { tail -n 3 "$conf.err" >&2; exit 1; }' _ "$1") || return 1
  set -- "$1" "$(tr '[:upper:]' '[:lower:]' <<<"${2:0:90}")"
  [ -n "$2" ] || return 0
  sed 's|/$||' <<<"$out" | while read -r out; do [[ $out != "$2"-* ]] || [[ ! ${out#"$2"-} =~ ^[0-9][0-9-]*$ ]] || echo "$out"; done
}

# remove_backups deletes what the cell keeps outside this machine: its folder
# at the backup target, its own exports beside it and its copies in other
# places. It needs the running cell, which alone has the keys, and stops the
# parts that write there first. What fails is undone and leaves the cell as it
# is; why is in REMOVE_WHY, and in REMOVE_CODE for the console.
remove_backups() {
  local root conf places name at domain folder list found ok=1
  REMOVE_CODE=stuck REMOVE_WHY="the cell on this machine does not answer, and only it has the keys to its backups"
  [ "$(remove_kube get --raw /readyz 2>/dev/null)" = ok ] || return 1
  root=$(remove_secret backup-target root) && conf=$(remove_secret backup-target rclone.conf && echo x) || return 1
  conf=${conf%x}
  [ -n "$root" ] || { REMOVE_WHY='' && return 0; }
  [ -n "$conf" ] || return 1
  list=$(remove_kube get exports.cell.internal -o 'jsonpath={range .items[*]}{.spec.folder}{"\n"}{end}') &&
    places=$(remove_kube get secret backup-places --ignore-not-found -o json | python3 -c '
import base64, json, sys
data = json.loads(sys.stdin.read() or "{}").get("data") or {}
for key, value in data.items():
    if key.endswith(".json"):
        print(key[:-5], json.loads(base64.b64decode(value))["root"])') || return 1
  domain=$(remove_domain)
  if remove_elsewhere "$domain"; then
    REMOVE_CODE=elsewhere REMOVE_WHY="${domain:-its address} leads to another server, which may be using these backups"
    return 1
  fi
  # Whoever writes there stops: the operator with its jobs, the API, and the
  # gateway itself, whose place rclone takes with the same configuration.
  REMOVE_WHY="the parts that write backups did not stop"
  trap 'remove_loud; exit 130' INT TERM
  remove_quiet || { remove_loud; return 1; }
  # A cell that moved, or came back elsewhere, goes on with these backups. Its
  # API answers while this one's is away.
  if remove_answers "$domain"; then
    REMOVE_CODE=elsewhere REMOVE_WHY="the cell $domain runs on another server now, and these are its backups"
    remove_loud
    return 1
  fi
  # Or it is off for now: the folder says who writes to it (E-1785).
  case $(remove_holds "$root" <<<"$conf") in
    ours) ;;
    other)
      REMOVE_CODE=elsewhere REMOVE_WHY="another cell goes on with these backups"
      remove_loud
      return 1
      ;;
    *)
      REMOVE_CODE=storage REMOVE_WHY="the storage does not say whether another cell goes on with these backups"
      remove_loud
      return 1
      ;;
  esac
  REMOVE_CODE=storage
  REMOVE_WHY=$({
    remove_wipe "target:$root/apps" "target:$root" <<<"$conf" || exit 1
    # Beside those it knows, the ones an earlier installation of this cell
    # left: their folders begin with its domain and end with their time.
    found=$(remove_exports "$(dirname "$root")/exports" "$domain" <<<"$conf") || exit 1
    while read -r folder; do
      [[ -z $folder ]] || [[ ! $folder =~ ^[a-z0-9][a-z0-9.-]*$ ]] || remove_wipe "target:$(dirname "$root")/exports/$folder" "target:$root" <<<"$conf" || exit 1
    done < <(sort -u <<<"$list"$'\n'"$found")
    while read -r name at; do
      [ -n "$name" ] || continue
      # A cell that came back from this copy goes on in it.
      case $(remove_secret backup-places "$name.conf" | remove_holds "$at") in
        ours) ;;
        other) continue ;;
        *) echo "the copy $name does not say whether another cell goes on in it" >&2; exit 1 ;;
      esac
      for folder in "$at/apps" "$at.removed"; do
        remove_secret backup-places "$name.conf" | remove_wipe "target:$folder" "target:$at" || exit 1
      done
    done <<<"$places"
  } 2>&1 >/dev/null </dev/null) || ok=''
  [ -n "$ok" ] || { REMOVE_WHY="the storage did not delete everything: $(tail -n 3 <<<"$REMOVE_WHY" | paste -sd' ')"; remove_loud; return 1; }
  trap - INT TERM
  REMOVE_WHY=''
}

# remove_quiet stops what writes backups, remove_loud lets it write again.
remove_quiet() {
  local end=$((SECONDS + 180)) image
  # Cut off in the middle, the watchdog lets them run again (--resume).
  mkdir -p /var/lib/cell && touch /var/lib/cell/ending && sync /var/lib/cell/ending || return 1
  remove_kube scale deployment cell-operator cell-api --replicas=0 >/dev/null || return 1
  remove_kube delete jobs -l app.kubernetes.io/name=backup-place --ignore-not-found --wait=false >/dev/null || return 1
  image=$(remove_kube get deployment backup-gateway -o 'jsonpath={.spec.template.spec.containers[0].image}') || return 1
  remove_kube patch deployment backup-gateway --type strategic -p "$(printf '{"spec":{"strategy":{"type":"Recreate","rollingUpdate":null},"template":{"spec":{"containers":[{"name":"rclone","image":"%s","command":["sleep","86400"],"args":null,"startupProbe":null,"readinessProbe":null,"livenessProbe":null}]}}}}' "$image")" >/dev/null || return 1
  while [ "$SECONDS" -lt "$end" ]; do
    [ "$(remove_kube get pods -o 'jsonpath={range .items[*]}{.metadata.labels.app\.kubernetes\.io/name}={.spec.containers[0].command[0]}={.status.phase}{"\n"}{end}' |
      grep -E '^(cell-operator|cell-api|backup-gateway|backup-place)=' | sort)" != backup-gateway=sleep=Running ] || return 0
    sleep 3
  done
  return 1
}
remove_loud() {
  trap - INT TERM
  [ "$(remove_kube get deployment backup-gateway -o 'jsonpath={.spec.template.spec.containers[0].command[0]}' 2>/dev/null)" != sleep ] ||
    remove_kube rollout undo deployment backup-gateway >/dev/null 2>&1
  remove_kube scale deployment cell-operator cell-api --replicas=1 >/dev/null 2>&1 && rm -f /var/lib/cell/ending
}

# remove_resume lets a cell run on whose removal was cut off (a power cut, a
# killed program) while its backups were being deleted. Whoever still works on
# it holds the lock.
remove_resume() {
  [ -e /var/lib/cell/ending ] || return 0
  exec 8>/run/cell-install.lock
  flock -n 8 || return 0
  [ "$(remove_kube get --raw /readyz 2>/dev/null)" = ok ] || return 1
  remove_loud && remove_told storage "the removal was cut off"
}

# remove_joined has the other machines of the cell take it off themselves, as
# one an admin removes does (cell-leave in node-update.yaml), and waits until
# they did. REMOVE_AWAY names those that did not.
remove_joined() {
  local end=$((SECONDS + 300)) others='!node-role.kubernetes.io/control-plane'
  # Those that are ready (1), or not (0).
  ready() {
    remove_kube get nodes -l "$others" -o 'jsonpath={range .items[*]}{.metadata.name}{" "}{.status.conditions[?(@.type=="Ready")].status}{"\n"}{end}' 2>/dev/null |
      awk -v want="$1" '($2 == "True") == want {print $1}' | paste -sd' '
  }
  REMOVE_AWAY=$(ready 0)
  if [ -n "$(ready 1)" ]; then
    printf '  Removing it from the other machines first: %s\n' "$(ready 1)"
    remove_kube label nodes -l "$others" --overwrite node-restriction.kubernetes.io/cell-leave=true >/dev/null
    while [ -n "$(ready 1)" ] && [ "$SECONDS" -lt "$end" ]; do sleep 5; done
    REMOVE_AWAY=$(echo "$REMOVE_AWAY $(ready 1)" | xargs)
  fi
  unset -f ready
}

# remove_ask lets a person choose what goes and prints the way: keep, purge or
# backups.
remove_ask() {
  local n
  printf '\n  What should go?\n\n' >&2
  printf '  1  Only the cell. Its data stays on this machine (recommended)\n     Everything stops. The installation command brings the cell back with all\n     its data, whenever you like, with a newer release too.\n\n' >&2
  printf '  2  The cell and the data on this machine\n     Gone for good. The backups stay at their storage: with the emergency sheet the\n     cell comes back from them on any server.\n\n' >&2
  printf '  3  Everything, the backups and exports too\n     Every app, file, account and backup is gone for good. Nobody can bring\n     anything back, and neither can we.\n\n' >&2
  read -r -p '  1, 2 or 3 [1]: ' n
  case ${n:-1} in 1) echo keep ;; 2) echo purge ;; 3) echo backups ;; *) return 1 ;; esac
}

# remove_json is cell-remove for a program (E-1871): the text goes to stderr, and
# one object to stdout. state is removed, kept (the data stays) or failed, and
# with --check clean, kept, installed or left; left names what is still here.
remove_json() {
  local a rc=0 check='' args=() text state left='' line since
  for a in "$@"; do
    [ "$a" != --check ] || check=1
    [ "$a" = --json ] || args+=("$a")
  done
  REMOVE_LEFT=''
  # Into a file, not a pipe: a reader that goes away stops nothing in the middle.
  text=$(mktemp) || return 1
  remove_main ${args[@]+"${args[@]}"} >"$text" 2>&1 </dev/null || rc=$?
  cat "$text" >&2 2>/dev/null
  since=$(remove_noted SINCE)
  while IFS= read -r line; do
    [ -z "$line" ] || left+="${left:+, }$(remove_quoted "$line")"
  done <<<"$REMOVE_LEFT"
  if [ "$rc" = 2 ] || { [ "$rc" != 0 ] && [ -z "$check" ]; }; then
    printf '{"state": "failed", "error": %s, "retry": %s, "left": [%s]}\n' \
      "$(remove_quoted "$(sed 's/^ *error: //; s/^ *✗ //' "$text")")" "$([ "$rc" = 2 ] && echo false || echo true)" "$left"
  else
    if [ -n "$since" ] && [ "$(remove_role)" = none ]; then state=kept
    elif [ -z "$check" ]; then state=removed
    elif [ "$rc" = 0 ]; then state=clean
    elif [ "$(remove_role)" != none ]; then state=installed
    else state=left; fi
    printf '{"state": "%s", "left": [%s]}\n' "$state" "$left"
  fi
  rm -f "$text"
  return "$rc"
}
# remove_quoted prints a text as a string of JSON, on one line.
remove_quoted() { printf '"%s"' "$(printf '%s' "$1" | tr -s '\n\t ' ' ' | tr -d '\000-\037' | sed 's/^ //; s/ $//; s/["\\]/\\&/g')"; }

# remove_main is cell-remove.
remove_main() {
  case " $* " in *" --json "*) remove_json "$@"; return ;; esac
  # As the installation shows them (ui.sh), which this program lives without.
  local yes=✓ no=✗
  if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then yes=$'\033[32m✓\033[0m' no=$'\033[31m✗\033[0m'; fi
  local ask=1 check='' way='' role left data='' what started word=remove a since key=''
  for a in "$@"; do
    case $a in
      --yes) ask='' ;;
      --check) check=1 ;;
      --resume) remove_resume; return ;;
      --keep-data) way+=keep ;;
      --purge) way+=purge ;;
      --purge-backups) way+=backups ;;
      *) way=wrong ;;
    esac
  done
  case $way in
    '' | keep | purge | backups) ;;
    *) printf 'usage: cell-remove [--keep-data | --purge | --purge-backups] [--yes] [--json]\n       cell-remove --check [--json]\n' >&2; return 2 ;;
  esac
  since=$(remove_noted SINCE)
  # What it needs once the files that say it are gone.
  REMOVE_IP6=$(sed -n 's/.*addr replace \([^ ]*\) dev lo.*/\1/p' /etc/systemd/system/cell-ipv6.service 2>/dev/null)
  REMOVE_PACKAGES_FILE=$(mktemp) REMOVE_USERS_FILE=$(mktemp)
  # shellcheck disable=SC2064 # the files of this run
  trap "rm -f '$REMOVE_PACKAGES_FILE' '$REMOVE_USERS_FILE'" RETURN
  sort -u /var/lib/cell/packages >"$REMOVE_PACKAGES_FILE" 2>/dev/null
  sort -u /var/lib/cell/users >"$REMOVE_USERS_FILE" 2>/dev/null
  [ "$(id -u)" -eq 0 ] || [ -n "$check" ] || { printf '\n  error: run as root (sudo cell-remove)\n\n' >&2; return 2; }
  role=$(remove_role)
  data=$(du -shc /var/lib/longhorn /var/lib/rancher/k3s/storage 2>/dev/null | awk 'END {print $1}')
  if [ -n "$check" ]; then
    REMOVE_KEEP=''
    [ -z "$since" ] || [ "$role" != none ] || {
      REMOVE_KEEP=1
      printf '\n  The cell was removed on %s and its data (%s) stays here.\n  The installation command brings it back; sudo cell-remove --purge deletes it.\n' "$since" "$data"
    }
    left=$(remove_leftovers) REMOVE_LEFT=$left
    if [ -z "$left$REMOVE_KEEP" ]; then printf "\n  $yes "'Nothing of the cell is on this machine\n\n'; return 0; fi
    [ -z "$left" ] || printf '\n  On this machine, of the cell:\n    %s\n' "${left//$'\n'/$'\n    '}"
    printf '\n'
    return 1
  fi
  case $role$way in
    joinedkeep | joinedbackups)
      printf "\n  This machine is one of the cell's machines, not its server. Leave it as it is\n  when the cell goes for a while: it comes along again with the server. To take\n  only this machine out, use the console (Machines, Let it go).\n\n" >&2
      return 2 ;;
    nonebackups)
      printf '\n  No cell runs here, and only a running cell has the keys to its backups.\n%s  Bring the cell back first, or delete them at the storage yourself.\n\n' "$(remove_noted BACKUPS | sed -n 's/^..*/  They are at &.\n/p')" >&2
      return 2 ;;
  esac
  case $role in
    server)
      if [ -n "$ask" ]; then
        printf '\n  This machine runs the cell%s. Removing it here ends the whole cell:\n  every app, the sign-in and the mail stop for everyone.\n' "$(remove_domain | sed 's/^/ /')"
        a=$(remove_moved)
        [ -z "$a" ] || printf '\n  This is the new server: the cell came here on %s. To delete the old one,\n  run this there.\n' "$a"
        [ -t 0 ] || { printf '\n  Not a terminal: say what should go, and --yes, for example\n  sudo cell-remove --keep-data --yes\n\n' >&2; return 2; }
        [ -n "$way" ] || way=$(remove_ask) || { printf '\n  Nothing removed.\n\n'; return 1; }
      fi
      way=${way:-keep} ;;
    joined) way=purge ;;
    *)
      # Data that stays is no leftover: only a word of its own deletes it.
      [ -n "$way$ask" ] || [ -z "$since" ] || way=keep
      way=${way:-purge} ;;
  esac
  REMOVE_KEEP=''
  [ "$way" != keep ] || REMOVE_KEEP=1
  if [ "$role" = none ] && [ -n "$REMOVE_KEEP" ] && [ -z "$since" ]; then
    printf '\n  No cell runs here, so there is no data to keep.\n\n'
    return 2
  fi
  what="Kubernetes (k3s)"
  [ -n "$REMOVE_KEEP" ] || [ -z "$data" ] || what+=", the apps' data ($data)"
  [ "$way" != backups ] || what+=", the backups, exports and copies"
  if [ -n "$ask" ]; then
    case $role in
      joined) printf "\n  This machine is one of the cell's machines. To keep the data of the\n  apps on it, remove it in the console instead (Machines, Let it go): the\n  cell moves everything off first. This removes it at once.\n" ;;
      none) [ -n "$since" ] || printf '\n  This machine runs no cell; this removes what is left of one.\n'
        [ -z "$since" ] || printf '\n  The cell was removed here on %s. Its data (%s) is still on this machine.\n  To bring the cell back, run the installation command instead.\n' "$since" "$data" ;;
    esac
    if [ -n "$REMOVE_KEEP" ]; then
      printf '\n  You are about to stop the cell. Nothing is lost.\n\n'
      printf '  Stops         every app, the sign-in and the mail, for everyone\n'
      printf '  Stays         all data (%s), on this machine\n' "$data"
      printf '  Comes back    with the installation command, whenever you like\n'
    elif [ "$role" != joined ] && [ -n "$data" ]; then
      word=delete
      if [ "$way" = backups ]; then
        printf '\n  You are about to delete everything, for good.\n\n'
        printf '  Gone for good every app with its files, all accounts and mail,\n                every backup, export and copy\n'
        printf '  Comes back    never. Nobody can bring it back, and neither can we\n'
      else
        printf '\n  You are about to delete the cell and its data on this machine.\n\n'
        printf '  Gone for good all data here (%s), and what people did since\n                the last backup\n' "$data"
        printf '  Stays         the backups, if the cell has any\n'
        printf '  Comes back    from the backups, with the emergency sheet\n'
        a=$(remove_noted SHEET)
        if [ "$role" = server ]; then key=$(remove_where) a=$(remove_sheet); fi
        if [ "$role" = server ] && [ "$(remove_kube get --raw /readyz 2>/dev/null)" != ok ]; then
          key=''
          printf '  Save first    the emergency sheet, if the cell has backups: their key goes with\n                this server. The cell does not answer, so whether anybody has\n                the sheet cannot be told from here\n'
        elif [ -n "$key$(remove_noted BACKUPS)" ]; then
          printf '  Save first    the emergency sheet: only it opens the backups. %s\n' "${a:+Last made $a}"
          if [ -z "$a" ]; then printf '                As far as this server knows, nobody has it\n'
          else printf '                One from before the server or the storage changed is of no use\n'; fi
          if [ -n "$key" ]; then printf '                Get it in the console, under Backups, or type key to see the key here\n'
          else printf '                To get one, bring the cell back first\n'; fi
        fi
      fi
    else
      printf '\n  It removes    %s, its services and its settings\n' "$what"
    fi
    printf '  It takes      a few minutes\n\n'
    [ -t 0 ] || { printf '  Not a terminal: add --yes to remove without asking.\n\n' >&2; return 2; }
    read -r -p "  Type $word to go on: " left
    if [ -n "$key" ] && [ "$left" = key ]; then
      remove_key || { printf '  Nothing removed.\n\n'; return 1; }
      read -r -p "  Type $word to go on: " left
    fi
    [ "$left" = "$word" ] || { printf '\n  Nothing removed.\n\n'; return 1; }
  fi
  started=$SECONDS
  printf '\n  Removing the cell from this machine\n'
  # A closed terminal stops nothing in the middle.
  trap '' HUP
  # An update or a new address would put back what goes.
  if [ "$role" = server ]; then
    systemctl stop cell-update.timer cell-address.timer cell-update.service cell-address.service >/dev/null 2>&1
    exec 8>/run/cell-install.lock
    if ! flock -n 8; then
      remove_told busy
      printf "\n  $no "'An installation runs on this machine. Nothing was removed.\n\n  Wait until it is done and run this again.\n\n' >&2
      systemctl start cell-update.timer cell-address.timer >/dev/null 2>&1
      return 1
    fi
  fi
  if [ "$way" = backups ]; then
    printf '  Deleting the backups first, which can take a while\n'
    if ! remove_backups; then
      remove_told "$REMOVE_CODE" "$REMOVE_WHY"
      systemctl start cell-update.timer cell-address.timer >/dev/null 2>&1
      printf "\n  $no "'The backups could not be deleted, so the cell and the data on this machine\n    stay: %s.\n\n  Run it again once that is solved. Or run sudo cell-remove --purge, which\n  leaves the backups alone, and delete them at the storage yourself.\n\n' "$REMOVE_WHY" >&2
      return 1
    fi
  fi
  if [ "$role" = server ] && [ -n "$REMOVE_KEEP" ]; then
    # The marker is on the disk before anything stops: a machine that goes off
    # in the middle still says what this is. A machine whose Kubernetes no
    # longer answers has no order to take back.
    if ! remove_note; then
      rm -f /etc/cell/kept
      printf "\n  $no "'There is no room to note on the disk what stays. Nothing was removed; make\n    some room and run this again.\n\n' >&2
      systemctl start cell-update.timer cell-address.timer >/dev/null 2>&1
      return 1
    fi
    if [ "$(remove_kube get --raw /readyz 2>/dev/null)" = ok ] && ! remove_told ''; then
      rm -f /etc/cell/kept
      printf "\n  $no "'Kubernetes does not take changes now. Nothing was removed; run this again.\n\n' >&2
      systemctl start cell-update.timer cell-address.timer >/dev/null 2>&1
      return 1
    fi
  fi
  a=$(remove_noted BACKUPS)
  [ -n "$a" ] || [ "$role" != server ] || a=$(remove_where)
  # A cell that ends for good ends on its other machines too; one that had
  # stopped before reaches them no more.
  REMOVE_AWAY=$(remove_noted JOINED)
  [ "$role" != server ] || [ -n "$REMOVE_KEEP" ] || remove_joined
  REMOVE_LAST=1
  remove_run
  left=$(remove_leftovers) REMOVE_LEFT=$left
  if [ -n "$left" ]; then
    printf "\n  $no "'Not everything went. Still here:\n    %s\n\n  Run sudo cell-remove %s--yes again. What stays after that needs a person:\n  restart the machine and run sudo cell-remove --check.\n\n' "${left//$'\n'/$'\n    '}" "$([ -n "$REMOVE_KEEP" ] || echo '--purge ')" >&2
    return 1
  fi
  remove_last
  if [ -n "$REMOVE_KEEP" ]; then
    printf "\n  $yes "'The cell is off this machine (%ss). Its data is still here.\n\n' "$((SECONDS - started))"
    printf '  Kept        %s of data, the settings and the accounts, in /var/lib/longhorn,\n              /var/lib/rancher, /var/lib/cell, /etc/cell, /etc/rancher and /opt/cell\n' "$data"
    printf '  Bring back  run the installation command again on this machine:\n              curl -fsSL https://get.eigen-platform.com | bash\n'
    printf '  Delete it   sudo cell-remove --purge\n\n'
    return 0
  fi
  printf "\n  $yes "'Nothing of the cell is left on this machine (%ss)\n\n' "$((SECONDS - started))"
  printf "  Removed     %s, the cell's services, firewall\n              rules, kernel settings, packages it added and its files\n" "$what"
  printf "  Checked     files, services, firewall, network links, mounts, processes,\n              storage sessions, packages and users: none of the cell's is left\n"
  printf "  Kept        the machine's own packages and users; kernel limits the cell\n              raised and empty firewall chains go at the next restart\n"
  [ -z "${REMOVE_KEPT:-}" ] || printf "              %s: the machine's own software needs them\n" "$REMOVE_KEPT"
  [ -z "$a" ] || [ "$way" = backups ] || printf '              the backups at %s\n' "$a"
  [ -z "${REMOVE_AWAY:-}" ] || printf '  To do       these machines of the cell were not reached and still hold its data:\n              run sudo cell-remove on each of them, or cancel them: %s\n' "$REMOVE_AWAY"
  printf '\n'
}

# remove_script prints cell-remove.
remove_script() {
  printf '#!/usr/bin/env bash\n# Takes the cell off this machine (E-615, E-1430), written by node.sh.\nset -uo pipefail\n'
  declare -f remove_processes remove_stop remove_paths remove_kept remove_found remove_lines remove_purgeable remove_mounts remove_orphan_mount remove_leftovers remove_role remove_files \
    remove_settle remove_run remove_last remove_domain remove_kube remove_secret remove_note remove_where remove_sheet remove_moved remove_key remove_noted remove_told remove_wipe remove_holds remove_answers remove_elsewhere remove_exports remove_backups remove_quiet remove_loud remove_resume remove_joined remove_ask remove_json remove_quoted remove_main
  printf 'remove_main "$@"\n'
}
