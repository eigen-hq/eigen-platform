#!/usr/bin/env bash
# Takes the cell off a machine and leaves nothing of it (E-615): Kubernetes,
# the apps' data, the cell's services, firewall rules, kernel settings,
# packages it added and its files. Functions only: node.sh writes them into
# /usr/local/sbin/cell-remove on every machine (remove_script), so a machine
# holds the way to remove the cell as long as it holds the cell. A machine
# an admin removes (E-352) runs it; a company that leaves runs it on each
# machine, the joined ones first and the server last.
#
#   cell-remove           says what it removes, asks, removes, proves it
#   cell-remove --yes     the same without asking
#   cell-remove --check   only says what of the cell is still here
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
    '/etc/systemd/system/kubepods.slice.d/50-cell-*'
}

# remove_lines prints the lines the cell added to files it shares with the
# system: "<file> <extended regex>".
remove_lines() {
  printf '%s\n' '/etc/iscsi/iscsid.conf ^node\.session\.reopen_max = 150$' '/etc/multipath.conf ^# cell: longhorn$'
}

# remove_mounts prints the mounts below the folders of k3s, Longhorn and
# the sandbox.
remove_mounts() {
  findmnt -rn -o TARGET 2>/dev/null | grep -E '^/(var/lib/(kubelet|rancher|longhorn)|run/(k3s|netns/cni-|containerd/runsc))'
}

# remove_files <path or glob> deletes what it names, but no folder that still
# has something mounted in it: deleting would go on into that, and it may be
# someone else's disk or share (E-1116). remove_leftovers names what stayed.
remove_files() {
  local p mounts
  mounts=$(findmnt -rn -o TARGET) || return 0
  # shellcheck disable=SC2086 # a glob on purpose
  for p in $1; do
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
    for f in $root$p; do [ -e "$f" ] || [ -L "$f" ] && echo "file ${f#"$root"}"; done
  done < <(remove_paths)
  # k3s links its tools into /usr/local/bin; a link left to nothing is its.
  for f in kubectl crictl ctr; do [ -L "$root/usr/local/bin/$f" ] && [ ! -e "$root/usr/local/bin/$f" ] && echo "file /usr/local/bin/$f"; done
  [ ! -L "$root/etc/apparmor.d/disable/runc" ] || echo "file /etc/apparmor.d/disable/runc"
  while read -r f re; do grep -Eq "$re" "$root$f" 2>/dev/null && echo "line in $f"; done < <(remove_lines)
  for f in rpcbind.service rpcbind.socket; do [ "$(readlink "$root/etc/systemd/system/$f" 2>/dev/null)" = /dev/null ] && echo "masked $f"; done
  [ -z "$root" ] || return 0
  # Not the units that run node.sh or this: they end by themselves.
  systemctl list-units --all --plain --no-legend 'cell-*' 'k3s*' 2>/dev/null | awk '$1 !~ /^cell-(leave|node-update)\./ {print "unit " $1}'
  nft list tables 2>/dev/null | awk '$3 ~ /^cell_(relay|conns|services)$/ {print "firewall table " $2 " " $3}'
  { iptables-save; ip6tables-save; } 2>/dev/null | grep -Eq -- '-j (KUBE-|CNI-|FLANNEL)|^:(KUBE-|CNI-|FLANNEL)' && echo "firewall rules of Kubernetes"
  ip -o link show 2>/dev/null | awk -F': ' '$2 ~ /^(cni0|flannel|kube-)/ {sub(/@.*/, "", $2); print "network link " $2}'
  remove_mounts | sed 's/^/mount /'
  remove_orphan_mount && echo "mount /run/rpc_pipefs"
  for f in /proc/[0-9]*/exe; do readlink "$f"; done 2>/dev/null | grep -Eq '^/(var/lib/rancher|usr/local/bin/k3s|usr/local/lib/cell-sandbox)' && echo "processes of k3s"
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
  if [ -x /usr/local/bin/k3s-uninstall.sh ]; then /usr/local/bin/k3s-uninstall.sh >/dev/null 2>&1
  elif [ -x /usr/local/bin/k3s-agent-uninstall.sh ]; then /usr/local/bin/k3s-agent-uninstall.sh >/dev/null 2>&1; fi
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
    DEBIAN_FRONTEND=noninteractive apt-get purge -yq $(cat "$REMOVE_PACKAGES_FILE") >/dev/null 2>&1
  fi
  # nfs-common's mount outlives its purge.
  ! remove_orphan_mount || umount /run/rpc_pipefs
  # The users those packages made (rpcbind's, nfs-common's) stay on a purge.
  [ ! -s "${REMOVE_USERS_FILE:-/nonexistent}" ] || while read -r u; do userdel "$u" >/dev/null 2>&1; done <"$REMOVE_USERS_FILE"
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

# remove_main is cell-remove.
remove_main() {
  local ask=1 role left data='' what started
  # What it needs once the files that say it are gone.
  REMOVE_IP6=$(sed -n 's/.*addr replace \([^ ]*\) dev lo.*/\1/p' /etc/systemd/system/cell-ipv6.service 2>/dev/null)
  REMOVE_PACKAGES_FILE=$(mktemp) REMOVE_USERS_FILE=$(mktemp)
  # shellcheck disable=SC2064 # the files of this run
  trap "rm -f '$REMOVE_PACKAGES_FILE' '$REMOVE_USERS_FILE'" RETURN
  sort -u /var/lib/cell/packages >"$REMOVE_PACKAGES_FILE" 2>/dev/null
  sort -u /var/lib/cell/users >"$REMOVE_USERS_FILE" 2>/dev/null
  case ${1:-} in
    --yes) ask='' ;;
    --check)
      left=$(remove_leftovers)
      if [ -z "$left" ]; then printf '\n  ✓ Nothing of the cell is on this machine\n\n'; return 0; fi
      printf '\n  On this machine, of the cell:\n    %s\n\n' "${left//$'\n'/$'\n    '}"
      return 1
      ;;
    '') ;;
    *) printf 'usage: cell-remove [--yes | --check]\n' >&2; return 2 ;;
  esac
  [ "$(id -u)" -eq 0 ] || { printf '\n  error: run as root (sudo cell-remove)\n\n' >&2; return 2; }
  role=$(remove_role)
  [ ! -d /var/lib/longhorn ] || data=$(du -sh /var/lib/longhorn 2>/dev/null | awk '{print $1}')
  what="Kubernetes (k3s)"
  [ -z "$data" ] || what+=", the apps' data ($data)"
  if [ -n "$ask" ]; then
    case $role in
      server) printf "\n  This machine is the cell's server: removing it here ends the whole cell.\n  Every app, sign-in and the mail stop for good, and the data on this\n  machine goes. Keep a complete export first (console, Backups, Take it along).\n  Joined machines: run sudo cell-remove on each of them before this one.\n" ;;
      joined) printf "\n  This machine is one of the cell's machines. To keep the data of the\n  apps on it, remove it in the console instead (Machines, Let it go): the\n  cell moves everything off first. This removes it at once.\n" ;;
      *) printf '\n  This machine runs no cell; this removes what is left of one.\n' ;;
    esac
    printf "\n  It removes    %s, the cell's services,\n                its firewall rules, settings, packages and files\n  It takes      about a minute\n\n" "$what"
    [ -t 0 ] || { printf '  Not a terminal: run sudo cell-remove --yes to remove without asking.\n\n' >&2; return 2; }
    read -r -p '  Type remove to go on: ' left
    [ "$left" = remove ] || { printf '\n  Nothing removed.\n\n'; return 1; }
  fi
  started=$SECONDS
  printf '\n  Removing the cell from this machine\n'
  remove_run
  left=$(remove_leftovers)
  if [ -n "$left" ]; then
    printf '\n  ✗ Not everything went. Still here:\n    %s\n\n  Run sudo cell-remove --yes again. What stays after that needs a person:\n  restart the machine and run sudo cell-remove --check.\n\n' "${left//$'\n'/$'\n    '}" >&2
    return 1
  fi
  printf '\n  ✓ Nothing of the cell is left on this machine (%ss)\n\n' "$((SECONDS - started))"
  printf "  Removed     %s, the cell's services, firewall\n              rules, kernel settings, packages it added and its files\n" "$what"
  printf "  Checked     files, services, firewall, network links, mounts, processes,\n              storage sessions, packages and users: none of the cell's is left\n"
  printf "  Kept        the machine's own packages and users; kernel limits the cell\n              raised and empty firewall chains go at the next restart\n"
  [ -z "${REMOVE_KEPT:-}" ] || printf "              %s: the machine's own software needs them\n" "$REMOVE_KEPT"
  printf '\n'
}

# remove_script prints cell-remove.
remove_script() {
  printf '#!/usr/bin/env bash\n# Takes the cell off this machine and leaves nothing of it (E-615), written by node.sh.\nset -uo pipefail\n'
  declare -f remove_paths remove_lines remove_purgeable remove_mounts remove_orphan_mount remove_leftovers remove_role remove_files remove_run remove_main
  printf 'remove_main "$@"\n'
}
