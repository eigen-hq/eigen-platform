#!/usr/bin/env bash
# Prepares an Ubuntu LTS machine and starts k3s on it: as the cell's server
# (install.sh) or as one more machine of a cell (the join command from the
# console, which the API builds from this file, E-44). Run as root.
# Idempotent: a second run with the same settings changes nothing.
#
#   K3S_VERSION        k3s release (versions.env)
#   K3S_INSTALL_SHA256, K3S_SHA256_AMD64, K3S_SHA256_ARM64
#                      its pinned install script and binaries (versions.env)
#   GVISOR_VERSION, GVISOR_SHA256_AMD64, GVISOR_SHA256_ARM64
#                      the pinned sandbox of people's own apps (versions.env)
#   CELL_STORAGE       longhorn (default) | local-path
#   CELL_NODE_IP       address of this machine in the network of the cell's
#                      machines, one of its own (default: the source address
#                      of the route to the server, on the server the default
#                      route). Machines talk only there (E-57).
#   CELL_INGRESS_IP    on the server: the cell's address, where it takes 80,
#                      443, 3478 and udp/41478 (default: CELL_NODE_IP, E-53)
#   CELL_INGRESS_IP6   on the server: the cell's IPv6 address, where it takes
#                      them too (install.sh; empty while it has none, E-435)
#   CELL_JOIN_SERVER   the server's address; set, this machine joins as agent
#   CELL_JOIN_TOKEN    join token (k3s secure format), with CELL_JOIN_SERVER
#   CELL_IPV6          1 (default on a first install): the cell runs IPv6 too,
#                      also before its machines have an IPv6 address; 0 on a
#                      first install keeps the cell on IPv4 for good. A
#                      joining machine gets it from the join script (E-435)
#
# Without them on a machine that joined, it updates that machine with the
# settings of its join: the platform runs it there on every update (E-213).
set -euo pipefail
# The join script carries ui.sh in front of this file.
# shellcheck source=ui.sh
declare -F step >/dev/null || { source "$(dirname "${BASH_SOURCE[0]}")/ui.sh" && source "$(dirname "${BASH_SOURCE[0]}")/words.sh"; }
# And remove.sh, the way to take the cell off this machine again (E-615).
# shellcheck source=remove.sh
declare -F remove_script >/dev/null || source "$(dirname "${BASH_SOURCE[0]}")/remove.sh"
[ "$(id -u)" -eq 0 ] || refuse "run as root (sudo)"
# The machine's watchdog leaves k3s alone while this runs (watchdog_run).
echo $$ >/run/cell-node.updating
: "${K3S_VERSION:?K3S_VERSION must be set}" "${K3S_INSTALL_SHA256:?K3S_INSTALL_SHA256 must be set}" \
  "${K3S_SHA256_AMD64:?K3S_SHA256_AMD64 must be set}" "${K3S_SHA256_ARM64:?K3S_SHA256_ARM64 must be set}" \
  "${GVISOR_VERSION:?GVISOR_VERSION must be set}" "${GVISOR_SHA256_AMD64:?GVISOR_SHA256_AMD64 must be set}" "${GVISOR_SHA256_ARM64:?GVISOR_SHA256_ARM64 must be set}"
CELL_STORAGE=${CELL_STORAGE:-longhorn}
# join_settings <env file> <config> prints the server, key and address a
# machine joined with: k3s keeps the first two in its service's environment
# (its install script writes them again from what it gets), node.sh wrote the
# address. A new address would move the machine in the cell's network.
join_settings() {
  local K3S_URL='' K3S_TOKEN='' server
  # shellcheck source=/dev/null
  . "$1"
  [ -n "$K3S_URL" ] && [ -n "$K3S_TOKEN" ] || return 1
  server=${K3S_URL#https://}
  printf '%s %s %s\n' "${server%:*}" "$K3S_TOKEN" "$(awk '$1 == "node-ip:" {print $2}' "$2" 2>/dev/null)"
}
role=server joining=""
if [ -n "${CELL_JOIN_SERVER:-}" ]; then
  : "${CELL_JOIN_TOKEN:?CELL_JOIN_TOKEN must be set to join}"
  role=agent joining=1
elif [ -f /etc/systemd/system/k3s-agent.service.env ]; then
  settings=$(join_settings /etc/systemd/system/k3s-agent.service.env /etc/rancher/k3s/config.yaml) ||
    die "this machine joined, but k3s-agent.service.env lacks K3S_URL or K3S_TOKEN"
  read -r CELL_JOIN_SERVER CELL_JOIN_TOKEN joined_ip <<<"$settings"
  CELL_NODE_IP=${CELL_NODE_IP:-${joined_ip%%,*}}
  role=agent
fi
CELL_NODE_IP=${CELL_NODE_IP:-$(ip -4 route get "${CELL_JOIN_SERVER:-1.1.1.1}" | awk '{for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1)}')}
[ -n "$CELL_NODE_IP" ] || die "found no address of this machine: set CELL_NODE_IP=<address>"
CELL_INGRESS_IP=${CELL_INGRESS_IP:-$CELL_NODE_IP}
# node_iface prints the interface that holds an address (ip -o -4 addr on
# stdin). Flannel takes the default route's interface unless told, so
# WireGuard would leave through the public one (E-57).
node_iface() { awk -v ip="$1" '{split($4, a, "/"); if (a[1] == ip) {print $2; exit}}'; }
iface=$(ip -o -4 addr show | node_iface "$CELL_NODE_IP")
[ -n "$iface" ] || refuse "$CELL_NODE_IP is not an address of this machine (CELL_NODE_IP)"

# The cell runs IPv6 from its install on (E-432, E-435), also on a machine
# without an IPv6 address: k3s takes it on later only with the whole cell
# stopped, and an office line may get IPv6 any day. Each machine's IPv6 node
# address is fixed, fd44:: and its IPv4 node address, on its loopback (k3s needs one of
# each family): it never changes when the machine's own IPv6 address comes,
# goes or moves to another prefix, so k3s never needs a restart for it. The
# machines still talk over IPv4 (E-57); pods get addresses of both families
# and leave through the machine's own IPv6 address once it has one. A rerun
# keeps what this machine's k3s config says, a joining machine what the
# join script says.
config=/etc/rancher/k3s/config.yaml
# node_ip6 <IPv4 node address> prints the machine's IPv6 node address
# (cellv1.NodeRange6).
node_ip6() { local a b c d; IFS=. read -r a b c d <<<"$1"; printf 'fd44::%x:%x\n' $((a * 256 + b)) $((c * 256 + d)); }
# had_ipv6 <config> says whether k3s here was set up with IPv6: its
# node-ip holds two addresses.
had_ipv6() { awk '$1 == "node-ip:" && $2 ~ /,/ {f = 1} END {exit !f}' "$1" 2>/dev/null; }
if [ -f "$config" ]; then
  ipv6=0
  if had_ipv6 "$config"; then ipv6=1; fi
elif [ "$role" = agent ]; then
  ipv6=${CELL_IPV6:-0}
else
  ipv6=${CELL_IPV6:-1}
fi
[ "$ipv6" = 0 ] || [ "$ipv6" = 1 ] || refuse "CELL_IPV6 is 1 (the cell runs IPv6 too) or 0 (IPv4 only, for good), not $ipv6"
node_ip6=""
if [ "$ipv6" = 1 ]; then
  node_ip6=$(node_ip6 "$CELL_NODE_IP")
  # Without IPv6 in the kernel k3s fails deep inside its network.
  off="CELL_IPV6=0 on a first install keeps the cell on IPv4, for good"
  [ "$role" = server ] || off="this machine cannot join this cell without it"
  [ -d /proc/sys/net/ipv6 ] ||
    refuse "IPv6 is switched off in this machine's kernel (ipv6.disable=1 in its boot settings). The cell runs IPv6 inside, also without an IPv6 address: remove ipv6.disable=1 from GRUB_CMDLINE_LINUX in /etc/default/grub, run update-grub, restart the machine and run this again ($off)"
  for dev in all lo "$iface"; do
    [ "$(sysctl -n "net/ipv6/conf/$dev/disable_ipv6" 2>/dev/null)" != 1 ] ||
      refuse "IPv6 is switched off on this machine (net.ipv6.conf.$dev.disable_ipv6 = 1). The cell runs IPv6 inside, also without an IPv6 address: remove that setting from /etc/sysctl.conf or /etc/sysctl.d, run sysctl --system and run this again ($off)"
  done
fi

# Joining: this script is all that runs, so it keeps its own log.
if [ -n "$joining" ] && [ -z "${CELL_UI_LOG:-}" ]; then
  ui '\n  %sJoining this machine to the cell%s %s%s%s\n\n' "$ui_bold" "$ui_off" "$ui_dim" "$K3S_VERSION" "$ui_off"
  ui_start /var/log/cell-install.log
  joined=1
fi

# Preflight on a first install or first join (E-354): what the machine has
# against what the cell needs, said up front instead of a failure deep in
# k3s or Longhorn. Total memory, not free: a running cell uses its own.
# The limits sit a little under the sizes the docs name, as an "8 GB" machine
# reports less than 8 GiB. Updates skip it: k3s is installed by then.
# os_untested prints the name of an OS (os-release on stdin) that is not
# tested; mem_short and disk_short print what a machine has (meminfo, or
# df -Pk, on stdin) when it is under the given MiB or GB.
os_untested() {
  local ID='' VERSION_ID='' PRETTY_NAME=''
  # shellcheck source=/dev/null
  . /dev/stdin
  case "$ID $VERSION_ID" in "ubuntu 24.04" | "ubuntu 26.04") ;; *) printf '%s' "${PRETTY_NAME:-unknown}" ;; esac
}
mem_short() { awk -v min="$1" '$1 == "MemTotal:" && $2 / 1024 < min {printf "%.1f GB", $2 / 1048576}'; }
disk_short() { awk -v min="$1" 'END {if ($4 / 1048576 < min) printf "%.0f GB", $4 / 1048576}'; }
# A cell that comes back to the data it left here had its check, and most of
# the room it needs is its own already (E-1430).
if [ ! -e /etc/systemd/system/k3s.service ] && [ ! -e /etc/systemd/system/k3s-agent.service ] && [ ! -e /etc/cell/kept ]; then
  step "Checking the machine"
  if [ -n "$joining" ]; then min_mem=1800 need_mem="2 GB" min_disk=15
  else min_mem=7400 need_mem="8 GB" min_disk=30; fi
  for tool in apt-get dpkg systemctl; do
    command -v "$tool" >/dev/null && continue
    refuse "this machine has no $tool: the cell runs on Ubuntu 24.04 LTS (also tested: 26.04) or Debian. Create the machine again with Ubuntu 24.04"
  done
  [ -d /run/systemd/system ] || refuse "this machine does not run systemd: create it again with Ubuntu 24.04 LTS"
  untested=$(os_untested </etc/os-release)
  [ -z "$untested" ] || note "$untested is not tested: Ubuntu 24.04 LTS and 26.04 are. It should work on Ubuntu 22.04 and Debian 12 or 13; if the install fails, create the machine with Ubuntu 24.04"
  found=$(mem_short "$min_mem" </proc/meminfo)
  [ -z "$found" ] || refuse "this machine has $found of memory, the cell needs at least $need_mem. Choose a bigger one at your hoster, or add memory"
  found=$(df -Pk /var/lib | disk_short "$min_disk")
  [ -z "$found" ] || refuse "this machine has $found free on its disk, the cell needs at least $min_disk GB. Choose one with a bigger disk at your hoster, or free space"
fi

k3s_current() { [ "$(k3s --version 2>/dev/null | awk 'NR==1{print $3}')" = "$K3S_VERSION" ]; }
# The largest files the next step needs come while the packages install.
k3s_current || ahead /k3s-io/k3s/
[ -d "/usr/local/lib/cell-sandbox/$GVISOR_VERSION" ] || ahead /gvisor/

step "System packages"
export DEBIAN_FRONTEND=noninteractive
packages=(curl nftables bzip2 openssl) behind=()
[ "$CELL_STORAGE" != longhorn ] || behind+=(open-iscsi nfs-common)
# The codes of people's phones, certificates and the backup storage need the
# right time (E-1063). A machine that nothing sets the clock of gets Ubuntu's own
# service for it, once: how its owner sets it later stays.
if ! command -v k3s >/dev/null && [ "$(timedatectl show -p NTP --value 2>/dev/null)" = no ]; then
  clock=1
  [ "$(timedatectl show -p CanNTP --value)" = yes ] || packages+=(systemd-timesyncd)
fi
# A disk of its own says when it is about to fail (E-1066); a rented virtual
# machine's says nothing. Only the question is asked: the package's own service
# stays off, unless the machine's owner runs it already.
if ! systemd-detect-virt -q && ! dpkg -s smartmontools >/dev/null 2>&1; then
  behind+=(smartmontools)
  smart=1
fi
# not_here <package>... prints those the machine does not have.
not_here() { local p; for p in "$@"; do dpkg -s "$p" >/dev/null 2>&1 || echo "$p"; done; }
# add_packages <package>... installs them.
add_packages() {
  local was users
  progress "installing $*"
  # The installer may just have done so (install.sh).
  [ -n "$(find /run/cell-packages-known -mmin -30 2>/dev/null)" ] || apt_update
  # Whoever installs now is done first: what they bring is not the cell's.
  apt-get -o DPkg::Lock::Timeout=600 install -qq
  # cell-remove takes off what the cell added with what they pulled in, and
  # only that (E-615).
  was=$(dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | awk '$1 == "ii" {print $2}' | sort)
  users=$(cut -d: -f1 /etc/passwd | sort)
  apt-get -o DPkg::Lock::Timeout=600 install -yq "$@"
  mkdir -p /var/lib/cell
  comm -13 <(echo "$was") <(dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | awk '$1 == "ii" {print $2}' | sort) >>/var/lib/cell/packages
  comm -13 <(echo "$users") <(cut -d: -f1 /etc/passwd | sort) >>/var/lib/cell/users
}
mapfile -t missing < <(not_here "${packages[@]}")
if [ "${#missing[@]}" -gt 0 ]; then
  mapfile -t missing < <(not_here "${packages[@]}" ${behind[@]+"${behind[@]}"})
  add_packages "${missing[@]}"
fi
[ -z "${clock:-}" ] || timedatectl set-ntp true || note "nothing sets this machine's clock: its hoster has to"
# disk_tools brings what the volumes and the watch over the disk need.
disk_tools() {
  local missing
  mapfile -t missing < <(not_here ${behind[@]+"${behind[@]}"})
  [ "${#missing[@]}" -eq 0 ] || add_packages "${missing[@]}"
  [ -z "${smart:-}" ] || systemctl -q mask --now smartmontools.service smartd.service 2>/dev/null || true
  # nfs-common pulls in rpcbind, which answers on port 111 from the internet.
  # Longhorn mounts NFSv4 only, which needs no rpcbind: the cell runs no
  # service it does not use.
  ! dpkg -s rpcbind >/dev/null 2>&1 || systemctl -q mask --now rpcbind.socket rpcbind.service
  [ "$CELL_STORAGE" != longhorn ] || volume_tools
}
# The apps' call servers (LiveKit, E-448) ask for 5 MB of UDP receive buffer,
# so a burst of media loses no packets; Ubuntu 24.04 allows 208 KB. A higher
# limit stays.
if [ "$(sysctl -n net.core.rmem_max)" -lt 5000000 ]; then
  echo 'net.core.rmem_max = 5000000' >/etc/sysctl.d/90-cell-udp.conf
  sysctl -q -p /etc/sysctl.d/90-cell-udp.conf
fi
# Every program that follows files takes an inotify instance; a cell's
# pods use more than Ubuntu's 128, after which the next one fails to start
# (CrowdSec's reading of the ingress's log did on the test cell, E-541). A
# higher limit stays.
if [ "$(sysctl -n fs.inotify.max_user_instances)" -lt 1024 ] || [ "$(sysctl -n fs.inotify.max_user_watches)" -lt 524288 ]; then
  printf 'fs.inotify.max_user_instances = %s\nfs.inotify.max_user_watches = %s\n' \
    "$(( $(sysctl -n fs.inotify.max_user_instances) > 1024 ? $(sysctl -n fs.inotify.max_user_instances) : 1024 ))" \
    "$(( $(sysctl -n fs.inotify.max_user_watches) > 524288 ? $(sysctl -n fs.inotify.max_user_watches) : 524288 ))" >/etc/sysctl.d/90-cell-inotify.conf
  sysctl -q -p /etc/sysctl.d/90-cell-inotify.conf
fi
volume_tools() {
  # Longhorn needs iSCSI; multipathd must not grab its block devices.
  # cell-remove puts /etc/iscsi and iscsid back as they were (E-615).
  if [ ! -e /var/lib/cell/iscsi/enabled ]; then
    mkdir -p /var/lib/cell/iscsi
    cp -a /etc/iscsi /var/lib/cell/iscsi/etc
    systemctl is-enabled iscsid.service >/var/lib/cell/iscsi/enabled 2>/dev/null || true
  fi
  # A session whose instance manager died tries to reconnect forever by
  # default, and nothing can log it out meanwhile: its volume never attaches
  # on this machine again. iscsid gives up within about 20 minutes (E-242);
  # it reads the limit of running sessions when it starts, and its restart
  # keeps them. On a new machine it starts with the limit in place: one that
  # is told to stop while it is still starting misses that, and systemd waits
  # 90 seconds before it ends it (E-1118).
  if ! grep -qx 'node.session.reopen_max = 150' /etc/iscsi/iscsid.conf; then
    sed -i '/^node\.session\.reopen_max/d' /etc/iscsi/iscsid.conf
    echo 'node.session.reopen_max = 150' >>/etc/iscsi/iscsid.conf
    ! iscsiadm -m node >/dev/null 2>&1 || iscsiadm -m node -o update -n node.session.reopen_max -v 150
    systemctl -q try-restart iscsid
  fi
  systemctl enable --now iscsid >/dev/null 2>&1
  echo iscsi_tcp >/etc/modules-load.d/cell-longhorn.conf
  modprobe iscsi_tcp
  if systemctl is-active -q multipathd && ! grep -q 'cell: longhorn' /etc/multipath.conf 2>/dev/null; then
    printf '# cell: longhorn\nblacklist {\n  devnode "^sd[a-z0-9]+"\n}\n' >>/etc/multipath.conf
    systemctl restart multipathd
  fi
}
if command -v k3s >/dev/null || [ "$role" != server ]; then
  disk_tools
  rm -f /run/cell-node.tools
else
  # On a new cell they come beside everything that needs no volume, and the
  # storage waits for the file to go (bootstrap.sh, E-1224). On a machine that
  # joins, the storage starts with k3s.
  echo coming >/run/cell-node.tools
  (
    trap - ERR
    for _ in 1 2; do
      disk_tools &
      ! wait $! || exec rm -f /run/cell-node.tools
    done
    echo failed >/run/cell-node.tools
  ) </dev/null >/run/cell-node.tools.log 2>&1 &
fi

# The cell's ports must be free on its address: never take them over.
# ports_taken prints the listeners (ss -Hl output on stdin) that hold one of
# the ports (a regex, default 80|443) on the address (IPv4 or IPv6), on all
# addresses, or as an IPv4-mapped IPv6 address.
ports_taken() {
  sed -E 's/\[::ffff:([0-9.]+)\]/\1/' | awk -v ip="$1" -v ports="${2:-80|443}" 'BEGIN {gsub(/\./, "\\.", ip); if (ip ~ /:/) ip = "\\[" ip "\\]"} $4 ~ "^(" ip "|0\\.0\\.0\\.0|\\*|\\[::\\]):(" ports ")$" {print $4}' |
    sort -u | awk '{printf "%s%s", sep, $0; sep = " "}'
}
# taken_ports prints what holds the cell's ports on an address, nothing if
# they are free: 80/443 for the ingress, 3478 (tcp and udp) for the TURN
# server, udp/41478 for the mesh relay (E-252). The cell's own TURN server
# listens on the machine itself: on a rerun it is no other program.
taken_ports() {
  local tcp udp
  tcp=$(ss -Hltnp '( sport = :80 or sport = :443 or sport = :3478 )' | { grep -v '"turnserver"' || true; } | ports_taken "$1" '80|443|3478') || return
  udp=$(ss -Hlunp '( sport = :3478 or sport = :41478 )' | { grep -v '"turnserver"' || true; } | ports_taken "$1" '3478|41478') || return
  printf '%s' "$tcp${udp:+ udp $udp}"
}
if [ "$role" = server ]; then
  for addr in "$CELL_INGRESS_IP" ${CELL_INGRESS_IP6:-}; do
    busy=$(taken_ports "$addr") || die "could not check ports 80, 443, 3478 and 41478 on $addr (ss failed)"
    [ -z "$busy" ] || refuse "ports 80/443 (tcp), 3478 (tcp, udp) or 41478 (udp) on $addr are taken by another program ($busy). Stop it, or give the cell an address of its own: CELL_INGRESS_IP=<address> (IPv6: CELL_INGRESS_IP6=<address>)"
  done
fi

step "Kubernetes (k3s ${K3S_VERSION%%+*})"
# The machines talk on their node addresses only, in one network (E-57):
# pod traffic through WireGuard, the apps the cell builds from its own registry
# under apps.cell.internal (E-188). A platform image that came as an archive is
# in no registry: k3s' mirror hands it to the other machines (E-42), and only
# then runs (E-1115).
mkdir -p /etc/rancher/k3s
# With IPv6, pods get addresses from fd42::/56 and services from
# fd43::/112, the IPv6 twins of k3s's defaults (cellv1.CellRanges), and
# leave through the machine's address; one WireGuard tunnel carries both
# families between the machines' IPv4 addresses (flannel's Mode ipv4), so
# their network needs no IPv6 and no second port. Pods ask the cluster's DNS
# over IPv4 alone (cluster-dns): it knows a pod's namespace only by the pod's
# IPv4 address, and the names it answers per namespace (bootstrap.sh, views
# copies and mailboxes) need that. It answers IPv6 addresses all the same.
flannel=/etc/rancher/k3s/flannel.json
flannel_conf() { printf '{"Network": "10.42.0.0/16", "EnableIPv4": true, "EnableIPv6": true, "IPv6Network": "fd42::/56", "Backend": {"Type": "wireguard", "PersistentKeepaliveInterval": 25, "Mode": "ipv4"}}\n'; }
if [ "$role" = server ]; then
  # No ServiceLB: it takes 80 and 443 on every address of every machine;
  # the ingress takes them on CELL_INGRESS_IP alone (E-53). No metrics
  # server: it dials every machine's kubelet; the collectors of E-87 send.
  # No Gateway API: nothing here speaks it, and its kinds alone cost the API
  # server 40 MB (E-1121). Beside Longhorn nothing asks for k3s's simple
  # volumes in a folder of the machine; they stay where one lies.
  want=$(printf 'write-kubeconfig-mode: "600"\nnode-ip: %s\nflannel-iface: %s\nflannel-backend: wireguard-native\ndisable:\n  - servicelb\n  - metrics-server\n  - gateway-api-crd\n' "$CELL_NODE_IP${node_ip6:+,$node_ip6}" "$iface")
  if [ "$CELL_STORAGE" = longhorn ] && [ -z "$(ls -A /var/lib/rancher/k3s/storage 2>/dev/null)" ]; then
    want+=$'\n  - local-storage'
  fi
  [ -z "${OPERATOR_IMAGE_TAR:-}" ] || want+=$'\nembedded-registry: true'
  [ -z "$node_ip6" ] || want+=$(printf '\ncluster-cidr: 10.42.0.0/16,fd42::/56\nservice-cidr: 10.43.0.0/16,fd43::/112\ncluster-dns: 10.43.0.10\nflannel-ipv6-masq: true\nflannel-conf: %s' "$flannel")
else
  want=$(printf 'node-ip: %s\nflannel-iface: %s\n' "$CELL_NODE_IP${node_ip6:+,$node_ip6}" "$iface")
  [ -z "$node_ip6" ] || want+=$(printf '\nflannel-conf: %s' "$flannel")
fi
changed=0
if [ -n "$node_ip6" ] && [ "$(cat "$flannel" 2>/dev/null)" != "$(flannel_conf)" ]; then
  flannel_conf >"$flannel"
  changed=1
fi
if [ "$(cat "$config" 2>/dev/null)" != "$want" ]; then
  printf '%s\n' "$want" >"$config"
  changed=1
fi
# ra_devices prints the interfaces the machine's IPv6 may come in on: those
# of its default routes and the node interface.
ra_devices() { { ip route show default; ip -6 route show default; } | awk '{for (i = 1; i < NF; i++) if ($i == "dev") print $(i + 1)}' | { cat; echo "$iface"; } | sort -u; }
# ra_sysctl prints the sysctl lines that keep router advertisements coming
# where the kernel takes them itself (accept_ra 1, or 2 from an earlier
# run): k3s turns forwarding on, and the kernel then ignores them unless
# accept_ra is 2, so IPv6 from the office router would end within the
# router's lifetime and never come later. networkd and NetworkManager take
# them themselves (accept_ra 0).
ra_sysctl() {
  local dev
  for dev in $(ra_devices); do
    case $(sysctl -n "net/ipv6/conf/$dev/accept_ra" 2>/dev/null) in 1 | 2) echo "net/ipv6/conf/$dev/accept_ra = 2" ;; esac
  done
}
if [ -n "$node_ip6" ]; then
  # The node address before k3s starts; cell-ipv6.service sets it at boot.
  ip -6 addr replace "$node_ip6/128" dev lo
  ra=$(ra_sysctl)
  if [ -z "$ra" ]; then
    rm -f /etc/sysctl.d/90-cell-ipv6.conf
  elif [ "$(cat /etc/sysctl.d/90-cell-ipv6.conf 2>/dev/null)" != "$ra" ]; then
    printf '%s\n' "$ra" >/etc/sysctl.d/90-cell-ipv6.conf
    sysctl -q -p /etc/sysctl.d/90-cell-ipv6.conf
  fi
fi
# Ubuntu 26.04 restricts unconfined processes: k3s' runc then stacks the
# containers' AppArmor profile onto "unconfined", and containerd's profile
# denies the signals between a container's own processes (containerd#14485,
# E-83). The apparmor package gives /usr/sbin/runc a named profile against
# this; the same profile covers k3s' runc here, and the package's file is set
# aside so the two do not compete for the name.
# name_k3s_runc <dir> does that in the AppArmor directory dir. It loads the
# profile on every run: a load that failed is tried again.
name_k3s_runc() {
  local profile
  profile=$(sed 's#^profile runc /usr/{bin,sbin}/runc #profile runc /{usr/{bin,sbin},var/lib/rancher/k3s/data/*/bin}/runc #' "$1/runc")
  grep -q '^profile runc /{usr/{bin,sbin},var/lib/rancher/k3s/data/\*/bin}/runc ' <<<"$profile" ||
    die "$1/runc has an unknown form; containers on this machine would not get signals (containerd#14485)"
  [ "$(cat "$1/cell-runc" 2>/dev/null)" = "$profile" ] || printf '%s\n' "$profile" >"$1/cell-runc"
  mkdir -p "$1/disable"
  ln -sfn "$1/runc" "$1/disable/runc"
  apparmor_parser -r "$1/cell-runc"
}
# k3s_apparmor <dir> names k3s' runc where the restriction is on. It also
# runs at every boot before k3s (cell-apparmor.service below), so a machine
# moved to 26.04, or an apparmor package that changed its runc profile, has
# it before its first container starts.
k3s_apparmor() {
  [ "$(sysctl -n kernel.apparmor_restrict_unprivileged_unconfined 2>/dev/null)" = 1 ] && [ -f "$1/runc" ] || return 0
  name_k3s_runc "$1"
}
# apparmor_script prints the boot step's program.
apparmor_script() {
  printf '#!/usr/bin/env bash\n# Names k3s'"'"' runc for AppArmor at boot (E-83), written by node.sh.\nset -euo pipefail\n'
  printf 'die() { echo "cell-apparmor: $*" >&2; exit 1; }\n'
  declare -f name_k3s_runc k3s_apparmor
  printf 'k3s_apparmor /etc/apparmor.d\n'
}
# apparmor_unit prints its unit: after AppArmor loaded the profiles, before
# k3s starts. One that fails leaves k3s to start all the same.
apparmor_unit() { printf '[Unit]\nDescription=Names k3s'"'"' runc for AppArmor before k3s starts\nAfter=apparmor.service\nBefore=k3s.service k3s-agent.service\n\n[Service]\nType=oneshot\nExecStart=/usr/local/sbin/cell-apparmor\n\n[Install]\nWantedBy=multi-user.target\n'; }
k3s_apparmor /etc/apparmor.d
# A platform image that came as an archive comes from another machine (E-42).
# Apps the cell builds come from its own registry at a fixed address
# (deploy/base/build.yaml, A-28), in plain HTTP inside the cell.
mirrors=$(printf 'mirrors:\n  registry.cell.internal:\n  apps.cell.internal:\n    endpoint:\n      - http://10.43.0.50:5000\n')
if [ "$(cat /etc/rancher/k3s/registries.yaml 2>/dev/null)" != "$mirrors" ]; then
  printf '%s\n' "$mirrors" >/etc/rancher/k3s/registries.yaml
  changed=1
fi
# The kubelet keeps unused images until 85 % disk use, and the cell puts no new
# app or data on a disk past 75 %: images go earlier, and after a week unused
# (E-104). The age has no flag, so a drop-in, merged after k3s' own. One pod
# takes at most a quarter of the threads a machine of 8 GB has (E-490); the
# most any pod of the cell needs is Longhorn's, about 45 per volume. The
# machine names all its images, not only 50: the disk's forecast leaves out
# those nothing uses. A container that fails starts again after a minute at
# most, not five (E-1053): after a power cut every app starts before its
# database.
kubelet_conf() { printf 'apiVersion: kubelet.config.k8s.io/v1beta1\nkind: KubeletConfiguration\nimageGCHighThresholdPercent: 65\nimageGCLowThresholdPercent: 55\nimageMaximumGCAge: 168h\nnodeStatusMaxImages: -1\npodPidsLimit: 16384\ncrashLoopBackOff:\n  maxContainerRestartPeriod: 60s\n'; }
# Room for the machine itself (E-601): the kubelet holds back what k3s and
# the system use, GKE's share by size (25 % of the first 4 GiB of memory,
# 20 % of the next 4, 10 % of the next 8, 6 % up to 128 GiB, 2 % above; 6 %
# of the first core, 1 % of the second, 0.5 % of the next two, 0.25 % above),
# and on the server 1 GiB and a quarter core more for the control plane that
# runs inside k3s there (2 to 2.7 GB on the test cell). The pods together
# get no more (enforce-node-allocatable stays pods), and the kubelet stops
# pods, the lowest priority first, while 4 % of the memory is still free
# (256 MiB to 1 GiB), and after a minute at twice that: long before the
# kernel must kill. k3s' own disk lines stay as they are. The kubelet's own
# for a disk that can hold no more files, however much room it has, count
# only when named here (E-1053): k3s' list leaves them out. No app starts more
# than 16384 processes and threads, and all of them leave the machine 2000
# (E-1068): one that starts them without end would else stop k3s and the sign-in
# to the machine too, long before it reaches its memory limit.
# kubelet_room <role> <memory in KiB> <cores> prints that drop-in.
kubelet_room() {
  awk -v role="$1" -v kib="$2" -v cores="$3" 'BEGIN {
    mib = kib / 1024; left = mib; mem = 0
    split("4096 4096 8192 114688 1e12", size); split("0.25 0.20 0.10 0.06 0.02", share)
    for (i = 1; i <= 5 && left > 0; i++) { take = left < size[i] ? left : size[i]; mem += take * share[i]; left -= take }
    left = cores; cpu = 0
    split("1 1 2 1e9", csize); split("60 10 5 2.5", cshare)
    for (i = 1; i <= 4 && left > 0; i++) { take = left < csize[i] ? left : csize[i]; cpu += take * cshare[i]; left -= take }
    if (role == "server") { mem += 1024; cpu += 250 }
    hard = mib * 0.04; if (hard < 256) hard = 256; if (hard > 1024) hard = 1024
    printf "apiVersion: kubelet.config.k8s.io/v1beta1\nkind: KubeletConfiguration\nkubeReserved:\n  cpu: %dm\n  memory: %dMi\n  pid: \"2000\"\npodPidsLimit: 16384\n", cpu, mem
    printf "evictionHard:\n  memory.available: %dMi\n  nodefs.available: 5%%\n  imagefs.available: 5%%\n  nodefs.inodesFree: 5%%\n  imagefs.inodesFree: 5%%\n", hard
    printf "evictionSoft:\n  memory.available: %dMi\nevictionSoftGracePeriod:\n  memory.available: 1m\nevictionMaxPodGracePeriod: 30\n", 2 * hard
  }'
}
dropins=/var/lib/rancher/k3s/agent/etc/kubelet.conf.d
mkdir -p "$dropins"
for want in "50-cell-images.conf:$(kubelet_conf)" "50-cell-room.conf:$(kubelet_room "$role" "$(awk '$1 == "MemTotal:" {print $2}' /proc/meminfo)" "$(nproc)")"; do
  [ "$(cat "$dropins/${want%%:*}" 2>/dev/null)" = "${want#*:}" ] && continue
  printf '%s\n' "${want#*:}" >"$dropins/${want%%:*}"
  changed=1
done
# The sandbox of people's own apps and of image builds (E-488, E-490):
# gVisor, a kernel of its own between their code and this machine's. A
# release has a folder of its own: a pod that runs keeps the one it started
# with until it restarts, and the folder goes once no pod uses it.
sandboxes=/usr/local/lib/cell-sandbox
# install_sandbox <dir> puts the pinned gVisor into dir, once it ran a
# program here: a machine whose kernel cannot run it says so now, not when
# someone's app fails.
install_sandbox() {
  local sum new=$1.new
  [[ $1 == /*/cell-sandbox/[0-9]* ]] || die "not a release of the sandbox: $1"
  case $(uname -m) in
    x86_64) sum=$GVISOR_SHA256_AMD64 ;;
    aarch64) sum=$GVISOR_SHA256_ARM64 ;;
    *) refuse "gVisor has no pinned build for $(uname -m)" ;;
  esac
  rm -rf "$new"
  mkdir -p "$new"
  fetch "https://storage.googleapis.com/gvisor/releases/release/$GVISOR_VERSION/$(uname -m)/gvisor.tar.bz2" "$sum" >"$new.tar.bz2" || return
  tar -xjf "$new.tar.bz2" --no-same-owner -C "$new"
  rm "$new.tar.bz2"
  "$new/runsc" --ignore-cgroups --network=none do true ||
    die "this machine cannot run the sandbox of people's own apps (gVisor, see the line above)"
  rm -rf "$1"
  mv "$new" "$1"
}
# The sandbox reports what runs in it to the sensor (E-515): its programs
# and the files it opens, over the socket of the sensor's watcher. A sandbox
# that finds no socket starts unwatched; the watcher takes it up when it
# starts. internal/sensor's PodInitConfig is the same; a test says so.
sandbox_watch='{"trace_session":{"name":"Default","ignore_missing":true,"points":[{"name":"sentry/execve","optional_fields":["fd_info","binary_info"],"context_fields":["container_id","process_name","is_exec_session"]},{"name":"syscall/openat/enter","optional_fields":["fd_path"],"context_fields":["container_id","group_id","process_name","cwd"]},{"name":"syscall/open/enter","context_fields":["container_id","group_id","process_name","cwd"]},{"name":"syscall/connect/enter","context_fields":["container_id","process_name"]}],"sinks":[{"name":"remote","ignore_setup_error":true,"config":{"endpoint":"/run/cell-sensor/gvisor.sock"}}]}}'
# runsc_conf <dir> prints the sandbox's settings: read by containerd at
# every sandbox's start, so a change needs no restart.
runsc_conf() { printf 'binary_name = "%s/runsc"\n[runsc_config]\n  systemd-cgroup = "true"\n  pod-init-config = "/etc/cell-sensor/pod-init.json"\n' "$1"; }
# sandbox_runtime <dir> prints what containerd needs to know of it.
sandbox_runtime() {
  local runtime="plugins.'io.containerd.cri.v1.runtime'.containerd.runtimes.runsc"
  printf 'version = 3\n\n[%s]\n  runtime_type = "io.containerd.runsc.v1"\n  runtime_path = "%s/containerd-shim-runsc-v1"\n\n' "$runtime" "$1"
  printf '[%s.options]\n  TypeUrl = "io.containerd.runsc.v1.options"\n  ConfigPath = "%s/runsc.toml"\n' "$runtime" "$1"
}
# sweep_sandboxes <folder> <release> takes the releases no pod uses out of the
# sandboxes' folder, all but the given one. It deletes only what is named like
# a release there, and nothing while one of the two names is missing or it
# cannot see what runs (E-1116).
sweep_sandboxes() {
  local running old
  [[ ${1:-} == /*/cell-sandbox && ${2:-} == "$1"/[0-9]* && -d $2 ]] || return 0
  # ls ends with 1 here: a kernel thread has no program.
  running=$(ls -l /proc/[0-9]*/exe 2>/dev/null || true)
  [ -n "$running" ] || return 0
  for old in "$1"/[0-9]*; do
    [ "$old" = "$2" ] || grep -qF " $old/" <<<"$running" || rm -rf "$old"
  done
}
sandbox=$sandboxes/$GVISOR_VERSION unpacking=
if [ -d "$sandbox" ]; then
  :
elif command -v k3s >/dev/null; then
  progress "downloading the sandbox for own apps"
  install_sandbox "$sandbox"
else
  # On a new machine it unpacks while k3s starts, which has nothing to run in
  # it before the installation is over (E-1222).
  (trap - ERR && install_sandbox "$sandbox") </dev/null >/dev/null 2>&1 &
  unpacking=$!
fi
mkdir -p /etc/cell-sensor
[ "$(cat /etc/cell-sensor/pod-init.json 2>/dev/null)" = "$sandbox_watch" ] || printf '%s' "$sandbox_watch" >/etc/cell-sensor/pod-init.json
settle_sandbox() {
  [ "$(cat "$sandbox/runsc.toml" 2>/dev/null)" = "$(runsc_conf "$sandbox")" ] || runsc_conf "$sandbox" >"$sandbox/runsc.toml"
  sweep_sandboxes "$sandboxes" "$sandbox"
}
[ -n "$unpacking" ] || settle_sandbox
runtimes=/var/lib/rancher/k3s/agent/etc/containerd/config-v3.toml.d/cell-sandbox.toml
if [ "$(cat "$runtimes" 2>/dev/null)" != "$(sandbox_runtime "$sandbox")" ]; then
  mkdir -p "${runtimes%/*}"
  sandbox_runtime "$sandbox" >"$runtimes"
  changed=1
fi
# An image's layers lie on the disk once, unpacked: containerd would keep them
# packed too, which is half as much again. It also asks every container each
# second for its processor time, for a statistic the kubelet does not read
# (E-1115).
frugal=${runtimes%/*}/cell-frugal.toml unpack=
frugal_containerd() { printf "version = 3\n\n[plugins.'io.containerd.cri.v1.images']\n  discard_unpacked_layers = true\n\n[plugins.'io.containerd.cri.v1.runtime']\n  stats_collect_period = '1m'\n"; }
if [ "$(cat "$frugal" 2>/dev/null)" != "$(frugal_containerd)" ]; then
  frugal_containerd >"$frugal"
  changed=1 unpack=1
fi
# keep_datastore <k3s data dir> <version> keeps the cluster's state as the
# k3s of that version leaves it, one copy beside it, before a newer one takes
# it over: what that one wrote an older one may not read (E-1057). Going back
# to an older k3s leaves the copy alone, as it is what the way back needs. No
# program writes while it is made; the install script starts k3s again, and so
# does the watchdog, should this end in the middle. Data that stayed when its
# cell was removed (E-1430) has no k3s to stop.
keep_datastore() {
  local dir=$1/server copy=$1/server/db-before
  if [ ! -f "$dir/db/state.db" ] || [ "$2" = "$K3S_VERSION" ] || [ "$(printf '%s\n' "$2" "$K3S_VERSION" | sort -V | tail -n 1)" != "$K3S_VERSION" ]; then
    return 0
  fi
  ! systemctl cat k3s >/dev/null 2>&1 || systemctl stop k3s || return
  rm -rf "$copy.new"
  if mkdir -m 700 "$copy.new" && cp -a "$dir"/db/state.db* "$copy.new/" && echo "$2" >"$copy.new/version"; then
    rm -rf "$copy" && mv "$copy.new" "$copy"
    return
  fi
  rm -rf "$copy.new"
  systemctl start k3s 2>/dev/null || true
  die "could not copy the cluster's state before Kubernetes changes, most likely for want of room on the disk; it runs on as it was"
}
# install_k3s <role> <dir> puts the pinned k3s binary into dir and runs
# k3s' pinned install script, which then only sets up the service (E-65).
# Both are downloaded and checked first: a failed download leaves the k3s
# in dir as it was, so a rerun tries again. The script sees the new binary
# as unchanged, so it is told to restart.
install_k3s() {
  local file sum script was
  case $(uname -m) in
    x86_64) file=k3s sum=$K3S_SHA256_AMD64 ;;
    aarch64) file=k3s-arm64 sum=$K3S_SHA256_ARM64 ;;
    *) refuse "k3s has no pinned build for $(uname -m)" ;;
  esac
  script=$(fetch "https://raw.githubusercontent.com/k3s-io/k3s/$K3S_VERSION/install.sh" "$K3S_INSTALL_SHA256") || return
  fetch "https://github.com/k3s-io/k3s/releases/download/${K3S_VERSION/+/%2B}/$file" "$sum" >"$2/k3s.new" || return
  chmod 755 "$2/k3s.new"
  was=$("$2/k3s" --version 2>/dev/null | awk 'NR==1{print $3}') || was=$(sed -n 's/^K3S=//p' /etc/cell/kept 2>/dev/null) || was=''
  [ "$1" = agent ] || keep_datastore /var/lib/rancher/k3s "$was" || return
  mv -f "$2/k3s.new" "$2/k3s"
  INSTALL_K3S_BIN_DIR=$2 INSTALL_K3S_SKIP_DOWNLOAD=binary INSTALL_K3S_FORCE_RESTART=true sh -s - "$1" <<<"$script"
}
service=k3s
[ "$role" = agent ] && service=k3s-agent
reload=0
# put <file> <content> writes the file when its content changed.
put() { [ "$(cat "$1" 2>/dev/null)" = "$2" ] || { printf '%s\n' "$2" >"$1" && reload=1; }; }
# k3s holds the state of the whole cluster in memory and is the largest
# program of the cell. A Go program lets its memory grow to twice what it
# needs before it tidies up; on the server k3s does so at one and a half
# times (E-992), for a little more processor time.
if [ "$role" = server ]; then
  mkdir -p /etc/systemd/system/k3s.service.d
  put /etc/systemd/system/k3s.service.d/50-cell-memory.conf "$(printf '[Service]\nEnvironment=GOGC=50')"
  # Every five minutes k3s removes old states from its database, a thousand at
  # a time. When the disk is so busy that one round takes over 5 seconds, k3s
  # ends itself (kine, "Transaction commit failed"), and the cell is without
  # Kubernetes until it is back. It waits longer here (E-1255).
  put /etc/systemd/system/k3s.service.d/50-cell-database.conf "$(printf '[Service]\nEnvironment=KINE_COMPACT_TIMEOUT=2m')"
  [ "$reload" = 0 ] || { systemctl daemon-reload && changed=1; }
fi
if ! k3s_current || ! systemctl is-enabled -q "$service" 2>/dev/null; then
  progress "downloading and starting k3s"
  [ "$role" = server ] || export K3S_URL="https://$CELL_JOIN_SERVER:6443" K3S_TOKEN="$CELL_JOIN_TOKEN"
  install_k3s "$role" /usr/local/bin
elif [ "$changed" = 1 ]; then
  systemctl restart "$service"
  # The packed layers a machine of before still has go too, unless another
  # machine may want them.
  if [ -n "$unpack" ] && [ -z "${OPERATOR_IMAGE_TAR:-}" ]; then k3s ctr -n k8s.io content prune references --async >/dev/null || true; fi
fi
if [ -n "$unpacking" ]; then
  # Once more says what went wrong.
  wait "$unpacking" || install_sandbox "$sandbox"
  settle_sandbox
fi

# The machine's watchdog (E-212): cell-watchdog.timer runs watchdog_run
# every minute, from 10 minutes after a boot on. It checks that k3s runs,
# the kubelet answers and the container runtime answers in time, and the
# mark the operator sets on the Node when the cell's health checks find pods
# there that do not stop (a runtime that lost track of its containers, which
# answers all the same): "<began> <checked>", renewed with every check, so a
# mark older than 5 minutes is no longer the operator's. It heals in steps: restart k3s; if that did not
# heal within 10 minutes, reboot, but never with a full disk (disk_full).
# node.sh writes the watchdog from these functions; lib_test.sh tests
# watchdog_next.
#
# watchdog_next <now> <failures> <restarted> prints what the watchdog does
# about a problem <failures> checks in a row found: wait, restart, reboot, or
# stop when it rebooted within the hour or 3 times within the day (the reboot
# times, one per line, on stdin; one it cannot read stops it).
# <restarted> is when it restarted k3s for the problem, 0 before.
watchdog_next() {
  local counts
  if [ "$2" -lt 3 ]; then
    echo wait
  elif [ "$3" = 0 ]; then
    echo restart
  elif [ $(($1 - $3)) -lt 600 ]; then
    echo wait
  else
    counts=$(awk -v now="$1" 'now - $1 < 3600 {h++} now - $1 < 86400 {d++} END {print h + 0, d + 0}') || counts=
    case $counts in
      "0 0" | "0 1" | "0 2") echo reboot ;;
      *) echo stop ;;
    esac
  fi
}
# planned_work <root> <now> <until> prints the planned work on the machine
# (E-421), nothing when there is none: window while an admin's window lasts
# (until: its end, unix seconds); packages while a process holds a lock of
# dpkg (apt and dpkg take fcntl locks, which only /proc/locks shows, and
# the lock files are always there); shutdown while systemd shuts the
# machine down or a shutdown is due within 30 minutes.
planned_work() {
  local f ino at
  if [[ $3 =~ ^[0-9]+$ ]] && [ "$3" -gt "$2" ]; then
    echo window
    return
  fi
  for f in "$1/var/lib/dpkg/lock-frontend" "$1/var/lib/dpkg/lock"; do
    ino=$(ls -di "$f" 2>/dev/null | awk '{print $1}')
    if [ -n "$ino" ] && awk -v i="$ino" '{for (f = 1; f <= NF; f++) if ($f ~ "^[0-9a-f]+:[0-9a-f]+:" i "$") found = 1} END {exit !found}' "$1/proc/locks" 2>/dev/null; then
      echo packages
      return
    fi
  done
  at=$(sed -n 's/^USEC=//p' "$1/run/systemd/shutdown/scheduled" 2>/dev/null)
  if [ "$(systemctl is-system-running 2>/dev/null)" = stopping ] || { [[ $at =~ ^[0-9]+$ ]] && [ $((at / 1000000 - $2)) -lt 1800 ]; }; then
    echo shutdown
  fi
}
# restart_now <root> <state folder> <now> <until> <system_state> tells whether
# the machine restarts for an update of its system (E-1674): the operator said
# so for these minutes (until, unix seconds) and had its next look since, or
# it would have taken that back; an update waits for it, its last
# such restart is most of a day ago (one that did not help is not tried over
# and over), no installation and no node.sh runs, however long it takes, and the disk has room to come back (E-1053).
restart_now() {
  local last since
  [[ $4 =~ ^[0-9]+$ ]] && [ "$4" -gt "$3" ] && [ "$4" -lt $(($3 + 210)) ] || return 1
  read -r _ since _ <<<"$5"
  [[ $since =~ ^[1-9][0-9]*$ ]] || return 1
  last=$(cat "$2/updated" 2>/dev/null)
  [ $(($3 - ${last:-0})) -ge 72000 ] || return 1
  flock -n "$1/run/cell-install.lock" true || return 1
  ! kill -0 "$(cat "$1/run/cell-node.updating" 2>/dev/null)" 2>/dev/null || return 1
  ! disk_full "$1"
}
# disk_full <root> tells whether less than 5 % of the disk under k3s or the
# volumes is free, room or files. A reboot frees none of it, and at that
# line Longhorn brings no volume back after one (storage-longhorn.yaml): the
# apps would stay down until a person made room (E-1053).
disk_full() { { df --output=pcent,ipcent "$1/var/lib/rancher" "$1/var/lib/longhorn" 2>/dev/null || :; } | tr -d % | awk '$1 + 0 > 95 || $2 + 0 > 95 {full = 1} END {exit !full}'; }
# certificate_ends <root> prints the first of k3s' own certificates that ends
# within 100 days, nothing when none does. k3s renews them only as it starts
# (a joined machine's each time, the server's from 120 days before they end):
# a machine that ran for a year without one would lose the cell, or the
# server its own API (E-1053). The authorities last ten years, and no start
# renews them.
certificate_ends() {
  local k3s=$1/var/lib/rancher/k3s crt
  for crt in "$k3s"/agent/client-kubelet.crt "$k3s"/server/tls/{client,serving}-*.crt; do
    if [[ $crt != *-ca.* ]] && [ "$(openssl x509 -noout -checkend 8640000 -in "$crt" 2>/dev/null)" = "Certificate will expire" ]; then
      echo "$crt"
      return
    fi
  done
}
# machine_addresses6 prints the machine's own stable IPv6 addresses, on
# all its interfaces (E-435), the internet's first, space-separated, "none"
# when it has none: the cell reads from them which addresses and sites are
# its own.
machine_addresses6() {
  local out
  out=$(ip -o -6 addr show scope global 2>/dev/null | stable_ip6s)
  echo "${out:-none}"
}
# stable_ip6s prints the stable addresses of ip -o -6 addr output on stdin:
# none temporary or not yet usable, none of the cell's own (fd42, fd43,
# fd44), the internet's (2000::/3) first, on one line.
stable_ip6s() {
  awk '$0 !~ / (temporary|deprecated|tentative|dadfailed)( |$)/ {split($4, a, "/"); if (a[1] !~ /^fd4[234]:/ && !seen[a[1]]++) print (a[1] ~ /^[23]/ ? 0 : 1), a[1]}' |
    sort -s -k1,1n | awk '{printf "%s%s", sep, $2; sep = " "}'
}
# system_state <root> <folder until the next boot> prints how the machine's own
# system is kept up to date (E-1053): whether it installs security updates by
# itself (on, off, or unknown without apt), and since when an update waits
# for a restart (unix seconds, 0 for none). Every further update writes its
# file anew, so the first sight of it is kept. Last, whether anything sets its
# clock (E-1063: set, alone, or unknown), as the kernel says, whichever program
# does it.
system_state() {
  local updates=unknown since=0 clock=unknown
  if command -v apt-config >/dev/null; then
    updates=off
    if command -v unattended-upgrade >/dev/null && systemctl is-enabled -q apt-daily-upgrade.timer 2>/dev/null &&
      apt-config dump --format '%f=%v%n' APT::Periodic | awk -F= '{v[$1] = $2} END {exit !(v["APT::Periodic::Enable"] != "0" && v["APT::Periodic::Unattended-Upgrade"] !~ /^0?$/)}'; then
      updates=on
    fi
  fi
  if [ -e "$1/run/reboot-required" ]; then
    [ -s "$2/restart-since" ] || date -r "$1/run/reboot-required" +%s >"$2/restart-since"
    since=$(cat "$2/restart-since")
  else
    rm -f "$2/restart-since"
  fi
  case $(timedatectl show -p NTPSynchronized --value 2>/dev/null) in
    yes) clock=set ;;
    no) clock=alone ;;
  esac
  echo "$updates ${since:-0} $clock"
}
# disk_faults <root> <folder until the next boot> prints what is wrong with the
# machine's disks (E-1066), "none" when nothing is: raid:<array> when it lost a
# disk and nothing rebuilds it, errors:<disk>:<unix seconds> when the file
# system met damage within 30 days (the kernel counts until a check repaired
# it), readonly:<folder> when the system stopped writing to one it needs, and
# failing:<disk> when the disk says so itself, asked once an hour. Longhorn's
# volumes are disks here too (vendor IET, or a crypt device on one): an app's,
# not the machine's.
disk_faults() {
  local d dev last now out=''
  now=$(date +%s)
  for d in "$1"/sys/block/md*/md; do
    [ "$(cat "$d/degraded" 2>/dev/null || echo 0)" != 0 ] || continue
    case $(cat "$d/sync_action" 2>/dev/null) in recover | resync) continue ;; esac
    dev=${d%/md}
    out+=" raid:${dev##*/}"
  done
  for d in "$1"/sys/fs/ext4/*; do
    [ "$(cat "$d/errors_count" 2>/dev/null || echo 0)" != 0 ] || continue
    dev=${d##*/} last=$(cat "$d/last_error_time" 2>/dev/null)
    ! grep -qs IET "$1/sys/class/block/$dev"/{device,../device,slaves/*/device}/vendor || continue
    [ $((now - ${last:-0})) -gt 2592000 ] || out+=" errors:$dev:$last"
  done
  out+=$(awk '$1 ~ "^/dev/" && $4 ~ /^ro(,|$)/ && $2 ~ "^/(var(/lib(/rancher|/longhorn)?)?)?$" {printf " readonly:%s", $2}' "$1/proc/mounts" 2>/dev/null)
  if command -v smartctl >/dev/null; then
    if [ -z "$(find "$2/failing" -mmin -60 2>/dev/null)" ]; then
      for d in "$1"/sys/block/{sd*,nvme*n*}; do
        [ -e "$d" ] && ! grep -qs IET "$d/device/vendor" || continue
        smartctl -H "/dev/${d##*/}" >/dev/null 2>&1
        [ $(($? & 8)) = 0 ] || printf ' failing:%s' "${d##*/}"
      done >"$2/failing"
    fi
    out+=$(cat "$2/failing")
  fi
  out=${out# }
  echo "${out:-none}"
}
# watchdog_kubectl reaches the API as this machine's kubelet: it reads and
# annotates its own Node, nothing else. On a machine that joined it goes to
# the server of watchdog_run directly: the kubelet's own address is a proxy
# of k3s-agent, gone while k3s-agent is.
watchdog_kubectl() { timeout 30 k3s kubectl --kubeconfig /var/lib/rancher/k3s/agent/kubelet.kubeconfig ${server:+--server "$server"} --request-timeout=20s "$@"; }
# watchdog_run <k3s service> [server] checks once and takes the next step.
# On a machine that joined, server is the k3s server's address: while it
# does not answer, a restart here cannot bring k3s back, and the server's
# machine heals itself. What it did (a reboot, or a stop at its limit or on a
# full disk) it
# leaves on its Node for the operator to mail (E-212). WATCHDOG_ROOT moves
# its files for lib_test.sh.
watchdog_run() {
  local service=$1 server=${2:-} root=${WATCHDOG_ROOT:-}
  local state=$root/var/lib/cell/watchdog run=$root/run/cell-watchdog
  local now node says seen problem='' mark='' began checked failures restarted work kind since addrs system disks renewed ends next
  # node.sh restarts k3s itself while it runs; one that hangs for 15
  # minutes counts as over.
  if [ -n "$(find "$root/run/cell-node.updating" -mmin -15 2>/dev/null)" ] && kill -0 "$(cat "$root/run/cell-node.updating")" 2>/dev/null; then
    return 0
  fi
  mkdir -p "$state" "$run"
  now=$(date +%s)
  node=$(hostname | tr '[:upper:]' '[:lower:]')
  # What the Node says, in one question, a line each: every question starts a
  # large program (E-1469). None says that the API did not answer.
  says=$(watchdog_kubectl get node "$node" -o jsonpath='{"on\n"}{.metadata.annotations.cell\.internal/watchdog-mailed}{"\n"}{.metadata.annotations.cell\.internal/addresses6}|{.metadata.annotations.cell\.internal/disks}|{.metadata.annotations.cell\.internal/system}{"\n"}{.metadata.annotations.cell\.internal/planned-until}{"\n"}{.metadata.annotations.cell\.internal/heal}{"\n"}{.metadata.annotations.cell\.internal/restart-until}{"\n"}' 2>/dev/null) || says=
  mapfile -t seen <<<"$says"
  # Its reports wait in line until the operator mailed them, one at a time.
  if [ -s "$state/reports" ] && [ "${seen[1]:-}" = "$(head -n 1 "$state/reports")" ]; then
    tail -n +2 "$state/reports" >"$state/reports.new" && mv "$state/reports.new" "$state/reports"
  fi
  [ ! -s "$state/reports" ] || watchdog_kubectl annotate --overwrite node "$node" "cell.internal/watchdog=$(head -n 1 "$state/reports")" >/dev/null
  # The machine's own IPv6 addresses (E-435), the state of its system and what
  # is wrong with its disks, when they changed.
  addrs=$(machine_addresses6)
  system=$(system_state "$root" "$run")
  disks=$(disk_faults "$root" "$run")
  if [ "${seen[2]:-}" != "$addrs|$disks|$system" ]; then
    watchdog_kubectl annotate --overwrite node "$node" "cell.internal/addresses6=$addrs" "cell.internal/disks=$disks" "cell.internal/system=$system" >/dev/null 2>&1
  fi
  # k3s a person turned off stays off.
  systemctl is-enabled -q "$service" || return 0
  # Planned work (E-421) is left alone while it lasts, above all a package
  # upgrade, which a restart or reboot could break past any undo; the Node
  # says what it is, and the count starts over once it ended. It keeps the
  # end of an admin's window, which holds while the API does not answer
  # (the server's own upgrade) and after a reboot.
  [ -z "$says" ] || echo "${seen[3]:-}" >"$state/planned-until"
  work=$(planned_work "$root" "$now" "$(cat "$state/planned-until" 2>/dev/null)")
  if [ -n "$work" ]; then
    read -r kind since _ 2>/dev/null <"$run/planned" || kind=''
    if [ "$kind" != "$work" ]; then
      since=$now
      echo "$work $since" >"$run/planned"
    fi
    [ "$work" = window ] || watchdog_kubectl annotate --overwrite node "$node" "cell.internal/planned=$now $work $since" >/dev/null
    rm -f "$run/failures" "$run/restarted" "$run/mark"
    return 0
  fi
  # One try: a mark not removed goes stale on its own (10 minutes).
  if [ -e "$run/planned" ]; then
    watchdog_kubectl annotate node "$node" cell.internal/planned- >/dev/null 2>&1
    rm "$run/planned"
  fi
  # A joined machine waits for the server's API: k3s-agent needs it ready
  # to start, so a restart gets its 10 minutes from when the API is back.
  if [ -n "$server" ]; then
    if ! watchdog_kubectl get --raw /readyz >/dev/null 2>&1; then
      touch "$run/waited"
      return 0
    fi
    if [ -e "$run/waited" ]; then
      rm "$run/waited"
      [ ! -e "$run/restarted" ] || echo "$now" >"$run/restarted"
    fi
  fi
  if ! systemctl is-active -q "$service"; then
    problem="$service does not run"
  elif ! curl -fsS --max-time 10 -o /dev/null http://127.0.0.1:10248/healthz; then
    problem="the kubelet does not answer"
  elif ! timeout 30 k3s crictl --timeout 20s ps -q >/dev/null; then
    problem="the container runtime does not answer"
  elif [ -z "$server" ] && ! watchdog_kubectl get --raw /livez >/dev/null 2>&1; then
    # The server's own API; a joined machine leaves it to the server's
    # watchdog.
    problem="the API does not answer"
  else
    # Without the API it cannot tell: it keeps what it counted.
    [ -n "$says" ] || return 0
    read -r began checked _ <<<"${seen[4]:-}"
    if [[ $began =~ ^[1-9][0-9]*$ && $checked =~ ^[1-9][0-9]*$ ]] && [ $((now - checked)) -lt 300 ] &&
      [ "$began" != "$(cat "$state/healed" 2>/dev/null)" ]; then
      problem="pods on it do not stop" mark=$began
    fi
  fi
  if [ -z "$problem" ]; then
    rm -f "$run/failures" "$run/restarted" "$run/stopped" "$run/full" "$run/mark"
    # Between 5 and 6, past the window for updates, a start renews k3s'
    # certificates in time. One that did not help is tried again a week
    # later: the API is away for a moment each time.
    renewed=$(cat "$state/renewed" 2>/dev/null)
    if [ "$(date +%H)" = 05 ] && [ $((now - ${renewed:-0})) -ge 604800 ]; then
      ends=$(certificate_ends "$root")
      if [ -n "$ends" ] && echo "$now" >"$state/renewed"; then
        echo "$ends ends within 100 days: restarting $service, which renews it"
        systemctl --no-block restart "$service"
      fi
    fi
    # Nothing is wrong and nothing runs: the best moment for the restart an
    # update waits for. Without the record of it, none.
    if restart_now "$root" "$state" "$now" "${seen[5]:-}" "$system" && echo "$now" >"$state/updated"; then
      sync
      echo "an update of the system waits for a restart: rebooting"
      systemctl reboot
    fi
    return 0
  fi
  # Stopped at its limits, it leaves the machine to a person until a check
  # passes.
  [ ! -e "$run/stopped" ] || return 0
  # A k3s that the restart for a mark took down hides the mark.
  if [ -n "$mark" ]; then echo "$mark" >"$run/mark"; else mark=$(cat "$run/mark" 2>/dev/null) || mark=; fi
  failures=$(($(cat "$run/failures" 2>/dev/null || echo 0) + 1))
  # The operator's checks saw it for 10 minutes already.
  [ -z "$mark" ] || [ "$failures" -ge 3 ] || failures=3
  echo "$failures" >"$run/failures"
  restarted=$(cat "$run/restarted" 2>/dev/null || echo 0)
  [ -e "$state/reboots" ] || : >"$state/reboots"
  next=$(watchdog_next "$now" "$failures" "$restarted" <"$state/reboots")
  # On a full disk it waits for a person instead of rebooting, and starts
  # over with k3s once there is room.
  if [ "$next" = reboot ] && disk_full "$root"; then
    [ ! -e "$run/full" ] || return 0
    next=full
  elif [ "$next" = reboot ] && [ -e "$run/full" ]; then
    rm "$run/full"
    next=restart
  fi
  case $next in
    restart)
      echo "$problem: restarting $service"
      echo "$now" >"$run/restarted"
      systemctl --no-block restart "$service"
      ;;
    reboot)
      # Without the record of this reboot, no reboot.
      { awk -v now="$now" 'now - $1 < 86400' "$state/reboots" && echo "$now"; } >"$state/reboots.new" &&
        mv "$state/reboots.new" "$state/reboots" && sync || return
      echo "$mark" >"$state/healed"
      echo "$now reboot $problem" >>"$state/reports"
      sync
      echo "$problem: restarting $service did not heal it, rebooting"
      # A shutdown that hangs: systemd forces the reboot after 30 minutes.
      systemctl reboot
      ;;
    full)
      touch "$run/full"
      # A disk with no room at all takes no report: then it goes to the Node
      # right away.
      echo "$now full $problem" >>"$state/reports" ||
        watchdog_kubectl annotate --overwrite node "$node" "cell.internal/watchdog=$now full $problem" >/dev/null
      echo "$problem: no reboot, the disk is full"
      ;;
    stop)
      touch "$run/stopped"
      echo "$now stop $problem" >>"$state/reports"
      echo "$problem: no reboot, the machine rebooted within the hour or 3 times today"
      ;;
  esac
}
# watchdog_shutdown <k3s service> [server] tells the operator, as the
# machine shuts down, that this is planned (E-421): a reboot a person typed
# is over before the watchdog's next check, and the machine's absence would
# count. cell-planned.service runs it when systemd stops it, before k3s.
watchdog_shutdown() {
  local server=${2:-} now
  [ "$(systemctl is-system-running)" = stopping ] || return 0
  now=$(date +%s)
  watchdog_kubectl annotate --overwrite node "$(hostname | tr '[:upper:]' '[:lower:]')" "cell.internal/planned=$now shutdown $now" >/dev/null
}
# watchdog_script prints the watchdog's program.
watchdog_script() {
  printf '#!/usr/bin/env bash\n# The machine'"'"'s watchdog (E-212), written by node.sh.\nset -uo pipefail\n'
  declare -f watchdog_next planned_work restart_now disk_full certificate_ends machine_addresses6 stable_ip6s system_state disk_faults watchdog_kubectl watchdog_run watchdog_shutdown
  printf 'if [ "${1:-}" = --shutdown ]; then shift; watchdog_shutdown "$@"; else watchdog_run "$@"; fi\n'
}
# planned_unit <watchdog arguments> prints the unit whose stop says a
# shutdown is planned: it starts after k3s, so it stops before k3s does,
# while the network is still up.
planned_unit() { printf '[Unit]\nDescription=Tells the cell this machine shuts down as planned\nAfter=network-online.target k3s.service k3s-agent.service\n\n[Service]\nType=oneshot\nRemainAfterExit=yes\nExecStart=/bin/true\nExecStop=/usr/local/sbin/cell-watchdog --shutdown %s\nTimeoutStopSec=30s\n\n[Install]\nWantedBy=multi-user.target\n' "$1"; }
step "Machine watchdog"
watch_args=$service
[ "$role" = server ] || watch_args="$service https://$CELL_JOIN_SERVER:6443"
reload=0
put /usr/local/sbin/cell-watchdog "$(watchdog_script)"
chmod 755 /usr/local/sbin/cell-watchdog
put /etc/systemd/system/cell-watchdog.service "$(printf '[Unit]\nDescription=Machine watchdog of the cell\n\n[Service]\nType=oneshot\nTimeoutStartSec=5min\nEnvironment=HOME=/root\nExecStartPre=-/bin/sh -c "[ ! -e /var/lib/cell/ending ] || exec /usr/local/sbin/cell-remove --resume"\nExecStart=/usr/local/sbin/cell-watchdog %s\n' "$watch_args")"
put /etc/systemd/system/cell-watchdog.timer "$(printf '[Unit]\nDescription=Machine watchdog of the cell, every minute\n\n[Timer]\nOnBootSec=10min\nOnUnitActiveSec=1min\nAccuracySec=5s\n\n[Install]\nWantedBy=timers.target\n')"
put /etc/systemd/system/cell-planned.service "$(planned_unit "$watch_args")"
if [ -n "$node_ip6" ]; then
  # The machine's IPv6 node address at every boot, before k3s (E-435).
  put /etc/systemd/system/cell-ipv6.service "$(printf '[Unit]\nDescription=Fixed IPv6 node address of the cell\nBefore=k3s.service k3s-agent.service\n\n[Service]\nType=oneshot\nRemainAfterExit=yes\nExecStart=%s -6 addr replace %s/128 dev lo\n\n[Install]\nWantedBy=multi-user.target\n' "$(command -v ip)" "$node_ip6")"
fi
put /usr/local/sbin/cell-apparmor "$(apparmor_script)"
put /usr/local/sbin/cell-remove "$(remove_script)"
chmod 755 /usr/local/sbin/cell-remove
chmod 755 /usr/local/sbin/cell-apparmor
put /etc/systemd/system/cell-apparmor.service "$(apparmor_unit)"
# The TURN relay (E-252) sends from its ports on the cell's address. To any
# address of the machine it reaches only another relay port, never a service
# of the machine that the provider's firewall keeps from the internet (E-257). Apps'
# ports pass: kube-proxy rewrites them to their pods before this hook.
# relay_guard <address>... prints the rules, one per address of the cell.
relay_guard() {
  local addr fam
  printf 'table inet cell_relay\ndelete table inet cell_relay\ntable inet cell_relay {\n  chain input {\n    type filter hook input priority filter; policy accept;\n'
  for addr in "$@"; do
    fam=ip
    [[ $addr != *:* ]] || fam=ip6
    printf '    %s saddr %s udp sport 49152-49407 fib daddr type local udp dport != 49152-49407 drop\n' "$fam" "$addr"
  done
  printf '  }\n}'
}
# One source may hold only so many connections to the ingress ports at once
# (E-1081). A slow-header or slow-body flood (Slowloris, RUDY) ties up a
# connection each and never finishes a request, so Traefik's read timeout
# (up to 6 hours, for large uploads, E-1242) and the rate guard never see it; a
# cap on how many connections one source keeps open stops it, and leaves a real
# upload, which is a single connection, untouched. Counted in prerouting, where
# the visitor's own address still stands, before the ingress forwards the packet
# to Traefik (E-436): loopback, the pods and services (10.42/10.43, fd42/fd43)
# and the cell's own machines never count. A visitor is handed a whole IPv6 /64,
# so IPv6 counts per /64. conn_guard <limit> <address of the cell>... prints it.
conn_guard() {
  local limit=$1 addr fam
  shift
  printf 'table inet cell_conns\ndelete table inet cell_conns\ntable inet cell_conns {\n  chain prerouting {\n    type filter hook prerouting priority mangle; policy accept;\n    iif lo accept\n    ip saddr { 10.42.0.0/16, 10.43.0.0/16 } accept\n    ip6 saddr { fd42::/56, fd43::/112 } accept\n'
  for addr in "$@"; do
    fam=ip
    [[ $addr != *:* ]] || fam=ip6
    printf '    %s saddr %s accept\n' "$fam" "$addr"
  done
  printf '    tcp dport { 80, 443 } ct state new meter cell_c4 { ip saddr ct count over %s } drop\n' "$limit"
  printf '    tcp dport { 80, 443 } ct state new meter cell_c6 { ip6 saddr and ffff:ffff:ffff:ffff:: ct count over %s } drop\n' "$limit"
  printf '  }\n}'
}
if [ "$role" = server ]; then
  mkdir -p /etc/cell
  # shellcheck disable=SC2086 # no IPv6 address is no argument
  put /etc/cell/relay-guard.nft "$(relay_guard "$CELL_INGRESS_IP" ${CELL_INGRESS_IP6:-})"
  put /etc/systemd/system/cell-relay-guard.service "$(printf '[Unit]\nDescription=Keeps the TURN relay of the cell off the machine'"'"'s own services\n\n[Service]\nType=oneshot\nRemainAfterExit=yes\nExecStart=/usr/sbin/nft -f /etc/cell/relay-guard.nft\n\n[Install]\nWantedBy=multi-user.target\n')"
  nft -f /etc/cell/relay-guard.nft
  conn_limit=${CELL_CONN_LIMIT:-2048}
  # shellcheck disable=SC2086 # an unset IPv6 address is no argument
  put /etc/cell/conn-guard.nft "$(conn_guard "$conn_limit" "$CELL_INGRESS_IP" ${CELL_INGRESS_IP6:-} "$CELL_NODE_IP" ${node_ip6:-})"
  put /etc/systemd/system/cell-conn-guard.service "$(printf '[Unit]\nDescription=Caps the connections one source may hold to the cell'"'"'s ingress\n\n[Service]\nType=oneshot\nRemainAfterExit=yes\nExecStart=/usr/sbin/nft -f /etc/cell/conn-guard.nft\n\n[Install]\nWantedBy=multi-user.target\n')"
  nft -f /etc/cell/conn-guard.nft
fi
# A service with nothing behind it, because it starts, restarts or is off,
# says so at once (E-1235). Kubernetes means to refuse such a call, but the
# rules that guard the pods let it through before that, and it leaves for the
# internet, where nobody answers: whoever asked hung until it gave up, also
# after the service was back. What is still on its way to a service's own
# address here found no pod to go to.
service_guard() {
  printf 'table inet cell_services\ndelete table inet cell_services\ntable inet cell_services {\n  chain forward {\n    type filter hook forward priority filter - 10; policy accept;\n'
  printf '    iifname "cni0" %s meta l4proto tcp reject with tcp reset\n    iifname "cni0" %s reject\n' "ip daddr 10.43.0.0/16"{,} "ip6 daddr fd43::/112"{,}
  printf '  }\n}'
}
mkdir -p /etc/cell
put /etc/cell/service-guard.nft "$(service_guard)"
put /etc/systemd/system/cell-service-guard.service "$(printf '[Unit]\nDescription=Refuses calls to services of the cell that nothing serves\n\n[Service]\nType=oneshot\nRemainAfterExit=yes\nExecStart=/usr/sbin/nft -f /etc/cell/service-guard.nft\n\n[Install]\nWantedBy=multi-user.target\n')"
nft -f /etc/cell/service-guard.nft
# Pods never swap (E-611). The kubelet's NoSwap caps the containers it
# starts, not a sandbox's own process, and gVisor's sentry holds a sandboxed
# app's memory there: the pods' slice as a whole gets no swap, from the
# drop-in when the kubelet makes it at boot, and now.
mkdir -p /etc/systemd/system/kubepods.slice.d
put /etc/systemd/system/kubepods.slice.d/50-cell-noswap.conf "$(printf '[Slice]\nMemorySwapMax=0')"
[ "$reload" = 0 ] || systemctl daemon-reload
! systemctl is-active -q kubepods.slice || systemctl set-property --runtime kubepods.slice MemorySwapMax=0
[ "$role" != server ] || systemctl enable -q cell-relay-guard.service
[ "$role" != server ] || systemctl enable -q cell-conn-guard.service
systemctl enable -q cell-apparmor.service cell-service-guard.service
[ -z "$node_ip6" ] || systemctl enable -q cell-ipv6.service
systemctl enable --now -q cell-planned.service
# On the server install.sh turns it on once the release passed its checks:
# the release an update goes back to would keep it.
[ "$role" = server ] || systemctl enable --now -q cell-watchdog.timer
# The machine's IPv6 addresses on its Node right away (E-435): until every
# machine reported, the cell keeps IPv6 closed, and the watchdog's first run
# is 10 minutes after a boot. Best effort, while the Node registers.
node=$(hostname | tr '[:upper:]' '[:lower:]')
[ "$role" = server ] || server="https://$CELL_JOIN_SERVER:6443"
if [ -n "$node_ip6" ]; then
  for _ in $(seq 30); do
    watchdog_kubectl annotate --overwrite node "$node" "cell.internal/addresses6=$(machine_addresses6)" >/dev/null 2>&1 && break
    sleep 2
  done
fi
# Only a machine that has the sandbox takes pods that run in it (RuntimeClass
# cell-sandbox): the other machines of a cell get it one after the other.
for try in $(seq 30); do
  watchdog_kubectl label --overwrite node "$node" cell.internal/sandbox=true >/dev/null && break
  [ "$try" -lt 30 ] || die "the cluster does not know yet that this machine has the sandbox of own apps: run this again"
  sleep 2
done
rm -f /run/cell-node.updating
if [ "${joined:-}" = 1 ]; then
  step_end
  ui '\n  %s%s✓ Joined%s The machine shows up in the console under Machines in a few minutes.\n\n' "$ui_bold" "$ui_ok" "$ui_off"
fi
