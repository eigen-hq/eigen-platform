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

# types <recording> <language> [<wait for> <type>]... runs the one command;
# what the terminal shows at the end is in $screen.
types() {
  local name=$1 speaks=$2 rc=0
  shift 2
  screen=$(python3 -I "$root/test/terminal.py" "$records/$name.cast" customer "export LANG=$speaks; curl -fsSL $command | bash" "$@") || rc=$?
  printf '%s\n' "$screen"
  ! grep -iE 'setlocale|perl: warning|unbound variable|command not found|syntax error' <<<"$screen" || fail "the terminal shows what is nobody's to read"
  [ "$(LC_ALL=C.UTF-8 wc -L <<<"$screen")" -le 80 ] || fail "a line is wider than the terminal"
  return "$rc"
}
shows() { grep -qF -- "$1" <<<"$screen" || fail "the terminal does not show: $1"; }

log "in German, with a domain whose record is not there yet"
rc=0
types record de_DE.UTF-8 "  > " $'cell.example.com\r' "wartet auf den Eintrag" $'\x03' || rc=$?
[ "$rc" != 0 ] || fail "a run that was stopped ends as if it were done"
shows "Unter welcher Domain soll deine Plattform laufen?"
shows "Trage das bei deinem Domain-Anbieter ein:"
shows "Abgebrochen."
[ ! -e /etc/rancher/k3s ] && [ ! -e /etc/cell/install.env ] || fail "it began before the domain was right"

log "again, in English, first with a typo"
began=$SECONDS
types install en_US.UTF-8 "  > " $'my company\r' "This is not a domain" $'https://Cell.test/\r' || fail "the cell did not install"
echo "ready after $(((SECONDS - began) / 60)) minutes and $(((SECONDS - began) % 60)) seconds"
shows "Your cell is ready"
runs=$(cat /opt/cell/VERSION)
echo "it runs $runs"
[ "${PUBLISHED:-}" != true ] || [ "$runs" != v99.0.0 ] || fail "this is not the published release"
[ "$(grep -c '^  ✓ ' <<<"$screen")" -le 9 ] || fail "more steps than somebody follows"
link=$(grep -oE "https://console\.$domain/welcome#[A-Za-z0-9_-]+" <<<"$screen") || fail "no link to the first account"
[ "$(wc -l <<<"$link")" = 1 ] || fail "more than one link"

log "what an agent reads there instead (docs/setup/skill.md)"
[ "$(field state </var/lib/cell/install.json)" = ready ] || fail "install.json does not say ready: $(cat /var/lib/cell/install.json)"
[ "$(kc -n cell-system get secret cell-first-link -o jsonpath='{.data.link}' | base64 -d)" = "$link" ] || fail "the link in the cell is another one than on the terminal"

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
