#!/usr/bin/env bash
# Tests for lib.sh with a fake kubectl. Run: deploy/lib_test.sh
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Fake kubectl: behaviour comes from $FAKE (notfound | down | value). Calls go
# to $FAKE_LOG, env files passed via --from-env-file to $FAKE_ENV.
cat >"$tmp/kubectl" <<'EOF'
#!/usr/bin/env bash
echo "$*" >>"$FAKE_LOG"
for a in "$@"; do
  case $a in --from-env-file=*) cat "${a#--from-env-file=}" >>"$FAKE_ENV" ;; esac
done
case "$FAKE:$*" in
  *--dry-run=client*) echo "kind: Secret" ;;
  *"create -f -"*) cat >/dev/null ;;
  notfound:*) echo 'Error from server (NotFound): secrets "x" not found' >&2; exit 1 ;;
  down:*) echo 'The connection to the server was refused' >&2; exit 1 ;;
  value:*get*) printf '%s' "$(printf 'secret-pw' | base64)" ;;
  stalwart:*get*) echo 1 stalwart ;;
esac
EOF
chmod +x "$tmp/kubectl"
export PATH="$tmp:$PATH" FAKE_LOG="$tmp/log" FAKE_ENV="$tmp/env"
source "$here/lib.sh"

fails=0
check() { # description, expected, actual
  if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# functions <script> <name>... prints these functions of a script and nothing
# else. A range of sed's goes on into the code after a function of one line
# and runs that too (E-1116).
functions() {
  local script=$1 name
  shift
  for name in "$@"; do
    awk -v start="$name() {" '
      index($0, start) == 1 {on = 1; one = /}[[:space:]]*(#.*)?$/}
      on {print}
      on && (one || /^}/) {whole = 1; exit}
      END {exit !whole}' "$script" || { echo "echo 'no function $name in $script' >&2; exit 1"; return; }
  done
}

applied=$'configmap/cell-mesh configured\ndeployment.apps/cell-mesh unchanged\nsecret/mesh-router-state created'
check "configured sees a changed resource" 0 "$(configured "$applied" configmap/cell-mesh && echo 0 || echo 1)"
check "configured ignores an unchanged one" 1 "$(configured "$applied" deployment.apps/cell-mesh && echo 0 || echo 1)"
check "configured ignores a new one" 1 "$(configured "$applied" secret/mesh-router-state && echo 0 || echo 1)"
check "configured matches the whole name" 1 "$(configured "$applied" configmap/cell && echo 0 || echo 1)"
images=$'IMAGE TAG IMAGE ID SIZE\nr/op v1 sha256:a 39MB\nr/op v2 sha256:b 39MB\nr/op v3 sha256:c 39MB\nr/op <none> sha256:d 39MB\nr/op v0 sha256:c 39MB\nr/opx v1 sha256:e 1MB'
check "old_images names the repository's other images" "sha256:a sha256:b sha256:d" "$(old_images r/op v3 <<<"$images" | sort | xargs)"
check "old_images keeps all while the tag is missing" "" "$(old_images r/op v9 <<<"$images")"
check "old_images tells tag 01 from tag 1" "sha256:b" "$(printf 'r/op 01 sha256:a 1MB\nr/op 1 sha256:b 1MB\n' | old_images r/op 01)"
export FAKE=value; check "secret_value decodes" "secret-pw" "$(secret_value ns s password)"
export FAKE=notfound; check "secret_value on missing secret prints nothing" "" "$(secret_value ns s password)"
for c in "notfound|a cell without its own mail server goes on|ok" \
  "stalwart|a mail server an earlier run started stops the run|stopped" \
  "down|no_mail_server aborts on API error|stopped"; do
  IFS='|' read -r FAKE what want <<<"$c"
  export FAKE
  check "$what" "$want" "$( (CELL_INGRESS_IP=203.0.113.5 no_mail_server) >/dev/null 2>&1 && echo ok || echo stopped)"
done
export FAKE=down; check "secret_value aborts on API error" "1" "$( (secret_value ns s password >/dev/null 2>&1) && echo 0 || echo 1)"

# node.sh's port check (node.sh runs on its own, so the function comes from there)
eval "$(functions "$here/node.sh" node_iface ports_taken taken_ports)"
listeners=$(printf 'LISTEN 0 4096 100.64.0.7:443 0.0.0.0:*\nLISTEN 0 4096 127.0.0.1:80 0.0.0.0:*\nLISTEN 0 4096 192.0.2.100:443 0.0.0.0:*\n')
check "port check leaves other addresses alone" "" "$(ports_taken 192.0.2.10 <<<"$listeners")"
check "port check finds the cell address" "192.0.2.10:443" "$(printf '%s\nLISTEN 0 1 192.0.2.10:443 0.0.0.0:*\n' "$listeners" | ports_taken 192.0.2.10)"
check "port check finds a wildcard" "*:80" "$(printf 'LISTEN 0 1 *:80 *:*\n' | ports_taken 192.0.2.10)"
check "port check finds an IPv4-mapped address" "192.0.2.10:443" "$(printf 'LISTEN 0 1 [::ffff:192.0.2.10]:443 [::]:*\n' | ports_taken 192.0.2.10)"
check "port check finds the relay port" "0.0.0.0:3478" "$(printf 'UNCONN 0 0 0.0.0.0:3478 0.0.0.0:*\n' | ports_taken 192.0.2.10 3478)"
check "port check ignores other udp ports" "" "$(printf 'UNCONN 0 0 0.0.0.0:34780 0.0.0.0:*\n' | ports_taken 192.0.2.10 3478)"
check "port check finds the cell's IPv6 address" "[2001:db8::5]:443" "$(printf 'LISTEN 0 1 [2001:db8::5]:443 [::]:*\nLISTEN 0 1 [2001:db8::6]:443 [::]:*\n' | ports_taken 2001:db8::5)"
check "port check reads dots as dots" "" "$(printf 'LISTEN 0 1 192x0x2x10:443 0.0.0.0:*\n' | ports_taken 192.0.2.10)"
# ss fake: TCP_LISTENERS for -Hltnp, UDP_LISTENERS for -Hlunp.
ss() { case $1 in -Hltnp) printf '%s' "${TCP_LISTENERS:-}" ;; -Hlunp) printf '%s' "${UDP_LISTENERS:-}" ;; esac; }
check "free ports print nothing" "" "$(TCP_LISTENERS="" UDP_LISTENERS="" taken_ports 192.0.2.10)"
check "free ports print nothing with other listeners" "" "$(TCP_LISTENERS="$listeners" UDP_LISTENERS=$'UNCONN 0 0 127.0.0.1:3478 0.0.0.0:*\n' taken_ports 192.0.2.10)"
check "a taken relay port is named" " udp 0.0.0.0:3478" "$(UDP_LISTENERS=$'UNCONN 0 0 0.0.0.0:3478 0.0.0.0:*\n' taken_ports 192.0.2.10)"
check "taken web and relay ports are named" "*:80 udp 0.0.0.0:3478" "$(TCP_LISTENERS=$'LISTEN 0 1 *:80 *:*\n' UDP_LISTENERS=$'UNCONN 0 0 0.0.0.0:3478 0.0.0.0:*\n' taken_ports 192.0.2.10)"
check "a taken TURN tcp or mesh port is named" "192.0.2.10:3478 udp 0.0.0.0:41478" "$(TCP_LISTENERS=$'LISTEN 0 1 192.0.2.10:3478 0.0.0.0:*\n' UDP_LISTENERS=$'UNCONN 0 0 0.0.0.0:41478 0.0.0.0:*\n' taken_ports 192.0.2.10)"
check "the cell's own TURN server is no other program" "" "$(TCP_LISTENERS=$'LISTEN 0 1 192.0.2.10:3478 0.0.0.0:* users:(("turnserver",pid=7,fd=9))\n' UDP_LISTENERS=$'UNCONN 0 0 192.0.2.10:3478 0.0.0.0:* users:(("turnserver",pid=7,fd=8))\n' taken_ports 192.0.2.10)"
addrs=$'2: eth0    inet 192.0.2.10/32 scope global dynamic eth0\n3: enp7s0    inet 10.0.0.2/32 brd 10.0.0.2 scope global dynamic enp7s0\n4: tailscale0    inet 100.64.0.1/32 scope global tailscale0'
check "flannel takes the private interface" enp7s0 "$(node_iface 10.0.0.2 <<<"$addrs")"
check "flannel takes the public one on a single address" eth0 "$(node_iface 192.0.2.10 <<<"$addrs")"
check "an address of another machine has no interface" "" "$(node_iface 10.0.0.20 <<<"$addrs")"
# An update keeps the server, key and address a machine joined with (E-213),
# as k3s' install script quotes them.
# node.sh's preflight (E-354)
meminfo() { printf 'MemTotal: %d kB\nMemFree: 1000 kB\n' "$(($1 * 1024))"; }
df_line() { printf 'Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sda1 83886080 1 %d 1%% /\n' "$(($1 * 1048576))"; }
check "enough memory prints nothing" "" "$(meminfo 7600 | mem_short 7400)"
check "too little memory prints what the machine has" "5.8 GB" "$(meminfo 5900 | mem_short 7400)"
check "enough disk prints nothing" "" "$(df_line 35 | disk_short 30)"
check "too little disk prints what is free" "12 GB" "$(df_line 12 | disk_short 30)"
check "Ubuntu 24.04 is tested" "" "$(printf 'ID=ubuntu\nVERSION_ID="24.04"\nPRETTY_NAME="Ubuntu 24.04.2 LTS"\n' | os_untested)"
check "Ubuntu 26.04 is tested" "" "$(printf 'ID=ubuntu\nVERSION_ID="26.04"\n' | os_untested)"
check "Ubuntu 22.04 is untested" "Ubuntu 22.04 LTS" "$(printf 'ID=ubuntu\nVERSION_ID="22.04"\nPRETTY_NAME="Ubuntu 22.04 LTS"\n' | os_untested)"
check "Debian is untested" "Debian GNU/Linux 12" "$(printf 'ID=debian\nVERSION_ID="12"\nPRETTY_NAME="Debian GNU/Linux 12"\n' | os_untested)"
eval "$(functions "$here/node.sh" join_settings)"
printf "K3S_TOKEN='K10abc::id.secret'\nK3S_URL='https://10.0.0.2:6443'\n" >"$tmp/k3s-agent.env"
printf 'node-ip: 100.64.0.7\nflannel-iface: tailscale0\n' >"$tmp/k3s-config.yaml"
check "a joined machine keeps its join" "10.0.0.2 K10abc::id.secret 100.64.0.7" "$(join_settings "$tmp/k3s-agent.env" "$tmp/k3s-config.yaml")"
check "a missing config keeps no address" "10.0.0.2 K10abc::id.secret " "$(join_settings "$tmp/k3s-agent.env" "$tmp/none.yaml")"
printf "K3S_URL='https://10.0.0.2:6443'\n" >"$tmp/k3s-agent.env"
check "a join without token stops the update" stopped "$(join_settings "$tmp/k3s-agent.env" "$tmp/k3s-config.yaml" >/dev/null && echo ok || echo stopped)"
printf "K3S_TOKEN='K10abc::id.secret'\n" >"$tmp/k3s-agent.env"
check "a join without server stops the update" stopped "$(join_settings "$tmp/k3s-agent.env" "$tmp/k3s-config.yaml" >/dev/null && echo ok || echo stopped)"
# A cell runs IPv6 from its install on, with a fixed IPv6 node address per
# machine; a rerun keeps what the config says (E-432, E-435).
eval "$(functions "$here/node.sh" node_ip6 had_ipv6 stable_ip6s relay_guard conn_guard service_guard)"
check "the IPv6 node address carries the IPv4 one" fd44::a00:5 "$(node_ip6 10.0.0.5)"
check "the IPv6 node address of a public machine" fd44::c000:20a "$(node_ip6 192.0.2.10)"
v6=$'2: eth0    inet6 2001:db8:1::99/64 scope global temporary dynamic \\       valid_lft 86000sec preferred_lft 14000sec\n2: eth0    inet6 2001:db8:1::7/64 scope global tentative \\       valid_lft forever preferred_lft forever\n2: eth0    inet6 fd00:1::10/64 scope global \\       valid_lft forever preferred_lft forever\n2: eth0    inet6 2001:db8:1::10/64 scope global \\       valid_lft forever preferred_lft forever\n1: lo    inet6 fd44::a00:5/128 scope global \\       valid_lft forever preferred_lft forever\n2: eth0    inet6 2001:db8:1::10/64 scope global \\       valid_lft forever preferred_lft forever'
check "the machine's stable IPv6 addresses, the internet's first, none of the cell's" "2001:db8:1::10 fd00:1::10" "$(stable_ip6s <<<"$v6")"
check "no IPv6 address, none" "" "$(stable_ip6s </dev/null)"
printf 'node-ip: 192.0.2.10,fd44::c000:20a\nflannel-iface: eth0\n' >"$tmp/k3s-dual.yaml"
check "a dual config had IPv6" yes "$(had_ipv6 "$tmp/k3s-dual.yaml" && echo yes || echo no)"
check "an IPv4 config had none" no "$(had_ipv6 "$tmp/k3s-config.yaml" && echo yes || echo no)"
printf "K3S_TOKEN='K10abc::id.secret'\nK3S_URL='https://10.0.0.2:6443'\n" >"$tmp/k3s-agent.env"
check "a dual machine keeps both addresses" "10.0.0.2 K10abc::id.secret 192.0.2.10,fd44::c000:20a" "$(join_settings "$tmp/k3s-agent.env" "$tmp/k3s-dual.yaml")"
check "the relay guard covers both addresses" "2" "$(relay_guard 192.0.2.10 2001:db8::5 | grep -c 'saddr .* udp sport 49152-49407')"
check "the relay guard says ip6 for IPv6" "ip6 saddr 2001:db8::5" "$(relay_guard 192.0.2.10 2001:db8::5 | grep -o 'ip6 saddr [^ ]*')"
# What no service took is refused at once, by TCP's own way and for the rest,
# at the addresses the cluster gives its services (E-1235).
check "the service guard refuses on IPv4 and IPv6" "ip daddr 10.43.0.0/16 meta l4proto tcp reject with tcp reset|ip daddr 10.43.0.0/16 reject|ip6 daddr fd43::/112 meta l4proto tcp reject with tcp reset|ip6 daddr fd43::/112 reject" \
  "$(service_guard | sed -n 's/^ *iifname "cni0" //p' | paste -sd'|')"
check "at the addresses node.sh gives them" 2 "$(grep -c 'service-cidr: 10.43.0.0/16,fd43::/112\|10.43.0.0/16"{,} "ip6 daddr fd43::/112' "$here/node.sh")"
check "the connection guard caps both families at the limit" "2" "$(conn_guard 2048 192.0.2.10 2001:db8::5 | grep -c 'ct count over 2048')"
check "the connection guard counts IPv6 per /64" "ip6 saddr and ffff:ffff:ffff:ffff::" "$(conn_guard 2048 192.0.2.10 | grep -o 'ip6 saddr and [^ ]*')"
check "the connection guard spares the cell's pods and services" "2" "$(conn_guard 2048 192.0.2.10 | grep -c 'saddr {')"
check "the connection guard spares the cell's own address" "ip saddr 192.0.2.10" "$(conn_guard 2048 192.0.2.10 2001:db8::5 | grep -o 'ip saddr 192.0.2.10')"
# The cell's IPv6 address: the stable one from the internet's space on the
# interface of the IPv6 default route (E-435).
check "the cell's IPv6 address" 2001:db8:1::10 "$(public_ip6 <<<"$v6" 3<<<"default via fe80::1 dev eth0 proto ra metric 100")"
check "no IPv6 default route, no address" "" "$(public_ip6 <<<"$v6" 3</dev/null)"
check "only the default route's interface" "" "$(public_ip6 <<<"$v6" 3<<<"default via fe80::1 dev eth1 proto ra")"
# The cell's addresses follow the machine's (E-453): only those the last
# run found itself, and the machine's own only once it lost them.
check "the addresses a machine holds for good" "2001:db8:1::10 fd00:1::10" "$(held_addrs <<<"$v6" | grep -v '^fd4[234]:' | sort -u | xargs)"
moved() { # <last run, key=value ...> <IPv4 now> <IPv6 now> <seen now> <held>
  tr ' ' '\n' <<<"$1" >"$tmp/addresses"
  tr ' ' '\n' <<<"$5" | moved_addresses "$tmp/addresses" "$2" "$3" "$4" | xargs
}
at4="node=10.0.0.5 ip4=10.0.0.5 found4=10.0.0.5" at6="ip6=2001:db8::5 found6=2001:db8::5"
check "addresses that hold are no move" "" "$(moved "$at4 $at6 public=192.0.2.1 foundpublic=192.0.2.1" 10.0.0.5 2001:db8::5 192.0.2.1 "10.0.0.5 2001:db8::5")"
check "a new IPv4 address, the machines' network too" "CELL_INGRESS_IP=10.0.0.9 CELL_NODE_IP=10.0.0.9" "$(moved "$at4 $at6" 10.0.0.9 2001:db8::5 "" "10.0.0.9 2001:db8::5")"
check "a private network between the machines stays" "CELL_INGRESS_IP=192.0.2.9" "$(moved "node=10.0.0.5 ip4=192.0.2.5 found4=192.0.2.5" 192.0.2.9 "" "" "192.0.2.9 10.0.0.5")"
check "another default route is no move" "" "$(moved "$at4" 10.8.0.2 "" "" "10.0.0.5 10.8.0.2")"
check "an address a person chose stays" "" "$(moved "node=10.0.0.5 ip4=192.0.2.8 found4=10.0.0.5 ip6= found6=2001:db8::5 public=192.0.2.1 foundpublic=192.0.2.2" 10.0.0.9 2001:db8::9 192.0.2.3 "10.0.0.9 2001:db8::9")"
check "a new IPv6 prefix" "CELL_INGRESS_IP6=2001:db8:9::5" "$(moved "$at4 $at6" 10.0.0.5 2001:db8:9::5 "" "10.0.0.5 2001:db8:9::5")"
check "a second IPv6 address is no move" "" "$(moved "$at4 $at6" 10.0.0.5 2001:db8::7 "" "10.0.0.5 2001:db8::7 2001:db8::5")"
check "IPv6 that comes and goes" "CELL_INGRESS_IP6=2001:db8::5 CELL_INGRESS_IP6=none" "$(moved "$at4 ip6= found6=" 10.0.0.5 2001:db8::5 "" 10.0.0.5) $(moved "$at4 $at6" 10.0.0.5 "" "" 10.0.0.5)"
check "the router's new address" "CELL_PUBLIC_IP=192.0.2.7" "$(moved "$at4 ip6= found6= public=192.0.2.1 foundpublic=192.0.2.1" 10.0.0.5 "" 192.0.2.7 10.0.0.5)"
check "no router named, a naming service that does not answer" "|" "$(moved "$at4 public= foundpublic=" 10.0.0.5 "" 192.0.2.7 10.0.0.5)|$(moved "$at4 public=192.0.2.1 foundpublic=192.0.2.1" 10.0.0.5 "" "" 10.0.0.5)"
# The kubelet removes unused images before the cell's line at 75 % used (E-104).
eval "$(functions "$here/node.sh" kubelet_conf)"
gc=$(kubelet_conf 2>/dev/null) || true
high=$(awk '$1 == "imageGCHighThresholdPercent:" {print $2}' <<<"$gc")
low=$(awk '$1 == "imageGCLowThresholdPercent:" {print $2}' <<<"$gc")
check "image GC starts before the cell's line" yes "$([ "${high:-100}" -lt 75 ] && [ "${low:-100}" -lt "${high:-0}" ] && echo yes || echo no)"
check "a machine names all its images" 1 "$(grep -c '^nodeStatusMaxImages: -1$' <<<"$gc")"
check "a failed container starts again within a minute" "crashLoopBackOff: maxContainerRestartPeriod: 60s" "$(grep -A 1 '^crashLoopBackOff:$' <<<"$gc" | xargs)"
check "unused images go after an age" 1 "$(grep -c '^imageMaximumGCAge: [1-9][0-9]*h$' <<<"$gc")"
# The kubelet holds memory back for k3s and stops pods before the kernel
# must (E-601).
eval "$(functions "$here/node.sh" kubelet_room)"
room=$(kubelet_room server 8388608 4)
check "an 8 GiB server holds back GKE's share and the control plane's" "330m 2867Mi" "$(awk '$1 == "cpu:" {c = $2} $1 == "memory:" && !m {m = $2} END {print c, m}' <<<"$room")"
check "pods stop at 4 % free, gently at 8 % after a minute" "327Mi 655Mi 1m" "$(awk '$1 == "memory.available:" {printf "%s%s", s, $2; s = " "}' <<<"$room")"
check "k3s' disk lines stay" 2 "$(grep -c '^  \(nodefs\|imagefs\).available: 5%$' <<<"$room")"
check "a disk that can hold no more files stops pods too" 2 "$(grep -c '^  \(nodefs\|imagefs\).inodesFree: 5%$' <<<"$room")"
check "one app cannot take all processes, nor can all of them" "2000 16384" "$(awk '$1 == "pid:" {gsub("\"", "", $2); r = $2} $1 == "podPidsLimit:" {print r, $2}' <<<"$room")"
check "a joining machine holds back no control plane" "1843Mi" "$(kubelet_room agent 8388608 4 | awk '$1 == "memory:" {print $2; exit}')"
check "a small machine keeps 256 MiB free" "256Mi" "$(kubelet_room agent 2097152 1 | awk '$1 == "memory.available:" {print $2; exit}')"
mkdir -p "$tmp/net/eth0/device" "$tmp/net/enp7s0/device" "$tmp/net/docker0"
addrs4=$'2: eth0    inet 192.0.2.10/32 scope global eth0\n3: enp7s0    inet 10.0.0.2/32 scope global enp7s0\n4: docker0    inet 172.17.0.1/16 scope global docker0\n5: tailscale0    inet 100.64.0.1/32 scope global tailscale0'
check "the private network card is found" 10.0.0.2 "$(private_addrs "$tmp/net" <<<"$addrs4")"
check "no private network, no address" "" "$(private_addrs "$tmp/net" <<<"${addrs4/10.0.0.2/203.0.113.5}")"
check "172.16/12 is private" 0 "$(private_ip 172.31.0.1; echo $?)"
check "a name is no private address" 1 "$(private_ip 10.example.com; echo $?)"
check "172.32 is not private" 1 "$(private_ip 172.32.0.1; echo $?)"
check "DNS ports on IPv4 alone" '{name: dns-udp, containerPort: 5353, protocol: UDP, hostPort: 53, hostIP: "203.0.113.7"}, {name: dns-tcp, containerPort: 5353, protocol: TCP, hostPort: 53, hostIP: "203.0.113.7"}' "$(dns_ports 203.0.113.7 '')"
check "DNS ports on IPv6 too" 4 "$(dns_ports 203.0.113.7 2001:db8::7 | grep -o 'hostPort: 53' | wc -l | tr -d ' ')"
check "DNS ports name IPv6 apart" 1 "$(dns_ports 203.0.113.7 2001:db8::7 | grep -c 'dns-tcp6, containerPort: 5354, protocol: TCP, hostPort: 53, hostIP: \"2001:db8::7\"')"
check "DNS ports refuse what is no address" 1 "$(dns_ports '1.2.3.4"}, {x: 1' '' >/dev/null 2>&1; echo $?)"
check "mail from the cell's own address" 203.0.113.5 "$(mail_address 203.0.113.5 203.0.113.5)"
check "mail from behind 1:1 NAT" 203.0.113.5 "$(mail_address 203.0.113.5 10.0.0.2)"
check "no route, the cell's address" 203.0.113.5 "$(mail_address 203.0.113.5 '')"
check "mail from another public address: no own server" "" "$(mail_address 203.0.113.5 198.51.100.7)"
check "behind NAT: no own server" "" "$(mail_address 10.0.0.2 203.0.113.5)"
check "a local cell: no own server" "" "$(mail_address 127.0.0.1 '')"
# The one question (E-1640): what somebody typed or copied becomes a domain, and
# what is none stays out.
for d in "cell.example.com|cell.example.com" " Cell.Example.com. |cell.example.com" "https://cell.example.com/start?x=1|cell.example.com" "*.cell.example.com|cell.example.com" \
  "müller-bau.de|xn--mller-bau-q9a.de" "example.com:443|example.com" "example|" "203.0.113.7|" "|" "my cell|" "a_b.example.com|" "-a.example.com|" "H4sIAAAAAAAAA_-Kz|"; do
  check "a domain out of \"${d%|*}\"" "${d#*|}" "$(domain_of "${d%|*}")"
done
check "only names of one's own network do without a public certificate" "cell.test office.internal nas.home.arpa" \
  "$(for d in cell.test office.internal nas.home.arpa cell.example.com test.example.com local.de; do ! home_name "$d" || echo "$d"; done | xargs)"
# What the DNS records lack, for a server on the internet and one behind a router.
wrong() { # <A> <AAAA> [the cell's address] [settings...]
  (got=$1 got6=$2 CELL_INGRESS_IP=${3:-203.0.113.7} CELL_INGRESS_IP6=2001:db8::7 CELL_PUBLIC_IP="" CELL_LOST_ADDRESS=""
  shift 2; [ $# = 0 ] || shift; for kv in "$@"; do export "$kv"; done; dns_wrong)
}
check "the record is right" "" "$(wrong 203.0.113.7 "")"
check "both records are right" "" "$(wrong 203.0.113.7 2001:db8::7)"
check "there is no record" none "$(wrong "" "")"
check "it leads to a page of the provider" other "$(wrong 198.51.100.1 "")"
check "only the IPv6 one leads elsewhere" six "$(wrong 203.0.113.7 2001:db8::9)"
check "it leads to the lost server" old "$(wrong 198.51.100.1 "" 203.0.113.7 CELL_LOST_ADDRESS=198.51.100.1)"
check "a router's address is fine, whichever it is" "" "$(wrong 198.51.100.1 "" 192.168.1.5)"
check "a router's address the run names is fine" "" "$(wrong 198.51.100.1 "" 203.0.113.7 CELL_PUBLIC_IP=198.51.100.1)"
# The wait: at a terminal it says what to set once, and goes on by itself.
points() ( # <what the names answer, one look a word> [asks]
  answers=($1) asks=${2:-} action=Installing recovery=/none CELL_DOMAIN=cell.example.com CELL_INGRESS_IP=${PRIVATE:-203.0.113.7} CELL_INGRESS_IP6="" CELL_PUBLIC_IP="" n=0
  dns_look() { got=${answers[n]:-${answers[-1]}} got6=""; [ "$got" != - ] || got=""; n=$((n + 1)); }
  dns_keeper() { zone=example.com keeper=provider.example; }
  read() { if [ "$1" = -rsn ]; then [ "${ENTER:-}" = 1 ] || return $([ -n "${GONE:-}" ] && echo 1 || echo 142); else builtin read "$@"; fi; }
  sleep() { :; }
  progress() { :; }
  ui_link_wait() { :; }
  dns_points
)
out=$(points "- - 203.0.113.7" 1 2>&1) && rc=0 || rc=$?
check "the record to set stands there once, as the provider's page asks for it" "0:1:0" "$rc:$(grep -c 'A  *\*\.cell  *203.0.113.7' <<<"$out"):$(grep -c 'provider.example' <<<"$out")"
out=$(points "198.51.100.1 203.0.113.7" 1 2>&1) && rc=0 || rc=$?
check "a record to another server is said, and waited for" "0:1:0" "$rc:$(grep -c 'another server (198.51.100.1)' <<<"$out"):$(grep -c CELL_PUBLIC_IP <<<"$out")"
out=$(ENTER=1 points "198.51.100.1" 1 2>&1) && rc=0 || rc=$?
check "Enter goes on behind a proxy" "0:1" "$rc:$(grep -c "Ports 80 and 443 have to lead from 198.51.100.1" <<<"$out")"
out=$(points "- 198.51.100.1" 2>&1) && rc=0 || rc=$?
check "a run nobody watches waits for a record, whichever it is" "0:1" "$rc:$(grep -c "Ports 80 and 443 have to lead from 198.51.100.1" <<<"$out")"
out=$(PRIVATE=10.1.0.4 points "- 198.51.100.1" 1 2>&1) && rc=0 || rc=$?
check "a server behind a router never asks for a record to its private address" "0:1:0" "$rc:$(grep -c 'A  *\*\.cell  *the public address' <<<"$out"):$(grep -c 'A  *\*\.cell  *10' <<<"$out")"
out=$(points "- 198.51.100.1" 2>&1)
check "and says once what it waits for" 1 "$(grep -c 'point \*.cell.example.com (A) to 203.0.113.7' <<<"$out")"
out=$(GONE=1 points "-" 1 2>&1) && rc=0 || rc=$?
check "a terminal that went away ends the wait" 130 "$rc"
unset -f wrong points
looked() { (local them=("$@"); getent() { printf '%s STREAM x\n' "${them[@]}"; }; CELL_DOMAIN=c.example.com CELL_INGRESS_IP=203.0.113.7; dns_look; echo "$got"); }
check "a proxy's addresses are the same in any order" "104.21.5.5 104.21.5.5" "$(looked 172.67.1.1 104.21.5.5) $(looked 104.21.5.5 172.67.1.1)"
check "the cell's own address counts among several" 203.0.113.7 "$(looked 104.21.5.5 203.0.113.7)"
# A joining machine runs the script from /tmp (E-1640).
mkdir "$tmp/join"
echo 'echo planted' >"$tmp/join/words.sh"
cat "$here/versions.env" "$here/ui.sh" - >"$tmp/join/tmp.x" <<<'told "Installing the cell"; refuse "no"'
check "a join script takes no words lying beside it, and fails without one of the shell's" "Installing the cell| error: no" "$(CELL_SPEAKS=de CELL_STEP_FILE="" bash "$tmp/join/tmp.x" 2>&1 | paste -sd '|' | sed 's/|  */| /g; s/|| /| /; s/|*$//')"
check "without the German a text stays English" "Installing the cell" "$(CELL_SPEAKS=de; german() { return 1; }; told "Installing the cell")"
# A terminal that closed halfway: no trap's words stand in for its width (found
# by first-test).
check "without a terminal a text is as wide as one reads easily" 76 "$(setsid -w bash -Eec 'trap "echo failed" ERR; . "$1"; ui_text_width' - "$here/ui.sh" 2>&1 </dev/null)"
# At a terminal set to German all of it is German, with what changes in it.
check "the terminal's language" "de de en en en" "$(for l in de_DE.UTF-8 de en_US.UTF-8 C den; do (unset LC_MESSAGES; LC_ALL=$l; speaks) 2>/dev/null; done | xargs)"
check "a text in German, with what changes in it" "Backup der Datenbanken|sent zurück|Console: 3 von 8 bereit" "$(german "database backup plugin")|$(german "sent zurück")|$(german "Console: 3 of 8 ready")"
check "every German text has its English one in the scripts" "" "$(german_words | perl -00 -e '
  local $/; my $all = ""; for my $f (@ARGV) { open my $h, "<", $f; $all .= <$h>; }
  local $/ = ""; while (<STDIN>) { chomp; my ($en, $de) = split /\n/, $_, 2; print "no German: $en\n" unless $de;
    my $re = join ".{1,120}?", map quotemeta, split /\{\}/, $en, -1; print "$en\n" unless $all =~ /$re/ }' "$here"/{install,bootstrap,node,lib,backup-storage,ui,watch}.sh)"
printf 'CELL_TLS=selfsigned\nCELL_ACME_EMAIL=\nCELL_DOMAIN=c.example.com\n' >"$tmp/install.env"
check "a saved setting fills in what the run does not set" "selfsigned c.example.com" "$(unset CELL_TLS CELL_ACME_EMAIL CELL_DOMAIN; load_settings "$tmp/install.env"; echo "$CELL_TLS $CELL_DOMAIN")"
check "a saved setting comes under its new name" "c.example.com" "$(unset CELL_TLS CELL_ACME_EMAIL CELL_DOMAIN; renamed_settings="CELL_X=CELL_Y CELL_DOMAIN=CELL_HOME"; load_settings "$tmp/install.env"; echo "$CELL_HOME")"
check "an email on a rerun turns self-signed into acme" acme "$(CELL_ACME_EMAIL=a@b.example; unset CELL_TLS; load_settings "$tmp/install.env"; echo "$CELL_TLS")"
check "an email with CELL_TLS keeps the given one" selfsigned "$(CELL_ACME_EMAIL=a@b.example CELL_TLS=selfsigned; load_settings "$tmp/install.env"; echo "$CELL_TLS")"
printf 'CELL_PUBLIC_IP=203.0.113.9\nCELL_APPS_DOMAIN=example-apps.com\n' >"$tmp/public.env"
check "none clears a saved router address and second domain" "[][]" "$(CELL_PUBLIC_IP=none CELL_APPS_DOMAIN=none; load_settings "$tmp/public.env"; echo "[$CELL_PUBLIC_IP][$CELL_APPS_DOMAIN]")"
check "without a setting the saved router address stays" "203.0.113.9" "$(unset CELL_PUBLIC_IP; load_settings "$tmp/public.env"; echo "$CELL_PUBLIC_IP")"
check "no IPv6 setting takes the address found" "2001:db8::5" "$(unset CELL_INGRESS_IP6; ingress_ip6 2001:db8::5; echo "$CELL_INGRESS_IP6")"
check "IPv6 none stays none over an update" "[]" "$(CELL_INGRESS_IP6=none; ingress_ip6 2001:db8::5; save_settings "$tmp/ip6.env" CELL_DOMAIN
  unset CELL_INGRESS_IP6; load_settings "$tmp/ip6.env"; ingress_ip6 2001:db8::5; echo "[$CELL_INGRESS_IP6]")"
check "a chosen IPv6 address is not kept: the next run finds it anew" "2001:db8::5" "$(CELL_INGRESS_IP6=2001:db8::9; ingress_ip6 2001:db8::5; save_settings "$tmp/ip6.env" CELL_DOMAIN
  unset CELL_INGRESS_IP6; load_settings "$tmp/ip6.env"; ingress_ip6 2001:db8::5; echo "$CELL_INGRESS_IP6")"
# What an admin gives once and nothing else in the cell holds comes back on an
# update by itself, and a settings file may name it.
for v in CELL_CONN_LIMIT CELL_DNS01_RESOLVERS; do
  check "$v outlasts an update" 1 "$(grep -c "^saved=(.*\b$v\b" "$here/install.sh")"
  check "$v may stand in a settings file" yes "$([[ $known_settings == *[[:space:]]"$v"[[:space:]]* ]] && echo yes || echo no)"
done
ui_shown() { true; } # a terminal
check "a password is shown once with its note" $'  Login       secret-pw\n              note\n|' "$(FAKE=value show_once "$tmp/shown" Login ns s k note; echo "|"; FAKE=value show_once "$tmp/shown" Login ns s k note)"
ui_shown() { false; } # cloud-init's log
check "a password never goes into kept output, and stays to be shown" "0:1:no" \
  "$(out=$(FAKE=value show_once "$tmp/kept" Login ns s k note); echo "$(grep -c secret-pw <<<"$out"):$(grep -c 'kubectl -n ns get secret s' <<<"$out"):$([ -f "$tmp/kept" ] && echo yes || echo no)")"
ui_shown() { true; }
check "a missing password returns 2 and is not marked" "2 no" "$(FAKE=notfound show_once "$tmp/m2" L ns s k; echo "$? $([ -f "$tmp/m2" ] && echo yes || echo no)")"
check "an unreadable password fails and is not marked" "1 no" "$(FAKE=down show_once "$tmp/m1" L ns s k 2>/dev/null; echo "$? $([ -f "$tmp/m1" ] && echo yes || echo no)")"
# The link of the first person (E-681), with a kubectl that keeps the Secret.
linked() { # <what the cell holds: fresh | made | sent | none | down> <marker> [when a sent link was made] [its domain], in a subshell
  local -A has=()
  case $1 in fresh) has[token]=old ;; made) has[token]=old has[username]=anna ;; sent) has[token]=old has[link]="https://console.${4:-example.com}/welcome#old" ;; esac
  local sent_at=${3:-}
  secret_value() { [ "$held" != down ] || return 1; printf '%s' "${has[$3]:-}"; }
  kubectl() { case $* in *"delete secret cell-first-link"*) has=() ;; *creationTimestamp*) printf '%s' "$sent_at" ;; esac; }
  ensure_secret() { local kv; [ "${#has[@]}" = 0 ] || return 1; shift 3; for kv in "$@"; do has[${kv%%=*}]=${kv#*=}; done; }
  link_token() { echo new; }
  local held=$1 code=0
  CELL_DOMAIN=example.com first_link "$2" || code=$?
  echo "$code ${has[token]:-} ${has[link]:-} ${has[username]:-} $([ -f "$2" ] && echo marked || echo unmarked)"
}
check "a new cell shows its link, a new one each run" \
  $'  Open this link and create your account:\n\n  https://console.example.com/welcome#new\n\n  It works for 7 days. Whoever opens it first runs the cell.\n\n0 new https://console.example.com/welcome#new  marked' "$(linked fresh "$tmp/l1")"
check "a new link knows the account the last one made" "0 new https://console.example.com/welcome#new anna marked" "$(linked made "$tmp/l2" | tail -1)"
check "a cell without a link says nothing and stays unmarked" "2    unmarked" "$(linked none "$tmp/l3")"
check "an unreadable link fails" "1    unmarked" "$(linked down "$tmp/l4")"
ui_shown() { false; }
check "a link never goes into kept output" "0:1:0 new" "$(out=$(linked fresh "$tmp/l5"); echo "$(sed '$d' <<<"$out" | grep -c '#new'):$(grep -c 'get secret cell-first-link' <<<"$out"):$(tail -1 <<<"$out" | cut -d' ' -f1,2)")"
# A run nobody sees, such as an update at night, leaves the link somebody may
# have in hand, as long as it opens the way in (E-1484).
days_ago() { perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - $ARGV[0] * 86400))' "$1"; }
token_after() { linked "$@" | tail -1 | cut -d' ' -f2; }
check "a run nobody sees keeps the link somebody has" old "$(token_after sent "$tmp/l6" "$(days_ago 6)")"
check "but not one that is over" new "$(token_after sent "$tmp/l7" "$(days_ago 8)")"
check "nor one to an address the cell no longer has" new "$(token_after sent "$tmp/l8" "$(days_ago 1)" old.example.com)"
ui_shown() { true; }
check "a run somebody sees shows a new one" new "$(token_after sent "$tmp/l9" "$(days_ago 1)")"
unset -f days_ago token_after
# The machine's own updates run in the first minutes of a new server: apt-get
# waits for dpkg by itself when told, but never for the lists of packages.
lists_after() { # <tries that fail> <what they say>: how it ended, and the tries
  (
    echo 0 >"$tmp/tries"
    sleep() { :; }
    apt-get() {
      local n=$(($(cat "$tmp/tries") + 1))
      echo "$n" >"$tmp/tries"
      [ "$n" -gt "$left" ] || { echo "$says" >&2; return 100; }
    }
    left=$1 says=$2
    apt_update >/dev/null 2>&1 && echo "ok $(cat "$tmp/tries")" || echo "failed $(cat "$tmp/tries")"
  )
}
check "the lists of packages wait for who reads them now" "ok 3" "$(lists_after 2 'E: Unable to lock directory /var/lib/apt/lists/')"
check "and do not wait for a source that is broken" "failed 1" "$(lists_after 2 'E: The repository does not have a Release file.')"
check "no script reads the lists without waiting" "" "$(grep -n 'apt-get update' "$here"/*.sh | grep -v 'lib_test.sh\|/ui.sh:' || true)"
check "nor installs or purges without waiting for dpkg" "" \
  "$(grep -nE 'apt-get .*(install|purge)' "$here"/{install,node,remove,bootstrap,lib}.sh | grep -vE 'apt-get (-o DPkg::Lock::Timeout=600|-s) ' || true)"
unset -f lists_after

ss() { return 42; }
check "a failing ss fails the check" 1 "$( (set -o pipefail; taken_ports 192.0.2.10 >/dev/null) && echo 0 || echo 1)"
unset -f ss

accounts=$(CELL_DOMAIN=acme-x.cells.test CELL_NAMES_LABEL=acme-x CELL_NAMES_TOKEN=tok names_accounts '{"forgejo.acme-x.cells.test":{"subdomain":"forgejo"}}' auth api)
check "names_accounts keeps the apps and adds platform hosts" 'api.acme-x.cells.test auth.acme-x.cells.test forgejo.acme-x.cells.test|api acme-x tok' \
  "$(python3 -c 'import json,sys; a=json.load(sys.stdin); print(" ".join(sorted(a)) + "|" + " ".join(a["api.acme-x.cells.test"][k] for k in ("subdomain","username","password")))' <<<"$accounts")"
accounts=$(CELL_DOMAIN=acme-x.cells.test CELL_NAMES_LABEL=acme-x CELL_NAMES_TOKEN=tok names_accounts '' '' auth)
check "the cell domain's own account is the wildcard's, with no subdomain" 'acme-x.cells.test auth.acme-x.cells.test|' \
  "$(python3 -c 'import json,sys; a=json.load(sys.stdin); print(" ".join(sorted(a)) + "|" + a["acme-x.cells.test"]["subdomain"])' <<<"$accounts")"

export FAKE=down
check "a failed read of the stored accounts aborts and prints nothing" "1:" \
  "$(out=$(CELL_DOMAIN=d CELL_NAMES_LABEL=l CELL_NAMES_TOKEN=t names_accounts_manifest auth 2>/dev/null) && echo "0:$out" || echo "1:$out")"

export FAKE=value
check "a stored gateway target is kept" "secret-pw" "$(stored_backup_target; echo "$stored")"
check "a target in the environment wins" "" "$(CELL_BACKUP_S3_ENDPOINT=https://b; stored_backup_target; echo "$stored")"
export FAKE=notfound
check "no stored target" "" "$(stored_backup_target; echo "$stored${CELL_BACKUP_S3_ENDPOINT:-}")"
export FAKE=down
check "a failed read of the stored target aborts" "1" "$( (stored_backup_target >/dev/null 2>&1) && echo 0 || echo 1)"

: >"$FAKE_LOG"
check "ensure_secret aborts on API error" "1" "$( (ensure_secret ns s Opaque a=b >/dev/null 2>&1) && echo 0 || echo 1)"
check "ensure_secret does not create after API error" "0" "$(grep -c create "$FAKE_LOG" || true)"
: >"$FAKE_LOG"
: >"$FAKE_ENV"
export FAKE=notfound
ensure_secret ns s Opaque user=a password=hunter2
check "ensure_secret creates a missing secret" "1" "$(grep -c 'create -f -' "$FAKE_LOG")"
check "ensure_secret passes values via env file" "user=a password=hunter2" "$(paste -sd' ' "$FAKE_ENV")"
check "ensure_secret keeps values out of argv" "0" "$(grep -c hunter2 "$FAKE_LOG" || true)"
: >"$FAKE_LOG"
: >"$FAKE_ENV"
manifest=$(backup_target_manifest "[target] secret_access_key = s3secret" gatewayKey=masterkey "root=a {path: \"/b\"}")
check "backup_target_manifest encodes values" 'masterkey|a {path: "/b"}' "$(grep -E '^  (gatewayKey|root):' <<<"$manifest" | awk '{gsub(/"/, "", $2); print $2}' | while read -r v; do base64 -d <<<"$v"; echo; done | paste -sd'|' -)"
check "die inside \$(...) still reports on stderr" "|error: gone" "$(: >"$CELL_STEP_FILE"; out=$( (die gone) 2>"$tmp/err"); printf '%s|' "$out"; grep -o 'error: gone' "$tmp/err")"
b64=$(backup_target_manifest $'[target]\ntype = s3' root= | awk '$1 == "rclone.conf:" {gsub(/"/, "", $2); print $2}')
check "backup_target_manifest writes rclone.conf as the operator does (no final line break)" "$(printf '[target]\ntype = s3' | base64)" "$(base64 -d <<<"$b64" | base64)"
check "no target writes an empty rclone.conf" '  rclone.conf: ""' "$(backup_target_manifest "" root= | grep rclone.conf)"
check "backup_target_manifest keeps values out of argv" "0" "$(grep -cE 'masterkey|hunter3|s3secret' "$FAKE_LOG" || true)"

# The endpoint rule, from the cases the Go side tests too.
while read -r endpoint private want; do
  case $endpoint in '' | '#'*) continue ;; esac
  check "endpoint $endpoint (private network: $private)" "$want" "$(backup_endpoint_ok "$endpoint" "$private" && echo ok || echo refused)"
done <"$here/../internal/cell/testdata/endpoints.txt"
while IFS=$'\t' read -r name key want; do
  [ -n "$want" ] || continue # the comment
  check "the own folder of $name with the key $key" "$want" "$(own_backup_folder "$name" "$key")"
done <"$here/../internal/cell/testdata/folders.txt"
inject=$'https://s3.example.com\nendpoint = http://203.0.113.5'
check "an endpoint with a line break is refused" "refused" "$(backup_endpoint_ok "$inject" false && echo ok || echo refused)"
s3ok() { env CELL_BACKUP_S3_ACCESS_KEY=AK CELL_BACKUP_S3_SECRET_KEY=sk "$@" bash -c 'source "$1"; s3_env_ok' _ "$here/lib.sh" >/dev/null 2>&1 && echo ok || echo refused; }
check "an https target passes" "ok" "$(s3ok CELL_BACKUP_S3_ENDPOINT=https://s3.example.com)"
check "an injected endpoint is refused" "refused" "$(s3ok CELL_BACKUP_S3_ENDPOINT="$inject")"
check "a key with a line break is refused" "refused" "$(s3ok CELL_BACKUP_S3_ENDPOINT=https://s3.example.com CELL_BACKUP_S3_SECRET_KEY=$'sk\nendpoint = http://203.0.113.5')"
check "a key with a comment mark is refused" "refused" "$(s3ok CELL_BACKUP_S3_ENDPOINT=https://s3.example.com CELL_BACKUP_S3_ACCESS_KEY='a#b')"
check "a region with a space is refused" "refused" "$(s3ok CELL_BACKUP_S3_ENDPOINT=https://s3.example.com CELL_BACKUP_S3_REGION='a b')"
check "plain http needs the flag" "refused" "$(s3ok CELL_BACKUP_S3_ENDPOINT=http://10.0.0.5:9000)"
check "plain http to a private IP with the flag passes" "ok" "$(s3ok CELL_BACKUP_S3_ENDPOINT=http://10.0.0.5:9000 CELL_BACKUP_S3_PRIVATE_NETWORK=true)"
# The installer refuses such a target before it changes anything.
printf '#!/bin/sh\nexit 1\n' >"$tmp/curl" && chmod +x "$tmp/curl"
: >"$FAKE_LOG"
out=$(unset CELL_UI_LOG CELL_STEP_FILE CELL_STEP_DIR; CELL_DOMAIN=c.example.com OPERATOR_IMAGE=x CELL_BACKUP_S3_ENDPOINT=http://203.0.113.5 CELL_BACKUP_S3_PRIVATE_NETWORK=true "$here/bootstrap.sh" 2>&1) && rc=0 || rc=$?
check "bootstrap stops on a public http target" "2 https" "$rc $(grep -o https <<<"$out" | head -1)"
check "bootstrap stops before any kubectl call" "" "$(cat "$FAKE_LOG")"
out=$(unset CELL_UI_LOG CELL_STEP_FILE CELL_STEP_DIR BRIDGE_IMAGE; CELL_DOMAIN=c.localhost OPERATOR_IMAGE=x "$here/bootstrap.sh" 2>&1) && rc=0 || rc=$?
check "a local cell without the bridge is refused with its reason" "2 1" "$rc $(grep -c 'BRIDGE_IMAGE must be set' <<<"$out")"
rm "$tmp/curl"

BASE_DIR=$tmp CELL_IMAGES_LOCK=$here/images.lock
printf 'host: ${CELL_DOMAIN}\n' >"$tmp/t.yaml"
export CELL_DOMAIN=example.org; check "render substitutes" "host: example.org" "$(render t.yaml)"
check "render fails on unset variable" "1" "$( (unset CELL_DOMAIN; render t.yaml >/dev/null 2>&1) && echo 0 || echo 1)"
printf 'secret: {secretName: ${CELL_SERVICE_TLS:-auth-tls}}\n' >"$tmp/w.yaml"
check "render takes the word while the variable is empty" "secret: {secretName: auth-tls}" "$(CELL_SERVICE_TLS="" render w.yaml)"
check "render takes the variable once it is set" "secret: {secretName: cell-wildcard}" "$(CELL_SERVICE_TLS=cell-wildcard render w.yaml)"
check "render fails on an unset variable with a word" "1" "$( (unset CELL_SERVICE_TLS; render w.yaml >/dev/null 2>&1) && echo 0 || echo 1)"

# A script in a manifest writes ${NAME-}, which render leaves alone.
check "every variable render looks for in the base is set by the installer" "" "$(perl -ne 'print "$1\n" while /\$\{([A-Z][A-Z0-9_]*)(?::-[^}]*)?\}/g' "$here"/base/*.yaml | sort -u |
  while read -r v; do grep -qE "(^|[^A-Z_\$])$v=|export ([A-Z_0-9]+ )*$v( |\$)" "$here"/{bootstrap,lib,install,address}.sh "$here/versions.env" || echo "$v"; done)"

export RETRY_ATTEMPTS=3 RETRY_DELAY=0
succeed_on() { echo x >>"$tmp/attempts"; [ "$(wc -l <"$tmp/attempts")" -ge "$1" ]; }
: >"$tmp/attempts"
check "retry succeeds on a middle attempt" "0" "$(retry succeed_on 2 && echo 0 || echo 1)"
: >"$tmp/attempts"
check "retry succeeds on the last attempt" "0" "$(retry succeed_on 3 2>/dev/null && echo 0 || echo 1)"
: >"$tmp/attempts"
check "retry fails when every attempt fails" "1" "$(retry succeed_on 4 2>/dev/null && echo 0 || echo 1)"
check "retry stops after the last attempt" "3" "$(wc -l <"$tmp/attempts" | tr -d ' ')"

# build_image with fake docker and k3d: $FAKE_DOCKER is ok | fail.
mkdir -p "$tmp/src/cmd" && echo 'package main' >"$tmp/src/cmd/main.go"
cat >"$tmp/docker" <<'EOF'
#!/usr/bin/env bash
echo "docker $*" >>"$FAKE_LOG"
case "$FAKE_DOCKER:$1" in
  *:image) exit 1 ;;                       # never built before
  fail:build) echo "build failed" >&2; exit 1 ;;
  ok:build) exit 0 ;;
  *:exec) exit 0 ;;                          # image not in the cell yet
esac
EOF
cat >"$tmp/k3d" <<'EOF'
#!/usr/bin/env bash
echo "k3d $*" >>"$FAKE_LOG"
[ "$FAKE_K3D" = ok ]
EOF
chmod +x "$tmp/docker" "$tmp/k3d"
: >"$FAKE_LOG"
out=$(FAKE_DOCKER=fail FAKE_K3D=ok build_image app op "$tmp/src" c cmd 2>/dev/null) && rc=0 || rc=$?
check "build_image fails when the build fails" "1:" "$rc:$out"
check "build_image does not import a failed build" "0" "$(grep -c '^k3d' "$FAKE_LOG" || true)"
out=$(FAKE_DOCKER=ok FAKE_K3D=fail build_image app op "$tmp/src" c cmd 2>/dev/null) && rc=0 || rc=$?
check "build_image fails when the import fails" "1:" "$rc:$out"
out=$(FAKE_DOCKER=ok FAKE_K3D=ok build_image app op "$tmp/src" c cmd) && rc=0 || rc=$?
check "build_image prints the hashed reference" "0:yes" "$rc:$([[ $out =~ ^app:[0-9a-f]{12}$ ]] && echo yes || echo "no ($out)")"
out=$(FAKE_DOCKER=ok FAKE_K3D=ok build_image app op "$tmp/src" c missing-dir 2>/dev/null) && rc=0 || rc=$?
check "build_image fails on missing sources" "1:" "$rc:$out"

# The live line never wraps: at most cols - 1 characters, also when narrow.
for cols in 20 45 70 80 200; do
  for label in "Identity" "Cell address a-rather-long-cell-name from https://names.example.org"; do
    line=$(ui_hue="" ui_dim="" ui_off="" ui_tick_line "$cols" x "$label" "12m 05s" "Longhorn: 5 of 8 ready, and more" 2>&1)
    check "live line fits $cols columns (${label:0:8})" "ok" "$(LC_ALL=C.UTF-8; [ "${#line}" -le $((cols - 1)) ] && echo ok || echo "${#line}: $line")"
  done
done
check "live line keeps the detail when it fits" "  x  Identity                       12m 05s  Longhorn: 5 of 8 ready" "$(ui_hue="" ui_dim="" ui_off="" ui_tick_line 120 x Identity "12m 05s" "Longhorn: 5 of 8 ready")"

# Certificate failures name the CA's reason and the machine's own drop rules.
kubectl() { case $* in *orders*) printf '%b' "${FAKE_ORDERS:-}" ;; *) printf '%b' "$FAKE_CHALLENGES" ;; esac; }
check "acme_reason reports a refused challenge" "invalid: Timeout during connect (likely firewall problem)" \
  "$(FAKE_CHALLENGES='other.x invalid nope\nauth.x invalid Timeout during connect (likely firewall problem)\n' acme_reason auth.x)"
check "acme_reason reports a failing check" "pending: failed to perform self check: connection timed out" \
  "$(FAKE_CHALLENGES='auth.x pending failed to perform self check: connection timed out\n' acme_reason auth.x)"
check "acme_reason is quiet without a reason" "" "$(FAKE_CHALLENGES='auth.x pending <none>\nauth.x valid <none>\n' acme_reason auth.x)"
limited='Failed to create Order: 429 urn:ietf:params:acme:error:rateLimited: too many certificates (50) already issued, retry after 2026-12-12 10:00:00 UTC'
for host in auth.x '*.auth.x'; do
  check "acme_reason tells the CA's weekly limit ($host)" "limit: $limited" "$(FAKE_ORDERS="other.x <none>\n$host $limited\n" FAKE_CHALLENGES="" acme_reason auth.x)"
done
check "another order's failure is no limit" "pending: wait" "$(FAKE_ORDERS='auth.x invalid order\n' FAKE_CHALLENGES='auth.x pending wait\n' acme_reason auth.x)"
kubectl() { case $* in *"get orders"*) printf 'cell-system tls-auth %s\ncell-system tls-auth %s\napp-wiki tls-wiki <none>\n' "$limited" "$limited" ;; *) echo "$*" ;; esac; }
check "a later run asks again for what met the limit" "-n cell-system delete certificate tls-auth --ignore-not-found" "$(forget_limited)"
unset -f kubectl
nft() { cat <<'RULES'
table ip filter {
	chain FORWARD {
		type filter hook forward priority filter; policy drop;
	}
}
table inet workstation_guard {
	chain public_forward {
		type filter hook forward priority filter - 10; policy accept;
		iifname "eth0" ct state established,related return
		iifname "eth0" counter packets 42 bytes 2512 drop
	}
	chain public_input {
		type filter hook input priority filter; policy drop;
	}
}
RULES
}
check "forward_drops names custom forward drops only" "nftables inet workstation_guard, chain public_forward" "$(forward_drops)"
out=$(: >"$CELL_STEP_FILE"; CELL_TLS=acme CELL_DOMAIN=cell.x CELL_INGRESS_IP=192.0.2.1 cert_failed "Timeout during connect" 2>&1) && rc=0 || rc=$?
check "cert_failed names reason, ports and the drop rule" "1:3" "$rc:$(grep -cE 'Timeout during connect|tcp 80, 443|workstation_guard, chain public_forward' <<<"$out")"
nft() { echo "nft: broken" >&2; return 1; }
out=$(set -e; : >"$CELL_STEP_FILE"; CELL_TLS=acme CELL_DOMAIN=cell.x CELL_INGRESS_IP=192.0.2.1 cert_failed "Timeout during connect" 2>&1) && rc=0 || rc=$?
check "cert_failed keeps its message when nft fails" "1:2" "$rc:$(grep -cE 'Timeout during connect|tcp 80, 443' <<<"$out")"
unset -f nft
out=$(set -e; : >"$CELL_STEP_FILE"; PATH=/nonexistent CELL_TLS=acme CELL_DOMAIN=cell.x CELL_INGRESS_IP=192.0.2.1 cert_failed "Timeout during connect" 2>&1) && rc=0 || rc=$?
check "cert_failed keeps its message without nft" "1:1" "$rc:$(grep -c 'Timeout during connect' <<<"$out")"
out=$(: >"$CELL_STEP_FILE"; CELL_TLS=names CELL_DOMAIN=acme-x1y2z3.cells.x CELL_NAMES_URL=https://names.x cert_failed "Incorrect TXT record" 2>&1) && rc=0 || rc=$?
check "cert_failed on a named cell names the wildcard, the reason and the naming service" "1:3" "$rc:$(grep -cE '\*\.acme-x1y2z3\.cells\.x|Incorrect TXT record|https://names\.x' <<<"$out")"
out=$(: >"$CELL_STEP_FILE"; : >"$CELL_STEP_FILE.cmd"; RETRY_ATTEMPTS=1 retry false --flag 2>&1) && rc=0 || rc=$?
check "retry names the failed command" "1:false --flag" "$rc:$(cat "$CELL_STEP_FILE.cmd")"
: >"$CELL_STEP_FILE.cmd"

# A volume that is there keeps the size it grew to; a new one is made (E-942).
mkdir "$tmp/claims"
printf '#!/bin/sh\ncase $* in *"pvc grown"*) echo persistentvolumeclaim/grown ;; *"pvc broken"*) exit 1 ;; esac\n' >"$tmp/claims/kubectl"
chmod +x "$tmp/claims/kubectl"
claim() { printf -- '---\nkind: PersistentVolumeClaim\nmetadata:\n  name: %s\n  namespace: ns\n' "$1"; }
out=$({ printf 'kind: ConfigMap\nmetadata:\n  name: grown\n'; claim grown; claim fresh; printf -- '---\nkind: Deployment\n'; } | PATH=$tmp/claims:$PATH new_claims)
check "new_claims leaves out the volume that is there and nothing else" "ConfigMap PersistentVolumeClaim Deployment fresh" \
  "$(grep -o 'ConfigMap\|PersistentVolumeClaim\|Deployment' <<<"$out" | tr '\n' ' ')$(grep -o fresh <<<"$out")"
claim broken | PATH=$tmp/claims:$PATH new_claims >/dev/null 2>&1 && rc=0 || rc=$?
check "new_claims stops when it cannot tell" "yes" "$([ "$rc" != 0 ] && echo yes || echo no)"
# A failed Secret apply keeps the Secret's values out of the log.
kubectl() { cat >/dev/null; printf 'Error from server (Invalid): error when applying patch:\n{"data":{"password":"aHVudGVyMg=="}}\naHVudGVyMg==\n' >&2; return 1; }
out=$(data_manifest ns s password=hunter2 | apply_secret 2>&1) && rc=0 || rc=$?
check "apply_secret withholds the Secret on failure" "1:0:1" "$rc:$(grep -c 'aHVudGVyMg' <<<"$out"):$(grep -c 'Error from server (Invalid)' <<<"$out")"
unset -f kubectl
# The install log is root's alone, also when an older one was readable.
printf old >"$tmp/install.log"; chmod 644 "$tmp/install.log"
( CELL_STEP_DIR=""; CELL_STEP_FILE=$tmp/ui-step; CELL_UI_LOG=""; ui_start "$tmp/install.log" ) 3>/dev/null
check "ui_start makes the log private" "600" "$(stat -c %a "$tmp/install.log" 2>/dev/null || stat -f %Lp "$tmp/install.log")"
ln -s "$tmp/elsewhere" "$tmp/link.log"
out=$( (CELL_STEP_DIR=""; CELL_STEP_FILE=$tmp/ui-step; CELL_UI_LOG=""; ui_start "$tmp/link.log") 2>&1) && rc=0 || rc=$?
check "ui_start refuses a linked log" "1:no" "$rc:$([ -e "$tmp/elsewhere" ] && echo yes || echo no)"

# wait_ready counts the deployments that have rolled out; kubectl prints
# "<replicas> <available> <generation> <observed> <updated> <all replicas>".
kubectl() {
  [ -z "${FAKE_AWAY:-}" ] || return 1
  case "$*" in
    *"get deployment"*custom-columns*) printf '%b' "$FAKE_DEPLOYS" ;;
    *"get deployment"*) return 1 ;;
    *"get pods"*) printf 'keycloak-0 0/1 Terminating 0 9m\nkeycloak-1 0/1 Running 3 (2m ago) 9m\nmigrate-1 0/1 Completed 0 9m\ncell-api-1 1/1 Running 0 9m\n' ;;
    *logs*) printf '%s\n' '{"level":"info","msg":"x"}' '{"level":"error","msg":"Reconciler error","error":"identity: \"admin\" refused","stacktrace":"main.go"}' ;;
  esac
}
out=$(FAKE_DEPLOYS='1 1 3 3 1 1\n2 2 1 1 2 2\n0 <none> 1 1 <none> <none>\n' wait_ready x ns 0 2>&1) && rc=0 || rc=$?
check "wait_ready returns when all have rolled out" "0" "$rc"
out=$(: >"$CELL_STEP_FILE"; FAKE_DEPLOYS='1 1 1 1 1 1\n1 <none> 1 1 1 1\n' wait_ready Longhorn ns 0 2>&1) && rc=0 || rc=$?
check "wait_ready fails at the deadline with the count" "1:1 of 2" "$rc:$(grep -o '1 of 2' <<<"$out" | head -1)"
check "wait_ready names the pod that is not ready and the way on" "1:1:0" \
  "$(grep -c 'keycloak-1 is not ready (Running, 3 restarts)' <<<"$out"):$(grep -c 'Run the installation again' <<<"$out"):$(grep -c 'migrate-1\|cell-api-1\|not made yet' <<<"$out")"
out=$(: >"$CELL_STEP_FILE"; FAKE_DEPLOYS='1 1 4 3 1 1\n' wait_ready x ns 0 2>&1) && rc=0 || rc=$?
check "wait_ready does not trust the status of an older spec" "1" "$rc"
out=$(: >"$CELL_STEP_FILE"; FAKE_DEPLOYS='1 1 2 2 <none> 1\n' wait_ready x ns 0 2>&1) && rc=0 || rc=$?
check "wait_ready does not count the old pod of an update" "1" "$rc"
out=$(: >"$CELL_STEP_FILE"; FAKE_DEPLOYS='2 2 2 2 2 3\n' wait_ready x ns 0 2>&1) && rc=0 || rc=$?
check "wait_ready waits until no old pod is left" "1" "$rc"
out=$(: >"$CELL_STEP_FILE"; FAKE_DEPLOYS='1 1 1 1 1 1\n' wait_ready x ns 0 a b 2>&1) && rc=0 || rc=$?
check "wait_ready waits for named deployments not created yet" "1:1 of 2" "$rc:$(grep -o '1 of 2' <<<"$out" | head -1)"
check "wait_ready says what the operator failed at" "1" "$(grep -c 'not made yet: a, b (the operator said last: identity: "admin" refused)' <<<"$out")"
# The sign-in (E-1225): the new one beside the old one only for the same version
# and with room for it. Where only what the apps asked for leaves none, the old
# one lends it what it asked for (E-1252). A scan that waits for room, $WAITS of
# memory, takes that at once, and goes first again (E-1454).
sign_in() { # <version that runs> <memory asked for, %> <free, MiB> [what the machine counts for the old one]: prints the way, and what the old one was told to ask for; what it lends is 8 %
  (
    asked=$(mktemp)
    render() { echo "strategy: $IDENTITY_STRATEGY"; }
    kubectl() {
      case "$*" in
        *"get deployment keycloak"*'{.spec.template}'*) echo '{"spec":"this"}' ;;
        *"apply --dry-run=server"*) [ "$(cat)" = "strategy: RollingUpdate" ] && printf %s "${NEXT-'{"spec":"next"}'}" ;;
        *"get pods -A"*cell-background*) echo "cell-build/scan " ;;
        *"get deployment keycloak"*requests.memory*) echo 640Mi ;;
        *"get deployment keycloak"*) printf '%s' "quay.io/keycloak/keycloak:$RUNS@sha256:0123" ;;
        *"describe node"*)
          [ -s "$asked" ] && [ "$COUNTS" = 64Mi ] && ASKED=$((ASKED - 8)) || WAITS=""
          printf 'Capacity:\n  memory:  16384000Ki\nAllocatable:\n  cpu:     4\n  memory:  %s\n' "${MEMORY:-8192000Ki}"
          printf 'Non-terminated Pods:  (2 in total)\n  Namespace  Name  CPU Requests  CPU Limits  Memory Requests  Memory Limits  Age\n  app-x  scan  10m (0%%)  0 (0%%)  3Gi (38%%)  9Gi (110%%)  5s\n'
          [ -z "$WAITS" ] || printf '  cell-build  scan  0 (0%%)  0 (0%%)  %s (7%%)  2Gi (25%%)  5s\n' "$WAITS"
          printf 'Allocated resources:\n  Resource  Requests  Limits\n  cpu     1 (25%%)  0 (0%%)\n  memory  4000Mi (%s%%)  9Gi (110%%)\n' $((ASKED + ${WAITS:+7} + 0))
          ;;
        *"get pods"*custom-columns*) printf 'keycloak-0   2026-12-26T15:03:51Z\nkeycloak-1   <none>\n' ;;
        *"get pods"*) echo "$COUNTS" ;;
        *"patch pod keycloak-1 --subresource resize"*) grep -o '[0-9]*Mi' <<<"$*" >>"$asked" ;;
        *) return 1 ;;
      esac
    }
    RUNS=$1 ASKED=$2 COUNTS=${4:-640Mi} WAITS=${WAITS:-} MEMINFO=$(mktemp) KEYCLOAK_VERSION=26.8.3 RETRY_DELAY=0
    printf 'MemTotal: 16384000 kB\nMemFree: 1 kB\nMemAvailable: %s kB\n' $(($3 * 1024)) >"$MEMINFO"
    way=$(identity_strategy)
    [ -z "${5:-}" ] || identity_whole
    echo "$way" $(cat "$asked")
    rm -f "$MEMINFO" "$asked"
  )
}
check "the new sign-in comes up beside the old one" "RollingUpdate" "$(sign_in 26.8.3 90 1700)"
check "a second one that would not fit even then waits" "Recreate 64Mi" "$(sign_in 26.8.3 100 6000 64Mi)"
check "a newer Keycloak waits until the old one is gone" "Recreate" "$(sign_in 26.8.2 50 6000)"
check "the apps asked for all: the old one lends its part" "RollingUpdate 64Mi" "$(sign_in 26.8.3 95 6000 64Mi)"
check "a sign-in that stayed gets it back" "RollingUpdate 64Mi 640Mi" "$(sign_in 26.8.3 95 6000 64Mi back)"
check "a machine that does not count it so gets no second one" "Recreate 64Mi" "$(sign_in 26.8.3 95 6000 640Mi)"
check "a second one would make the machine stop apps" "Recreate" "$(sign_in 26.8.3 50 1600)"
check "a scan that waits for room gives back what it took of that" "RollingUpdate 64Mi" "$(WAITS=560Mi sign_in 26.8.3 95 6000 64Mi)"
check "in whatever unit the machine tells it" "RollingUpdate 64Mi RollingUpdate 64Mi" "$(WAITS=587202560 sign_in 26.8.3 95 6000 64Mi) $(MEMORY=8000Mi sign_in 26.8.3 95 6000 64Mi)"
check "a sign-in that stays as it is lends nothing" "RollingUpdate" "$(NEXT='{"spec":"this"}' sign_in 26.8.3 100 100 64Mi)"
check "nobody can say whether it stays: it changes" "RollingUpdate 64Mi" "$(NEXT="" sign_in 26.8.3 95 6000 64Mi)"
check "a machine that says nothing gets no second one" "Recreate 0 0" "$(
  kubectl() { case "$*" in *deployment*) echo keycloak:26.8.3 ;; *) return 1 ;; esac; }
  KEYCLOAK_VERSION=26.8.3 MEMINFO=/nowhere
  echo "$(identity_strategy) $(mib_unasked) $(mib_unused)"
)"
# Longhorn (E-1052): the release before names an older one, which Longhorn
# refuses, and during an update the version before is ready too.
longhorn() { # <version asked for> <function> [argument]: with the DaemonSet's version in $DS, "<node> <ready>" in $NODES, "<node> <version> <ready>" in $PODS
  (
    kubectl() {
      case "$*" in
        *"get daemonset"*jsonpath*) printf '%s' "${DS:+longhornio/longhorn-manager:v$DS}" ;;
        *"get daemonset"*) echo "DaemonSet longhornio/longhorn-manager:v$DS" ;;
        *"get nodes"*) printf "$NODES" | sed 's/^/Node /' ;;
        *"get pods"*) printf "$PODS" | sed -E 's,^([^ ]+) ,Pod \1 docker.io/longhornio/longhorn-manager:v,' ;;
        *logs*) echo "pre-upgrade hooks failed" ;;
      esac
    }
    : >"$CELL_STEP_FILE"
    export LONGHORN_VERSION=$1
    shift
    "$@" 2>&1 && echo "goes on with $LONGHORN_VERSION" || echo "exit $?"
  ) | paste -sd'|' - | tr -s ' '
}
check "a new cell gets the release's Longhorn" "goes on with 1.13.0" "$(DS="" longhorn 1.13.0 longhorn_kept)"
check "a newer one is taken" "goes on with 1.13.0" "$(DS=1.9.2 longhorn 1.13.0 longhorn_kept)"
check "an older one is never put in its place, and the run says so" "1:goes on with 1.14.0" \
  "$(DS=1.14.0 longhorn 1.13.0 longhorn_kept | awk -F'|' '{print ($1 ~ /stays on 1.14.0: it cannot go back to 1.13.0/) ":" $NF}')"
check "Longhorn runs once every machine that is ready has it" "goes on with 1.13.0" \
  "$(DS=1.13.0 NODES='a True\nb True\naway Unknown\n' PODS='a 1.13.0 True\nb 1.13.0 True\naway 1.12.0 False\n' longhorn 1.13.0 longhorn_runs 0)"
check "not while its job has not got through, though the old one is ready" "1:1" \
  "$(DS=1.12.0 NODES='a True\n' PODS='a 1.12.0 True\n' longhorn 1.13.0 longhorn_runs 0 | tr '|' '\n' | awk '/did not get to version 1.13.0.*its installation has not begun/ {a++} /pre-upgrade hooks failed/ {b++} END {print a + 0 ":" b + 0}')"
check "nor while a machine still runs the old one" 1 \
  "$(DS=1.13.0 NODES='a True\nb True\n' PODS='a 1.13.0 True\nb 1.12.0 True\n' longhorn 1.13.0 longhorn_runs 0 | grep -c '1 of 2 machines run it')"
# Its helpers that elect a leader for nobody start once more; the others stay.
check "a helper that elects among one pod starts once more" "said -n longhorn-system rollout restart deployment/csi-attacher" "$(
  unset -f kubectl
  mkdir -p "$tmp/alone"
  printf '#!/bin/sh\ncase "$*" in *json) cat "%s/alone/list" ;; *) echo "said $*" >"%s/alone/did" ;; esac\n' "$tmp" "$tmp" >"$tmp/alone/kubectl"
  chmod +x "$tmp/alone/kubectl"
  helper() { printf '{"metadata":{"name":"%s"},"spec":{"replicas":%s,"template":{"spec":{"containers":[{"args":["--v=2"%s]}]}}}}' "$@"; }
  echo "{\"items\":[$(helper csi-attacher 1 ',"--leader-election"'),$(helper csi-resizer 2 ',"--leader-election"'),$(helper longhorn-ui 1 '')]}" >"$tmp/alone/list"
  PATH=$tmp/alone:$PATH longhorn_alone
  cat "$tmp/alone/did"
)"
unset -f longhorn

# Kinds nothing uses go together, or not at all (E-1223).
dropped() {
  (
    kubectl() {
      case "$*" in
        "get crd"*) for k in $HAS; do echo "customresourcedefinition.apiextensions.k8s.io/$k"; done ;;
        "get "*) [ "$2" = "$(tr ' ' , <<<"$HAS")" ] || echo "asked for $2"; printf '%s' "$USED"; return "${FAILS:-0}" ;;
        *) echo "$*" >&2 ;;
      esac
    }
    drop_kinds a.x b.x c.x 2>&1
    echo "ends with $?"
  ) | paste -sd'|' -
}
check "a cell without them is left alone" "ends with 0" "$(HAS="" USED="" dropped)"
check "those that are there go when nothing uses them" "ends with 0|delete crd a.x c.x --wait=false" "$(HAS="a.x c.x" USED="" dropped | tr '|' '\n' | sort -r | paste -sd'|' -)"
check "one in use keeps them all" "ends with 0" "$(HAS="a.x c.x" USED="a.x/theirs" dropped)"
check "and nothing goes when the cell does not say what is there" "ends with 1" "$(HAS="a.x" USED="" FAILS=1 dropped)"
unset -f dropped
check "a group's kinds stay out of what is applied" "$(printf 'kind: A\n---\nspec:\n  group: y.x\n')" \
  "$(printf 'kind: A\n---\nspec:\n  group: x\n---\nspec:\n  group: y.x\n' | without_group x)"
# database_serves waits for a database the operator makes (E-871) and says
# why it does not, in the operator's words about that one. One that still runs
# the release before serves too, but not this one (E-1220).
served() { # <its instances, each with its image and whether it is ready>
  (
    ready=$1
    kubectl() {
      case "$*" in
        *PLATFORM_POSTGRES_IMAGE*) printf %s new ;;
        *version-held*) printf '%s\n' "${HELD:-}" ;;
        *"cnpg.io/cluster=identity-db,"*range*{.status*) [[ $* == *containers* ]] && printf "$ready" || printf "$ready" | cut -d' ' -f2 ;;
        *"cnpg.io/cluster=identity-db,"*) printf "$ready" ;;
        *logs*) printf '%s\n' '{"level":"error","error":"cell-db: x\nidentity-db: the database waits for the backup target"}' '{"level":"error","error":"the mail server is away"}' ;;
      esac
    }
    retry() { "$@" 2>/dev/null; }
    : >"$CELL_STEP_FILE"
    database_serves identity-db "the database of the sign-in" 2>&1
  )
}
check "database_serves goes on with one instance" "0" "$(served 'new true\nnew false\n' >/dev/null && echo 0 || echo "$?")"
check "but not with one of the release before, nor one that starts" "1 1" "$(served 'old true\n' >/dev/null && echo 0 || echo "$?") $(served 'new false\n' >/dev/null && echo 0 || echo "$?")"
check "one held back from this image serves as it is, not one held back from another" "0 1 1" "$(for h in "new 2027 failed|old true" "older 2027 failed|old true" "new 2027 failed|old false"; do HELD=${h%|*} served "${h#*|}\n" >/dev/null && echo 0 || echo "$?"; done | xargs)"
check "database_serves says why the operator holds it off" "1" "$(served "" | grep -c 'the database of the sign-in did not start: cell-db: x; identity-db: the database waits for the backup target')"
out=$(: >"$CELL_STEP_FILE"; FAKE_DEPLOYS='1 <none> 1 1 1 1\n' wait_ready x ns 0 cell-api 2>&1) && rc=0 || rc=$?
check "wait_ready names no pod it does not wait for" "1:0" "$rc:$(grep -c 'keycloak-1' <<<"$out")"
out=$(: >"$CELL_STEP_FILE"; FAKE_DEPLOYS='1 <none> 1 1 1 1\n' wait_ready x ns 0 keycloak 2>&1) && rc=0 || rc=$?
check "wait_ready names the pod of the deployment it waits for" "1:1:0" \
  "$rc:$(grep -c 'keycloak-1 is not ready' <<<"$out"):$(grep -c 'keycloak-0' <<<"$out")"
out=$(: >"$CELL_STEP_FILE"; FAKE_AWAY=1 wait_ready x ns 0 a b 2>&1) && rc=0 || rc=$?
check "wait_ready says when the cluster itself does not answer" "1:1:0" \
  "$rc:$(grep -c 'the cluster itself does not answer' <<<"$out"):$(grep -c 'not made yet' <<<"$out")"
# The limit counts from the last service that got ready: 40 s a look, one
# more ready each time, is past a minute in all and never without progress.
out=$(: >"$CELL_STEP_FILE"; echo 0 >"$tmp/clock"
  date() { cat "$tmp/clock"; }
  sleep() { echo $(($(cat "$tmp/clock") + 40)) >"$tmp/clock"; }
  kubectl() { local n; n=$(($(cat "$tmp/clock") / 40)); for i in 1 2 3; do [ "$i" -le "$n" ] && echo "1 1 1 1 1 1" || echo "1 0 1 1 1 1"; done; }
  wait_ready x ns 1 2>&1) && rc=0 || rc=$?
check "wait_ready goes on while services get ready" "0:120" "$rc:$(cat "$tmp/clock")"
unset -f kubectl

# What the job at the cell's data says goes on: whether people wait for this
# release's API (E-1580), and what the release no longer runs.
brought() { # <what the job says>: whether the API comes next | what goes
  (
    said=$1
    apply() { :; }
    render() { :; }
    kubectl() {
      case "$*" in
        *"get job cell-format"*) echo "Complete " ;;
        *"logs job/cell-format"*) printf '%s\n' "$said" ;;
        "-n cell-old delete "*) echo "$4/$5" >>"$tmp/went" ;;
      esac
    }
    : >"$tmp/went"
    bring_format
    echo "${api_next:-no}|$(paste -sd' ' "$tmp/went")"
  )
}
check "where the cell's data changed, the API comes next" "1|" "$(brought $'2 objects have format 9 now\nnext cell-api')"
check "where it did not, in its own step, and what is over goes" "no|Deployment/web Service/web" \
  "$(brought $'0 objects have format 9 now\ngone Deployment cell-old web\ngone Service cell-old web')"

# pin_images adds the digest from the lock; strict refuses an unlisted image field.
sum=sha256:$(printf 'a%.0s' {1..64})
printf '# comment\nquay.io/x/y:v1@%s\n' "$sum" >"$tmp/images.lock"
export CELL_IMAGES_LOCK=$tmp/images.lock
check "pin_images pins a listed image" "image: \"quay.io/x/y:v1@$sum\"" "$(pin_images lax <<<'image: "quay.io/x/y:v1"')"
check "pin_images pins a flag value" "--img=quay.io/x/y:v1@$sum" "$(pin_images lax <<<'--img=quay.io/x/y:v1')"
check "pin_images keeps a pinned image" "image: quay.io/x/y:v1@$sum" "$(pin_images lax <<<"image: quay.io/x/y:v1@$sum")"
check "pin_images leaves another tag alone" "image: quay.io/x/y:v10" "$(pin_images lax <<<'image: quay.io/x/y:v10')"
out=$(pin_images strict <<<'image: ghcr.io/o/new:v2' 2>&1) && rc=0 || rc=$?
check "pin_images strict refuses an unlisted image" "1:ghcr.io/o/new:v2" "$rc:$(grep -o 'ghcr.io/o/new:v2' <<<"$out" | head -1)"
out=$(pin_images strict <<<$'image: quay.io/x/y:v1\nimage: ghcr.io/o/new:v2' 2>/dev/null) || true
check "pin_images strict prints nothing for rejected input" "" "$out"
out=$(pin_images strict <<<'image: quay.io/x/y:v1' 2>&1) && rc=0 || rc=$?
check "pin_images strict accepts a listed image" "0" "$rc"
check "what is pinned starts without its registry" $'image: quay.io/x/y:v1@'"$sum"$'\n  imagePullPolicy: IfNotPresent\n  imagePullPolicy:' "$(pin_images strict <<<$'image: quay.io/x/y:v1\n  imagePullPolicy: Always\n  imagePullPolicy:')"
unset CELL_IMAGES_LOCK

# fetch passes on a download only when it matches its pin (E-65).
printf 'kind: List\n' >"$tmp/served"
pin=$( (sha256sum "$tmp/served" 2>/dev/null || shasum -a 256 "$tmp/served") | awk '{print $1}')
curl() { while [ $# -gt 1 ]; do [ "$1" = -o ] && cp "$tmp/served" "$2"; shift; done; }
mkdir "$tmp/fetch"
check "fetch prints the pinned file" "kind: List" "$(TMPDIR=$tmp/fetch fetch https://example.invalid/m "$pin")"
out=$(: >"$CELL_STEP_FILE"; TMPDIR=$tmp/fetch fetch https://example.invalid/m 0000 2>&1) && rc=0 || rc=$?
check "fetch refuses another file and keeps none of it" "1:0:1:" "$rc:$(grep -c 'kind: List' <<<"$out"):$(grep -c 'not the pinned file' <<<"$out"):$(ls "$tmp/fetch")"
out=$( (: >"$CELL_STEP_FILE"; TMPDIR=$tmp/fetch fetch https://example.invalid/m "$pin" >&- || exit) 2>&1) && rc=0 || rc=$?
check "fetch fails when it cannot pass the file on" "1:1:" "$rc:$(grep -c 'could not pass on' <<<"$out"):$(ls "$tmp/fetch")"
mkdir "$tmp/downloads"
echo damaged >"$tmp/downloads/$pin"
check "a damaged file on the disk is downloaded again" "kind: List" "$(CELL_DOWNLOADS=$tmp/downloads TMPDIR=$tmp/fetch fetch https://example.invalid/m "$pin" 2>&1)"
# ahead downloads what a later step fetches (E-1120): fetch takes that file,
# and downloads one that did not come, or came wrong, again.
printf '#!/bin/sh\necho "%s https://example.invalid/m"\necho "%s https://example.invalid/other once"\n' "$pin" "${pin//[0-9]/0}" >"$tmp/list"
chmod +x "$tmp/list"
curl() { echo x >>"$tmp/asked"; while [ $# -gt 1 ]; do [ "$1" = -o ] && cp "$tmp/served" "$2"; shift; done; }
fetched_ahead() { # what ahead leaves; prints the file, the downloads and what stays
  (
    CELL_STEP_DIR=$(mktemp -d "$tmp/ahead.XXXX") CELL_DOWNLOADS_LIST=$tmp/list
    export CELL_DOWNLOADS=${KEPT:-$tmp/none}
    : >"$tmp/asked"
    ahead /m$
    ahead /m$
    wait
    "$@" "$CELL_STEP_DIR/ahead.$pin"
    echo "$(fetch https://example.invalid/m "$pin"):$(grep -c x "$tmp/asked" || true):$(ls "$CELL_STEP_DIR")"
  )
}
check "fetch takes a file that came ahead" "kind: List:1:" "$(fetched_ahead true)"
check "and downloads one again that did not come" "kind: List:2:" "$(fetched_ahead rm)"
check "or was cut short" "kind: List:2:" "$(fetched_ahead truncate -s 3)"
cp "$tmp/served" "$tmp/downloads/$pin"
check "what get.sh had ahead does not come twice" "kind: List:0:" "$(KEPT=$tmp/downloads fetched_ahead true)"
unset -f fetched_ahead
curl() { return 22; }
check "what get.sh had ahead needs no internet (E-1052)" "kind: List" "$(CELL_DOWNLOADS=$tmp/downloads TMPDIR=$tmp/fetch fetch https://example.invalid/m "$pin" 2>&1)"
out=$(: >"$CELL_STEP_FILE"; TMPDIR=$tmp/fetch fetch https://example.invalid/m "$pin" 2>&1) && rc=0 || rc=$?
check "fetch fails when the download fails" "1:1:" "$rc:$(grep -c 'could not download' <<<"$out"):$(ls "$tmp/fetch")"
unset -f curl
# A server that takes the call and stays silent, or sends a few bytes now and
# then, ends a download; a slow line does not (E-1244). In the test after two
# seconds of it instead of sixty.
check "get.sh and the installer wait equally long" "$(functions "$here/ui.sh" web)" "$(functions "$here/../get.sh" web)"
python3 -c 'import http.server, socketserver, sys, time
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self):
        if self.path == "/silent": time.sleep(60)
        self.send_response(200); self.end_headers()
        for _ in range(8 if self.path == "/slow" else 120):
            self.wfile.write(b"x" * (2048 if self.path == "/slow" else 50)); time.sleep(0.5)
class S(socketserver.ThreadingMixIn, http.server.HTTPServer): daemon_threads = True
s = S(("127.0.0.1", 0), H)
open(sys.argv[1], "w").write(str(s.server_port) + "\n")
s.serve_forever()' "$tmp/port" 2>/dev/null &
silent=$!
until [ -s "$tmp/port" ]; do sleep 0.1; done
curl() { command curl --noproxy '*' "$@" --speed-time 2; }
for path in silent trickle slow; do
  (rc=0; web -o "$tmp/got.$path" "http://127.0.0.1:$(cat "$tmp/port")/$path" 2>/dev/null || rc=$?; echo "$rc" >"$tmp/ended.$path") &
  waits+=($!)
done
wait "${waits[@]}"
kill "$silent"
check "a server that is silent or trickles ends a download, a slow line does not" "28 28 0:16384" \
  "$(cat "$tmp/ended.silent") $(cat "$tmp/ended.trickle") $(cat "$tmp/ended.slow"):$(wc -c <"$tmp/got.slow" | tr -d ' ')"
unset -f curl
check "what runs the installer by itself is stopped when it hangs" 2 "$(grep -c 'Type=oneshot\\nTimeoutStartSec=6h\\n.*/etc/systemd/system/cell-\(update\|address\).service' "$here/install.sh")"
check "the installer downloads from GitHub only through fetch" "" \
  "$(grep -nE 'https://(github\.com|raw\.githubusercontent\.com)' "$here"/{node,bootstrap,install,lib,ui}.sh | grep -vE ':[0-9]+:[[:space:]]*#|fetch "https|\?ref=\$EXTERNAL_SNAPSHOTTER_COMMIT"' || true)"
# What they fetch, with the addresses downloads.sh names (E-1052).
called() {
  (source "$here/versions.env"
    uname() { echo x86_64; }
    file=k3s arch=amd64 sum="" flux_sum=""
    kubectl() { echo "x $2"; }
    export CELL_DOWNLOADS=$tmp/none
    grep -hv '^ *#' "$here"/{node,bootstrap,install,lib}.sh | grep -oE 'fetch "https[^"]*" "[^"]*"|\bsnapshotter [a-z][a-z/-]+' | while read -r c; do
      fetch() { echo "$2 $1"; }
      eval "$c"
    done)
}
names() { (uname() { echo x86_64; }; export -f uname; CELL_STORAGE=$1 bash "$here/downloads.sh"); }
check "downloads.sh names all the installer downloads" "$(called | awk '{print $NF}' | sort)" "$(names longhorn | awk '{print $2}' | sort)"
check "each with its pin" "" "$(comm -23 <(called | grep -E '^[0-9a-f]{64} ' | sort) <(names longhorn | awk '{print $1, $2}' | sort))"
check "the snapshots' manifests only where Longhorn runs" "0 2" "$(names local-path | grep -c '?ref=' || true) $(names "" | grep -c '?ref=')"
printf 'kind: CRD\n' >"$tmp/downloads/$(names longhorn | sed -n 's/^\([^ ]*-crd\) .*/\1/p')"
check "and bootstrap.sh finds them by the same name" "kind: CRD" "$(source "$here/versions.env"; CELL_DOWNLOADS=$tmp/downloads snapshotter client/config/crd)"
unset -f called names

# flux_manifest (E-1120): the program writes it once a version and goes again.
source "$here/versions.env"
fluxes() { # prints the manifest and how often the program was downloaded
  (
    uname() { echo x86_64; }
    flux() { return 1; } # not one of this computer
    fetch() {
      echo x >>"$tmp/asked"
      printf '#!/bin/sh\necho "manifest $*"\n' >"$tmp/flux"
      chmod +x "$tmp/flux"
      tar cz -C "$tmp" flux
    }
    flux_kept=$tmp/kept/flux
    : >"$tmp/asked"
    flux_manifest >/dev/null
    echo "$(flux_manifest):$(grep -c x "$tmp/asked"):$(ls "$tmp/kept")"
  )
}
mkdir "$tmp/kept"
: >"$tmp/kept/flux-0.1.0.yaml"
check "Flux's program is downloaded once a version" \
  "manifest install --version=v$FLUX_VERSION --components=source-controller,helm-controller --export:1:flux-$FLUX_VERSION.yaml" "$(fluxes)"
unset -f fluxes

# keep_pods (E-1129): what the operator made of them stays, a new one waits.
kept_pods() { # <pods of the one that is there>
  (
    kubectl() {
      case "$*" in
        *kustomize*) cat "$2/all.yaml" "$2/kustomization.yaml" ;;
        *" there "*) printf %s "$have" ;;
      esac
    }
    have=$1
    echo manifest | keep_pods ns there new | tr '\n' ' '
  )
}
check "Flux keeps the pods it has, and gets none on a new cell" \
  "manifest resources: [all.yaml] replicas:   - {name: there, count: 1}   - {name: new, count: 0} " "$(kept_pods 1)"
unset -f kept_pods

# alone (E-1121): the building blocks' three ways to elect a leader, and what
# must stay as it is.
elected() { # <kind> <argument> [<line under spec>]: the argument afterwards, and how the update goes
  printf 'kind: Other\nspec:\n  args:\n  - --leader-elect\n---\napiVersion: apps/v1\nkind: %s\nmetadata:\n  name: x\nspec:\n%s  template:\n    spec:\n      containers:\n        - args:\n            - --one\n            - %s\n            - --two\n' \
    "$1" "${3:+  $3$'\n'}" "$2" | alone | awk '/^---/ {d = 1} d && /leader/ {a = $2} d && /strategy:/ {s = $0} !d && /leader/ {o = $2} END {print o, a, s}' | tr -s ' '
}
once="strategy: {type: RollingUpdate, rollingUpdate: {maxSurge: 0, maxUnavailable: 1}}"
check "a part that runs alone elects no leader" "--leader-elect --leader-elect=false $once" "$(elected Deployment --leader-elect)"
check "Flux's neither" "--leader-elect --enable-leader-election=false $once" "$(elected Deployment --enable-leader-election)"
check "the snapshot controller's neither" "--leader-elect --leader-election=false $once" "$(elected Deployment '"--leader-election=true"')"
check "cert-manager's neither" "--leader-elect --leader-elect=false $once" "$(elected Deployment --leader-election-namespace=kube-system)"
check "one that says how it updates keeps that" "--leader-elect --leader-elect=false strategy: {type: Recreate}" "$(elected Deployment --leader-elect 'strategy: {type: Recreate}')"
check "a DaemonSet stays as it is" "--leader-elect --leader-elect " "$(elected DaemonSet --leader-elect)"
unset -f elected

# install_k3s replaces k3s only when its binary and install script both
# match their pins; a failed download keeps the old one, so a rerun
# installs again.
eval "$(functions "$here/node.sh" install_k3s)"
mkdir -p "$tmp/k3s/bin"
printf 'new k3s\n' >"$tmp/k3s/binary"
printf 'echo "$INSTALL_K3S_SKIP_DOWNLOAD $INSTALL_K3S_BIN_DIR $*" >"$K3S_TEST_RAN"\n' >"$tmp/k3s/install.sh"
uname() { echo x86_64; }
# A fake download: install.sh and the binary, or a failed one for $K3S_TEST_FAIL.
curl() {
  local o="" u
  while [ $# -gt 0 ]; do case $1 in -o) o=$2; shift 2 ;; -*) shift ;; *) u=$1; shift ;; esac; done
  [ "${u##*/}" != "${K3S_TEST_FAIL:-}" ] || return 22
  case $u in */install.sh) cp "$tmp/k3s/install.sh" "$o" ;; *) cp "$tmp/k3s/binary" "$o" ;; esac
}
k3s_sums() {
  K3S_VERSION=v1.0.0+k3s1 K3S_INSTALL_SHA256=$(sha "$tmp/k3s/install.sh") K3S_SHA256_AMD64=$(sha "$tmp/k3s/binary") K3S_SHA256_ARM64=x K3S_TEST_RAN=$tmp/k3s/ran "$@"
}
sha() { (sha256sum "$1" 2>/dev/null || shasum -a 256 "$1") | awk '{print $1}'; }
for fail in install.sh k3s; do
  printf 'old k3s\n' >"$tmp/k3s/bin/k3s"
  rm -f "$tmp/k3s/ran"
  out=$(: >"$CELL_STEP_FILE"; K3S_TEST_FAIL=$fail k3s_sums install_k3s agent "$tmp/k3s/bin" 2>&1) && rc=0 || rc=$?
  check "a failed download of $fail keeps the old k3s" "1:old k3s:no" "$rc:$(cat "$tmp/k3s/bin/k3s"):$([ -e "$tmp/k3s/ran" ] && echo yes || echo no)"
done
out=$(: >"$CELL_STEP_FILE"; K3S_TEST_FAIL=none k3s_sums install_k3s agent "$tmp/k3s/bin" 2>&1) && rc=0 || rc=$?
check "install_k3s puts the pinned k3s in place and sets up the service" "0:new k3s:binary $tmp/k3s/bin agent" "$rc:$(cat "$tmp/k3s/bin/k3s"):$(cat "$tmp/k3s/ran" 2>/dev/null)"
unset -f curl uname k3s_sums sha install_k3s

# keep_datastore copies k3s' state before a newer k3s takes it over, while
# nothing writes it, and keeps the last copy only; going back to an older k3s,
# or starting the same one again, leaves the copy alone.
eval "$(functions "$here/node.sh" keep_datastore)"
data=$tmp/k3s/data
mkdir -p "$data/server/db"
systemctl() { [ "$1" = cat ] || echo "$1" >>"$tmp/k3s/systemctl"; }
state() { rm -f "$tmp/k3s/systemctl" && printf '%s' "$1" >"$data/server/db/state.db" && printf 'log' >"$data/server/db/state.db-wal"; }
copy() { echo "$(cat "$data/server/db-before/version"):$(cat "$data/server/db-before/state.db")$(cat "$data/server/db-before/state.db-wal"):$(cat "$tmp/k3s/systemctl" 2>/dev/null)"; }
K3S_VERSION=v1.37.2+k3s1 keep_datastore "$data" ""
check "a new machine has nothing to copy" "no" "$([ -e "$data/server/db-before" ] && echo yes || echo no)"
state one && K3S_VERSION=v1.37.2+k3s1 keep_datastore "$data" v1.37.0+k3s1
check "a newer k3s finds a copy of the state before it" "v1.37.0+k3s1:onelog:stop" "$(copy)"
state two && K3S_VERSION=v1.37.10+k3s1 keep_datastore "$data" v1.37.2+k3s1
check "only the last copy stays" "v1.37.2+k3s1:twolog:stop" "$(copy)"
state three && K3S_VERSION=v1.37.10+k3s1 keep_datastore "$data" v1.37.10+k3s1
check "the same k3s copies nothing" "v1.37.2+k3s1:twolog:" "$(copy)"
state three && K3S_VERSION=v1.37.2+k3s1 keep_datastore "$data" v1.37.10+k3s1
check "nor does going back" "v1.37.2+k3s1:twolog:" "$(copy)"
out=$(: >"$CELL_STEP_FILE"; state four; cp() { return 1; }; K3S_VERSION=v1.38.0+k3s1 keep_datastore "$data" v1.37.10+k3s1 2>&1) && rc=0 || rc=$?
check "without room for a copy k3s runs on and nothing changes" "1:v1.37.2+k3s1:twolog:stop
start" "$rc:$(copy)"
# A cell that comes back to its kept data (E-1430) has no k3s to stop.
systemctl() { [ "$1" != cat ] || return 1; echo "$1" >>"$tmp/k3s/systemctl"; }
state five && K3S_VERSION=v1.38.0+k3s1 keep_datastore "$data" v1.37.10+k3s1
check "kept data gets its copy too" "v1.37.10+k3s1:fivelog:" "$(copy)"
unset -f systemctl state copy keep_datastore

# name_k3s_runc widens the apparmor package's runc profile to k3s' runc and
# loads it on every run, so a failed load is tried again (E-83).
eval "$(functions "$here/node.sh" name_k3s_runc)"
aa=$tmp/apparmor
mkdir -p "$aa"
printf 'abi <abi/5.0>,\nprofile runc /usr/{bin,sbin}/runc flags=(unconfined) {\n  userns,\n}\n' >"$aa/runc"
apparmor_parser() { echo "$*" >>"$tmp/aa-loaded"; [ -z "${AA_FAIL:-}" ]; }
(AA_FAIL=1 name_k3s_runc "$aa") 2>/dev/null && rc=0 || rc=$?
check "a failed profile load fails the run" "1" "$rc"
rm -f "$tmp/aa-loaded"
(name_k3s_runc "$aa") && rc=0 || rc=$?
check "the rerun loads the profile again" "0:-r $aa/cell-runc" "$rc:$(cat "$tmp/aa-loaded")"
check "the profile also covers k3s' runc" "1" "$(grep -c '^profile runc /{usr/{bin,sbin},var/lib/rancher/k3s/data/\*/bin}/runc flags=(unconfined) {$' "$aa/cell-runc")"
check "the package's profile is set aside" "$aa/runc" "$(readlink "$aa/disable/runc")"
printf 'profile runc /opt/runc {\n}\n' >"$aa/runc"
(name_k3s_runc "$aa") 2>/dev/null && rc=0 || rc=$?
check "an unknown runc profile stops the run" "1" "$rc"
# The same step runs at every boot before k3s, so a machine moved to 26.04
# between two platform updates has it before its first container.
eval "$(functions "$here/node.sh" k3s_apparmor apparmor_script apparmor_unit)"
printf 'abi <abi/5.0>,\nprofile runc /usr/{bin,sbin}/runc flags=(unconfined) {\n}\n' >"$aa/runc"
rm -f "$tmp/aa-loaded" "$aa/cell-runc"
sysctl() { echo "${RESTRICT:-0}"; }
(k3s_apparmor "$aa") && rc=0 || rc=$?
check "on 24.04 the boot step does nothing" "0:no" "$rc:$([ -e "$aa/cell-runc" ] && echo yes || echo no)"
(RESTRICT=1 k3s_apparmor "$aa") && rc=0 || rc=$?
check "on 26.04 it names k3s' runc" "0:-r $aa/cell-runc" "$rc:$(cat "$tmp/aa-loaded")"
check "the boot step is valid bash" 0 "$(bash -n <(apparmor_script) && echo 0)"
check "the boot step carries its own die" 1 "$(apparmor_script | grep -c '^die()')"
check "the boot step runs before k3s" "Before=k3s.service k3s-agent.service" "$(apparmor_unit | grep '^Before=')"
check "node.sh turns the boot step on for both roles, and the service guard" 1 "$(grep -c '^systemctl enable -q cell-apparmor.service cell-service-guard.service$' "$here/node.sh")"
unset -f apparmor_parser name_k3s_runc k3s_apparmor apparmor_script apparmor_unit sysctl

# The machine's watchdog heals in steps and stops at its limits (E-212).
eval "$(functions "$here/node.sh" watchdog_next planned_work restart_now disk_full certificate_ends machine_addresses6 stable_ip6s system_state disk_faults watchdog_kubectl watchdog_run watchdog_shutdown watchdog_script planned_unit)"
# The machine's own IPv6 addresses, on all its interfaces (E-435).
ip() {
  case $* in
    "-o -6 addr show scope global") [ -z "${NO_V6:-}" ] && printf '%s\n' "$v6" ;;
  esac
}
check "the machine reports its IPv6 addresses" "2001:db8:1::10 fd00:1::10" "$(machine_addresses6)"
check "a machine without IPv6 reports none" none "$(NO_V6=1 machine_addresses6)"
check "node.sh reports them as it ends, before the watchdog's first run" 1 "$(grep -c 'cell.internal/addresses6=$(machine_addresses6)' "$here/node.sh")"
unset -f ip
machine_addresses6() { echo "${ADDR6:-none}"; }
n=1000000
check "the watchdog waits for 3 failed checks" wait "$(watchdog_next $n 2 0 </dev/null)"
check "then it restarts k3s" restart "$(watchdog_next $n 3 0 </dev/null)"
check "a restart gets 10 minutes" wait "$(watchdog_next $n 9 $((n - 599)) </dev/null)"
check "a restart that did not heal leads to a reboot" reboot "$(watchdog_next $n 9 $((n - 600)) </dev/null)"
check "2 reboots today still allow a third" reboot "$(printf '%s\n' $((n - 7200)) $((n - 9000)) | watchdog_next $n 9 1)"
check "no reboot within an hour of the last" stop "$(echo $((n - 3599)) | watchdog_next $n 9 1)"
check "no fourth reboot within a day" stop "$(printf '%s\n' $((n - 4000)) $((n - 8000)) $((n - 80000)) | watchdog_next $n 9 1)"
check "reboots older than a day do not count" reboot "$(printf '%s\n' $((n - 86400)) $((n - 90000)) $((n - 99999)) | watchdog_next $n 9 1)"
check "a reboot time in the future stops it" stop "$(echo $((n + 60)) | watchdog_next $n 9 1)"
check "the written watchdog is valid bash" 0 "$(bash -n <(watchdog_script) && echo 0)"
export WATCHDOG_ROOT=$tmp/wd
wlog=$tmp/wd.log
mkdir -p "$WATCHDOG_ROOT/run"
date() { case $* in +%H) echo "${HOUR:-12}" ;; *) echo "$n" ;; esac; }
hostname() { echo Slider-1; }
sync() { :; }
timeout() { shift; "$@"; }
systemctl() {
  case $1 in
    is-enabled) [ -z "${OFF:-}" ] ;;
    is-active) [ -z "${DOWN:-}" ] ;;
    is-system-running) echo "${SYSTEM:-running}" ;;
    *) echo "systemctl $*" >>"$wlog" ;;
  esac
}
# PERIODIC is what apt does by itself.
unattended-upgrade() { :; }
apt-config() { printf 'APT::Periodic::%s\n' ${PERIODIC:-Update-Package-Lists=1 Unattended-Upgrade=1}; }
# CLOCK is whether anything sets the machine's clock.
timedatectl() { echo "${CLOCK-yes}"; }
# FULL is the use of the disk's room and of its files, in percent.
# Like df where one of the folders is missing, it fails all the same.
df() { printf 'Use%% IUse%%\n%s\n' "${FULL:- 60%   3%}"; return 1; }
curl() {
  case $* in
    *healthz) [ -z "${HUNG:-}" ] ;;
  esac
}
# k3s keeps the Node's report and logs when it changes; MAILED is the
# report the operator mailed.
report=''
k3s() {
  [ "$1" != crictl ] || return 0
  [ -z "${SERVER_DOWN:-}" ] || return 1
  case $* in
    *'get node'*)
      echo asked >>"$tmp/node-asked"
      printf 'on\n%s\n' "${MAILED:-}"
      if [ -f "$tmp/state" ]; then sed 's/cell[^=]*=//g' "$tmp/state"; else echo '||'; fi
      echo "${UNTIL:-}"
      if [ -n "${MARK:-}" ]; then echo "$MARK ${MARK_AT:-$n}"; else echo; fi
      echo "${RESTART:-}"
      ;;
    *cell.internal/addresses6=*) echo "${*: -3:1}|${*: -2:1}|${*: -1}" >"$tmp/state" && echo "${*: -2:1}" >>"$tmp/disks" && echo "${*: -1}" >>"$tmp/states" ;;
    *annotate*cell.internal/planned*) echo "planned ${*: -1}" >>"$wlog" ;;
    *annotate*) [ "${*: -1}" = "cell.internal/watchdog=$report" ] || { report=${*: -1} && report=${report#*=} && echo "annotate ${*: -1}" >>"$wlog"; } ;;
    *livez*) [ -z "${API_DOWN:-}" ] ;;
    *readyz*) [ -z "${NOT_READY:-}" ] ;;
  esac
}
check "a joined machine asks the server itself, past k3s-agent" "--server https://s:6443" "$(server=https://s:6443 && k3s() { echo "$*"; } && watchdog_kubectl get node | grep -o -- '--server [^ ]*')"
check "the server asks itself" "" "$(server='' && k3s() { echo "$*"; } && watchdog_kubectl get node | grep -o -- '--server' || :)"
# watch <runs> runs the watchdog that often, a minute apart, without set -e
# as on the machine; did prints what it did.
watch() {
  : >"$wlog"
  for _ in $(seq "$1"); do watchdog_run k3s-agent https://server:6443 >/dev/null || :; n=$((n + 60)); done
}
did() { xargs <"$wlog"; }
HUNG=1
watch 2
check "2 failed checks do nothing yet" "" "$(did)"
check "each check asks the Node once (E-1469)" 2 "$(wc -l <"$tmp/node-asked" | xargs)"
check "the watchdog reports the machine's IPv6 addresses, none too" "cell.internal/addresses6=none" "$(cut -d'|' -f1 "$tmp/state")"
ADDR6="2001:db8::5 fd00::5" watch 1
check "and a new one when they change" "cell.internal/addresses6=2001:db8::5 fd00::5" "$(cut -d'|' -f1 "$tmp/state")"
rm "$tmp/state"
watch 1
check "and again when the Node lost them" "cell.internal/addresses6=none" "$(cut -d'|' -f1 "$tmp/state")"
HUNG='' watch 1
HUNG=1
watch 2
check "2 failed checks do nothing yet, also after a pause" "" "$(did)"
watch 1
check "the third restarts k3s" "systemctl --no-block restart k3s-agent" "$(did)"
watch 9
check "the restart gets its 10 minutes" "" "$(did)"
t=$n
watch 1
check "then the machine reboots" "systemctl reboot" "$(did)"
check "the reboot is on record" "$t" "$(cat "$WATCHDOG_ROOT/var/lib/cell/watchdog/reboots")"
rm -r "$WATCHDOG_ROOT/run/cell-watchdog" # the reboot
SERVER_DOWN=1
watch 5
check "while the server does not answer, nothing counts" "" "$(did)"
unset SERVER_DOWN
watch 3
check "then it reports the reboot on the Node and counts again" "annotate cell.internal/watchdog=$t reboot the kubelet does not answer systemctl --no-block restart k3s-agent" "$(did)"
t=$((n + 540))
watch 11
check "no second reboot within the hour: its stop waits for the reboot's mail" "" "$(did)"
MAILED=$report
watch 1
check "then it reports the stop" "annotate cell.internal/watchdog=$t stop the kubelet does not answer" "$(did)"
watch 3
check "the stop is reported once" "" "$(did)"
n=$((n + 86400))
watch 3
check "it stays stopped while the failure lasts, past its limits" "" "$(did)"
MAILED=$report
watch 1
check "a mailed report leaves the line" "" "$(cat "$WATCHDOG_ROOT/var/lib/cell/watchdog/reports")"
unset HUNG
watch 1
check "a healthy check starts over" "" "$(ls "$WATCHDOG_ROOT/run/cell-watchdog")"
n=$((n + 7200)) MARK=1700000000
watch 1
check "the operator's mark counts as confirmed: k3s restarts at once" "systemctl --no-block restart k3s-agent" "$(did)"
SERVER_DOWN=1
watch 2
unset SERVER_DOWN
watch 1
check "an API that does not answer keeps what it counted: no second restart" "" "$(did)"
DOWN=1 # the restart hangs, and with it the way to the mark
t=$((n + 540))
watch 10
check "a mark the restart did not heal reboots the machine" "systemctl reboot" "$(did)"
unset DOWN
rm -r "$WATCHDOG_ROOT/run/cell-watchdog"
watch 5
check "the mark it rebooted for counts no more" "annotate cell.internal/watchdog=$t reboot k3s-agent does not run" "$(did)"
MARK=1700000999 MARK_AT=$((n - 300))
watch 3
check "a mark the operator no longer renews counts no more" "" "$(did)"
unset MARK_AT
watch 1
check "a new mark counts again" "systemctl --no-block restart k3s-agent" "$(did)"
MARK='$(touch pwned) 1'
watch 3
check "a mark that is no mark counts not" "" "$(did)"
unset MARK
API_DOWN=1
: >"$wlog"
for _ in 1 2 3; do watchdog_run k3s >/dev/null || :; n=$((n + 60)); done
check "the server's API that does not answer restarts k3s" "systemctl --no-block restart k3s" "$(did)"
unset API_DOWN
watch 1
HUNG=1
watch 3
check "a joined machine restarts k3s-agent" "systemctl --no-block restart k3s-agent" "$(did)"
NOT_READY=1
watch 11
check "a joined machine waits while the server's API is not ready" "" "$(did)"
unset NOT_READY
watch 10
check "the restart gets its 10 minutes from when the API is back" "" "$(did)$([ ! -e "$WATCHDOG_ROOT/run/cell-watchdog/stopped" ] || echo stopped)"
watch 1
check "then it acts" acted "$({ [ -n "$(did)" ] || [ -e "$WATCHDOG_ROOT/run/cell-watchdog/stopped" ]; } && echo acted)"
unset HUNG
watch 1
watch 1
HUNG=1
watch 3
check "k3s-agent restarts again" "systemctl --no-block restart k3s-agent" "$(did)"
unset HUNG
SERVER_DOWN=1
watch 11
unset SERVER_DOWN
HUNG=1
watch 10
check "a server that does not answer gives the restart 10 minutes from when it is back" "" "$(did)$([ ! -e "$WATCHDOG_ROOT/run/cell-watchdog/stopped" ] || echo stopped)"
unset HUNG
watch 1
OFF=1 DOWN=1
watch 5
check "k3s a person turned off stays off" "" "$(did)"
unset OFF
echo $$ >"$WATCHDOG_ROOT/run/cell-node.updating"
watch 5
check "it leaves k3s alone while node.sh runs" "" "$(did)"
sh -c 'echo $$' >"$WATCHDOG_ROOT/run/cell-node.updating"
watch 3
check "a node.sh that failed leaves it no longer alone" "systemctl --no-block restart k3s-agent" "$(did)"
unset DOWN
# The machine's own system (E-1053): the Node hears of a change, once.
rm "$tmp/state" "$tmp/states"
watch 3
check "a system that updates itself, told once" "cell.internal/system=on 0 set" "$(xargs <"$tmp/states")"
rm "$tmp/states"
PERIODIC="Unattended-Upgrade=0" watch 1
PERIODIC="Enable=0 Unattended-Upgrade=1" watch 1
check "updates switched off, or all that apt does by itself" "cell.internal/system=off 0 set" "$(xargs <"$tmp/states")"
rm "$tmp/states"
t=$n
touch "$WATCHDOG_ROOT/run/reboot-required"
watch 3
rm "$WATCHDOG_ROOT/run/reboot-required"
watch 1
check "one waits for a restart since it was first seen, then none" "cell.internal/system=on $t set cell.internal/system=on 0 set" "$(xargs <"$tmp/states")"
# The restart an update waits for (E-1674): when the operator says so for
# these minutes, and nothing here speaks against it.
flock() { [ -z "${INSTALLING:-}" ]; }
RESTART=$((n + 150)) watch 1
check "no update waits: no restart" "" "$(did)"
touch "$WATCHDOG_ROOT/run/reboot-required"
watch 1
check "nobody said it may: no restart" "" "$(did)"
RESTART=$n watch 1
check "a word that ran out counts no more" "" "$(did)"
RESTART=$((n + 86400)) watch 1
check "nor one for longer than the operator gives" "" "$(did)"
RESTART=$((n + 299)) watch 1
check "nor one so new that the operator has not looked again" "" "$(did)"
echo $$ >"$WATCHDOG_ROOT/run/cell-node.updating"
touch -d '16 minutes ago' "$WATCHDOG_ROOT/run/cell-node.updating"
RESTART=$((n + 150)) watch 1
check "not while a slow node.sh still runs" "" "$(did)"
rm "$WATCHDOG_ROOT/run/cell-node.updating"
RESTART=$((n + 150)) INSTALLING=1 watch 1
check "not while an installation runs" "" "$(did)"
RESTART=$((n + 150)) FULL=' 96%   3%' watch 1
check "not on a full disk" "" "$(did)"
RESTART=$((n + 150)) UNTIL=$((n + 600)) watch 1
check "not during an admin's planned work" "" "$(did)"
watch 1
RESTART=$((n + 150)) HUNG=1 watch 1
check "not while something is wrong" "" "$(did)"
watch 1
RESTART=$((n + 150)) watch 1
check "else the machine restarts" "systemctl reboot" "$(did)"
RESTART=$((n + 150)) watch 1
check "one that did not help is not repeated the same night" "" "$(did)"
n=$((n + 72000))
RESTART=$((n + 150)) watch 1
check "but the next" "systemctl reboot" "$(did)"
rm "$WATCHDOG_ROOT/run/reboot-required"
watch 1
unset -f flock
rm "$tmp/states"
CLOCK=no watch 2
CLOCK='' watch 1
check "a clock nothing sets, and one it knows nothing of" "cell.internal/system=on 0 alone cell.internal/system=on 0 unknown" "$(xargs <"$tmp/states")"
# What is wrong with its disks (E-1066): nothing at first. SMART is the disk
# that says it fails; it is asked once an hour.
watch 1
check "disks that are fine say so" "cell.internal/disks=none" "$(sort -u "$tmp/disks")"
rm "$tmp/disks"
smartctl() { echo "$2" >>"$tmp/smart"; [ "$2" != "/dev/${SMART:-}" ] || return 8; }
sys=$WATCHDOG_ROOT/sys
disk() { mkdir -p "$sys/block/$1/device" "$sys/fs/ext4/$1" "$sys/class/block"; echo "$2" >"$sys/block/$1/device/vendor"; echo 0 >"$sys/fs/ext4/$1/errors_count"; ln -s "../../block/$1" "$sys/class/block/$1"; }
disk sda ATA
disk sdb 'IET     '
mkdir -p "$sys/block/sda/sda2" "$sys/fs/ext4/sda2" "$sys/block/md0/md" "$sys/block/dm-1/slaves" "$sys/fs/ext4/dm-1" "$WATCHDOG_ROOT/proc"
ln -s ../../block/sda/sda2 "$sys/class/block/sda2"
ln -s ../../block/dm-1 "$sys/class/block/dm-1"
ln -s ../../sdb "$sys/block/dm-1/slaves/sdb"
echo 0 >"$sys/block/md0/md/degraded"
echo idle >"$sys/block/md0/md/sync_action"
# An app's own volumes met damage, plain and encrypted, and an old one here.
for d in sdb dm-1 sda2; do echo 4 >"$sys/fs/ext4/$d/errors_count"; echo "$n" >"$sys/fs/ext4/$d/last_error_time"; done
echo $((n - 2600000)) >"$sys/fs/ext4/sda2/last_error_time"
printf '/dev/sda2 / ext4 rw,relatime,errors=remount-ro 0 0\n/dev/sdb /var/lib/kubelet/x ext4 ro 0 0\n/dev/loop1 /snap/core ro squashfs ro 0 0\n' >"$WATCHDOG_ROOT/proc/mounts"
watch 2
check "an app's volume and what was long ago are no fault of the disks" "" "$(cat "$tmp/disks" 2>/dev/null)"
check "each of its own disks is asked once an hour" "/dev/sda" "$(xargs <"$tmp/smart")"
t=$n
echo "$t" >"$sys/fs/ext4/sda2/last_error_time"
echo 1 >"$sys/block/md0/md/degraded"
watch 2
check "errors, and an array that lost a disk" "cell.internal/disks=raid:md0 errors:sda2:$t" "$(cat "$tmp/disks")"
rm "$tmp/disks" "$WATCHDOG_ROOT/run/cell-watchdog/failing"
echo recover >"$sys/block/md0/md/sync_action"
sed -i '1s/ rw,/ ro,/' "$WATCHDOG_ROOT/proc/mounts"
SMART=sda watch 1
check "one that is rebuilt, one read-only, and one that says it fails" "cell.internal/disks=errors:sda2:$t readonly:/ failing:sda" "$(cat "$tmp/disks")"
rm -r "$sys" "$WATCHDOG_ROOT/proc/mounts" "$tmp/smart"
unset -f disk
unset sys
# A full disk (E-1053): k3s restarts, the machine never, until there is room.
rm -r "$WATCHDOG_ROOT/run/cell-watchdog" "$WATCHDOG_ROOT/var/lib/cell/watchdog"
FULL=' 96%   3%' HUNG=1
watch 3
check "on a full disk k3s restarts as ever" "systemctl --no-block restart k3s-agent" "$(did)"
t=$((n + 540))
watch 13
check "but the machine does not, and says why, once" "annotate cell.internal/watchdog=$t full the kubelet does not answer" "$(did)"
MAILED=$report
FULL=' 40% 100%' watch 3
check "a disk that can hold no more files is full too" "" "$(did)"
unset FULL
watch 1
check "once there is room it starts over with k3s" "systemctl --no-block restart k3s-agent" "$(did)"
watch 10
check "and reboots when that did not help" "systemctl reboot" "$(did)"
unset HUNG
rm -r "$WATCHDOG_ROOT/run/cell-watchdog" "$WATCHDOG_ROOT/var/lib/cell/watchdog"
# Certificates that end within 100 days (E-1053): one start of k3s at night
# renews them.
tls=$WATCHDOG_ROOT/var/lib/rancher/k3s
mkdir -p "$tls/agent" "$tls/server/tls"
cert() { openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj /CN=test -days "$2" -keyout /dev/null -out "$tls/$1" 2>/dev/null; }
cert agent/client-kubelet.crt 101
cert server/tls/client-ca.crt 50
HOUR=05 watch 3
check "certificates that last start nothing, nor does an authority's" "" "$(did)"
cert agent/client-kubelet.crt 99
watch 3
check "one that ends within 100 days waits for the night" "" "$(did)"
HOUR=05 UNTIL=$((n + 3600)) watch 3
check "and for planned work to end" "" "$(did)"
watch 1
HOUR=05 HUNG=1 watch 1
check "and for k3s to be well" "" "$(did)"
HOUR=05 watch 3
check "then k3s restarts once" "systemctl --no-block restart k3s-agent" "$(did)"
n=$((n + 86400))
HOUR=05 watch 1
check "a restart that did not help is not repeated the next night" "" "$(did)"
cert agent/client-kubelet.crt 364
cert server/tls/serving-kube-apiserver.crt 99
n=$((n + 604800))
HOUR=05 watch 1
check "the server's own certificates count too" "systemctl --no-block restart k3s-agent" "$(did)"
rm -r "$tls"
unset -f cert
# Planned work (E-421): it holds still, says so on its Node, and starts
# over once the work ended.
check "no planned work" "" "$(planned_work "$WATCHDOG_ROOT" $n '')"
check "an admin's window" window "$(planned_work "$WATCHDOG_ROOT" $n $((n + 1)))"
check "a window that ended" "" "$(planned_work "$WATCHDOG_ROOT" $n $n)"
check "a window that is no number" "" "$(planned_work "$WATCHDOG_ROOT" $n '1e9')"
mkdir -p "$WATCHDOG_ROOT/var/lib/dpkg" "$WATCHDOG_ROOT/proc" "$WATCHDOG_ROOT/run/systemd/shutdown"
touch "$WATCHDOG_ROOT/var/lib/dpkg/lock-frontend" "$WATCHDOG_ROOT/var/lib/dpkg/lock"
ino=$(ls -di "$WATCHDOG_ROOT/var/lib/dpkg/lock-frontend" | awk '{print $1}')
# A number that neither of the two files has.
other=$(ls -di "$WATCHDOG_ROOT"/var/lib/dpkg/lock* | awk '{n += $1} END {print n + 7}')
locked() { printf '1: POSIX  ADVISORY  WRITE 2342 fd:01:%s 0 EOF\n2: FLOCK  ADVISORY  WRITE 911 00:19:%s 0 EOF\n' "$1" "$other" >"$WATCHDOG_ROOT/proc/locks"; }
locked "$((other + 1))"
check "lock files nobody holds" "" "$(planned_work "$WATCHDOG_ROOT" $n '')"
locked "$ino"
check "a package manager holds dpkg's lock" packages "$(planned_work "$WATCHDOG_ROOT" $n '')"
locked "1$ino"
check "another file's lock" "" "$(planned_work "$WATCHDOG_ROOT" $n '')"
check "a shutdown under way" shutdown "$(SYSTEM=stopping planned_work "$WATCHDOG_ROOT" $n '')"
echo "USEC=$(((n + 600) * 1000000))" >"$WATCHDOG_ROOT/run/systemd/shutdown/scheduled"
check "a reboot due in 10 minutes" shutdown "$(planned_work "$WATCHDOG_ROOT" $n '')"
echo "USEC=$(((n + 7200) * 1000000))" >"$WATCHDOG_ROOT/run/systemd/shutdown/scheduled"
check "a reboot due in 2 hours is not yet" "" "$(planned_work "$WATCHDOG_ROOT" $n '')"
rm "$WATCHDOG_ROOT/run/systemd/shutdown/scheduled"
HUNG=1
locked "$ino"
t=$n
watch 1
check "a package upgrade: no restart, its Node says so" "planned cell.internal/planned=$t packages $t" "$(did)"
watch 120
check "it holds still however long the package manager works" "0" "$(grep -vc '^planned cell.internal/planned=[0-9]* packages '"$t"'$' "$wlog")"
locked 4
watch 2
check "then the Node hears it ended, and the count starts over" "planned cell.internal/planned-" "$(did)"
watch 1
check "3 failed checks after it, k3s restarts" "systemctl --no-block restart k3s-agent" "$(did)"
UNTIL=$((n + 300))
watch 1
check "an admin's window holds the next step; the operator knows of it" "" "$(did)"
SERVER_DOWN=1
watch 3
check "the window holds while the server does not answer" "window" "$(planned_work "$WATCHDOG_ROOT" $n "$(cat "$WATCHDOG_ROOT/var/lib/cell/watchdog/planned-until")")$(did)"
unset SERVER_DOWN
watch 2
check "once it ended the count starts over" "planned cell.internal/planned-" "$(did)"
watch 2
check "and k3s restarts at the third failed check after it" "systemctl --no-block restart k3s-agent" "$(did)"
unset UNTIL HUNG
: >"$wlog"
watchdog_shutdown k3s-agent https://server:6443
check "a shutdown a person typed is not planned outside a shutdown" "" "$(did)"
SYSTEM=stopping watchdog_shutdown k3s-agent https://server:6443
check "at a shutdown the Node says it is planned" "planned cell.internal/planned=$n shutdown $n" "$(did)"
check "the unit that says so stops before k3s" "After=network-online.target k3s.service k3s-agent.service:ExecStop=/usr/local/sbin/cell-watchdog --shutdown k3s https://s:6443" "$(planned_unit 'k3s https://s:6443' | grep -E '^(After|ExecStop)=' | paste -sd: -)"
unset WATCHDOG_ROOT MAILED report
unset -f date hostname sync timeout systemctl df curl k3s unattended-upgrade apt-config timedatectl system_state disk_faults smartctl watch did watchdog_next planned_work restart_now watchdog_kubectl watchdog_run watchdog_shutdown watchdog_script planned_unit locked

# install.sh starts node.sh as a process of its own: it passes every pin
# node.sh needs.
call=$(grep '"$here/node.sh"' "$here/install.sh")
for v in $(grep -oE '\$\{K3S_[A-Z0-9_]+:\?' "$here/node.sh" | tr -d '${:?' | sort -u); do
  check "install.sh passes $v to node.sh" "1" "$(grep -c "$v=\$$v " <<<"$call")"
done
# Once the machines take this release, install.sh cannot fail any more: a
# failure would send the server back and leave them ahead (E-213). The
# server's watchdog turns on only after that (E-212).
after=$(awk '/^apply node-update.yaml$/ { n = NR } { line[NR] = $0 } END { for (i = n + 1; i <= NR; i++) print line[i] }' "$here/install.sh")
check "install.sh does not die after the machines' rollout" "0" "$(grep -c 'die ' <<<"$after")"
check "install.sh turns the server's watchdog on after the machines' rollout" "1" "$(grep -c '^systemctl enable --now -q cell-watchdog.timer ||' <<<"$after")"

# Signed releases (E-65): release.sh builds and signs one with a key made
# here, get.sh's release checks it.
rel=$tmp/rel
mkdir -p "$rel/repo/deploy" "$rel/srv/test/cell/releases/download/v9.9.9" "$rel/bin"
# A fake registry: every image of the commit is there, with NO_IMAGE none.
printf '#!/bin/sh\n[ -z "$NO_IMAGE" ] || exit 1\nprintf "Name:      %%s\\nDigest:    sha256:feed\\n" "$4"\n' >"$rel/bin/docker"
chmod +x "$rel/bin/docker"
ssh-keygen -q -t ed25519 -N '' -C test -f "$rel/key"
ssh-keygen -q -t ed25519 -N '' -C test -f "$rel/other"
signer() { printf 'cell-release namespaces="cell-release" %s' "$(cut -d' ' -f1,2 "$1")"; }
g() { git -C "$rel/repo" -c user.name=test -c user.email=test@example.invalid -c commit.gpgsign=false -c tag.gpgsign=false -c core.hooksPath=/dev/null -c init.defaultBranch=main "$@"; }
cp "$here/release.sh" "$rel/repo/deploy/"
signer "$rel/key.pub" >"$rel/repo/deploy/release-signers"
echo hello >"$rel/repo/README"
echo PLATFORM_IMAGE=example.invalid/op >"$rel/repo/deploy/versions.env"
mkdir -p "$rel/repo/docs/releases"
echo written notes >"$rel/repo/docs/releases/v9.9.9.md"
g init -q
g add -A
g commit -qm release
g tag v9.9.9
mkdir "$rel/wrong"
out=$(PATH=$rel/bin:$PATH CELL_RELEASE_KEY=$rel/other "$rel/repo/deploy/release.sh" build v9.9.9 "$rel/wrong" 2>&1) && rc=0 || rc=$?
check "release.sh refuses a key the release does not carry" "1:1" "$rc:$(grep -c 'does not match' <<<"$out")"
mkdir "$rel/noimage"
out=$(PATH=$rel/bin:$PATH NO_IMAGE=1 CELL_RELEASE_KEY=$rel/key "$rel/repo/deploy/release.sh" build v9.9.9 "$rel/noimage" 2>&1) && rc=0 || rc=$?
check "release.sh refuses a commit without its platform image" "1:1" "$rc:$(grep -c 'no image example.invalid/op:' <<<"$out")"
pub=$rel/srv/test/cell/releases/download/v9.9.9
PATH=$rel/bin:$PATH CELL_RELEASE_KEY=$rel/key "$rel/repo/deploy/release.sh" build v9.9.9 "$pub" 2>&1 && rc=0 || rc=$?
check "release.sh signs a tagged release" "0:yes" "$rc:$([ -f "$pub/cell-v9.9.9.tar.gz" ] && [ -f "$pub/SHA256SUMS" ] && [ -f "$pub/SHA256SUMS.sig" ] && [ ! -e "$pub/signers" ] && echo yes)"
image=example.invalid/op:$(g rev-parse 'v9.9.9^{commit}')@sha256:feed
check "release.sh names the platform image of the commit by digest, signed" "$image:2" "$(cat "$pub/cell-v9.9.9.image"):$(grep -c 'cell-v9.9.9' "$pub/SHA256SUMS")"

# Longhorn and Kubernetes skip no version (E-1067): v1 to v7 with what they
# bring, and from which one the next may be reached.
n=0
for w in "1.12.1 v1.36.1" "1.12.3 v1.36.4" "1.13.0 v1.36.9" "1.13.1 v1.37.2" "1.13.2 v1.37.4" "1.14.0 v1.37.8" "1.15.0 v1.38.0"; do
  n=$((n + 1))
  printf 'LONGHORN_VERSION=%s\nK3S_VERSION=%s+k3s1\nPLATFORM_IMAGE=example.invalid/op\n' $w >"$rel/repo/deploy/versions.env"
  g commit -qam "v$n"
  g tag "v0.0.$n"
done
# froms <version> <release>... prints what the release says of the way to it.
froms() {
  rm -rf "$rel/from" && mkdir "$rel/from"
  PATH=$rel/bin:$PATH CELL_RELEASE_KEY=$rel/key "$rel/repo/deploy/release.sh" build "$1" "$rel/from" "${@:2}" >"$rel/out" 2>&1 || { echo "exit $?"; return; }
  cat "$rel/from/cell-$1.from" 2>/dev/null || echo any
}
check "a release says from where it may be reached" "any any v0.0.3 v0.0.5 v0.0.6 v0.0.6" \
  "$(froms v0.0.3 v0.0.1 v0.0.2 | xargs) $(froms v0.0.5 v0.0.4 v0.0.3 v0.0.2 | xargs) $(froms v0.0.6 v0.0.1 v0.0.2 v0.0.3 v0.0.4 v0.0.5 | xargs) $(froms v0.0.7 v0.0.10 v0.0.1 v0.0.4 v0.0.5 v0.0.6 v0.0.7 | xargs)"
check "signed" 1 "$(grep -c 'cell-v0.0.7.from' "$rel/from/SHA256SUMS")"
check "one nobody could be updated to is none" "exit 1:1" "$(froms v0.0.7 v0.0.1 v0.0.2):$(grep -c 'Release the one between first' "$rel/out")"
g reset -q --hard v9.9.9
unset -f froms

# publish: the tag on the remote and the live installer's key checked, the
# four files and the tag's notes handed to gh, nothing left behind.
git init -q --bare "$rel/origin.git"
g remote add origin "$rel/origin.git"
g push -q origin v9.9.9
mkdir -p "$rel/published" "$rel/pubtmp"
live() { printf '#!/bin/sh\nprintf "%%s\\n" %q\n' "signers='$1'" >"$rel/bin/curl"; }
live "$(grep -v '^#' "$rel/repo/deploy/release-signers")"
printf '#!/bin/sh\ncase "$*" in *"/releases?"*) exit ;; esac\n[ "$1" != api ] || { printf "%%s\\thttps://x/run\\n" "${TESTED:-success}"; exit; }\necho "$*" >>"%s/gh-args"\nfor a; do [ -f "$a" ] && cp "$a" "%s/published/"; done\nexit 0\n' "$rel" "$rel" >"$rel/bin/gh"
chmod +x "$rel/bin/curl" "$rel/bin/gh"
out=$(PATH=$rel/bin:$PATH TMPDIR=$rel/pubtmp CELL_RELEASE_KEY=$rel/key "$rel/repo/deploy/release.sh" publish v9.9.9 2>&1) && rc=0 || rc=$?
check "release.sh publishes a tagged release and cleans up" "0:release create v9.9.9:5:written notes:" \
  "$rc:$(grep -o 'release create v9.9.9' "$rel/gh-args"):$(find "$rel/published" -type f | wc -l | tr -d ' '):$(cat "$rel/published/notes.md"):$(ls "$rel/pubtmp")"
check "release.sh publishes for our own production first" 1 "$(grep -c -- --prerelease "$rel/gh-args")"
check "release.sh asks at once who else gets it" "workflow run releases.yml" "$(tail -n 1 "$rel/gh-args")"
rm "$rel/gh-args"
out=$(PATH=$rel/bin:$PATH TESTED=failure TMPDIR=$rel/pubtmp CELL_RELEASE_KEY=$rel/key "$rel/repo/deploy/release.sh" publish v9.9.9 2>&1) && rc=0 || rc=$?
check "release.sh publishes nothing whose update test failed" "1:1:no" "$rc:$(grep -c 'the update test failed: https://x/run' <<<"$out"):$([ -e "$rel/gh-args" ] && echo yes || echo no)"
out=$(PATH=$rel/bin:$PATH URGENT='closes a hole' TMPDIR=$rel/pubtmp CELL_RELEASE_KEY=$rel/key "$rel/repo/deploy/release.sh" publish v9.9.9 2>&1) && rc=0 || rc=$?
check "release.sh marks an urgent release, signed" "0:closes a hole:1" "$rc:$(cat "$rel/published/cell-v9.9.9.urgent"):$(grep -c 'cell-v9.9.9.urgent' "$rel/published/SHA256SUMS")"
rm "$rel/gh-args"
live "$(signer "$rel/other.pub")"
out=$(PATH=$rel/bin:$PATH TMPDIR=$rel/pubtmp CELL_RELEASE_KEY=$rel/key "$rel/repo/deploy/release.sh" publish v9.9.9 2>&1) && rc=0 || rc=$?
check "release.sh publishes nothing the live installer would refuse" "1:1:no:" "$rc:$(grep -c 'another release key' <<<"$out"):$([ -e "$rel/gh-args" ] && echo yes || echo no):$(ls "$rel/pubtmp")"
unset -f live

# promote (E-750): GitHub's marks follow what the address says of a release.
# promoted <verdict of v0.7.0> <of v0.10.0> [v0.10.0 is a pre-release] prints
# what it changed; v0.10.0 is the newest, v0.7.0 and v0.6.0 came before it.
pro=$tmp/promote
mkdir -p "$pro/bin"
cat >"$pro/bin/gh" <<'GH'
#!/usr/bin/env bash
case "$*" in
  *PATCH*) echo "$4 ${*:5}" >>"$PRO/did" ;;
  *releases/latest*) if [ "$PRE" = true ]; then echo v0.7.0; else echo v0.10.0; fi ;;
  *) jq -c "$4" <<<'[{"id":10,"tag_name":"v0.10.0","draft":false,"prerelease":'"$PRE"',"assets":[{"name":"cell-v0.10.0.urgent"}]},
    {"id":7,"tag_name":"v0.7.0","draft":false,"prerelease":false,"assets":[]},{"id":8,"tag_name":"v0.8.0","draft":false,"prerelease":true,"assets":[]},
    {"id":9,"tag_name":"v0.9.0-rc1","draft":false,"prerelease":true,"assets":[]},{"id":11,"tag_name":"v0.11.0","draft":true,"prerelease":true,"assets":[]}]' ;;
esac
GH
cat >"$pro/bin/curl" <<'CURL'
#!/usr/bin/env bash
case "${*: -1}" in
  https://v.example/v0.7.0) v=$V7 ;;
  "https://v.example/v0.10.0?urgent=1" | https://v.example/v0.10.0) v=$V10 ;;
  *) exit 6 ;;
esac
[ -n "$v" ] || exit 22
echo '{"verdict":"'"$v"'","why":"because"}'
CURL
chmod +x "$pro/bin/gh" "$pro/bin/curl"
promoted() {
  : >"$pro/did"
  PATH=$pro/bin:$PATH PRO=$pro V7=$1 V10=$2 PRE=${3:-true} RELEASE_VERDICT=https://v.example "$here/release.sh" promote >"$pro/out" 2>&1 || echo "exit $?"
  sed -E 's|repos/\{owner\}/\{repo\}/releases/||; s/-F prerelease=//; s/-f make_latest=//' "$pro/did" | paste -sd, -
}
check "a release our production likes goes to everyone" "10 false true" "$(promoted go go)"
check "one that still runs its day changes nothing" "" "$(promoted go wait)"
check "no answer changes nothing" ":2" "$(promoted "" ""):$(grep -c '::warning::' "$pro/out")"
check "the latest that went wrong is taken back for the one before" "7 false true,10 true false" "$(promoted go stop false)"
check "nothing before it: the latest stays" ":1" "$(promoted stop wait):$(grep -c 'no release before it' "$pro/out")"

check "get.sh carries the key of deploy/release-signers" "$(grep -v '^#' "$here/release-signers")" "$(sed -n "s/^signers='\(.*\)'$/\1/p" "$here/../get.sh")"
eval "$(functions "$here/../get.sh" fail cell_json web sha256 release)"
export repo=test/cell
# A fake GitHub: URLs below https://github.com/ are files below $rel/srv.
curl() {
  local o="" u f
  while [ $# -gt 0 ]; do case $1 in -o) o=$2; shift 2 ;; -*) shift ;; *) u=$1; shift ;; esac; done
  echo "$u" >>"$rel/urls"
  f=$rel/srv/${u#https://github.com/}
  [ -f "$f" ] || return 22
  if [ -n "$o" ]; then cp "$f" "$o"; else cat "$f"; fi
}
# installs <version> prints "<exit>:<README there?>" and keeps the output
# and the release's IMAGE.
installs() {
  local dl to
  dl=$(mktemp -d "$rel/dl.XXXXXX") to=$(mktemp -d "$rel/to.XXXXXX")
  (release "$1" "$dl" "$to") >"$rel/out" 2>&1 && rc=0 || rc=$?
  cat "$to/IMAGE" >"$rel/image" 2>/dev/null || rm -f "$rel/image"
  echo "$rc:$([ -f "$to/README" ] && echo yes || echo no)"
}
signers=$(signer "$rel/key.pub")
export signers
check "a signed release installs, with its platform image" "0:yes:$image" "$(installs v9.9.9):$(cat "$rel/image")"
# A signed release must name its platform image (E-216).
old=$rel/srv/test/cell/releases/download/v9.9.7
mkdir -p "$old"
cp "$pub/cell-v9.9.9.tar.gz" "$old/cell-v9.9.7.tar.gz"
printf '%s  cell-v9.9.7.tar.gz\n' "$(sha256 "$old/cell-v9.9.7.tar.gz")" >"$old/SHA256SUMS"
ssh-keygen -Y sign -q -f "$rel/key" -n cell-release "$old/SHA256SUMS"
check "a signed release without an image is refused" "1:no:1" "$(installs v9.9.7):$(grep -c 'could not download cell-v9.9.7.image' "$rel/out")"
cp "$pub/cell-v9.9.9.image" "$old/cell-v9.9.7.image"
check "an image the signed checksums do not name never reaches IMAGE" "1:no:no:1" "$(installs v9.9.7):$([ -f "$rel/image" ] && echo yes || echo no):$(grep -c 'cell-v9.9.7.image does not match' "$rel/out")"
check "a signed release leaves no download behind" "" "$(rm -rf "$rel"/dl.*; installs v9.9.9 >/dev/null; ls -d "$rel"/dl.* 2>/dev/null)"
cp "$pub/cell-v9.9.9.tar.gz" "$rel/good.tar.gz"
printf x >>"$pub/cell-v9.9.9.tar.gz"
check "a changed archive is refused" "1:no:1" "$(installs v9.9.9):$(grep -c 'does not match the signed checksums' "$rel/out")"
cp "$rel/good.tar.gz" "$pub/cell-v9.9.9.tar.gz"
cp "$pub/cell-v9.9.9.image" "$rel/good.image"
echo example.invalid/evil:1 >"$pub/cell-v9.9.9.image"
check "a changed image name is refused" "1:no:no:1" "$(installs v9.9.9):$([ -f "$rel/image" ] && echo yes || echo no):$(grep -c 'cell-v9.9.9.image does not match' "$rel/out")"
cp "$rel/good.image" "$pub/cell-v9.9.9.image"
mv "$pub/SHA256SUMS.sig" "$rel/sig"
check "a release without signature is refused" "1:no" "$(installs v9.9.9)"
mv "$rel/sig" "$pub/SHA256SUMS.sig"
check "a release under another name is refused" "1:no" "$(cp -R "$pub" "$pub/../v9.9.10" && mv "$pub/../v9.9.10/cell-v9.9.9.tar.gz" "$pub/../v9.9.10/cell-v9.9.10.tar.gz" && installs v9.9.10)"
# An update that did not finish goes on without the internet, with the release
# it checked before; nothing else does.
source <(sed -n '/^bring()/,/^}/p' "$here/../get.sh")
brings() { (dir=$rel/cell; rm -rf "$rel/new"; mkdir "$rel/new"; bring "$1" "$(mktemp -d "$rel/dl.XXXXXX")" "$rel/new") >"$rel/out" 2>&1 && cat "$rel/new/README" || echo "exit $?"; }
mkdir -p "$rel/cell"
echo v9.9.6 >"$rel/cell/VERSION" && echo checked >"$rel/cell/README"
check "without the internet nothing is installed" "exit 1" "$(brings v9.9.6)"
mkdir "$rel/cell.old"
check "but an update that did not finish goes on" checked "$(brings v9.9.6)"
check "only with its own release" "exit 1" "$(brings v9.9.5)"
unset -f bring brings
signers=$(signer "$rel/other.pub")
check "a release signed with another key is refused" "1:no:1" "$(installs v9.9.9):$(grep -c 'does not match the release key' "$rel/out")"

# Which release a run takes (E-750): v9.9.9 is the latest, v9.10.0 is only in
# the feed, v9.11.0 is a tag whose release is not signed yet.
eval "$(functions "$here/../get.sh" setting older way pick)"
check "get.sh and the platform go the same way" "$(functions "$here/lib.sh" older way)" "$(functions "$here/../get.sh" older way)"
eval "had_$(declare -f curl)"
curl() {
  case "$*" in *releases/latest) [ ! -e "$rel/nonet" ] || return 6; printf https://github.com/test/cell/releases/tag/v9.9.9 ;; *) had_curl "$@" ;; esac
}
for v in v9.9.9 v9.11.0 v9.10.0; do printf '<entry><link rel="alternate" type="text/html" href="https://github.com/test/cell/releases/tag/%s"/></entry>\n' "$v"; done >"$rel/srv/test/cell/releases.atom"
mkdir -p "$rel/srv/test/cell/releases/download/v9.10.0" "$rel/opt"
touch "$rel/srv/test/cell/releases/download/v9.10.0/SHA256SUMS.sig"
# picks <release that runs> <saved settings> [NAME=value ...]
picks() {
  if [ -n "$1" ]; then echo "$1" >"$rel/opt/VERSION"; else rm -f "$rel/opt/VERSION"; fi
  printf '%b' "$2" >"$rel/install.env"
  shift 2
  (unset "${!CELL_@}"; [ $# -eq 0 ] || export "$@"; dir=$rel/opt settings=$rel/install.env; pick) 2>"$rel/out" || echo "exit $?"
}
check "a new cell gets the latest release" v9.9.9 "$(picks "" "")"
check "an older one too" v9.9.9 "$(picks v9.9.8 "CELL_UPDATES=\n")"
check "never one older than it runs" "v9.10.0:1" "$(picks v9.10.0 ""):$(grep -c 'runs v9.10.0, which is newer than v9.9.9' "$rel/out")"
check "unless somebody names it" v9.9.8 "$(picks v9.10.0 "" CELL_VERSION=v9.9.8)"
check "a cell that takes releases early gets the newest signed one" "v9.10.0 v9.10.0" "$(picks v9.9.9 "CELL_UPDATES=early\n") $(picks "" "" CELL_UPDATES=early)"
printf 'CELL_UPDATES="early"\r\n' >"$rel/cell.env"
check "also when only its settings file says so" v9.10.0 "$(picks "" "" CELL_SETTINGS_FILE="$rel/cell.env")"
check "this run's word wins over the saved one" v9.9.9 "$(picks "" "CELL_UPDATES=early\n" CELL_UPDATES=default)"
# Too old for one step (E-1067): the release says which one comes first.
echo "v9.8.0 v9.8.3" >"$rel/srv/test/cell/releases/download/v9.9.9/cell-v9.9.9.from"
mkdir -p "$rel/srv/test/cell/releases/download/v9.8.3"
echo "v9.6.0 v9.6.7" >"$rel/srv/test/cell/releases/download/v9.8.3/cell-v9.8.3.from"
check "a cell that is too old for the latest goes in steps" "v9.6.7:1 v9.8.3 v9.9.9" "$(picks v9.5.0 ""):$(grep -c 'takes v9.6.7 first' "$rel/out") $(picks v9.6.7 "") $(picks v9.8.3 "")"
check "a new one does not" v9.9.9 "$(picks "" "")"
rm "$rel/srv/test/cell/releases.atom"
touch "$rel/nonet"
check "without an answer nothing is picked" "exit 1 exit 1" "$(picks v9.9.9 "") $(picks v9.9.9 "CELL_UPDATES=early\n")"
check "a cell of another repository stays with it" "own/cell" "$(echo CELL_REPO=own/cell >"$rel/install.env"; unset CELL_REPO; settings=$rel/install.env; setting CELL_REPO)"
rm "$rel/srv/test/cell/releases/download/"*/*.from
unset -f curl had_curl fail setting older pick picks

# get.sh's update (E-180), with fake releases in $upd: release <dir> <version>
# <exit> [command] makes one whose installer notes its run in $upd/runs, runs
# the command and ends so.
eval "$(functions "$here/../get.sh" fail cell_json setting load ahead say run_install update)"
on_terminal() { false; }
upd=$(mktemp -d)
downloads=$upd/downloads
sync() { echo "$* before $(cat "$upd/cell/VERSION" 2>/dev/null)" >"$upd/synced"; }
settings=$upd/install.env
result=$upd/install.json
release() {
  mkdir -p "$1/deploy"
  echo "$2" >"$1/VERSION"
  printf '#!/usr/bin/env bash\necho %s >>"%s/runs"\n%s\nexit %s\n' "$2" "$upd" "${4:-}" "$3" >"$1/deploy/install.sh"
  chmod +x "$1/deploy/install.sh"
}
# updates <version> <exit> [command] runs update to a new release as get.sh does and
# prints "<exit>:<release in cell>:<installer runs>:<what is left>".
updates() {
  local rc
  : >"$upd/runs"
  new=$(mktemp -d "$upd/cell.XXXXXX")
  release "$new" "$1" "$2" "${3:-}"
  set +e
  (set -e; dir=$upd/cell log=$upd/log version=$1; update) >"$upd/out" 2>&1
  rc=$?
  set -e
  echo "$rc:$(cat "$upd/cell/VERSION"):$(paste -sd, "$upd/runs"):$(cd "$upd" && ls -d cell* | paste -sd, -)"
}
release "$upd/cell" v1 0
check "a healthy update keeps no release before it" "0:v2:v2:cell" "$(updates v2 0)"
check "a release is on the disk before it takes its place" "-f cell.X before v1" "$(sed -E "s,$upd/,,; s,cell\..{6},cell.X," "$upd/synced")"
check "what fails once the cell is ready is no news to a program" "v2:0" "$(
  load() { fail "could not download it"; }
  CELL_JSON=1 updates v2 0 | cut -d: -f2 | tr '\n' :
  grep -c '"failed"' "$upd/out" || true)"
check "a failed update goes back and installs the release before again" "1:v2:v3,v2:cell" "$(updates v3 1)"
check "a failed update says where it went" "1:1:1" "$(grep -c 'the update to v3 failed: going back to v2' "$upd/out"):$(grep -c 'the cell runs v2 again' "$upd/out"):$(grep -c 'the cell runs v2 again' "$upd/log")"
echo '{"state": "failed"}' >"$result"
updates v3 1 "echo broke >$result" >/dev/null
check "a failed update keeps why" broke "$(cat "$upd/install-failed.json")"
release "$upd/cell" v2 1
check "going back that fails keeps the release before" "1:v2:v3,v2:cell" "$(updates v3 1)"
check "going back that fails says so" 1 "$(grep -c 'going back to v2 failed too' "$upd/out")"
rm -rf "$upd/cell"
check "a failed first install stays, with the installer's exit" "3:v1:v1:cell" "$(updates v1 3)"
release "$upd/cell" v1 0
check "a failed rerun of the same release does not go back to itself" "1:v1:v1:cell,cell.old" "$(updates v1 1)"
rm -rf "$upd"/cell*
release "$upd/cell.old" v1 0
release "$upd/cell" v2 1
check "after an update that did not finish, its release before is the way back" "1:v1:v3,v1:cell" "$(updates v3 1)"
release "$upd/cell.old" v1 0
release "$upd/cell" v2 1
check "an update that did not finish, run again, goes back on failure too" "1:v1:v2,v1:cell" "$(updates v2 1)"
release "$upd/cell.old" v1 0
release "$upd/cell" v2 1
check "an update that did not finish, run again, can come up" "0:v2:v2:cell" "$(updates v2 0)"
set +e
(set -e; dir=$upd/cell log=$upd/log version=v3 new=$upd/missing; update) >"$upd/out" 2>&1
rc=$?
set -e
check "a failed swap leaves the release that ran" "1:v2:cell" "$rc:$(cat "$upd/cell/VERSION"):$(cd "$upd" && ls -d cell* | paste -sd, -)"
check "a stopped installer (pkill) is no failure to go back from" "143:v3:v3:cell,cell.old" "$(updates v3 143)"
rm -rf "$upd"/cell*
release "$upd/cell" v1 0 "echo its first line; echo reached >$upd/seen"
: >"$upd/runs"
new=$(mktemp -d "$upd/cell.XXXXXX")
release "$new" v2 1
set +e
(set -e; dir=$upd/cell log=$upd/log version=v2; sleep 1; update) 2>&1 | (exec true)
set -e
check "a closed output pipe stops neither going back nor its installer" "v1:v2,v1:reached" "$(cat "$upd/cell/VERSION"):$(paste -sd, "$upd/runs"):$(cat "$upd/seen")"
: >"$upd/target"
ln -sf "$upd/target" "$upd/log"
updates v3 1 >/dev/null
check "going back writes no log through a link" "" "$(cat "$upd/target")"
rm -rf "$upd"/cell*
echo CELL_DOMAIN=a >"$settings"
release "$upd/cell" v1 0 "echo \"\${CELL_BACKUP_S3_ENDPOINT:-none} \$(cat $settings)\" >$upd/seen"
check "an update with new settings that fails goes back" "1:v1:v2,v1:cell" "$(export CELL_BACKUP_S3_ENDPOINT=https://rejected; updates v2 1 "echo CELL_DOMAIN=b >$settings")"
check "going back runs with the settings the release before ran with" "none CELL_DOMAIN=a" "$(cat "$upd/seen")"
check "going back leaves no copy of the settings in the release" no "$([ -e "$upd/cell/.install.env" ] && echo yes || echo no)"
rm -rf "$upd"/cell*
release "$upd/cell.old" v1 0
echo CELL_DOMAIN=a >"$upd/cell.old/.install.env"
release "$upd/cell" v2 1
echo CELL_DOMAIN=b >"$settings"
check "the release before, installed by hand after an update that did not finish, comes back" "0:v1:v1:cell" "$(updates v1 0 "cat $settings >$upd/seen")"
check "it comes back with the settings it ran with" CELL_DOMAIN=a "$(cat "$upd/seen")"
# What an update needs is on the disk before the release takes its place, for
# the way back too (E-1052). aheads <file or program the new release names>...
# runs it next to a release that names cm1, k3s1 and flux1.
rm -rf "$upd"/cell* "$downloads"
curl() { [ -e "$upd/net" ] && echo "${*: -1}" >>"$upd/asked" && basename "${*: -1}" >"${*: -2:1}"; }
kubectl() { [ -e "$upd/net" ] && echo "kustomized $2"; }
k3s() { case "$2" in version) [ ! -e "$upd/nok3s" ] ;; inspecti) false ;; pull) echo "${*: -1}" >>"$upd/asked"; [ -e "$upd/registry" ] ;; esac; }
sum_of_name() { echo "$1" >"$upd/sum"; sha256 "$upd/sum"; }
# has <release> <name>... makes its downloads.sh: k3s1 and flux1 are programs.
has() {
  local to=$1/deploy/downloads.sh f
  shift
  { echo '#!/bin/sh'
    for f in "$@"; do case $f in
      git*) echo "echo '$(printf '%040d' 1)-$f https://x/$f?ref=1'" ;;
      cm*) echo "echo '$(sum_of_name "$f") https://x/$f'" ;;
      *) echo "echo '$(sum_of_name "$f") https://x/$f once'" ;;
    esac; done; } >"$to"
  chmod +x "$to"
}
kept() { local f; for f in "$downloads"/*; do cat "$f"; done | sort | paste -sd, -; }
aheads() {
  : >"$upd/asked"
  new=$upd/cell.new
  rm -rf "$new"
  release "$new" v2 0
  echo image@sha256:2 >"$new/IMAGE"
  has "$new" "$@"
  (dir=$upd/cell; ahead) >"$upd/out" 2>&1 && echo "goes on:$(kept)" || echo "stays:$(kept)"
}
release "$upd/cell" v1 0
has "$upd/cell" cm1 k3s1 flux1
touch "$upd/net" "$upd/registry"
check "what both releases need is had ahead, but no program they share" "goes on:cm1,cm2,k3s1,k3s2,kustomized https://x/git1?ref=1" "$(aheads cm2 k3s2 flux1 git1)"
check "and the platform's image" 1 "$(grep -c 'image@sha256:2' "$upd/asked")"
echo half >"$downloads/.new"
check "what is there stays, also after a run that was cut off" "goes on:cm1,cm2,k3s1,k3s2,kustomized https://x/git1?ref=1" "$(aheads cm2 k3s2 flux1 git1)"
check "and is not downloaded again" "image@sha256:2" "$(cat "$upd/asked")"
check "what neither names any more goes" "goes on:cm1,cm3" "$(aheads cm3 k3s1 flux1)"
echo damaged >"$downloads/$(sum_of_name cm1)"
check "a damaged one is downloaded again" "goes on:cm1,cm3" "$(aheads cm3 k3s1 flux1)"
rm "$upd/registry"
check "an image that cannot be had stops it before anything changed" "stays:cm1,cm3:1" "$(aheads cm3 k3s1 flux1):$(grep -c 'could not pull image$' "$upd/out")"
touch "$upd/nok3s"
check "not where k3s does not answer: the update may be the cure" "goes on:cm1,cm3" "$(aheads cm3 k3s1 flux1)"
rm "$upd/net"
check "so does a file" "stays:cm1,cm3:1" "$(aheads cm4 k3s1 flux1):$(grep -c 'could not download https://x/cm4' "$upd/out")"
check "nor does it take part of what kustomize said" "stays:cm1,cm3" "$(aheads git1 k3s1 flux1)"
mv "$upd/cell" "$upd/cell.old"
release "$upd/cell" v2 0
check "an update that did not finish goes on without what it cannot have" "goes on:cm1,cm3:1" "$(aheads cm4 k3s1 flux1):$(grep -c 'could not download https://x/cm4' "$upd/out")"
touch "$upd/net"
check "its way back is the release before" "goes on:cm1,cm4" "$(aheads cm4 k3s1 flux1)"
rm -rf "$upd"/cell*
check "a new cell has nothing to go back to" "goes on:cm1,cm4" "$(aheads cm5)"
rm -rf "$upd/cell.new"
release "$upd/cell" v1 0
updates v2 0 >/dev/null
check "after the update the programs go" "" "$(ls "$downloads")"
rm -rf "$upd"
unset -f on_terminal release say run_install update sync fail setting load ahead has kept aheads sum_of_name curl kubectl k3s

# update.sh takes the release the operator picked (E-750), on a machine below
# $UPDATE_ROOT whose get.sh does what $up/get says.
up=$(mktemp -d)
mkdir -p "$up/bin" "$up/opt/cell/deploy" "$up/var/lib/cell" "$up/run"
printf '#!/bin/sh\n. "%s/get"\n' "$up" >"$up/opt/cell/get.sh"
printf '#!/bin/sh\necho again >>"%s/runs"\nexit $(cat "%s/again")\n' "$up" "$up" >"$up/opt/cell/deploy/install.sh"
# The cell: get prints a ConfigMap of $up/maps, patch keeps the result.
cat >"$up/bin/kubectl" <<'SH'
#!/bin/sh
case "$*" in
  *patch*) [ ! -e "$up/away" ] || exit 1; for a; do f=$a; [ "$was" = --patch-file ] && break; was=$a; done; cat "$f" >"$up/told" ;;
  *"get configmap cell-platform-updates"*) cat "$up/updates" ;;
  *"get configmap cell-updates"*) echo '{"data": {"start": "0", "hours": "24"}}' ;;
  *"get configmap cell-config"*) printf 'https://example.invalid/releases' ;;
esac
SH
cat >"$up/bin/curl" <<'CURL'
#!/bin/sh
[ ! -e "$up/nonet" ] || exit 6
case "$*" in
  */cell-v0.7.0.from) cat "$up/from" 2>/dev/null || exit 22 ;;
  *.from) exit 22 ;;
  *) printf https://example.invalid/releases/tag/v0.7.0 ;;
esac
CURL
command -v flock >/dev/null || printf '#!/bin/sh\nexit 0\n' >"$up/bin/flock" # macOS has none
chmod +x "$up/bin/"* "$up/opt/cell/deploy/install.sh"
export up
# asks <version> [minutes ago] [state] [wish]: what the operator wrote.
asks() {
  python3 -c 'import datetime as d, json, sys
now = d.datetime.now(d.timezone.utc)
at = lambda m: (now - d.timedelta(minutes=int(m))).strftime("%Y-%m-%dT%H:%M:%S.%fZ")
run = json.dumps({"version": sys.argv[1], "at": at(sys.argv[2])}) if sys.argv[1] else ""
print(json.dumps({"data": {"run": run, "state": json.dumps({"looked": at(sys.argv[3])}), "wish": sys.argv[4]}}))' "$1" "${2:-1}" "${3:-5}" "${4:-}" >"$up/updates"
}
# upd8 runs it once and prints "<runs>|<release>|<state>:<error>".
upd8() {
  : >"$up/runs"
  env -u CELL_STEP_DIR -u CELL_STEP_FILE PATH="$up/bin:$PATH" UPDATE_ROOT="$up" "$here/update.sh" >"$up/out" 2>&1 || echo "exit $?"
  python3 -c 'import json, sys
r = json.load(open(sys.argv[1])) if len(sys.argv) > 1 else {}
print(",".join(open(sys.argv[2]).read().split()), open(sys.argv[3]).read().strip(), r.get("state", "") + ":" + r.get("error", ""), sep="|")' "$up/var/lib/cell/update.json" "$up/runs" "$up/opt/cell/VERSION"
}
echo '{}' >"$up/var/lib/cell/update.json"
echo v0.5.0 >"$up/opt/cell/VERSION"
echo 'echo "$CELL_VERSION" >>"$up/runs"; echo "$CELL_VERSION" >"$up/opt/cell/VERSION"' >"$up/get"
asks ""
check "without a word from the operator nothing happens" "|v0.5.0|:" "$(upd8)"
asks v0.6.0 90
check "what it asked for more than an hour ago is over" "|v0.5.0|:" "$(upd8)"
asks v0.4.0
check "an older release is never installed" "|v0.5.0|:" "$(upd8)"
asks '../v0.6.0'
check "only a release's name is taken" "|v0.5.0|:" "$(upd8)"
echo dev >"$up/opt/cell/VERSION"
asks v0.6.0
check "a clone is left alone" "|dev|:" "$(upd8)"
echo v0.5.0 >"$up/opt/cell/VERSION"
check "the release asked for is installed" "v0.6.0|v0.6.0|updated:" "$(upd8)"
check "the cell hears how it went" "updated v0.5.0 v0.6.0" "$(python3 -c 'import json, sys; r = json.loads(json.load(open(sys.argv[1]))["data"]["result"]); print(r["state"], r["from"], r["version"])' "$up/told")"
# It does not come up: get.sh went back.
failed() { printf 'echo "$CELL_VERSION" >>"$up/runs"; echo '"'"'{"error": "did not start", "step": "Sign-in"}'"'"' >"$up/var/lib/cell/install-failed.json"; echo '"'"'{"state": "%s"}'"'"' >"$up/var/lib/cell/install.json"; exit 1\n' "$1" >"$up/get"; }
failed ready
asks v0.7.0
check "a release that did not come up says why" "v0.7.0|v0.6.0|wentBack:Sign-in: did not start" "$(upd8)"
check "asked once, it runs once" "|v0.6.0|wentBack:Sign-in: did not start" "$(upd8)"
# The cell does not answer when it ends: it hears of it later.
rm "$up/told" && touch "$up/away"
failed failed
asks v0.7.1
check "a way back that failed too" "v0.7.1|v0.6.0|stuck:Sign-in: did not start" "$(upd8)"
rm "$up/away"
echo 1 >"$up/again"
check "it tries again to go back" "again|v0.6.0|stuck:Sign-in: did not start" "$(upd8)"
check "once an hour" "|v0.6.0|stuck:Sign-in: did not start" "$(upd8)"
# A newer release may be the cure: it is taken at once, and one that cannot
# be had leaves the cell as stuck as it was.
asks v0.7.2
echo 'echo "$CELL_VERSION" >>"$up/runs"; echo "  error: could not download"; exit 1' >"$up/get"
check "a stuck cell that cannot have the newer release stays stuck" "v0.7.2|v0.6.0|stuck:Sign-in: did not start" "$(upd8)"
rm "$up/run/cell-update.tried"
asks v0.7.3
echo 'echo "$CELL_VERSION" >>"$up/runs"; echo "$CELL_VERSION" >"$up/opt/cell/VERSION"' >"$up/get"
check "a stuck cell takes the newer release the operator asks for" "again,v0.7.3|v0.7.3|updated:" "$(upd8)"
echo v0.6.0 >"$up/opt/cell/VERSION"
failed failed
asks v0.7.4
rm "$up/run/cell-update.tried"
check "a way back that failed once more" "v0.7.4|v0.6.0|stuck:Sign-in: did not start" "$(upd8)"
echo 0 >"$up/again"
check "until the release before runs" "again|v0.6.0|wentBack:Sign-in: did not start" "$(upd8)"
check "and the cell hears of it" 1 "$(grep -c wentBack "$up/told")"
# No download: nothing changed on the machine.
echo 'echo "$CELL_VERSION" >>"$up/runs"; echo "  error: could not download"; exit 1' >"$up/get"
asks v0.7.2
check "a release that cannot be had" "v0.7.2|v0.6.0|notLoaded:could not download" "$(upd8)"
# The machine went down in the middle: it goes on with the same release.
halfway() { # <state> <release in cell, what the power cut left of it>
  echo '{"state": "'"$1"'", "version": "v0.7.2", "from": "v0.6.0", "run": "x"}' >"$up/var/lib/cell/update.json"
  mkdir -p "$up/opt/cell.old"
  echo v0.6.0 >"$up/opt/cell.old/VERSION"
  echo "$2" >"$up/opt/cell/VERSION"
  echo 'echo "$CELL_VERSION" >>"$up/runs"; echo "$CELL_VERSION" >"$up/opt/cell/VERSION"; rm -rf "$up/opt/cell.old"' >"$up/get"
  asks ""
}
halfway running v0.7.2
check "an update a power cut stopped goes on, on a full disk too" "v0.7.2|v0.7.2|updated:" "$(CELL_UPDATE_DISK=9999999 upd8)"
check "a new one does not begin on a full disk" "|v0.7.2|notLoaded:this machine has only" "$(asks v0.7.3; CELL_UPDATE_DISK=9999999 upd8 | cut -d' ' -f1-4)"
halfway running ""
cp "$up/opt/cell/get.sh" "$up/opt/cell.old/get.sh"
: >"$up/opt/cell/get.sh"
check "also when the power cut emptied its files" "v0.7.2|v0.7.2|updated:" "$(upd8)"
printf '#!/bin/sh\n. "%s/get"\n' "$up" >"$up/opt/cell/get.sh"
halfway notLoaded v0.7.2
check "one that was stopped leaves an hour to whoever stopped it" "|v0.7.2|notLoaded:" "$(upd8)"
touch -t 202601010000 "$up/run/cell-update.stopped"
check "then it goes on by itself" "v0.7.2|v0.7.2|updated:" "$(upd8)"
halfway notLoaded v0.7.2
touch -t 202601010000 "$up/run/cell-update.stopped"
echo 'echo "$CELL_VERSION" >>"$up/runs"; exit 143' >"$up/get"
check "stopped again, it says when it goes on" "v0.7.2|v0.7.2|notLoaded:it was stopped on the machine. It goes on by itself in an hour" "$(upd8)"
# A run by hand of the release that runs already failed: a newer one still comes.
echo v0.7.2 >"$up/opt/cell.old/VERSION"
echo 'echo "$CELL_VERSION" >>"$up/runs"; echo "$CELL_VERSION" >"$up/opt/cell/VERSION"; rm -rf "$up/opt/cell.old"' >"$up/get"
asks v0.7.3
check "a run by hand that failed keeps no newer release away" "v0.7.3|v0.7.3|updated:" "$(upd8)"
# What the unit runs: the release's own update.sh, or the one before's while
# this one's is empty or broken.
start=$(update_start "$up/opt/cell" | sed 's/^ExecStart=//')
begins() { bash -c "$start" 2>/dev/null || echo "exit $?"; }
mkdir -p "$up/opt/cell.old/deploy"
echo 'echo new' >"$up/opt/cell/deploy/update.sh" && echo 'echo before' >"$up/opt/cell.old/deploy/update.sh"
check "the unit runs the release's update.sh" new "$(begins)"
echo 'exit 3' >"$up/opt/cell/deploy/update.sh"
check "and no other one after it" "exit 3" "$(begins)"
: >"$up/opt/cell/deploy/update.sh"
check "an empty one gives way to the release before" before "$(begins)"
echo 'if' >"$up/opt/cell/deploy/update.sh"
check "a broken one too" before "$(begins)"
rm -rf "$up/opt/cell.old"
check "without either the unit fails" "exit 127" "$(begins)"
# The operator is silent: the machine looks itself, after two days.
echo v0.6.0 >"$up/opt/cell/VERSION"
echo '{}' >"$up/var/lib/cell/update.json"
echo 'echo "$CELL_VERSION" >>"$up/runs"; echo "$CELL_VERSION" >"$up/opt/cell/VERSION"' >"$up/get"
asks "" 0 2000
check "a day of silence is none" "|v0.6.0|:" "$(upd8)"
asks "" 0 3000 '{"hold": true}'
check "without the operator an admin's word still counts" "|v0.6.0|:" "$(upd8)"
asks "" 0 3000
printf 'v0.6.1 v0.6.9\n' >"$up/from"
check "without the operator for two days the machine takes the newest release, in steps if need be" "v0.6.9|v0.6.9|updated:" "$(upd8)"
check "and the rest of the way" "v0.7.0|v0.7.0|updated:" "$(upd8)"
rm -rf "$up"
unset -f asks upd8 failed halfway begins
unset up

# What ran before an update runs after it (E-750).
curl() { [ -z "${FAKE_DOWN:-}" ] || [[ $* != *"$FAKE_DOWN"* ]]; }
sleep() { :; }
kubectl() { printf '%s\n' "files Ready" "chat ${FAKE_CHAT:-Ready}" "wiki NeedsAttention" "old ${FAKE_OLD:-Paused}"; }
printf '%s\n' files chat old gone >"$tmp/ran-before"
check "apps that run well are noted" "chat,files" "$(apps_ready | paste -sd, -)"
# An update that goes on after a power cut: the apps are not back yet.
mkdir -p "$tmp/rel" "$tmp/rel.old" "$tmp/first"
CELL_STEP_DIR=$tmp/first ran_before "$tmp/rel" >/dev/null
check "an update that goes on keeps the apps its first run found" "chat,files" "$(paste -sd, "$(FAKE_CHAT=Installing CELL_STEP_DIR=$tmp/first ran_before "$tmp/rel")")"
rm -rf "$tmp/rel" && mv "$tmp/rel.old" "$tmp/rel"
check "the next update looks anew" "files" "$(mkdir "$tmp/rel.old"; paste -sd, "$(FAKE_CHAT=Installing CELL_STEP_DIR=$tmp/first ran_before "$tmp/rel")")"
rmdir "$tmp/rel.old" 2>/dev/null || rm -rf "$tmp/rel.old"
check "a first run or one by hand keeps its list to itself" "chat,files:no" "$(paste -sd, "$(CELL_STEP_DIR=$tmp/first ran_before "$tmp/rel")"):$([ -e "$tmp/rel/.ran" ] && echo yes || echo no)"
check "a release under which everything runs again works" "0:" "$(CELL_DOMAIN=c.x CELL_INGRESS_IP=192.0.2.1 release_works "$tmp/ran-before" 0 && echo 0:)"
check "an app in an update of its own is not waited for" "0:" "$(FAKE_CHAT=Updating CELL_DOMAIN=c.x CELL_INGRESS_IP=192.0.2.1 release_works "$tmp/ran-before" 0 && echo 0:)"
check "an app that ran before and does not now is named" "these apps ran before and do not now: chat:1" "$(FAKE_CHAT=NeedsAttention CELL_DOMAIN=c.x CELL_INGRESS_IP=192.0.2.1 release_works "$tmp/ran-before" 0 | tr '\n' :; echo "${PIPESTATUS[0]}")"
check "a sign-in that does not answer is named" "auth.c.x does not answer:1" "$(FAKE_DOWN=auth. CELL_DOMAIN=c.x CELL_INGRESS_IP=192.0.2.1 release_works "$tmp/ran-before" 0 | tr '\n' :; echo "${PIPESTATUS[0]}")"
unset -f curl sleep kubectl

# A target named again on a live cell goes through the operator (E-69).
# The fake cell's backup-target: one file per key in $tmp/bt.
kubectl() {
  local a=$* k
  case $a in
    *"get secret backup-target -o jsonpath="*)
      k=${a##*\{.data.} && k=${k%\}} && k=${k//\\/}
      [ "$k" != "${FAKE_FAIL:-}" ] || { echo "Unable to connect to the server" >&2; return 1; }
      [ ! -f "$tmp/bt/$k" ] || base64 <"$tmp/bt/$k"
      ;;
  esac
}
live_cell() { # conf, root, prefix
  rm -rf "$tmp/bt" && mkdir "$tmp/bt"
  printf gk >"$tmp/bt/gatewayKey" && printf pw >"$tmp/bt/password"
  printf '%s' "$1" >"$tmp/bt/rclone.conf" && printf '%s' "$2" >"$tmp/bt/root" && printf '%s' "$3" >"$tmp/bt/prefix"
}
s3a=$'[target]\ntype = s3\nendpoint = https://a' s3b=$'[target]\ntype = s3\nendpoint = https://b'
again() { # conf, root, prefix as bootstrap chose them from the environment; prints request|kept|conf|root|prefix
  (stored="" where=t conf=$1 root=$2 prefix=$3; : >"$CELL_STEP_FILE"
    keep_live_backup_target && echo "$backup_request|$backup_kept|$conf|$root|$prefix") 2>/dev/null || echo refused
}
live_cell "$s3a" bk/c.x c.x
check "the same S3 target again changes nothing" "|1|$s3a|bk/c.x|c.x" "$(CELL_BACKUP_S3_ENDPOINT=https://a again "$s3a" bk/c.x c.x)"
check "another S3 target keeps the stored one and asks the operator" "1|1|$s3a|bk/c.x|c.x" "$(CELL_BACKUP_S3_ENDPOINT=https://b again "$s3b" bk2/c.x c.x)"
check "another bucket alone asks the operator" "1|1|$s3a|bk/c.x|c.x" "$(CELL_BACKUP_S3_ENDPOINT=https://a again "$s3a" bk2/c.x c.x)"
live_cell "$s3a" bk/from/console from/console
check "without a prefix named, the cell's prefix counts" "|1|$s3a|bk/from/console|from/console" "$(CELL_BACKUP_S3_ENDPOINT=https://a again "$s3a" bk/c.x c.x)"
check "a prefix named counts" "1|1|$s3a|bk/from/console|from/console" "$(CELL_BACKUP_S3_ENDPOINT=https://a CELL_BACKUP_PREFIX=c.x again "$s3a" bk/c.x c.x)"
beside=$(own_backup_folder c.x pw)
live_cell "$s3a" "bk/$beside" "$beside"
check "a prefix named that others use keeps the cell's folder beside it" "|1|$s3a|bk/$beside|$beside" "$(CELL_BACKUP_S3_ENDPOINT=https://a CELL_BACKUP_PREFIX=c.x again "$s3a" bk/c.x c.x)"
live_cell "" "" c.x
check "a cell without a target asks the operator for its first S3 one" "1|1|||c.x" "$(CELL_BACKUP_S3_ENDPOINT=https://b again "$s3b" bk/c.x c.x)"
rm -rf "$tmp/bt"
check "a fresh cell writes the target itself" "||$s3b|bk/c.x|c.x" "$(CELL_BACKUP_S3_ENDPOINT=https://b again "$s3b" bk/c.x c.x)"
live_cell "$s3a" bk/c.x c.x
check "an unreadable gateway key stops the run" "refused" "$(FAKE_FAIL=gatewayKey CELL_BACKUP_S3_ENDPOINT=https://b again "$s3b" bk/c.x c.x)"
check "an unreadable stored target stops the run" "refused" "$(FAKE_FAIL=root CELL_BACKUP_S3_ENDPOINT=https://b again "$s3b" bk2/c.x c.x)"
live_cell "$s3a" bk/c.x c.x
check "a target the environment does not name stays, unwritten" "|1|x|bk/c.x|c.x" "$( (stored=x conf=x root=bk/c.x prefix=c.x; keep_live_backup_target; echo "$backup_request|$backup_kept|$conf|$root|$prefix") )"
kept() { (: >"$CELL_STEP_FILE"; backup_password_kept) >/dev/null 2>&1 && echo kept || echo refused; }
check "the cell's backup key again is kept" "kept" "$(CELL_BACKUP_PASSWORD=pw kept)"
check "no backup key named is kept" "kept" "$(unset CELL_BACKUP_PASSWORD; kept)"
check "another backup key on a live cell is refused" "refused" "$(CELL_BACKUP_PASSWORD=other kept)"
rm -rf "$tmp/bt"
check "a fresh cell takes the backup key named" "kept" "$(CELL_BACKUP_PASSWORD=other kept)"

# The request: as the API writes it, through stdin; then the operator's result.
kubectl() {
  case "$*" in
    "create -f - -o jsonpath={.metadata.uid}")
      cat >"$tmp/request"
      [ -z "${FAKE_EXISTS:-}" ] || { echo 'Error from server (AlreadyExists): secrets "backup-target-request" already exists' >&2; return 1; }
      echo uid-1
      ;;
    *"get secret backup-target-request"*)
      polls=$(($(cat "$tmp/polls") + 1)) && echo "$polls" >"$tmp/polls"
      [ "$polls" -gt 2 ] || echo secret/backup-target-request
      ;;
    *"get configmap backup-target-status"*) printf '%s' "$FAKE_STATUS" ;;
    *) echo "unexpected: $*" >&2; return 1 ;;
  esac
}
sleep() { :; }
ask() { (: >"$CELL_STEP_FILE"; echo 0 >"$tmp/polls"; export CELL_BACKUP_S3_ENDPOINT=https://b CELL_BACKUP_S3_BUCKET=bk CELL_BACKUP_S3_ACCESS_KEY=AK CELL_BACKUP_S3_SECRET_KEY=plain-secret-key; [ $# -eq 0 ] || export "${@?}"; request_backup_target) 2>&1; }
b64() { printf '%s' "$1" | base64; }
status() { python3 -c 'import json, sys; print(json.dumps({"data": {"request": sys.argv[1], "target.json": sys.argv[2]}}))' "$@"; }
out=$(FAKE_STATUS=$(status uid-1 '{"configured":true,"check":{"state":"passed","by":"installer"}}') ask) && rc=0 || rc=$?
check "the operator's switch ends the request" "0:3" "$rc:$(cat "$tmp/polls")"
check "the request names the installer and the S3 target" "4" "$(grep -cE "requester: \"$(b64 installer)\"|privateNetwork: \"$(b64 false)\"|endpoint: \"$(b64 https://b)\"|requestedAt: \"" "$tmp/request")"
check "the request holds no key in plain text" "0" "$(grep -c plain-secret-key "$tmp/request" || true)"
out=$(FAKE_STATUS=$(status uid-1 '{"check":{"state":"passed","by":"installer"}}') ask CELL_BACKUP_S3_PRIVATE_NETWORK=true) && rc=0 || rc=$?
check "the request carries the private network asked for" "0:1" "$rc:$(grep -c "privateNetwork: \"$(b64 true)\"" "$tmp/request")"
out=$(FAKE_STATUS=$(status uid-1 '{"check":{"state":"failed","by":"installer","message":"403 Forbidden from the bucket"}}') ask) && rc=0 || rc=$?
check "a failed check stops the run with its reason" "1:1" "$rc:$(grep -c '403 Forbidden from the bucket' <<<"$out")"
out=$(FAKE_STATUS=$(status uid-1 '{"check":{"state":"failed","message":"passed"}}') ask) && rc=0 || rc=$?
check "a failed check is no success, whatever its message" "1" "$rc"
out=$(FAKE_STATUS=$(status uid-2 '{"check":{"state":"passed","by":"installer"}}') ask) && rc=0 || rc=$?
check "a later check's result is not taken for this one" "1:1" "$rc:$(grep -c 'another check answered last' <<<"$out")"
out=$(FAKE_EXISTS=1 ask) && rc=0 || rc=$?
check "a check running already stops the run" "1:1" "$rc:$(grep -c 'being checked already' <<<"$out")"
unset -f kubectl sleep

# A terminal that went away (closed fd) fails no step: notes, the log's end
# and plain lines are dropped, the run goes on.
gone=$(mktemp); echo "last line" >"$gone"
# Its own bash: errexit is off in a subshell on the left of ||.
out=$(CELL_UI_LOG=$gone bash -c '
  set -euo pipefail
  source "$1"
  exec 7>&-
  ui_fd=7 ui_tty=1
  note "queued"
  ui_notes
  ui_log_tail
  ui "line\n"
  echo survived
' _ "$here/ui.sh" 2>/dev/null | tail -n 1 || true)
check "a lost terminal does not stop the run" survived "$out"

gone=$(mktemp -d)
CELL_UI_LOG="" bash -c '
  set -euo pipefail
  source "$1"
  ui_start "$2/log"
  sleep 0.3 # the reader is gone
  ui "line\n"
  note "queued"
  ui_notes
  ui_log_tail
  # A script it runs (bootstrap.sh, node.sh) writes to the same pipe.
  bash -c "set -euo pipefail; source \"\$1\"; ui \"child\\n\"; note child; echo survived >\"\$2/child\"" _ "$1" "$2"
  echo survived >"$2/result"
' _ "$here/ui.sh" "$gone" | (exec true) || true
check "a closed output pipe does not stop a script the run starts" survived "$(cat "$gone/child" 2>/dev/null)"
check "a closed output pipe does not stop the run" survived "$(cat "$gone/result" 2>/dev/null)"
rm -rf "$gone"

lockdir=$(mktemp -d)
held=$(
  flock() { [ "$*" = "-n 8" ]; }
  exec 8>"$lockdir/other"
  hold_lock "$lockdir/lock" && fd8_is "$lockdir/lock" && echo lock
)
check "an inherited fd 8 on another file is not taken for the lock" lock "$held"
held=$(
  flock() { [ "$*" = "-n 8" ]; }
  exec 8>"$lockdir/lock"
  echo kept >"$lockdir/lock" # opening it again would empty it
  hold_lock "$lockdir/lock" && cat "$lockdir/lock"
)
check "the lock get.sh hands over is kept" kept "$held"
rm -rf "$lockdir"
rm -f "$gone"

# An installation without a person (E-474): settings from a file, read and
# never run, root's alone, with no mistyped name.
conf=$tmp/cell.conf
mkdir "$tmp/steps" && export CELL_STEP_FILE=$tmp/steps/step # an earlier test's run took its own away
settings() { # file content on stdin; prints "<exit>:<output>" of "$@" after it
  (umask 077 && cat >"$conf")
  (: >"$CELL_STEP_FILE"; unset CELL_DOMAIN CELL_TLS CELL_MAIL_PASSWORD CELL_PLAN_NAME; CELL_SETTINGS_FILE=$conf; settings_file "$conf" && "$@") 2>&1 && return 0
  echo "exit $?"
}
shown() { echo "$CELL_DOMAIN|$CELL_PLAN_NAME|$CELL_MAIL_PASSWORD"; }
check "a settings file gives its values as they stand" "cell.example.com|Example Hosting|a\$(touch $tmp/ran)=\"b' #c" \
  "$(printf '# a comment\n\nCELL_DOMAIN=cell.example.com\r\nCELL_PLAN_NAME="Example Hosting"\nCELL_MAIL_PASSWORD=a$(touch %s/ran)="b'"' #c"'' "$tmp" | settings shown)"
check "a settings file may start the naming service" "cells.example.com|ns.example.net 203.0.113.9" \
  "$(printf 'CELL_NAMES_ZONE=cells.example.com\nCELL_NAMES_COPIES=ns.example.net 203.0.113.9\n' | settings eval 'echo "$CELL_NAMES_ZONE|$CELL_NAMES_COPIES"')"
check "a settings file is never run" no "$([ -e "$tmp/ran" ] && echo yes || echo no)"
check "the environment wins over the file" mine "$(printf 'CELL_TLS=acme\n' | { (umask 077 && cat >"$conf"); CELL_TLS=mine; settings_file "$conf"; echo "$CELL_TLS"; })"
out=$(printf 'CELL_DOMAIN=cell.example.com\nCELL_MAIL_PASWORD=hunter2\n' | settings true)
check "a mistyped setting stops the run by its name, not its value" "1:1:0" "$(grep -c 'exit 2' <<<"$out"):$(grep -c 'line 2: CELL_MAIL_PASWORD is no setting' <<<"$out"):$(grep -c hunter2 <<<"$out")"
out=$(printf 'hunter2\n' | settings true)
check "a line without a name is not quoted" "1:0" "$(grep -c 'line 1: the text before =' <<<"$out"):$(grep -c hunter2 <<<"$out")"
chmod 644 "$conf"
check "a settings file others can read is refused" 2 "$( (: >"$CELL_STEP_FILE"; settings_file "$conf") >/dev/null 2>&1; echo $?)"

# settings_ok names the wrong setting before anything changes.
ok_with() { # KEY=VALUE...; prints ok or the setting the refusal names
  (
    : >"$CELL_STEP_FILE"
    for v in "$@"; do export "${v?}"; done
    settings_ok
  ) >"$tmp/out" 2>&1 && { echo ok; return; }
  grep -o 'CELL_[A-Z0-9_]*' "$tmp/out" | head -1
}
relay="CELL_MAIL_HOST=smtp.example.com CELL_MAIL_FROM=cell@example.com"
store="CELL_BACKUP_S3_ENDPOINT=https://s3.example.com CELL_BACKUP_S3_BUCKET=b CELL_BACKUP_S3_ACCESS_KEY=k CELL_BACKUP_S3_SECRET_KEY=s"
check "no setting at all is fine" ok "$(ok_with)"
check "a whole profile is fine" ok "$(ok_with $relay CELL_ADMIN_EMAIL=anna@example.com "CELL_ADMIN_NAME=Anna Example" "CELL_PLAN_NAME=Example Hosting" CELL_PLAN_URL=https://hosting.example/account CELL_SUPPORT_EMAIL=support@hosting.example CELL_RESULT_URL=https://orders.hosting.example/cells/1)"
for c in "CELL_PLAN_NAME|CELL_PLAN_NAME=x" "CELL_PLAN_URL|CELL_PLAN_NAME=x CELL_PLAN_URL=http://hosting.example" "CELL_PLAN_URL|CELL_PLAN_NAME=x CELL_PLAN_URL=javascript:alert(1)" \
  "CELL_SUPPORT_EMAIL|CELL_SUPPORT_EMAIL=support" "CELL_SUPPORT_NAME|CELL_SUPPORT_NAME=x" "CELL_ADMIN_EMAIL|CELL_ADMIN_EMAIL=anna@example.com" "CELL_ADMIN_NAME|CELL_ADMIN_NAME=Anna" \
  "CELL_MAIL_FROM|CELL_MAIL_HOST=smtp.example.com" "CELL_MAIL_USERNAME|$relay CELL_MAIL_USERNAME=x" "CELL_MAIL_PORT|$relay CELL_MAIL_PORT=0" "CELL_MAIL_TLS|$relay CELL_MAIL_TLS=maybe" \
  "CELL_RESULT_URL|CELL_RESULT_URL=http://203.0.113.5/cells" "CELL_RESULT_URL|CELL_RESULT_URL=http://10.example.com/cells" "CELL_ADMIN_EMAIL|$relay CELL_ADMIN_EMAIL=a@example.com CELL_SUPPORT_EMAIL=A@example.com" "ok|CELL_RESULT_URL=http://10.0.0.5:8080/cells" \
  "ok|$store CELL_MOVE_IN=newest" "ok|$store CELL_MOVE_IN=newest CELL_MOVE_IN_KEY=k" "CELL_MOVE_IN_KEY|$store CELL_MOVE_IN_KEY=k" "ok|$store CELL_MOVE_IN=acme.example-2026-12-21-0920" "CELL_MOVE_IN|CELL_MOVE_IN=newest" "CELL_MOVE_IN|$store CELL_MOVE_IN=../other" \
  "ok|$store CELL_PLAN_BACKUPS=true CELL_PLAN_NAME=x CELL_PLAN_URL=https://hosting.example" "CELL_PLAN_BACKUPS|$store CELL_PLAN_BACKUPS=true" "CELL_PLAN_BACKUPS|CELL_PLAN_BACKUPS=yes" \
  "ok|CELL_HOSTING=none" "CELL_HOSTING|CELL_HOSTING=none CELL_PLAN_NAME=x CELL_PLAN_URL=https://hosting.example" "CELL_HOSTING|CELL_HOSTING=gone" \
  "ok|CELL_PLAN_NAME=x CELL_PLAN_URL=https://hosting.example CELL_BOOKING_URL=https://hosting.example/api CELL_BOOKING_TOKEN=0123456789abcdef0123" \
  "CELL_BOOKING_URL|CELL_BOOKING_URL=https://hosting.example/api CELL_BOOKING_TOKEN=0123456789abcdef0123" \
  "CELL_BOOKING_URL|CELL_PLAN_NAME=x CELL_PLAN_URL=https://hosting.example CELL_BOOKING_URL=https://hosting.example/api" \
  "CELL_BOOKING_URL|CELL_PLAN_NAME=x CELL_PLAN_URL=https://hosting.example CELL_BOOKING_URL=http://hosting.example CELL_BOOKING_TOKEN=0123456789abcdef0123" \
  "CELL_BOOKING_TOKEN|CELL_PLAN_NAME=x CELL_PLAN_URL=https://hosting.example CELL_BOOKING_URL=https://hosting.example/api CELL_BOOKING_TOKEN=short"; do
  IFS='|' read -r want given <<<"$c"
  check "settings_ok: $given" "$want" "$(ok_with $given)"
done
curl() { echo "$*" >>"$tmp/sent"; }
(: >"$CELL_STEP_FILE"; export CELL_RESULT_FILE=$tmp/refused.json CELL_RESULT_URL=http://203.0.113.5/cells CELL_RESULT_TOKEN=hunter2 CELL_PLAN_NAME=x; settings_ok) >/dev/null 2>&1 || true
unset -f curl
check "a refused result address gets no report" "no" "$([ -e "$tmp/sent" ] && echo yes || echo no)"
check "a backup target without its key stops a run nobody watches" CELL_BACKUP_S3_ "$(ok_with CELL_SETTINGS_FILE=x CELL_BACKUP_S3_ENDPOINT=https://s3.example.com)"
check "the mail port follows its kind of TLS" "465 true|587 false|465 true" \
  "$(for p in CELL_MAIL_TLS=true CELL_MAIL_TLS= CELL_MAIL_PORT=465; do (export CELL_MAIL_HOST=smtp.example.com CELL_MAIL_FROM=cell@example.com "$p"; settings_ok; echo "$CELL_MAIL_PORT $CELL_MAIL_TLS"); done | paste -sd'|' -)"

# The run for a program: every state is valid JSON and says whether another
# run helps; 2 means it does not.
result() { python3 -c 'import json,sys; r=json.load(open(sys.argv[1])); print(r["state"], [(s["name"],s["state"]) for s in r["steps"]], r.get("step"), r.get("retry"), r.get("error"))' "$1"; }
run() { # how the run ends, as bash; prints "<exit> <result>"
  local rc=0
  CELL_STEP_FILE="" CELL_UI_LOG="" CELL_RESULT_FILE=$tmp/result.json CELL_DOMAIN=cell.example.com bash -c 'set -euo pipefail; source "$1"; ui_start "$2"; step "First \"one\""; step Second; '"$1" _ "$here/ui.sh" "$tmp/run.log" >/dev/null 2>&1 || rc=$?
  echo "$rc $(result "$tmp/result.json")"
}
done1="('First \"one\"', 'done')"
check "a wrong setting ends with 2 and no retry" "2 failed [$done1, ('Second', 'failed')] Second False CELL_X is wrong" "$(run 'refuse "CELL_X is wrong"')"
check "any other failure ends with 1 and a retry" "1 failed [$done1, ('Second', 'failed')] Second True no answer" "$(run 'die "no answer"')"
check "a failed command names itself and may be tried again" "1 failed [$done1, ('Second', 'failed')] Second True this command failed" "$(run '(exit 2)' | cut -d: -f1 | head -1)"
check "a finished run is ready" "0 ready [$done1, ('Second', 'done')] None None None" "$(run 'step_end; report ready')"
check "a program hears every step at once, and the link with the end" \
  "installing None|installing None|ready https://console.cell.example.com/welcome#x|0" "$(
    CELL_JSON=7 CELL_STEP_FILE="" CELL_UI_LOG="" CELL_RESULT_FILE=$tmp/result.json CELL_DOMAIN=cell.example.com bash -c 'set -euo pipefail; exec 7>&1 1>&2
      source "$1"; ui_start "$2"; step "First \"one\""; step Second; step_end; ui_json_link=https://console.cell.example.com/welcome#x; report ready' _ "$here/ui.sh" "$tmp/run.log" 2>/dev/null |
      python3 -c 'import json, sys
for l in sys.stdin: r = json.loads(l); print(r["state"], r.get("link"))' | paste -sd'|')|$(grep -c 'welcome#' "$tmp/result.json" "$tmp/run.log" | awk -F: '{n += $2} END {print n}')"
# A line that broke (E-1871): the terminal takes nothing any more, and nobody says so.
check "a terminal that takes nothing holds nothing up" "ended 0" "$(python3 - "$here/ui.sh" "$tmp/stuck.log" <<'EOF'
import os, pty, sys, time
pid, _ = pty.fork()
if pid == 0:
    os.environ.update(TERM="xterm-256color", CELL_STEP_FILE="", CELL_UI_LOG="", CELL_RESULT_FILE="")
    os.environ.pop("NO_COLOR", None)
    os.execvp("bash", ["bash", "-c", 'source "$1"; ui_start "$2"; for i in {1..3000}; do ui "%0100d\\n" "$i"; done; step First; step_end', "_", *sys.argv[1:]])
for _ in range(300):
    done, status = os.waitpid(pid, os.WNOHANG)
    if done: print("ended", os.waitstatus_to_exitcode(status)); break
    time.sleep(0.1)
else:
    os.kill(pid, 9); print("hangs")
EOF
)"
check "the result is root's alone" 600 "$(stat -c %a "$tmp/result.json" 2>/dev/null || stat -f %Lp "$tmp/result.json")"

# company (E-544, E-1130) makes the place for the company's name and language
# on every cell, fills each once and never touches what an admin decided.
# DATA is what the cell holds, "none" without the ConfigMap.
kubectl() {
  case $* in
    *"create configmap"*) echo create >>"$tmp/company"; DATA="" ;;
    *jsonpath*) printf '%s' "$DATA" ;;
    *"get configmap"*) [ "$DATA" != none ] ;;
    *patch*) printf '%s\n' "${*: -1}" >>"$tmp/company" ;;
  esac
}
named() { : >"$tmp/company"; (DATA=$1 CELL_COMPANY_NAME=$2 CELL_LANGUAGE=${3:-}; company) && paste -sd' ' "$tmp/company"; }
check "a new cell can take a company name later" "create" "$(named none "")"
check "a new cell starts with the name of its settings" 'create {"data": {"name": "Mueller \"Bau\" GmbH"}}' "$(named none 'Mueller "Bau" GmbH')"
check "a cell nobody named yet takes the name of its settings" '{"data": {"name": "Acme"}}' "$(named "" Acme)"
check "a name an admin set stays" "" "$(named '{"name":"Mueller"}' Acme)"
check "a name an admin emptied stays empty" "" "$(named '{"name":""}' Acme)"
check "a new cell speaks the language of its settings" 'create {"data": {"name": "Acme"}} {"data": {"language": "de"}}' "$(named none Acme de)"
check "a name still finds its place beside a language" '{"data": {"name": "Acme"}}' "$(named '{"language":"en"}' Acme de)"

# invite_first asks, waits for its own request's answer and tells who.
kubectl() {
  case $* in
    *apply*) sed -n 's/^  asked: "\(.*\)"$/\1/p' >"$tmp/asked" ;;
    *data.answered*) [ "$FIRST" = stuck ] || cat "$tmp/asked" ;;
    *data.done*) [ "$FIRST" != in ] || echo true ;;
    *data.username*) echo anna ;;
    *data.expires*) echo 2026-12-18T10:00:00Z ;;
    *data.error*) echo "the mail server refuses the address" ;;
  esac
}
export CELL_ADMIN_EMAIL=anna@example.com CELL_ADMIN_NAME="Anna Example"
check "the invite's answer is in the result, without a link" '{"email": "anna@example.com", "username": "anna", "expiresAt": "2026-12-18T10:00:00Z"}' "$(FIRST=sent; invite_first; echo "$CELL_INVITED")"
check "a person who is in already needs none" "" "$(FIRST=in; unset CELL_INVITED; invite_first >/dev/null; echo "${CELL_INVITED:-}")"
out=$( (FIRST=stuck INVITE_WAIT=0; : >"$CELL_STEP_FILE"; invite_first) 2>&1) && rc=0 || rc=$?
check "an invite that does not go out fails the run with its reason" "1:1" "$rc:$(grep -c 'did not go out: the mail server refuses the address' <<<"$out")"
unset CELL_ADMIN_EMAIL CELL_ADMIN_NAME

# move_in (E-650) waits until the people are here, and asks once.
kubectl() {
  case $* in
    *apply*) sed -n 's/^  asked: "\(.*\)"$/\1/p' | tee "$tmp/asked" >>"$tmp/asks" ;;
    *data.export*) [ "$MOVE" != again ] || echo newest ;;
    *data.people*) [ "$MOVE" = stuck ] || { [ "$MOVE" = again ] && echo before; } || cat "$tmp/asked" ;;
    *data.folder*) echo acme.example-2026-12-21-0920 ;;
    *data.error*) [ "$MOVE" != stuck ] || echo "no complete export of acme.example" ;;
  esac
}
export CELL_MOVE_IN=newest
: >"$tmp/asks" && rm -f "$tmp/asked" && touch "$tmp/asked"
check "a move that came in is in the result" '{"folder": "acme.example-2026-12-21-0920"}:1' "$(MOVE=in; move_in; echo "$CELL_MOVED"):$(wc -l <"$tmp/asks" | tr -d ' ')"
: >"$tmp/asks"
check "a later run asks for no second move" ":0" "$(MOVE=again; unset CELL_MOVED; move_in; echo "${CELL_MOVED:-}"):$(wc -l <"$tmp/asks" | tr -d ' ')"
out=$( (MOVE=stuck MOVE_WAIT=0; : >"$CELL_STEP_FILE"; move_in) 2>&1) && rc=0 || rc=$?
check "a move that does not begin fails the run with its reason" "1:1" "$rc:$(grep -c 'nobody is invited yet: no complete export of acme.example' <<<"$out")"
unset CELL_MOVE_IN
unset -f kubectl

# The recovery code of an emergency sheet (E-905): only a whole one counts,
# what it does not know is left out, a mail's line breaks do not matter.
code() { printf '%s\n' "$@" | gzip -nc | base64 | tr -d '\n' | tr '+/' '-_'; }
sheet=(CELL_DOMAIN=acme.example CELL_BACKUP_PASSWORD=k3y "CELL_TARGET_CONF=$(printf '[target]\ntype = sftp\n' | base64 | tr -d '\n')"
  "CELL_TARGET_KEY=$(printf 'KEY\n' | base64 | tr -d '\n')" CELL_LATER=x CELL_LOST_ADDRESS=203.0.113.7)
opened() { # code; prints what the file says, or no
  rm -rf "$tmp/rec"
  (recovery_open "$1" "$tmp/rec/recovery.env" && cut -d= -f1 "$tmp/rec/recovery.env" | paste -sd' ' -) || echo no
}
whole=$(code "${sheet[@]}")
check "a code opens" "CELL_DOMAIN CELL_BACKUP_PASSWORD CELL_TARGET_CONF CELL_TARGET_KEY CELL_LOST_ADDRESS" "$(opened "$whole")"
check "a code broken into lines opens too" "CELL_DOMAIN CELL_BACKUP_PASSWORD CELL_TARGET_CONF CELL_TARGET_KEY CELL_LOST_ADDRESS" "$(opened "$(fold -w 60 <<<"$whole")")"
check "what it says is root's alone" 600 "$(stat -c %a "$tmp/rec/recovery.env" 2>/dev/null || stat -f %Lp "$tmp/rec/recovery.env")"
check "a cut off code, a domain and a code without the key open nothing" "no no no" \
  "$(echo "$(opened "${whole:0:80}") $(opened acme.example) $(opened "$(code CELL_DOMAIN=acme.example CELL_TARGET_CONF=x)")")"
opened "$whole" >/dev/null
check "a code brings the target back as it was, and the apps" "own [target]:type = sftp|KEY:x backups" \
  "$(unset CELL_MOVE_IN; export CELL_DOMAIN=own; recovery_load "$tmp/rec/recovery.env"; echo "$CELL_DOMAIN $(target_value CONF | paste -sd: - | cut -d: -f1,2)|$(target_value KEY | paste -sd: -) $CELL_MOVE_IN")"
curl() { [[ $* == *":443:$ALIVE "* ]] && echo ok; }
check "only a lost cell that still answers elsewhere stops the way back" "yes no no no" \
  "$(export CELL_DOMAIN=acme.example CELL_INGRESS_IP=198.51.100.4 ALIVE=203.0.113.7; for at in 203.0.113.7 203.0.113.8 198.51.100.4 ""; do lost_cell_answers "$at" && echo yes || echo no; done | paste -sd' ' -)"
unset -f curl code opened

# names_moved (E-651) keeps the name the old cell hands over, checked.
taken() { # KEY=VALUE...; prints what names.env holds, or the exit
  rm -rf "$tmp/names"
  (
    : >"$CELL_STEP_FILE"
    unset CELL_DOMAIN CELL_NAME
    for v in "$@"; do export "${v?}"; done
    names_moved "$tmp/names/names.env"
  ) >/dev/null 2>&1 || { echo "exit $?"; return; }
  if [ -f "$tmp/names/names.env" ]; then paste -sd'|' - <"$tmp/names/names.env"; else echo none; fi
}
token=$(printf 'a%.0s' {1..64})
moved="CELL_NAMES_URL=https://names.example CELL_NAMES_LABEL=acme-x1 CELL_NAMES_DOMAIN=acme-x1.cells.example CELL_NAMES_TOKEN=$token"
check "the old cell's name is kept" "$(tr ' ' '|' <<<"$moved")" "$(taken $moved)"
check "its file is root's alone" 600 "$(taken $moved >/dev/null; stat -c %a "$tmp/names/names.env" 2>/dev/null || stat -f %Lp "$tmp/names/names.env")"
check "no name, no file" none "$(taken CELL_NAMES_URL=https://names.example)"
check "a name without its token is refused" "exit 2" "$(taken ${moved% *})"
check "a name that would run as a command is refused" "exit 2" "$(taken ${moved% *} 'CELL_NAMES_TOKEN=$(id)')"
check "a name beside another domain is refused" "exit 2" "$(taken $moved CELL_DOMAIN=cell.example.com)"

# still_hosts (E-651) names what a host may have left, and nothing else.
kubectl() { case $* in *cell-mail*data.host*) printf smtp.hosting.example | base64 ;; esac; }
printf '# the host\nssh-ed25519 AAAA host\nfrom="203.0.113.5" ssh-rsa AAAA ops\n' >"$tmp/authorized_keys"
check "what a host may have left on the cell" "2 keys, mail" "$(still_hosts "$tmp/authorized_keys" | sed -n "s|^SSH keys that open this machine: \([0-9]*\) .*|\1 keys|p; s|^Mail server .*smtp.hosting.example.*|mail|p; s|^Backup.*|backups|p" | paste -sd, - | sed 's/,/, /g')"
unset -f kubectl

# cell-remove (E-615): what of the cell is still on a machine.
source "$here/remove.sh"
# Where people look for their backups once the cell is gone (E-1860).
check "the place of the backups names the storage and the folder" "https://s3.example/acme/cell" \
  "$(remove_secret() { case $2 in root) printf acme/cell ;; *) printf '[target]\ntype = s3\nendpoint = https://s3.example\n' ;; esac; }; remove_where)"
# Deleting the old server on the new one by mistake (E-1864).
check "a cell that came from another server says since when" "2026-12-30" "$(remove_kube() { printf 2026-12-30T17:04:05Z; }; remove_moved)"
check "a cell that began here says nothing" "" "$(remove_kube() { :; }; remove_moved)"
r=$tmp/machine
mkdir -p "$r/etc/cell" "$r/usr/local/sbin" "$r/etc/systemd/system" "$r/var/lib/longhorn/replicas" "$r/etc/iscsi" "$r/usr/local/bin" "$r/etc/apparmor.d/disable"
touch "$r/etc/cell/install.env" "$r/usr/local/sbin/cell-watchdog" "$r/etc/systemd/system/cell-watchdog.timer" "$r/var/log-not-ours"
printf 'node.startup = manual\nnode.session.reopen_max = 150\n' >"$r/etc/iscsi/iscsid.conf"
printf 'defaults {\n}\n# cell: longhorn\nblacklist {\n  devnode "^sd[a-z0-9]+"\n}\n' >"$r/etc/multipath.conf"
ln -s /usr/local/bin/k3s "$r/usr/local/bin/kubectl"
ln -s /dev/null "$r/etc/systemd/system/rpcbind.service"
ln -s ../runc "$r/etc/apparmor.d/disable/runc"
want=$'file /etc/cell\nfile /etc/systemd/system/cell-watchdog.timer\nfile /usr/local/sbin/cell-watchdog\nfile /var/lib/longhorn\nfile /usr/local/bin/kubectl\nfile /etc/apparmor.d/disable/runc\nline in /etc/iscsi/iscsid.conf\nline in /etc/multipath.conf\nmasked rpcbind.service'
check "cell-remove finds each thing of the cell" "$want" "$(REMOVE_ROOT=$r remove_leftovers)"
rm -rf "$r/etc/cell" "$r/usr/local/sbin/cell-watchdog" "$r/etc/systemd/system/cell-watchdog.timer" "$r/var/lib/longhorn" "$r/etc/systemd/system/rpcbind.service" "$r/etc/apparmor.d/disable/runc" "$r/usr/local/bin/kubectl"
sed -i.bak '/reopen_max = 150/d' "$r/etc/iscsi/iscsid.conf"
sed -i.bak '/^# cell: longhorn$/,/^}$/d' "$r/etc/multipath.conf"
rm -f "$r"/etc/*/*.bak "$r"/etc/*.bak
touch "$r/usr/local/bin/kubectl"
check "cell-remove leaves the machine's own things alone" "" "$(REMOVE_ROOT=$r remove_leftovers)"
# Keeping the data (E-1430): what the way back needs is no leftover, and what
# runs beside it still is.
k=$tmp/kept
mkdir -p "$k/etc/cell" "$k/opt/cell" "$k/opt/cell.old" "$k/var/lib/cell" "$k/etc/rancher/k3s" "$k/var/lib/longhorn/replicas" "$k/var/lib/kubelet/pods" \
  "$k/var/lib/rancher/k3s/server/db" "$k/var/lib/rancher/k3s/storage" "$k/var/lib/rancher/k3s/agent" "$k/var/lib/rancher/k3s/data" "$k/usr/local/sbin" "$k/var/log/pods"
touch "$k/etc/cell/kept" "$k/usr/local/sbin/cell-remove" "$k/usr/local/sbin/cell-watchdog"
check "keeping the data takes what runs and leaves the rest" \
  "/usr/local/sbin/cell-watchdog /var/lib/kubelet /var/lib/rancher/k3s/agent /var/lib/rancher/k3s/data /var/log/pods" \
  "$(REMOVE_ROOT=$k REMOVE_KEEP=1 remove_leftovers | sed 's/^file //' | sort | xargs)"
check "without keeping it all goes" \
  "/etc/cell /etc/rancher /opt/cell /opt/cell.old /usr/local/sbin/cell-remove /usr/local/sbin/cell-watchdog /var/lib/cell /var/lib/kubelet /var/lib/longhorn /var/lib/rancher /var/log/pods" \
  "$(REMOVE_ROOT=$k remove_leftovers | sed 's/^file //' | sort -u | xargs)"
# Which way it goes, before anything does: a stand-in says what would run.
went() { # <role> <since> <arguments>: what cell-remove prints, and how it ends
  (
    was_role=$1 was_since=$2 REMOVE_ROOT=$tmp/way; shift 2
    id() { echo 0; }
    exec() { :; }
    flock() { :; }
    systemctl() { :; }
    remove_role() { echo "$was_role"; }
    remove_noted() { case $1 in SINCE) echo "$was_since" ;; JOINED) [ -z "$was_since" ] || echo "m2 m3" ;; esac; }
    remove_kube() { :; }
    remove_note() { [ -z "${NO_ROOM:-}" ]; }
    remove_where() { :; }
    remove_joined() { echo joined-too; }
    remove_leftovers() { [ -z "${STAYED:-}" ] || echo "$STAYED"; }
    remove_backups() { echo backups; }
    remove_run() { [ -n "$REMOVE_KEEP" ] && echo keep || echo purge; remove_files "$REMOVE_ROOT/var/lib/cell"; remove_files "$REMOVE_ROOT/usr/local/sbin/cell-*"; }
    findmnt() { echo /; }
    remove_main "$@" </dev/null 2>/dev/null
    echo "=$?"
  )
}
way() { # the same: the way it takes
  went "$@" | sed 's/.*or cancel them: /still:/' | grep -xE 'joined-too|backups|keep|purge|=[0-9]+|still:.*' | xargs
}
check "on a server --yes alone keeps the data" "keep =0" "$(way server "" --yes)"
check "a purge takes the joined machines along" "joined-too purge =0" "$(way server "" --purge --yes)"
check "the backups go before the server" "backups joined-too purge =0" "$(way server "" --purge-backups --yes)"
check "a joined machine that goes, goes with its data" "purge =0" "$(way joined "" --yes)"
check "and does not keep it alone" "=2" "$(way joined "" --keep-data --yes)"
check "kept data stays until somebody says purge" "keep =0" "$(way none "2027-01-01" --yes)"
check "and goes then, and the machines out of reach are named" "purge still:m2 m3 =0" "$(way none "2027-01-01" --purge --yes)"
check "without room to note what stays, nothing goes" "=1" "$(NO_ROOM=1 way server "" --keep-data --yes)"
check "a stopped cell cannot delete its backups" "=2" "$(way none "2027-01-01" --purge-backups --yes)"
check "nothing goes without an answer" "=2" "$(way server "" --purge)"
check "nor with two ways at once, or one nobody knows" "=2|=2" "$(way server "" --purge --keep-data --yes)|$(way server "" --prune --yes)"
# What the way out needs goes last: while something stays, cell-remove can run
# again and still knows which packages and users are the cell's.
last() { # <what stays> <role> <since> <arguments>: which of its files are left
  rm -rf "$tmp/way"
  mkdir -p "$tmp/way/var/lib/cell" "$tmp/way/usr/local/sbin"
  touch "$tmp/way/var/lib/cell/"{packages,users,install.json} "$tmp/way/usr/local/sbin/"{cell-remove,cell-watchdog}
  STAYED=$1 way "${@:2}" >/dev/null
  (cd "$tmp/way" && find var usr -name cell -o -type f | sed 's|.*/||' | sort | xargs)
}
check "a removal that left something can be run again" "cell cell-remove packages users" "$(last "package nfs-common" server "" --purge --yes)"
check "one that left nothing takes itself off too" "" "$(last "" server "" --purge --yes)"
check "with the data kept, only the notes on packages go" "cell cell-remove install.json" "$(last "" server "" --keep-data --yes)"
check "and stay while a package does" "cell cell-remove install.json packages users" "$(last "package nfs-common" server "" --keep-data --yes)"
# For a program (E-1871): one object, whatever happens, and nobody is asked.
check "a removal says to a program how it ended" '{"state": "removed", "left": []}|=0' "$(went server "" --purge --yes --json | paste -sd'|')"
check "or that the data stays" '{"state": "kept", "left": []}|=0' "$(went none "2027-01-01" --yes --json | paste -sd'|')"
check "or what is still there" 'failed True package nfs-common|=1' "$(STAYED="package nfs-common" went server "" --purge --yes --json |
  { read -r line; python3 -c 'import json, sys; r = json.loads(sys.argv[1]); print(r["state"], r["retry"], *r["left"])' "$line"; cat; } | paste -sd'|')"
check "it asks nothing, and says what it needs" "failed False True" "$(went server "" --json |
  python3 -c 'import json, sys; r = json.loads(sys.stdin.readline()); print(r["state"], r["retry"], "--keep-data --yes" in r["error"])')"
check "a look finds what runs here" '{"state": "installed", "left": ["unit k3s.service"]}|=1' "$(STAYED="unit k3s.service" went server "" --check --json | paste -sd'|')"
unset -f went
unset -f way last
# The backups (E-1430): only this cell's folders, and a cell that cannot lose
# them all stays.
wiped() { # <what the address answers> <folder whose deletion fails> <where the address leads> <who has the name>
  (
    answer=$1 fails_at=${2:-} leads=${3:-192.0.2.1} taken=${4:-} REMOVE_PAUSE=0
    getent() { echo "$leads STREAM"; }
    ip() { :; }
    curl() { [ "$answer" = proxy ] && echo ok || echo "$answer"; }
    remove_quiet() { [ "$answer" != proxy ] || answer=gone; }
    remove_loud() { echo restored >&3; }
    remove_domain() { echo example.org; }
    remove_kube() {
      case $* in
        *readyz*) echo ok ;;
        *cell-names-address*) echo "$taken" ;;
        *cell-config*) echo '{"publicAddress":"192.0.2.1"}' ;;
        *exec*) cat >/dev/null; printf 'example.org-2026-12-01-1200/\nexample.org-1/\nexample.org-shop-2026-12-01-1200/\nmy.example.org-2026-12-01-1200/\nother.org-2026-12-01-1200/\n' ;;
        *exports*) printf 'example.org-1\n\n../others\n' ;;
        *backup-places*) printf '{"data": {"nas.json": "%s"}}' "$(printf '{"root": "disk/cell"}' | base64 | tr -d '\n')" ;;
      esac
    }
    remove_secret() { case $2 in root) echo cells/example.org ;; "${UNREAD:-}") return 1 ;; *) printf '[target]\ntype = s3\n' ;; esac; }
    remove_holds() { cat >/dev/null; case $1 in disk/*) echo "${COPY_HOLDS-ours}" ;; *) echo "${HOLDS-ours}" ;; esac; }
    remove_wipe() { cat >/dev/null; echo "$1" >&3; [ "$1" != "$fails_at" ] || { echo "locked" >&2; return 1; }; }
    remove_backups 3>&1 || echo "$REMOVE_CODE"
  ) | xargs
}
check "a cell's backups, exports and copies go, and nothing beside them" \
  "target:cells/example.org/apps target:cells/exports/example.org-1 target:cells/exports/example.org-2026-12-01-1200 target:disk/cell/apps target:disk/cell.removed" "$(wiped "")"
check "a storage that refuses ends it there, and the cell goes on" "target:cells/example.org/apps target:cells/exports/example.org-1 restored storage" "$(wiped "" target:cells/exports/example.org-1)"
check "a cell that runs elsewhere keeps its backups" "restored elsewhere" "$(wiped ok)"
check "also while that one does not answer" "elsewhere|elsewhere" "$(wiped "" "" 198.51.100.7)|$(wiped "" "" 192.0.2.1 2026-12-26)"
check "and while that one is off: the folder says whose it is" "restored elsewhere" "$(HOLDS=other wiped "")"
check "a storage that does not say whose they are deletes nothing" "restored storage" "$(HOLDS='' wiped "")"
check "a copy another cell came back from stays" "target:cells/exports/example.org-2026-12-01-1200" "$(COPY_HOLDS=other wiped "" | tr ' ' '\n' | tail -n 1)"
check "and one that does not say so ends it there" "restored storage" "$(COPY_HOLDS='' wiped "" | tr ' ' '\n' | tail -n 2 | xargs)"
check "behind a proxy it is this cell that answers, until it stands still" "target:cells/example.org/apps" "$(wiped proxy "" 198.51.100.7 | cut -d' ' -f1)"
check "a target that cannot be read is not one without backups" stuck "$(UNREAD=rclone.conf wiped "")"
unset -f wiped
# What wipes runs in the gateway's shell, with an rclone that shows a storage.
wipe_says() { # <type> <what lsf says of every folder>
  (
    mkdir -p "$tmp/rc"
    printf '#!/bin/sh\n[ "$1" != lsf ] || { echo "%s" >&2; exit 3; }\n' "$2" >"$tmp/rc/rclone"
    chmod +x "$tmp/rc/rclone"
    remove_kube() { while [ "$1" != -- ]; do shift; done; shift; PATH="$tmp/rc:$PATH" "$@"; }
    printf '[target]\ntype = %s\n' "$1" | remove_wipe target:a/apps target:a >/dev/null 2>&1 && echo gone || echo stays
  )
}
check "a storage whose disk is away has not lost the backups" stays "$(wipe_says sftp "directory not found")"
check "an object storage without them has" gone "$(wipe_says s3 "directory not found")"
unset -f wipe_says
# An order is taken back only when that is known.
check "an order nobody can read is not taken back" 1 "$(remove_kube() { return 1; }; remove_told busy && echo 0 || echo 1)"
check "and its label goes also without one" label "$(remove_kube() { [ "$1" != label ] || echo label >&2; }; remove_told busy 2>&1)"
# What deletes on a machine never takes more than it means to, also when a
# name is missing (E-1116). Where that is tried, a stand-in says what rm would
# have taken.
findmnt() { printf '%s\n' / "$tmp/m/disk/theirs"; }
mkdir -p "$tmp/m/disk/theirs" "$tmp/m/disk2/ours" "$tmp/m/ours"
touch "$tmp/m/disk/theirs/file"
remove_files "$tmp/m/*"
check "cell-remove deletes no folder with something mounted in it" "disk disk/theirs disk/theirs/file" "$(cd "$tmp/m" && find . -mindepth 1 | sed 's|^\./||' | sort | xargs)"
findmnt() { return 1; }
check "cell-remove deletes nothing when it cannot see the mounts" "" "$(rm() { echo "rm $*"; }; remove_files "$tmp/m/*")"
unset -f findmnt
check "cell-remove names no folder of the system's own, nor all that is in one" "" "$(remove_paths | grep -vE '^/[^/*]+(/[^/*]+)*/[^/*]+\*?$|^/\.kube$' || true)"
eval "$(functions "$here/node.sh" sweep_sandboxes)"
s=$tmp/cell-sandbox
mkdir -p "$s/20260101.0" "$s/20260201.0" "$s/20260201.0.new" "$s/20260301.0" "$s/theirs"
ls() { printf 'lrwxrwxrwx 1 root root 0 /proc/7/exe -> %s\n' "$s/20260101.0/runsc"; }
check "no sandbox goes while a name is missing or wrong" "" "$(
  rm() { echo "rm $*"; }
  (sweep_sandboxes)
  for names in "|" "$s|" "|$s/20260301.0" "/|/20260301.0" "$s|$s/" "$s|$s/20260401.0" "$tmp|$tmp/log"; do (sweep_sandboxes "${names%|*}" "${names#*|}"); done
)"
check "no sandbox goes while nobody can say what runs" "" "$(rm() { echo "rm $*"; }; ls() { :; }; sweep_sandboxes "$s" "$s/20260301.0")"
sweep_sandboxes "$s" "$s/20260301.0"
unset -f ls sweep_sandboxes
check "a sandbox goes once no pod uses it" "20260101.0 20260301.0 theirs" "$(ls "$s" | xargs)"
check "no script loops over all of a folder whose name could be missing" "" \
  "$(grep -nE 'for [a-z_]+ in "?\$\{?[A-Za-z_0-9]+\}?"?/\*|rm -[a-z]+ .*\$\{?[A-Za-z_0-9]+\}?"?/\*' "$here"/{address,bootstrap,install,lib,node,remove,ui,update}.sh "$here/../get.sh" "$here"/../test/*.sh || true)"
# The tests that take a machine over, and break it, run on one made for them.
eval "$(functions "$here/../test/throwaway.sh" not_throwaway)"
mounts=$'ext4 /\nfuse.lxcfs /var/lib/lxcfs\nsquashfs /snap/core'
findmnt() { echo "$mounts"; }
throwaway() { CELL_TEST_MACHINE=${1-throwaway} CELL_TEST_HELD="$tmp/none ${2:-}" not_throwaway | cut -d: -f1; }
check "a test takes over a machine made for it" "" "$(throwaway)"
check "but none that nobody called one" "say that this machine is made for the test and holds nothing of anyone's" "$(throwaway "")"
check "none with a cell on it" "a cell runs here, or did" "$(throwaway throwaway "$tmp/m")"
mounts+=$'\nfuse.rclone /mnt/files\nnfs4 /home'
check "and none that reaches a shared folder" "somebody else's folder is mounted here" "$(throwaway)"
findmnt() { return 1; }
check "nor one that hides what is mounted" "it does not say what is mounted on it" "$(throwaway)"
unset -f findmnt throwaway not_throwaway; unset mounts
# A package the cell added that the machine's own software came to need
# stays, with what it pulled in; the rest goes.
apt-get() { # -s purge <package>: what a purge would take
  case $3 in
    git) printf 'Purg git [1]\nPurg owners-tool [1]\n' ;;
    git-man) printf 'Purg git-man [1]\nPurg git [1]\nPurg owners-tool [1]\n' ;;
    nfs-common) printf 'Purg nfs-common [1]\n' ;;
    rpcbind) printf 'Purg nfs-common [1]\nPurg rpcbind:amd64 [1]\n' ;;
  esac
}
REMOVE_PACKAGES_FILE=$tmp/packages
printf 'git\ngit-man\nnfs-common\nrpcbind\n' >"$REMOVE_PACKAGES_FILE"
check "cell-remove purges no package the machine's own software needs" $'nfs-common\nrpcbind' "$(remove_purgeable)"
unset -f apt-get; unset REMOVE_PACKAGES_FILE
check "cell-remove is a whole program" 0 "$(remove_script | bash -n && echo 0)"
check "and brings along every function it calls" "" "$(script=$(remove_script)
  for f in $(compgen -A function remove_); do ! grep -qw "$f" <<<"$script" || grep -q "^$f ()" <<<"$script" || echo "$f"; done)"
# A unit without its file is only a name that systemd has not tidied up yet,
# unless it still runs (found by lifecycle-test).
check "cell-remove takes no name of a unit that is gone for the unit" "unit cell-a.service|unit k3s.service" "$(
  printf '%s\n' 'k3s.service not-found inactive dead k3s.service' 'k3s.service not-found active running k3s.service' 'cell-a.service loaded inactive dead x' |
    awk "$(grep -m1 "systemctl list-units --all --plain" "$(dirname "$0")/remove.sh" | sed "s/.*| awk '//; s/'\$//")" | sort | paste -sd'|' -)"
# A process of the sandbox is not k3s's to end, and one whose file is gone
# still counts (found by lifecycle-test).
ours=$(mktemp -d)
cp "$(command -v sleep)" "$ours/shim"
"$ours/shim" 300 &
pid=$!
disown "$pid"
sleep 0.2
rm "$ours/shim"
check "a process whose program is gone is still found" "$pid" "$(remove_processes "^$ours/")"
remove_stop "^$ours/"
check "cell-remove ends what k3s leaves running" "" "$(remove_processes "^$ours/")"
rmdir "$ours"
# What runs cell-remove from a pod is a unit of the cell itself: named as
# left behind, a removal that went well would end as one that did not.
check "cell-remove does not count the units it runs in as left behind" "" "$(grep -rhoE -- '--unit=cell-[a-z-]+' "$(dirname "$0")/base" | sed 's/.*=cell-//' | sort -u | while read -r u; do
  sed -n 's/.*!~ .^cell-(\(.*\))\\\..*/\1/p' "$(dirname "$0")/remove.sh" | tr '|' '\n' | grep -qx "$u" || echo "$u"; done)"
# Every file node.sh puts on a machine is one cell-remove takes off: a new
# one without a line in remove_paths fails here, not first on a machine.
uncovered=$(grep -oE '^ *put +"?/[^ "$]+' "$(dirname "$0")/node.sh" | sed -E 's/^ *put +"?//' | sort -u | while read -r f; do
  covered=''
  while read -r g; do
    # shellcheck disable=SC2053 # a glob on purpose
    [[ $f == $g || $f == "$g"/* ]] && covered=1
  done < <(remove_paths)
  [ -n "$covered" ] || echo "$f"
done)
check "cell-remove takes off every file node.sh puts" "" "$uncovered"

# What runs only once something uses it comes stopped the first time, without
# a pod that would have its image downloaded (E-1112); an update leaves it as
# it is (E-797).
render() { echo "kind: Deployment"; }
without_pods() { cat >/dev/null; echo "none of $*"; }
stopped() { # <what kubectl finds>: what apply_stopped applies, and how
  : >"$FAKE_LOG"
  FAKE=$1 apply_stopped mail.yaml mail turn 2>/dev/null || true
  grep '^apply' "$FAKE_LOG" | paste -sd'|' || true
}
check "a new cell's mail server and call server come without pods" "apply -f -|apply set-last-applied -f -" "$(stopped none)"
check "an update applies the file as it is" "apply -f -" "$(stopped value)"
source "$here/lib.sh"
# Only the service itself is noted: a configuration noted that way looks
# changed to the next apply, which starts its service again (E-1234).
check "and only the services that came stopped are noted as applied" "---|kind: Deployment|metadata:|  name: turn" "$(
  printf 'kind: ConfigMap\nmetadata:\n  name: turn\n---\nkind: Deployment\nmetadata:\n  name: mail\n---\nkind: Deployment\nmetadata:\n  name: turn\n' | only_deployments turn speech | paste -sd'|')"

# The command's options (E-1871): each is a setting, and what is missing or
# unknown ends it with 2 before anything happens.
options() { # <option>...: what cell_args sets
  env -i PATH="$PATH" HOME="$tmp" bash -c "set -euo pipefail; on_terminal() { false; }; $(functions "$here/../get.sh" cell_say cell_stop cell_json cell_usage cell_args cell_set)
    cell_args \"\$@\"; compgen -e | grep '^CELL_' | while read -r v; do echo \"\$v=\${!v}\"; done | sort | paste -sd'|'" x "$@" 2>&1 || echo "ends with $?"
}
check "every option is a setting" "CELL_DOMAIN=a.example.com|CELL_NO_INPUT=1|CELL_ON=root@192.0.2.1|CELL_SSH_FINGERPRINT=SHA256:x|CELL_SSH_KEY=/k|CELL_SSH_PORT=2222" \
  "$(options --on root@192.0.2.1 --domain=a.example.com --port 2222 --identity /k --fingerprint SHA256:x --no-input)"
check "for a program nothing is asked" "CELL_JSON=1|CELL_NO_INPUT=1" "$(options --json)"
check "and what is wrong is JSON alone, wherever the option stands" '["error", "retry", "state"] False There is no --fr"oce. All there is: --help' "$(
  options '--fr"oce' --json | sed -n '/^{/p' | python3 -c 'import json, sys; r = json.load(sys.stdin); print(json.dumps(sorted(r)), r["retry"], r["error"])')"
check "an unknown option ends with 2" "There is no --froce.:ends with 2" "$(options --froce | grep -oE 'There is no --froce\.|ends with 2' | paste -sd:)"
check "a cell is known by its name, its code or its backups" "no yes yes no yes" "$(
  eval "$(functions "$here/../get.sh" cell_set cell_known)"
  unset "${!CELL_@}"
  printf 'CELL_MOVE_IN="backups"\n' >"$tmp/known.env"
  for v in A=1 CELL_DOMAIN=a.example.com CELL_RECOVERY_CODE=x CELL_MOVE_IN=newest CELL_SETTINGS_FILE="$tmp/known.env"; do (export "$v"; cell_known && echo yes || echo no); done | paste -sd' ')"
check "an option without its value ends with 2" "ends with 2" "$(options --on --no-input | tail -n 1)"
# Somebody between here and the server can pass on its real key and add one of
# their own; the person saw one fingerprint.
check "only the key whose fingerprint was shown is trusted" "203.0.113.7 ssh-ed25519" "$(
  eval "$(functions "$here/../get.sh" cell_host_key)"
  for v in ed25519 ecdsa; do ssh-keygen -q -t "$v" -N '' -f "$tmp/host-$v"; done
  print=$(ssh-keygen -lf "$tmp/host-ed25519.pub" | awk '{print $2}')
  for v in ecdsa ed25519; do echo "203.0.113.7 $(cut -d' ' -f1,2 "$tmp/host-$v.pub")"; done | cell_host_key "$print" | cut -d' ' -f1,2)"
check "--help changes nothing and ends well" "0" "$(options --help | grep -c 'ends with')"
printf 'CELL_DOMAIN="file.example.com"\nCELL_SSH_PORT=22\n' >"$tmp/options.env"
check "an option comes before the environment, and that before the file" "option.example.com env.example.com 22" "$(
  eval "$(functions "$here/../get.sh" cell_args cell_set)"
  export CELL_DOMAIN=env.example.com CELL_SETTINGS_FILE=$tmp/options.env
  env=$(cell_set CELL_DOMAIN)
  cell_args --domain option.example.com
  echo "$(cell_set CELL_DOMAIN) $env $(cell_set CELL_SSH_PORT)")"

printf "CELL_SSH_PASSWORD=ge'heim\"x\nCELL_VERSION='v1.2.3'\nCELL_NO_INPUT=1\nCELL_DOMAIN=\"file.example.com\"\n" >"$tmp/options.env"
chmod 600 "$tmp/options.env"
check "a password keeps its quotes, and the file's own names count" "ge'heim\"x v1.2.3 1" "$(
  eval "$(functions "$here/../get.sh" cell_set cell_own)"
  unset "${!CELL_SSH@}" CELL_VERSION CELL_NO_INPUT CELL_ON
  CELL_SETTINGS_FILE=$tmp/options.env
  cell_own
  echo "$CELL_SSH_PASSWORD $CELL_VERSION $CELL_NO_INPUT")"
check "and the installer lets them pass" "file.example.com" "$(unset CELL_DOMAIN; settings_file "$tmp/options.env" 2>&1; echo "${CELL_DOMAIN:-}")"
# Another window reads the plan as root (watch.sh): a number is a number.
check "a plan runs nothing" "" "$(
  CELL_STEP_FILE=$tmp/evil ui_drawn=$tmp/evil.drawn ui_rows=40 ui_cols=80
  printf 'x[$(touch %s/ran)]\tA\tA\twhy\n' "$tmp" >"$CELL_STEP_FILE.plan"
  printf '1\na\nb\nc\n' >"$CELL_STEP_FILE.began"
  echo A >"$CELL_STEP_FILE.phase"
  ui_draw >/dev/null 2>&1
  ls "$tmp/ran" 2>/dev/null)"

[ "$fails" -eq 0 ]
