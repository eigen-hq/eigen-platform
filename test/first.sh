#!/usr/bin/env bash
# The first customer (E-1640): somebody with a fresh server pastes the command
# from the website into its terminal, answers what it asks and opens the link
# it shows. All of it as they do: not root, at a terminal of 80 columns, through
# get.sh and a signed release.
#   1. a domain whose record is not there yet: it shows the record and waits;
#      they stop it with Ctrl-C, and nothing is on the machine
#   2. the command again, with a domain that works: the cell and one link
#   3. their account, over that link; the link of a stranger opens nothing
#   4. the command once more, as many do to be sure: nothing breaks
#
#   sudo CELL_TEST_MACHINE=throwaway test/first.sh <image> [folder for the recordings]
#
# With ELSEWHERE=true they sit at a laptop and name the server (E-1871): first
# with its password, then with their key, and the line between the two breaks in
# the middle of the installation. The laptop is a network of its own on this
# machine, with SSH as the only way over; the command from the
# website needs the internet there too.
#
# <image> is the platform image of this commit, by digest. With PUBLISHED=true
# it is the command from the website instead, with the newest release out there,
# as after publishing one (docs/installation.md). What only a rented
# server with a real domain shows: the certificates and the record at a provider.
set -euo pipefail
source "$(dirname "$0")/machine.sh"
records=${2:-$work}
mkdir -p "$records"
if [ "${PUBLISHED:-}" = true ]; then
  command=https://get.eigen-platform.com
else
  source "$root/test/releases.sh"
  trap 'kill "$server" 2>/dev/null || true' EXIT
  this "$work/release"
  make_release v99.0.0 "$work/release" "$image"
  cp "$work/release/get.sh" "$pub/get.sh"
  command=$from/get.sh
fi
useradd -m -s /bin/bash customer
echo 'customer ALL=(ALL) NOPASSWD:ALL' >/etc/sudoers.d/customer

on="" laptop=() person=customer
if [ "${ELSEWHERE:-}" = true ]; then
  person=traveller laptop=(ip netns exec laptop) on="customer@10.99.0.1"
  useradd -m -s /bin/bash "$person"
  word=$(rand)
  echo "customer:$word" | chpasswd
  mkdir -p /run/sshd /etc/ssh/sshd_config.d
  echo 'PasswordAuthentication yes' >/etc/ssh/sshd_config.d/00-test.conf
  systemctl restart ssh
  ip netns add laptop
  ip link add cell-laptop type veth peer name line netns laptop
  ip addr add 10.99.0.1/24 dev cell-laptop
  ip link set cell-laptop up
  ip -n laptop addr add 10.99.0.2/24 dev line
  ip -n laptop link set lo up
  ip -n laptop link set line up
  ip -n laptop route add default via 10.99.0.1
  if [ "${PUBLISHED:-}" = true ]; then
    # The command comes from the website, so the laptop needs the internet.
    # Its own names: the machine's resolver listens on an address of its own.
    sysctl -qw net.ipv4.ip_forward=1
    iptables -t nat -I POSTROUTING -s 10.99.0.0/24 ! -o cell-laptop -j MASQUERADE
    iptables -I FORWARD -i cell-laptop -j ACCEPT
    iptables -I FORWARD -o cell-laptop -j ACCEPT
    mkdir -p /etc/netns/laptop
    cp /run/systemd/resolve/resolv.conf /etc/netns/laptop/resolv.conf
    "${laptop[@]}" curl -fsSL --max-time 60 -o /dev/null "$command" || fail "the laptop of this test does not reach $command"
  fi

  log "a script that says too little changes nothing and says all it needs"
  rc=0
  said=$("${laptop[@]}" env -u CELL_TEST_MACHINE runuser -u "$person" -- bash -c "cd; curl -fsSL $command | setsid bash -s -- --json --on $on" </dev/null) || rc=$?
  echo "$said"
  [ "$rc" = 2 ] || fail "it ends with $rc instead of 2"
  [ "$(field retry <<<"$said")" = False ] || fail "it is not JSON alone, or says that trying again helps"
  for want in --fingerprint --domain SHA256:; do grep -qF -- "$want" <<<"$said" || fail "it does not name $want"; done
fi

# types <recording> <language> [<wait for> <type>]... runs the one command;
# what the terminal shows at the end is in $screen.
types() {
  local name=$1 speaks=$2 rc=0
  shift 2
  screen=$("${laptop[@]}" env -u CELL_TEST_MACHINE python3 -I "$root/test/terminal.py" "$records/$name.cast" "$person" "export LANG=$speaks${on:+ CELL_COMPANY_NAME=Weber-Bau}; curl -fsSL $command | bash${on:+ -s -- --on $on}" "$@") || rc=$?
  printf '%s\n' "$screen"
  ! grep -iE 'setlocale|perl: warning|unbound variable|command not found|syntax error' <<<"$screen" || fail "the terminal shows what is nobody's to read"
  [ "$(LC_ALL=C.UTF-8 wc -L <<<"$screen")" -le 80 ] || fail "a line is wider than the terminal"
  return "$rc"
}
shows() { grep -qF -- "$1" <<<"$screen" || fail "the terminal does not show: $1"; }

log "in German, with a domain whose record is not there yet"
rc=0
in=()
[ -z "$on" ] || in=("  > " $'j\r' "password:" "$word"$'\r')
types record de_DE.UTF-8 "${in[@]}" "  > " $'cell.example.com\r' "wartet auf den Eintrag" $'\x03' || rc=$?
[ "$rc" != 0 ] || fail "a run that was stopped ends as if it were done"
grep -qE "✓ +Domain +cell.example.com" <<<"$screen" || fail "it does not say which domain it took"
shows "Trage diesen DNS-Eintrag bei deinem Domain-Anbieter ein:"
shows "Abgebrochen."
[ ! -e /etc/rancher/k3s ] && [ ! -e /etc/cell/install.env ] || fail "it began before the domain was right"

log "again, in English, first with a typo"
if [ -n "$on" ]; then
  # From here on with their key, so nobody types when the line is back.
  runuser -u "$person" -- ssh-keygen -q -t ed25519 -N '' -f "/home/$person/.ssh/id_ed25519"
  install -d -m 700 -o customer -g customer /home/customer/.ssh
  install -m 600 -o customer -g customer "/home/$person/.ssh/id_ed25519.pub" /home/customer/.ssh/authorized_keys
  # GitHub's runners give everything new under /home rights of their own, with
  # which SSH takes no key.
  chmod go-w /home/customer
  chmod 600 "/home/$person/.ssh/id_ed25519"
  ls -ld /home/customer /home/customer/.ssh /home/customer/.ssh/authorized_keys "/home/$person/.ssh/id_ed25519"
  fail_more() { journalctl -u ssh --no-pager | tail -n 20; }
  ip netns exec laptop runuser -u "$person" -- ssh -o BatchMode=yes "$on" true || fail "the key does not get in"
  # A cable pulled for longer than SSH puts up with, once Kubernetes comes.
  (for _ in $(seq 300); do [ ! -e /etc/rancher/k3s ] || break; sleep 1; done
    ip link set cell-laptop down; sleep 80; ip link set cell-laptop up) &
fi
began=$SECONDS
types install en_US.UTF-8 "  > " $'my company\r' "This is not a domain" $'https://Cell.test/\r' || fail "the cell did not install"
echo "ready after $(((SECONDS - began) / 60)) minutes and $(((SECONDS - began) % 60)) seconds"
shows "Your cell is ready"
if [ -n "$on" ]; then
  shows "The connection broke."
  screen=${screen##*The connection broke.}
fi
runs=$(cat /opt/cell/VERSION)
echo "it runs $runs"
[ "${PUBLISHED:-}" != true ] || [ "$runs" != v99.0.0 ] || fail "this is not the published release"
[ "$(grep -c '^  ✓ ' <<<"$screen")" -le 10 ] || fail "more steps than somebody follows"
link=$(grep -oE "https://console\.$domain/welcome#[A-Za-z0-9_-]+" <<<"$screen") || fail "no link to the first account"
[ "$(wc -l <<<"$link")" = 1 ] || fail "more than one link"

log "what an agent reads there instead (docs/setup/skill.md)"
[ "$(field state </var/lib/cell/install.json)" = ready ] || fail "install.json does not say ready: $(cat /var/lib/cell/install.json)"
[ "$(kc -n cell-system get secret cell-first-link -o jsonpath='{.data.link}' | base64 -d)" = "$link" ] || fail "the link in the cell is another one than on the terminal"

log "and what a program gets that runs the command (--json)"
rc=0
said=$("${laptop[@]}" env -u CELL_TEST_MACHINE runuser -u "$person" -- bash -c "cd; curl -fsSL $command | setsid bash -s -- --json${on:+ --on $on}" 2>"$work/beside" </dev/null) || rc=$?
cat "$work/beside"
[ "$rc" = 0 ] || fail "it ends with $rc: $(tail -n 1 <<<"$said")"
python3 -c 'import json, sys
runs = [json.loads(l) for l in sys.stdin]
print(len(runs), "lines, the last one:", runs[-1])
assert len(runs) > 3 and all(r["state"] == "installing" for r in runs[:-1])
assert runs[-1]["state"] == "ready" and runs[-1]["link"] == sys.argv[1] and "error" not in runs[-1]' "$link" <<<"$said" || fail "a program cannot read it: $said"
! grep -qF "${link#*#}" "$work/beside" || fail "the link stands beside the JSON too, where it may be kept"

log "their account"
authority
first() { curl -sS --max-time 60 --cacert "$work/ca.crt" -o "$work/answer" -w '%{http_code}' -H "Authorization: Bearer $1" -H 'Content-Type: application/json' "https://api.$domain/v0/first-account" "${@:2}"; }
curl -fsS --max-time 30 --cacert "$work/ca.crt" "${link%%#*}" | grep -qi '<html' || fail "the page behind the link does not open"
[ "$(first "$(rand)")" = 404 ] || fail "a made-up link opens something: $(cat "$work/answer")"
[ "$(first "${link#*#}" -d '{"name":"Anna Weber","email":"anna@mueller-bau.example"}')" = 201 ] || fail "no account over the link: $(cat "$work/answer")"
[ -n "$(field password <"$work/answer")" ] || fail "the account came without a way in"

log "the same command once more"
types again en_US.UTF-8 || fail "the command does not run a second time"
shows "Your cell is up to date"
[[ $screen != *"Which domain"* ]] || fail "it asks again what it knows"
log "passed: from the command to the first account"
