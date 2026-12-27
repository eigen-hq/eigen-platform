#!/usr/bin/env bash
# The tests of the repo in this folder on days unlike today (E-1449): what holds only on a working day in
# the afternoon is found here, and not on the first of January, by a release that has to wait.
#
#   CELL_TEST_MACHINE=throwaway <platform>/test/other-times.sh [<day> <hour>]...
#
# Without times it takes the eight days ahead, each at another hour, and one half a year on, all in
# Berlin's time. Everything the tests need of the network has to be there before: at another time no
# certificate of the internet holds.
set -uo pipefail
if [ "${CELL_TEST_MACHINE:-}" != throwaway ]; then
  echo "This sets the computer's clock, so it runs only on a machine that is thrown away: CELL_TEST_MACHINE=throwaway $0" >&2
  exit 2
fi
if [ $(($# % 2)) -ne 0 ]; then
  echo "each day needs its hour, such as 2027-03-28 03:20" >&2
  exit 2
fi
berlin() { TZ=Europe/Berlin date "$@"; }
# Another day is no reason for Go to run a test again.
export GOFLAGS="${GOFLAGS:-} -count=1"

if [ $# = 0 ]; then
  today=$(berlin +%F)
  week=$((10#$(berlin +%V)))
  hours=(00:20 06:40 08:00 10:00 14:00 18:30 21:00 23:20)
  for i in 1 2 3 4 5 6 7 8; do set -- "$@" "$(berlin -d "$today $i days" +%F)" "${hours[(i + week) % 8]}"; done
  set -- "$@" "$(berlin -d "$today 182 days" +%F)" 10:00
fi

# Nothing else puts the clock right meanwhile, and in the end it is right again.
sudo systemctl stop chrony systemd-timesyncd 2>/dev/null
began=$(date +%s)
up=$(cut -d. -f1 /proc/uptime)
trap 'sudo date -s "@$((began + $(cut -d. -f1 /proc/uptime) - up))" >/dev/null' EXIT

failed=0
# holds NAME COMMAND...: what a command says is worth reading only when it fails.
holds() {
  local name=$1 out
  shift
  out=$(mktemp)
  if "$@" >"$out" 2>&1; then
    echo "$time  $name: fine"
  else
    failed=1
    echo "$time  $name: FAILED"
    echo "- $time, $name: failed" >>"${GITHUB_STEP_SUMMARY:-/dev/null}"
    cat "$out"
  fi
  rm -f "$out"
}

while [ $# -ge 2 ]; do
  time="$(LC_ALL=C berlin -d "$1 $2" '+%a %F %H:%M')" || exit 2
  sudo date -s "@$(berlin -d "$1 $2" +%s)" >/dev/null || exit 2
  shift 2
  # Go throws away what it built more than five days ago.
  [ ! -f go.mod ] || find "$(go env GOCACHE)" -type f -exec touch {} +
  if [ -d console ]; then
    holds "Go" make test-go
    holds "the console" bash -c 'cd console && node --test unit/*.test.ts'
    holds "its pages" make console-test
    continue
  fi
  [ ! -f go.mod ] || holds "Go" go test ./...
  # The kit where it is made: everywhere else it is a copy.
  [ ! -f scripts/kit.sh ] || holds "the kit" go -C kit test ./...
  holds "its pages" npm run -s e2e
done
exit $failed
