#!/usr/bin/env bash
# The tests of one package in several processes at once, each with a test API server of its own:
#   test/shards.sh ./internal/controller [SHARDS] [go test flags of the build, such as -cover]
# The tests of a package share one cell and so run one after the other, mostly waiting. Split over
# processes they wait at the same time. KUBEBUILDER_ASSETS names the API server (make test sets it).
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
PKG=$1
N=${2:-4}
shift $(($# < 2 ? $# : 2))
OUT=$(mktemp -d)
trap 'rm -rf "$OUT"' EXIT
go test -c "$@" -o "$OUT/bin" "$PKG"
cd "$PKG"
# Every Nth test: slow ones stand together in a file.
"$OUT/bin" -test.list . | grep '^Test' >"$OUT/all"
[ -s "$OUT/all" ] || { echo "no tests in $PKG" >&2; exit 1; }
for i in $(seq 0 $((N - 1))); do
  awk -v n="$N" -v i="$i" 'NR % n == i' "$OUT/all" | paste -sd '|' >"$OUT/run.$i"
  [ -s "$OUT/run.$i" ] && [ -n "$(cat "$OUT/run.$i")" ] || continue
  "$OUT/bin" -test.run "^($(cat "$OUT/run.$i"))\$" -test.timeout 20m -test.v ${SHARD_COVER:+-test.coverprofile="$SHARD_COVER.$i"} >"$OUT/log.$i" 2>&1 &
  PIDS[i]=$!
done
FAILED=0
for i in "${!PIDS[@]}"; do
  wait "${PIDS[$i]}" || FAILED=1
done
# A test that ran in no process is a broken split, never a pass.
RAN=$(cat "$OUT"/log.* | grep -cE '^--- (PASS|FAIL|SKIP): ' || true)
if [ "$FAILED" = 0 ] && [ "$RAN" != "$(wc -l <"$OUT/all" | tr -d ' ')" ]; then
  echo "$PKG: $RAN of $(wc -l <"$OUT/all" | tr -d ' ') tests ran" >&2
  FAILED=1
fi
if [ "$FAILED" != 0 ]; then
  for i in "${!PIDS[@]}"; do
    # The whole log of a process that broke off, else what its failed tests said.
    if grep -qE '^(panic:|fatal error:)' "$OUT/log.$i"; then tail -n 200 "$OUT/log.$i"; else
      awk 'function out() { if (bad) printf "%s", buf; buf = ""; bad = 0 }
        /^=== RUN +[^\/]+$/ { out() } { buf = buf $0 "\n" } /^--- FAIL: / { bad = 1 } END { out() }' "$OUT/log.$i"
    fi
  done
  echo "FAIL $PKG" >&2
  exit 1
fi
[ -z "${SHARD_LOG:-}" ] || cat "$OUT"/log.* >"$SHARD_LOG"
echo "ok   $PKG ($RAN tests in $N processes)"
