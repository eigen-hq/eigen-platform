#!/usr/bin/env bash
# Follows the cell's addresses when they change by themselves (E-453): the
# machine's own IPv4 or IPv6 address (a new lease, another prefix), or, for
# a cell with its name from the naming service, the router's address in
# front of it. cell-address.timer (install.sh) runs it every 3 minutes on
# the first machine. An address found changed twice in a row makes it run
# the installer of this release again with the new one: that moves
# everything that names the address (the ingress, app ports, calls, the
# mesh, Kubernetes) and tells the naming service.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=lib.sh
source "$here/lib.sh"
trap 'rm -rf "$CELL_STEP_DIR"' EXIT # ui.sh made it; the installer makes its own
last=/etc/cell/addresses state=/run/cell-address
[ -s "$last" ] || exit 0
# A run that failed is tried again after an hour.
[ -z "$(find "$state.tried" -mmin -60 2>/dev/null)" ] || exit 0
flock -n /run/cell-install.lock true || exit 0
ip4=$(route_ip4)
[ -n "$ip4" ] || exit 0 # no network now: that says nothing
public=""
if [ -f /etc/cell/names.env ]; then
  # shellcheck source=/dev/null
  public=$(source /etc/cell/names.env && seen_ip4 "$CELL_NAMES_URL")
fi
old() { sed -n "s/^$1=//p" "$last"; }
# The service did not answer during the last run: noted once it does.
if [ -n "$public" ] && [ -z "$(old foundpublic)" ] && [ "$public" = "$(old public)" ]; then
  sed -i "s/^foundpublic=.*/foundpublic=$public/" "$last"
fi
moved=$({ ip -o -4 addr show; ip -o -6 addr show scope global; } | held_addrs | moved_addresses "$last" "$ip4" "$(own_ip6)" "$public")
if [ -z "$moved" ]; then
  rm -f "$state.seen"
  exit 0
fi
if [ "$(cat "$state.seen" 2>/dev/null)" != "$moved" ]; then
  echo "$moved" >"$state.seen"
  exit 0
fi
echo "the cell's address changed:" $moved
# The records of a domain of its own are the admins' to set: while they name
# an address the cell lost, the operator mails them what to set, once per
# change, like the watchdog's reports (E-212).
if [ ! -f /etc/cell/names.env ] && [ "$(cat /var/lib/cell/address-told 2>/dev/null)" != "$moved" ]; then
  new() { sed -n "s/^$1=//p" <<<"$moved"; }
  new4=$(new CELL_INGRESS_IP) new6=$(new CELL_INGRESS_IP6)
  domain=$(sed -n 's/^CELL_DOMAIN=//p' /etc/cell/install.env)
  records=" $(getent ahosts "dns-check.$domain" | awk '{print $1}' | sort -u | xargs) " || records=""
  if { [ -n "$new4" ] && [[ $records == *" $(old ip4) "* ]]; } || { [ -n "$new6" ] && [ -n "$(old ip6)" ] && [[ $records == *" $(old ip6) "* ]]; }; then
    ip6=${new6:-$(old ip6)}
    mkdir -p /var/lib/cell/watchdog
    echo "$(date +%s) address ${new4:-$(old ip4)} ${ip6:-none}" >>/var/lib/cell/watchdog/reports
    echo "$moved" >/var/lib/cell/address-told
  fi
fi
touch "$state.tried"
mapfile -t settings <<<"$moved"
# The installer saves this one only as none: a choice of an address stays.
[[ $moved == *CELL_INGRESS_IP6=* ]] || settings+=("CELL_INGRESS_IP6=$(old ip6 | grep . || echo none)")
env -u CELL_STEP_DIR -u CELL_STEP_FILE "${settings[@]}" "$here/install.sh" </dev/null
rm -f "$state.tried" "$state.seen" /var/lib/cell/address-told
