# A second machine of the cell for outage.sh and move.sh: a virtual one beside this
# machine (KVM), on a network of its own, that joins with the command the
# console shows. It can lose its power, and come back or not. Sourced after
# machine.sh.
# shellcheck shell=bash disable=SC2154 # what machine.sh sets
second=second second_ip=10.88.0.2 second_gate=10.88.0.1

on_second() { ssh -i "$work/key" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -o ConnectTimeout=5 "root@$second_ip" "$@"; }

# second_on starts it, second_off takes its power: what it had not written to
# its disk is gone.
second_on() {
  qemu-system-x86_64 -enable-kvm -cpu host -smp 2 -m 4096 -display none -serial "file:$work/second.log" \
    -drive "file=$work/second.qcow2,if=virtio" -drive "file=$work/seed.iso,if=virtio,format=raw,readonly=on" \
    -netdev tap,id=n,ifname=tapsecond,script=no,downscript=no -device virtio-net-pci,netdev=n,mac=52:54:00:63:65:6c \
    -pidfile "$work/second.pid" -daemonize || fail "the second machine does not start"
  within 5 "the second machine does not come up" on_second true
}
second_off() { kill -9 "$(cat "$work/second.pid")"; }

# second_new makes the machine and has it join.
second_new() {
  local base=https://cloud-images.ubuntu.com/releases/noble/release image=ubuntu-24.04-server-cloudimg-amd64.img join
  [ -e /dev/kvm ] || fail "this machine runs no virtual ones (/dev/kvm)"
  apt-get update -q >/dev/null 2>&1 || true
  DEBIAN_FRONTEND=noninteractive apt-get install -yq --no-install-recommends qemu-system-x86 qemu-utils cloud-image-utils >/dev/null || fail "qemu could not be installed"
  curl -fsSL -o "$work/$image" "$base/$image" || fail "no image for the second machine"
  curl -fsSL "$base/SHA256SUMS" | awk -v f="$image" '{sub(/^\*/, "", $2)} $2 == f {print $1 "  " f}' >"$work/image.sum"
  [ -s "$work/image.sum" ] && (cd "$work" && sha256sum -c image.sum) || fail "the image of the second machine is not the published one"
  qemu-img create -q -f qcow2 -b "$work/$image" -F qcow2 "$work/second.qcow2" 30G
  ssh-keygen -q -t ed25519 -N '' -f "$work/key"
  cat >"$work/user-data" <<USER
#cloud-config
hostname: $second
disable_root: false
ssh_authorized_keys: ["$(cat "$work/key.pub")"]
USER
  cat >"$work/network" <<NET
version: 2
ethernets:
  lan:
    match: {macaddress: "52:54:00:63:65:6c"}
    addresses: [$second_ip/24]
    routes: [{to: default, via: $second_gate}]
    nameservers: {addresses: [$(awk '$1 == "nameserver" && $2 !~ /^127\./ {print $2; exit}' /run/systemd/resolve/resolv.conf /etc/resolv.conf)]}
NET
  cloud-localds -N "$work/network" "$work/seed.iso" "$work/user-data"
  ip link add brsecond type bridge
  ip addr add "$second_gate/24" dev brsecond
  ip link set brsecond up
  ip tuntap add tapsecond mode tap
  ip link set tapsecond master brsecond up
  sysctl -qw net.ipv4.ip_forward=1
  iptables -t nat -A POSTROUTING -s 10.88.0.0/24 ! -o brsecond -j MASQUERADE
  iptables -I FORWARD -i brsecond -j ACCEPT
  iptables -I FORWARD -o brsecond -j ACCEPT
  second_on
  on_second cloud-init status --wait >/dev/null || true
  # The cell has no public name and a certificate of its own.
  on_second "cat >/usr/local/share/ca-certificates/cell.crt && update-ca-certificates >/dev/null && echo '$ip api.$domain' >>/etc/hosts" <"$work/ca.crt" || fail "the second machine cannot be reached"
  join=$(person ask POST /v0/nodes/joins) || fail "no machine may join"
  { read -r command; read -r key; } < <(python3 -c 'import json, sys; j = json.loads(sys.argv[1]); print(j["command"]); print(j["key"])' "$join")
  on_second "CELL_JOIN_KEY='$key' bash -c '$command'" || fail "the second machine did not join"
  within 5 "the second machine is not ready" second_ready
}
second_ready() { [ "$(kc get node "$second" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" = True ]; }
second_silent() { [ "$(kc get node "$second" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')" = Unknown ]; }
