#!/usr/bin/env bash
# What the platform's own parts do together on a real machine (E-1443): this
# machine becomes a cell with a backup target, and the tests of test/e2e ask
# it, with real apps, disks, databases, backups and network rules.
#
#   sudo CELL_TEST_MACHINE=throwaway test/parts.sh <image> [<which>]    on a fresh Ubuntu machine it may keep
#
# <image> is the platform image of this commit, by digest. <which> is 1, 2 or 3, a third of the tests each,
# for three machines side by side, or the names of the tests to run, such as '^TestTokenExchange$'.
set -euo pipefail
source "$(dirname "$0")/machine.sh"

one='^(TestAdaptedApp|TestAgent.*|TestAPI.*|TestChangeApproval|TestAccessGroups|TestReferenceApps|TestOwnAssistant|TestBackup.*|TestKeepBackup|Test.*Block|TestDatabaseOutside|TestBoundary|TestCell.*|TestWikiInKnowledge|TestRestoreAsCopy|TestTryOnCopy|TestGrowVolume)$'
two='^(TestDeploy.*|TestTokenExchange|TestExportEverything|TestGuideAnswers|TestSingleSignOn|TestRemoveAndRestore|TestSupportAccess|TestKnowledge.*|TestCapabilityMap|TestLeaveOnDate|TestMachines|TestMailboxes|TestMalware.*|TestMCPGateway|TestModel.*|TestNightlyUpdate)$'
case ${2:-} in
  '') which=() ;;
  1) which=(-run "$one") ;;
  2) which=(-run "$two") ;;
  3) which=(-skip "$one|$two") ;; # what is new runs here
  *) which=(-run "$2") ;;
esac

# A misspelled name would end well, having tested nothing.
(cd "$root" && go test -tags e2e -list "${which[1]:-.}" ./test/e2e) | grep '^Test' >/dev/null || {
  echo "no test is called ${2:-}" >&2
  exit 1
}

log "a backup target beside the cell"
target_new

log "the cell"
# People's own apps answer under a domain of their own, so everyone may start one (E-500).
apps_domain=own.test
export CELL_APPS_DOMAIN=$apps_domain
cell_install

# The tests install apps under names of their own. All of the cell's names lead
# to this machine, for the tests alone: the cell itself keeps its own resolver.
apt-get install -yq --no-install-recommends dnsmasq-base >/dev/null
dnsmasq --keep-in-foreground --no-hosts --bind-interfaces --listen-address=127.0.0.2 --resolv-file=/run/systemd/resolve/resolv.conf --address="/$domain/$apps_domain/$ip" &
names=$!
trap 'kill "$names" 2>/dev/null || true; target_down' EXIT
echo nameserver 127.0.0.2 >"$work/resolv.conf"

log "the tests"
mkdir -p "$root/bin"
ln -sf "$(command -v kubectl)" "$root/bin/kubectl"
cd "$root"
unshare --mount sh -c 'mount --bind "$0" /etc/resolv.conf && exec "$@"' "$work/resolv.conf" \
  go test -tags e2e -count=1 -timeout 170m -v "${which[@]}" ./test/e2e || fail "not every test passed"
