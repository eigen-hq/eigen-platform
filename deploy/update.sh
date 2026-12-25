#!/usr/bin/env bash
# Installs the platform's next release on this cell once the operator picked
# it (E-750). cell-update.timer (install.sh) runs it every 2 minutes on the
# first machine. The operator writes the version into ConfigMap
# cell-platform-updates when the cell's turn has come, its window is open and
# nothing else runs; this script installs it with get.sh of the release that
# runs, which checks the signature against the key it knows (E-65) and goes
# back when the new release does not come up (E-180). It takes only a newer
# release, so nobody who can write that ConfigMap gets more out of it than
# an update that comes earlier. How it went goes into the same ConfigMap.
#
# An update always ends, forward or back (E-1052): one a power cut stopped goes
# on at the next start of the machine, one that was stopped by hand an hour
# later, and one whose way back failed too is tried again every hour, until
# that works or a newer release does.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# The update replaces the folder this file is in: read as a whole first.
{
cell_update() {
# shellcheck source=lib.sh
source "$here/lib.sh"
trap 'rm -rf "$CELL_STEP_DIR"' EXIT # ui.sh made it; the installer makes its own
# UPDATE_ROOT moves the files it works on, for lib_test.sh.
local dir=${UPDATE_ROOT:-}/opt/cell kept=${UPDATE_ROOT:-}/var/lib/cell run=${UPDATE_ROOT:-}/run
local last told failed stuck release_re from version asked=""
last=$kept/update.json told=$kept/update-told.json failed=$kept/install-failed.json
# The update whose way back failed too, until a release runs again.
stuck=$kept/update-stuck.json
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
release_re='^v[0-9]+\.[0-9]+\.[0-9]+$'

runs() { cat "$dir/VERSION" 2>/dev/null; }
# field <file> <key> [key] prints a value of a JSON file, nothing without it.
field() { python3 -Ic 'import json, sys
try: v = json.load(open(sys.argv[1]))
except (OSError, ValueError): sys.exit()
for k in sys.argv[2:]: v = v.get(k) if isinstance(v, dict) else None
print("" if v is None else v)' "$@"; }

# result <state> <version> <from> [error] keeps how the update stands and
# tells the cell, which may not answer yet: then the next run does. A cell
# that is stuck and could not get a newer release either is still stuck.
result() {
  [ "$1" != notLoaded ] || [ ! -f "$stuck" ] || set -- stuck "$(field "$stuck" version)" "$(field "$stuck" from)" "$(field "$stuck" error)"
  python3 -Ic 'import datetime, json, sys
r = dict(zip(("run", "state", "version", "from", "error"), sys.argv[1:]))
r["error"] = " ".join(r.get("error", "").split())[:500]
r["at"] = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
print(json.dumps({k: v for k, v in r.items() if v}))' "$asked" "$@" >"$last.new"
  mv "$last.new" "$last"
  case $1 in stuck) cp "$last" "$stuck" ;; updated | wentBack) rm -f "$stuck" ;; esac
  tell
}
tell() {
  [ -f "$last" ] && ! cmp -s "$last" "$told" || return 0
  python3 -Ic 'import json, sys; print(json.dumps({"data": {"result": open(sys.argv[1]).read()}}))' "$last" >"$CELL_STEP_DIR/patch"
  if kubectl -n cell-system patch configmap cell-platform-updates --type merge --patch-file "$CELL_STEP_DIR/patch" --request-timeout=20s >/dev/null 2>&1; then cp "$last" "$told"; fi
}

# ended <version> <from> <exit> says how the update went, from what is there.
ended() {
  local why
  if [ -d "$dir.old" ]; then
    case $3 in 130 | 143) why="it was stopped on the machine" ;; *) why=$(tail -n 5 "$kept/update.log" | sed 's/^ *error: //') ;; esac
    result notLoaded "$1" "$2" "$why. It goes on by itself in an hour"
  elif [ "$(runs)" = "$1" ]; then result updated "$1" "$2"
  elif [ -f "$failed" ]; then
    why=$(field "$failed" error message)
    why="$(field "$failed" error step)${why:+: $why}"
    if [ "$(field "$kept/install.json" state)" = ready ]; then result wentBack "$1" "$2" "$why"
    else result stuck "$1" "$2" "$why"; fi
  else result notLoaded "$1" "$2" "$(tail -n 5 "$kept/update.log" | sed 's/^ *error: //')"; fi
}

# install <version> <from> runs the update to its end, whatever that is.
install() {
  local rc=0 free repo get=$dir/get.sh
  free=$(df -Pk "$kept" | awk 'END {printf "%d", $4 / 1048576}')
  # Not in the middle of one: its images are here already, and neither the new
  # release nor the one before runs as it should.
  if [ ! -d "$dir.old" ] && [ "$free" -lt "${CELL_UPDATE_DISK:-6}" ]; then
    result notLoaded "$1" "$2" "this machine has only $free GB free on its disk, an update needs 6 GB"
    return
  fi
  rm -f "$failed"
  result running "$1" "$2"
  echo "updating the platform from $2 to $1"
  # The release before is whole, whatever became of the one that came.
  [ ! -s "$dir.old/get.sh" ] || get=$dir.old/get.sh
  cp "$get" "$run/cell-update.get"
  # Never this run's own settings, only the saved ones (get.sh, install.sh).
  repo=$(sed -n 's/^CELL_REPO=//p' /etc/cell/install.env 2>/dev/null) || repo=""
  (unset "${!CELL_@}"
    export CELL_VERSION=$1
    [ -z "$repo" ] || export CELL_REPO=$repo
    exec bash "$run/cell-update.get") </dev/null >"$kept/update.log" 2>&1 || rc=$?
  tail -n 5 "$kept/update.log"
  ended "$1" "$2" "$rc"
}

# alone picks the newest release itself while the operator, which should, has
# not looked for two days: a release that broke it would else keep the cell on
# it for good. It goes by what an admin set and by the window all the same.
alone() {
  python3 -Ic 'import datetime as d, json, sys, zoneinfo
data = lambda f: (json.load(open(f)).get("data") or {})
u, w = data(sys.argv[1]), data(sys.argv[2])
get = lambda k: json.loads(u.get(k) or "{}")
at = lambda s: d.datetime.fromisoformat(s[:19] + "+00:00") if s else None
now = d.datetime.now(d.timezone.utc)
looked, wish = at(get("state").get("looked")), get("wish")
until = at(wish.get("until"))
hour = now.astimezone(zoneinfo.ZoneInfo(w.get("timeZone") or "UTC")).hour
opened = (hour - int(w.get("start") or 1)) % 24 < int(w.get("hours") or 4)
ok = looked and now - looked > d.timedelta(days=2) and not wish.get("hold") and not (until and now < until) and opened
sys.exit(not ok)' "$CELL_STEP_DIR/updates" "$CELL_STEP_DIR/window" || return 1
  local releases url
  releases=$(config_value cell-system cell-config releases) && [ -n "$releases" ] || return 1
  url=$(curl -fsSIL -o /dev/null -w '%{url_effective}' --max-time 30 "$releases/latest") || return 1
  echo "${url##*/}"
}

[ ! -d "$dir/.git" ] || return 0
flock -n "$run/cell-install.lock" true || return 0
from=$(field "$last" from) version=$(field "$last" version) asked=$(field "$last" run)
# The release before waits only while an update is not done. The same one
# twice is a run by hand that failed: nothing to go on with.
if [ -d "$dir.old" ] && [ "$(cat "$dir.old/VERSION" 2>/dev/null)" != "$(runs)" ]; then
  # When the machine went down in the middle, it goes on now. When somebody
  # stopped it, or it could not go on, it does after an hour: half an update
  # is no state to stay in.
  if [ "$(field "$last" state)" != running ]; then
    [ -e "$run/cell-update.stopped" ] || touch "$run/cell-update.stopped"
    [ -n "$(find "$run/cell-update.stopped" -mmin +60)" ] || return 0
    version=$(runs)
  fi
  rm -f "$run/cell-update.stopped"
  from=$(cat "$dir.old/VERSION" 2>/dev/null) || from=""
  install "${version:-$from}" "$from"
  return 0
fi
[[ $(runs) =~ $release_re ]] || return 0
case $(field "$last" state) in
  running)
    ended "$version" "$from" 0
    return 0
    ;;
  stuck)
    if [ -z "$(find "$run/cell-update.tried" -mmin -60 2>/dev/null)" ]; then
      touch "$run/cell-update.tried"
      echo "trying again to bring $(runs) up"
      if (unset "${!CELL_@}"; "$dir/deploy/install.sh") </dev/null; then
        if [ "$(runs)" = "$version" ]; then result updated "$version" "$from"
        else result wentBack "$version" "$from" "$(field "$last" error)"; fi
        return 0
      fi
    fi
    # Still stuck: the release the operator asks for now may be the cure.
    ;;
esac
tell
kubectl -n cell-system get configmap cell-platform-updates -o json --request-timeout=20s >"$CELL_STEP_DIR/updates" 2>/dev/null || return 0
# When the operator asked for it, and for which one: for an hour.
read -r asked version < <(python3 -Ic 'import datetime as d, json, sys
r = json.loads((json.load(open(sys.argv[1])).get("data") or {}).get("run") or "{}")
at = r.get("at", "")[:19]
if at and d.datetime.now(d.timezone.utc) - d.datetime.fromisoformat(at + "+00:00") < d.timedelta(hours=1): print(r["at"], r.get("version", ""))' "$CELL_STEP_DIR/updates") || asked="" version=""
if [ -n "$asked" ]; then
  # Each time it asks counts once: it may not have read yet how that went.
  [ "$(field "$last" run)" != "$asked" ] || return 0
else
  kubectl -n cell-system get configmap cell-updates -o json --request-timeout=20s >"$CELL_STEP_DIR/window" 2>/dev/null || return 0
  version=$(alone) || return 0
  # What did not work here once is not tried again without the operator.
  [ "$(field "$last" version)" != "$version" ] || return 0
fi
from=$(runs)
[[ $version =~ $release_re ]] && [ "$version" != "$from" ] && [ "$(printf '%s\n' "$from" "$version" | sort -V | tail -n 1)" = "$version" ] || return 0
install "$version" "$from"
}
cell_update
exit
}
