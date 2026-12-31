#!/usr/bin/env bash
# Installs a cell on this machine, or updates it, from a release of the
# platform:
#
#   curl -fsSL https://get.eigen-platform.com | bash
#
# Not root, it runs through sudo itself, with the terminal as its input: so
# sudo keeps it in the foreground and the installer can ask there (sudo-rs
# runs a piped "| sudo bash" in the background, where reading the terminal
# stops it for good). "| sudo bash" works too, without the questions there.
#
# That address serves a copy of this file (GitHub Pages, branch pages):
# update the copy whenever this file changes, but only once the latest
# release is one this file installs (publish that release first).
#
# From another machine, over SSH: ... | bash -s -- --on root@203.0.113.7 (E-1871).
# Everything it asks can be said beforehand, as an option, in a file or in the
# environment: --help.
#
# CELL_VERSION picks a release, for example ... | CELL_VERSION=v1.2.3 bash.
# Without it the cell gets the latest, and one that takes releases before the
# others (CELL_UPDATES=early) the newest; never an older one than it runs
# (pick, E-750), and first the one between when its own is too old for the
# latest (E-1067). Other settings (CELL_*, NO_COLOR) pass
# through to deploy/install.sh the same way. The release lands in /opt/cell; settings
# and data live elsewhere, so an update only replaces that folder. The
# release before waits in /opt/cell.old until the new one is healthy and
# goes back in when it is not (E-180).
set -euo pipefail
# Read as a whole before running: a download cut short runs nothing.
{
cell_get() {
dir=/opt/cell
log=/var/log/cell-install.log
settings=/etc/cell/install.env
result=/var/lib/cell/install.json
downloads=/var/lib/cell/downloads
fail() { printf '\n  error: %s\n\n' "$*" >&2; cell_json true "$*"; exit 1; }
# web asks the internet, with curl's own options. A server that takes the call
# and then stays silent holds nothing up for good (E-1244): it is over without a
# connection after 20 seconds, or after a minute with less than 1 KB a second.
# A slow line has all the time it needs.
web() { curl -fsSL --connect-timeout 20 --speed-limit 1024 --speed-time 60 "$@"; }

# setting <name> prints a setting as the installer will read it: this run's,
# the one in its settings file, or the saved one.
setting() {
  local v=${!1:-} f
  for f in "${CELL_SETTINGS_FILE:-}" "$settings"; do
    [ -z "$v" ] && [ -f "$f" ] || continue
    v=$(sed -n "s/^$1=//p" "$f" | tail -n 1 | tr -d "\"'\r")
  done
  printf '%s' "$v"
}
repo=$(setting CELL_REPO)
repo=${repo:-eigen-hq/eigen-platform}

# older <a> <b>: whether release a came before b.
older() { [ "$1" != "$2" ] && [ "$(printf '%s\n' "$1" "$2" | sort -V | head -n 1)" = "$1" ]; }
# way <releases> <version> <from> prints the release a cell that runs from
# takes next on its way to version: that one, or an earlier one when its own is
# too old for one step, since Longhorn and Kubernetes refuse to skip a version
# (E-1067). The release says so itself, in cell-<version>.from: the oldest one
# that may go there, and the one an older cell takes first. It fails without
# an answer.
way() {
  local v=$2 c rc oldest first re='^v[0-9]+\.[0-9]+\.[0-9]+$'
  while [[ $3 =~ $re && $v =~ $re ]] && older "$3" "$v"; do
    rc=0 oldest="" first=""
    c=$(curl -fsSL --max-time 30 "$1/download/$v/cell-$v.from" 2>/dev/null) || rc=$?
    case $rc in 0) read -r oldest first <<<"$c" || true ;; 22) ;; *) return 1 ;; esac
    [[ $oldest =~ $re && $first =~ $re ]] && older "$3" "$oldest" && older "$first" "$v" || break
    v=$first
  done
  echo "$v"
}

# pick prints the release this run installs. Only CELL_VERSION goes back to an
# older one than the cell runs: the same command again, to change a setting,
# must not, and a cell that takes releases early is ahead of the latest.
pick() {
  local v="" to url c rc runs re='^v[0-9]+\.[0-9]+\.[0-9]+$'
  if [ -n "${CELL_VERSION:-}" ]; then echo "$CELL_VERSION"; return; fi
  if [ "$(setting CELL_UPDATES)" = early ]; then
    # Every release is in the feed, also one that is not the latest yet. A tag
    # is there before its release is signed.
    url=$(web "https://github.com/$repo/releases.atom") || fail "could not reach github.com to find the newest release"
    for c in $(grep -oE "/releases/tag/v[0-9]+\.[0-9]+\.[0-9]+\"" <<<"$url" | tr -d '"' | sed 's|.*/||' | sort -urV); do
      rc=0
      web -o /dev/null "https://github.com/$repo/releases/download/$c/SHA256SUMS.sig" 2>/dev/null || rc=$?
      case $rc in
        0) v=$c; break ;;
        22) ;; # not there
        *) fail "could not reach github.com to look at release $c" ;;
      esac
    done
  else
    # From GitHub's redirect: no API call, no rate limit.
    url=$(web -I -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest") ||
      fail "could not reach github.com to find the latest release"
    v=${url##*/}
  fi
  runs=$(cat "$dir/VERSION" 2>/dev/null) || runs=""
  if [[ $runs =~ $re && $v =~ $re && $runs != "$v" ]] && [ "$(printf '%s\n' "$runs" "$v" | sort -V | tail -n 1)" = "$runs" ]; then
    printf '\n  This cell runs %s, which is newer than %s: it stays on it. CELL_VERSION=%s goes back.\n' "$runs" "$v" "$v" >&2
    v=$runs
  fi
  to=$v
  v=$(way "https://github.com/$repo/releases" "$to" "$runs") || fail "could not reach github.com to ask how this cell gets to $to"
  [ "$v" = "$to" ] || printf '\n  This cell runs %s, which is too old to go to %s in one step: it takes %s first. Run the same command again after that, or leave the rest to the cell.\n' "$runs" "$to" "$v" >&2
  echo "$v"
}

# The key that signs the releases (deploy/release-signers, E-65): a release
# carries SHA256SUMS and its signature, and this script installs it only when
# both match its archive and its platform image (E-216).
signers='cell-release namespaces="cell-release" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIJAf1fP9JzJsAF+OgS11THHJw7VAEQjk/07XFARsAQ22'
sha256() { (sha256sum "$1" 2>/dev/null || shasum -a 256 "$1") | awk '{print $1}'; }

# release <version> <download dir> <dir> unpacks the release into dir once
# its signature and checksums match, with the platform image it names in
# dir/IMAGE, then removes the download dir; dir stays empty otherwise.
release() {
  local v=$1 dl=$2 to=$3 file=cell-$1.tar.gz image=cell-$1.image sum a
  command -v ssh-keygen >/dev/null || fail "ssh-keygen is missing, it checks the release (apt-get install openssh-client)"
  for a in SHA256SUMS SHA256SUMS.sig "$file" "$image"; do
    web -o "$dl/$a" "https://github.com/$repo/releases/download/$v/$a" ||
      fail "could not download $a of release $v"
  done
  printf '%s\n' "$signers" >"$dl/signers"
  ssh-keygen -Y verify -f "$dl/signers" -I cell-release -n cell-release -s "$dl/SHA256SUMS.sig" <"$dl/SHA256SUMS" >/dev/null 2>&1 ||
    fail "the signature of release $v does not match the release key: refusing it"
  for a in "$file" "$image"; do
    sum=$(awk -v f="$a" '$2 == f {print $1}' "$dl/SHA256SUMS")
    [ -n "$sum" ] && [ "$(sha256 "$dl/$a")" = "$sum" ] ||
      fail "$a does not match the signed checksums of release $v: refusing it"
  done
  tar xzf "$dl/$file" -C "$to" --strip-components=1 || fail "could not unpack release $v"
  cp "$dl/$image" "$to/IMAGE" || fail "could not unpack release $v"
  rm -rf "$dl"
}

# bring <version> <download dir> <dir> is release, but an update that did not
# finish goes on without the internet, which a power cut takes along, with
# what it checked before (E-1052).
bring() {
  if ! (release "$@"); then
    [ -d "$dir.old" ] && [ "$(cat "$dir/VERSION" 2>/dev/null)" = "$1" ] || exit 1
    rm -rf "$3" && cp -a "$dir" "$3" || fail "could not copy release $1"
  fi
}

# load <release>... keeps in $downloads what these releases download
# (deploy/downloads.sh), and nothing else: the release that comes and the one
# that is the way back find it there when the internet goes away in the middle
# (E-1052). A program both name is on the machine already.
load() {
  local r list name url
  list=$(for r in "$@"; do
    [ ! -x "$r/deploy/downloads.sh" ] || CELL_STORAGE=$(setting CELL_STORAGE) "$r/deploy/downloads.sh"
  done | sort | uniq -c | awk '!($1 > 1 && $4 == "once") {print $2, $3}')
  mkdir -p "$downloads"
  rm -f "$downloads/.new" # half a file of a run that was cut off
  while read -r name url; do
    [ -n "$name" ] || continue
    case $url in
      *\?ref=*) # a git repository at a commit, which is its checksum
        [ -s "$downloads/$name" ] || kubectl kustomize "$url" >"$downloads/.new" || fail "could not download $url" ;;
      *)
        [ "$(sha256 "$downloads/$name" 2>/dev/null)" = "$name" ] || {
          web --retry 3 -o "$downloads/.new" "$url" || fail "could not download $url"
          [ "$(sha256 "$downloads/.new")" = "$name" ] || fail "$url is not the pinned file: refusing it"
        } ;;
    esac
    [ ! -f "$downloads/.new" ] || mv "$downloads/.new" "$downloads/$name"
  done <<<"$list"
  # Only what is named like something of ours goes (E-1116).
  [[ $downloads == /*/downloads ]] || return 0
  for r in "$downloads"/[0-9a-f]*; do
    [[ ! ${r##*/} =~ ^[0-9a-f]{40} ]] || grep -qF "${r##*/} " <<<"$list" || rm -f "$r"
  done
}

# ahead has the new release's files and its image on the disk while the one
# before still runs: what cannot be had stops nothing, and comes another night.
ahead() {
  local image before=$dir
  [ ! -d "$dir.old" ] || before=$dir.old
  [ -d "$before" ] || return 0
  # Nothing runs: the cell was removed and comes back to its data (E-1430).
  command -v k3s >/dev/null || return 0
  (
    load "$new" "$before"
    image=$(cat "$new/IMAGE")
    # A k3s that does not answer says nothing about the image: the update may
    # be what brings it back.
    if [ -z "${OPERATOR_IMAGE:-}" ] && k3s crictl version >/dev/null 2>&1 && ! k3s crictl inspecti -q "$image" >/dev/null 2>&1; then
      k3s crictl pull --pull-timeout 30m "$image" >/dev/null || fail "could not pull ${image%@*}"
    fi
    # One that did not finish goes on without: it is worse to stay there.
  ) || [ -d "$dir.old" ]
}

# update puts the release in $new in $dir and runs its installer, which ends
# well only once the cell is healthy. Until then the release before waits in
# $dir.old; when the new one fails, it goes back in and its installer runs
# again (E-180).
update() {
  local rc=0 back
  # On the disk before it takes its place: a power cut right after the swap
  # would else leave a release of empty files (E-1052).
  sync -f "$new"
  # $dir is never gone for good: a failed step brings the release before back.
  trap 'rm -rf "$new" "$new.gone"; [ -d "$dir" ] || [ ! -d "$dir.old" ] || mv "$dir.old" "$dir"' EXIT
  # An update that did not finish left the release before it in $dir.old:
  # that stays the way back, the unfinished one goes.
  if [ -d "$dir.old" ]; then
    [ ! -d "$dir" ] || mv "$dir" "$new.gone"
    # Going back to it by hand: with the settings it ran with, kept in $dir.old
    # until it is healthy.
    [ "$(cat "$dir.old/VERSION" 2>/dev/null)" != "$version" ] || [ ! -f "$dir.old/.install.env" ] ||
      cp -p "$dir.old/.install.env" "$settings"
  elif [ -d "$dir" ]; then
    mv "$dir" "$dir.old"
    # The installer's saved settings go back with it.
    [ ! -f "$settings" ] || cp -p "$settings" "$dir.old/.install.env"
  fi
  mv "$new" "$dir"
  rm -rf "$new.gone"
  # A closed SSH session or output pipe must not stop this script before it
  # can go back: HUP is ignored, PIPE only caught (the installer keeps its own).
  trap '' HUP
  trap : PIPE
  # Nor does a broken line, which takes nothing any more (ui_open in ui.sh).
  if [ -t 1 ] && { exec >/proc/self/fd/1; } 2>/dev/null; then
    LC_ALL=C perl -MFcntl -e 'fcntl(STDOUT, F_SETFL, O_WRONLY | O_NONBLOCK)' || true
    [ ! -t 2 ] || exec 2>&1
  fi
  run_install || rc=$?
  if [ "$rc" -eq 0 ]; then
    rm -rf "$dir.old"
    # Its programs run now, only what every run applies again stays.
    # What fails there is no news to a program: the cell is ready.
    (unset CELL_JSON; load "$dir" "$dir") 2>/dev/null || true
    exit 0
  fi
  # Stopped by a person (Ctrl-C, or the pkill the lock's error names): no
  # failure, the next run goes on from $dir.old. A first install, or a rerun
  # of the same release, has no other way back.
  case $rc in 130 | 143) exit "$rc" ;; esac
  back=$(cat "$dir.old/VERSION" 2>/dev/null) || back="the release before"
  [ -d "$dir.old" ] && [ "$back" != "$version" ] || exit "$rc"
  # Why, for update.sh: going back writes its own result over it (E-750).
  cp -p "$result" "${result%.json}-failed.json" 2>/dev/null || true
  say "the update to $version failed: going back to $back"
  # Output that went away (a closed SSH session) would stop the installer at
  # its first line; its log gets everything anyway.
  if ! { printf '\n' 2>/dev/null && printf '\n' >&2 2>/dev/null; }; then exec >/dev/null 2>&1; fi
  mv "$dir" "$new"
  mv "$dir.old" "$dir"
  rm -rf "$new"
  # It runs as a plain update, with the settings it ran with, not this run's
  # (a rejected backup target, say), and the image of its release.
  [ ! -f "$dir/.install.env" ] || mv "$dir/.install.env" "$settings"
  (unset "${!CELL_@}" OPERATOR_IMAGE OPERATOR_IMAGE_TAR; run_install) || {
    say "error: the update to $version failed, and going back to $back failed too; $dir holds $back (log: $log)"
    exit 1
  }
  say "error: the update to $version failed; the cell runs $back again (log: $log)"
  exit 1
}

# Piped into bash, stdin is this script: the installer asks on the terminal,
# when this is its foreground job.
run_install() { if on_terminal; then "$dir/deploy/install.sh" </dev/tty; else "$dir/deploy/install.sh"; fi; }
# say tells the terminal, while it is there, and the installer's log, which is
# root's own file, never a link (as the installer checks).
say() {
  printf '\n  %s\n\n' "$*" >&2 2>/dev/null || true
  [ -L "$log" ] || printf '%s get.sh: %s\n' "$(date -u +%FT%TZ)" "$*" 2>/dev/null >>"$log" || true
}

[ "$(id -u)" -eq 0 ] || fail "run as root"
cell_own
# For a program only its JSON is output; what a person reads goes beside it.
if [ -n "${CELL_JSON:-}" ]; then exec 7>&1 1>&2; export CELL_JSON=7; fi
[ -z "${CELL_ON:-}" ] || cell_stop 2 "The settings name another server (CELL_ON), but only root can read them. Make the file yours, or name the server with --on." \
  "Die Einstellungen nennen einen anderen Server (CELL_ON), aber nur root kann sie lesen. Mach die Datei zu deiner, oder nenne den Server mit --on."
for c in curl tar flock; do command -v "$c" >/dev/null || fail "$c is missing (apt-get install $c)"; done
[ ! -d "$dir/.git" ] || fail "$dir is a git clone: run deploy/install.sh there"
# One run at a time, from before the release in $dir is replaced to the end
# of the installer and of going back; the installer keeps this lock (fd 8).
exec 8>/run/cell-install.lock
# Whoever comes back to one that runs, after a closed window or a broken
# connection, sees it go on.
if ! flock -n 8; then
  if [ ! -x "$dir/deploy/watch.sh" ]; then [ -z "${CELL_ATTACH:-}" ] || flock -w 900 8 || true
  elif on_terminal; then
    rc=0
    "$dir/deploy/watch.sh" 8>&- </dev/tty || rc=$?
    [ "$rc" = 75 ] || exit "$rc"
    # It waits for an answer, in a window that may be gone: this one takes over,
    # with the domain that one knew.
    view=$(cat /run/cell-install.view 2>/dev/null) || view=""
    if [[ $view =~ ^/run/cell-step\.[A-Za-z0-9]+/step$ ]] && { read -r pid; read -r domain; } 2>/dev/null <"$view.asks"; then
      [ -z "$domain" ] || [ -n "$(cell_set CELL_DOMAIN)" ] || export CELL_DOMAIN=$domain
      [[ ! $pid =~ ^[0-9]+$ ]] || ! grep -qz 'deploy/install\.sh' "/proc/$pid/cmdline" 2>/dev/null || kill "$pid" 2>/dev/null || true
      # Its end came without a chance to tidy up.
      ! flock -w 20 8 || [ ! -O "${view%/*}" ] || rm -rf "${view%/*}"
    fi
    flock -w 20 8 || true
  elif [ -n "${CELL_ATTACH:-}${CELL_JSON:-}" ]; then exec "$dir/deploy/watch.sh" 8>&- </dev/null; fi
fi
# The connection broke, and the run it belonged to came to its end meanwhile:
# show that, and do not begin anew.
if [ -n "${CELL_RUN:-}" ] && [ "$(cat /run/cell-install.ended 2>/dev/null)" = "$CELL_RUN" ] && [ -x "$dir/deploy/watch.sh" ] && flock -n 8; then
  flock -u 8
  if on_terminal; then exec "$dir/deploy/watch.sh" 8>&- </dev/tty; else exec "$dir/deploy/watch.sh" 8>&- </dev/null; fi
fi
flock -n 8 || fail "another installation is running: follow it with sudo tail -f /var/log/cell-install.log, or stop it with sudo pkill -f 'deploy/(install|bootstrap).sh' and run again"

# Nobody to ask: what is missing is said before anything is downloaded.
if ! on_terminal && [ ! -f "$settings" ] && [ ! -f /etc/cell/names.env ] && [ ! -f /etc/cell/recovery.env ] && ! cell_known; then
  cell_stop 2 "The domain is missing. Name it with --domain cell.example.com, or as CELL_DOMAIN in the environment or the file of --settings. Nothing was changed." \
    "Die Domain fehlt. Nenne sie mit --domain cloud.example.com, oder als CELL_DOMAIN in der Umgebung oder der Datei von --settings. Es wurde nichts geändert."
fi

# The installer has the terminal in a moment; until then nobody looks at an
# empty one.
if [ -t 1 ] && [ "${TERM:-dumb}" != dumb ]; then
  case ${LC_ALL:-${LC_MESSAGES:-${LANG:-}}} in de | de[_.@-]*) printf '  Wird geladen …' ;; *) printf '  Loading …' ;; esac
  loaded() { printf '\r\033[K'; }
else
  loaded() { :; }
fi
version=$(pick) || exit 1
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]] || fail "no release found (got \"$version\"); set CELL_VERSION=v<x.y.z>"

new=$(mktemp -d "$dir.XXXXXX")
dl=$(mktemp -d)
trap 'rm -rf "$new" "$dl"' EXIT
bring "$version" "$dl" "$new"
echo "$version" >"$new/VERSION"
chmod 755 "$new"
ahead || exit 1
loaded
update
}

# on_terminal: this is the terminal's foreground job (in the background,
# reading the terminal would stop it for good), and may ask there.
on_terminal() {
  local fg
  [ -z "${CELL_NO_INPUT:-}" ] || return 1
  fg=$(ps -o pgid=,tpgid= -p $$ 2>/dev/null | awk '{print ($1 == $2)}') || fg=0
  [ "$fg" = 1 ] && { true </dev/tty; } 2>/dev/null
}

# From here to the end also runs on a Mac, whose bash is 3.2.
# cell_say <English> <German> prints the one the terminal is set to.
cell_say() { case ${LC_ALL:-${LC_MESSAGES:-${LANG:-}}} in de | de[_.@-]*) printf '%s' "$2" ;; *) printf '%s' "$1" ;; esac; }
# cell_stop <code> <English> <German> ends it before anything changed: 2 for what
# fails again until somebody changes it, 1 for what can work later.
cell_stop() {
  if [ -t 2 ]; then { echo; cell_say "$2" "$3" | fold -s -w 74 | sed 's/^/  /'; printf '\n\n'; } >&2
  else printf '\n  error: %s\n\n' "$(cell_say "$2" "$3")" >&2; fi
  cell_json "$([ "$1" = 2 ] && echo false || echo true)" "$(cell_say "$2" "$3")"
  exit "$1"
}
# cell_json <retry> <text> says a failure to a program (E-1871), in the form of
# the installer's own (report in deploy/ui.sh).
cell_json() {
  [ -n "${CELL_JSON:-}" ] || return 0
  printf '{"state": "failed", "error": "%s", "retry": %s}\n' "$(printf '%s' "$2" | tr '\n\t' '  ' | tr -d '\000-\037' | sed 's/["\\]/\\&/g')" "$1" >&"$CELL_JSON"
}

cell_usage() {
  cell_say 'Installs Eigen on this machine or on another one, or updates it.

  curl -fsSL https://get.eigen-platform.com | bash
  curl -fsSL https://get.eigen-platform.com | bash -s -- --on root@203.0.113.7

  --on <user@server>     the server it goes on, over SSH; without it, this machine
  --domain <domain>      the domain, such as cell.example.com
  --settings <file>      a file with settings, one KEY=VALUE per line
  --version <v1.2.3>     a certain release instead of the latest
  --no-input             ask nothing; stop and say what is missing
  --json                 for programs: every step and the result as JSON, one
                         object per line, the last one the result; asks nothing

  With --on:
  --port <port>          the port of SSH
  --identity <file>      the SSH key; without it, those SSH finds, or a password
  --fingerprint <SHA256:...>  the server'"'"'s fingerprint, when nobody can confirm it

  Every setting has a name in the file and the environment too: CELL_ON,
  CELL_DOMAIN, CELL_SSH_PORT, CELL_SSH_KEY, CELL_SSH_FINGERPRINT, CELL_NO_INPUT=1,
  CELL_JSON=1.
  Passwords go only there (CELL_SSH_PASSWORD), never on the command line.

  Ends with 0 when it is ready, 2 when something is missing or wrong, 1 when
  the same command can work later.

  All settings: https://github.com/eigen-hq/eigen-platform/blob/main/docs/installation.md#settings' \
'Installiert Eigen auf diesem Rechner oder einem anderen Server, oder aktualisiert es.

  curl -fsSL https://get.eigen-platform.com | bash
  curl -fsSL https://get.eigen-platform.com | bash -s -- --on root@203.0.113.7

  --on <nutzer@server>   der Server, auf den es kommt, über SSH; sonst dieser Rechner
  --domain <domain>      die Domain, zum Beispiel cloud.example.com
  --settings <datei>     eine Datei mit Einstellungen, je Zeile KEY=VALUE
  --version <v1.2.3>     ein bestimmtes Release statt des neuesten
  --no-input             nichts fragen; abbrechen und sagen, was fehlt
  --json                 für Programme: jeder Schritt und das Ergebnis als JSON,
                         je Zeile ein Objekt, zuletzt das Ergebnis; fragt nichts

  Mit --on:
  --port <port>          der Port von SSH
  --identity <datei>     der SSH-Schlüssel; sonst die, die SSH findet, oder ein Passwort
  --fingerprint <SHA256:...>  der Fingerabdruck des Servers, wenn ihn niemand bestätigen kann

  Jede Einstellung geht auch in der Datei und als Umgebungsvariable: CELL_ON,
  CELL_DOMAIN, CELL_SSH_PORT, CELL_SSH_KEY, CELL_SSH_FINGERPRINT, CELL_NO_INPUT=1,
  CELL_JSON=1.
  Passwörter stehen nur dort (CELL_SSH_PASSWORD), nie in der Befehlszeile.

  Endet mit 0, wenn alles läuft, mit 2, wenn etwas fehlt oder falsch ist, mit 1,
  wenn derselbe Befehl später klappen kann.

  Alle Einstellungen: https://github.com/eigen-hq/eigen-platform/blob/main/docs/installation.md#settings'
  echo
}

# cell_args turns what stands behind the command into the settings of the same name.
cell_args() {
  local key value
  # Before all others: what is wrong with those is said in it too.
  case " $* " in *" --json "*) CELL_JSON=1 ;; esac
  [ -z "${CELL_JSON:-}" ] || export CELL_JSON=1 CELL_NO_INPUT=1
  while [ $# -gt 0 ]; do
    case ${1%%=*} in
      -h | --help) cell_usage; exit 0 ;;
      --no-input) export CELL_NO_INPUT=1; shift; continue ;;
      --json) shift; continue ;;
      --on) key=CELL_ON ;;
      --domain) key=CELL_DOMAIN ;;
      --settings) key=CELL_SETTINGS_FILE ;;
      --version) key=CELL_VERSION ;;
      --port) key=CELL_SSH_PORT ;;
      --identity) key=CELL_SSH_KEY ;;
      --fingerprint) key=CELL_SSH_FINGERPRINT ;;
      *) cell_stop 2 "There is no ${1%%=*}. All there is: --help" "${1%%=*} gibt es nicht. Alles, was es gibt: --help" ;;
    esac
    case $1 in
      *=*) value=${1#*=}; shift ;;
      *)
        case ${2:-} in '' | --*) cell_stop 2 "$1 needs a value. See --help" "Zu $1 fehlt der Wert. Siehe --help" ;; esac
        value=$2; shift 2 ;;
    esac
    export "$key=$value"
  done
}

# cell_set <name> prints a setting of this run: the environment's, or the file's.
cell_set() {
  local v=${!1:-}
  if [ -z "$v" ] && [ -n "${CELL_SETTINGS_FILE:-}" ] && [ -r "$CELL_SETTINGS_FILE" ]; then
    v=$(sed -n "s/^$1=//p" "$CELL_SETTINGS_FILE" | tail -n 1 | tr -d '\r')
    # One pair of quotes around it, as the installer reads it.
    case $v in \"*\" | \'*\') v=${v#?} v=${v%?} ;; esac
  fi
  printf '%s' "$v"
}
# cell_known tells whether the settings say which cell to install: by its name,
# by the code of a lost one, or by its backups, which name it (E-1786).
cell_known() {
  [ -n "$(cell_set CELL_DOMAIN)$(cell_set CELL_NAME)$(cell_set CELL_NAMES_LABEL)$(cell_set CELL_RECOVERY_CODE)" ] || [ "$(cell_set CELL_MOVE_IN)" = backups ]
}

# cell_own takes the settings that are this script's own from the file.
cell_own() {
  local v
  for v in CELL_ON CELL_VERSION CELL_NO_INPUT CELL_JSON CELL_SSH_PORT CELL_SSH_KEY CELL_SSH_FINGERPRINT CELL_SSH_PASSWORD; do
    [ -n "${!v:-}" ] || [ -z "$(cell_set "$v")" ] || export "$v=$(cell_set "$v")"
  done
  [ -z "${CELL_JSON:-}" ] || export CELL_JSON=1 CELL_NO_INPUT=1
}

# cell_ask <text> reads an answer at the terminal into $answer. Without a line
# (Ctrl-D) it is over.
cell_ask() {
  answer=""
  printf '\n' >/dev/tty
  IFS= read -rep "  > " answer </dev/tty 2>/dev/tty || { printf '\n' >/dev/tty; exit 130; }
  answer=$(printf '%s' "$answer" | tr -d '[:space:]')
}

# cell_elsewhere tells whether whoever sits here may mean another machine: a Mac,
# Windows, or a Linux with a desktop. On a server nobody is asked.
cell_elsewhere() {
  [ ! -e /etc/cell/install.env ] || return 1
  case $(uname -sr) in Linux*[Mm]icrosoft*) return 0 ;; Linux*) ;; *) return 0 ;; esac
  # Not by systemd's default target: that is the graphical one on servers too.
  [ -z "${SSH_CONNECTION:-}" ] && [ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ]
}

# cell_host_key <fingerprint> passes on only the server's key with it: a yes to
# one fingerprint is none to the other keys that came with it.
cell_host_key() {
  local line
  while IFS= read -r line; do
    [ "$(printf '%s\n' "$line" | ssh-keygen -lf - 2>/dev/null | awk '{print $2}')" != "$1" ] || printf '%s\n' "$line"
  done
}

# cell_remote <server> installs over SSH (E-1871), with the ssh of this machine:
# its keys, its agent, its ~/.ssh/config and its question for a password. There
# the same script runs, at this terminal. The connection may break: there it goes
# on, and this comes back to it.
cell_remote() {
  local on=$1 port key print tmp host known name keys prints out rc=0 tries=0 there cmd v run term secret=""
  local opts
  # A Mac's terminal says LC_CTYPE=UTF-8 and ssh passes it on: Linux knows no
  # such language, and what runs there complains (perl, for one).
  [ "${LC_CTYPE:-}" != UTF-8 ] || unset LC_CTYPE
  command -v ssh >/dev/null || cell_stop 2 "ssh is missing on this machine." "Auf diesem Rechner fehlt ssh."
  port=$(cell_set CELL_SSH_PORT) key=$(cell_set CELL_SSH_KEY) print=$(cell_set CELL_SSH_FINGERPRINT)
  # root@server:2222, but not an IPv6 address
  if [ -z "$port" ] && [[ $on =~ ^([^:]+):([0-9]+)$ ]]; then on=${BASH_REMATCH[1]} port=${BASH_REMATCH[2]}; fi
  [[ $on =~ ^([A-Za-z0-9_][A-Za-z0-9._-]*@)?[A-Za-z0-9:][A-Za-z0-9.:%_-]*$ ]] ||
    cell_stop 2 "$on is no server. It looks like root@203.0.113.7." "$on ist kein Server. So sieht er aus: root@203.0.113.7."
  [[ $port =~ ^[0-9]*$ ]] || cell_stop 2 "$port is no port." "$port ist kein Port."
  tmp=$(mktemp -d /tmp/cell-get.XXXXXX)
  # The terminal by its own name: ssh on a Mac shows what comes through /dev/tty
  # but never hears what is typed there.
  term=/dev/$(ps -o tty= -p $$ 2>/dev/null | tr -d '[:space:]') || term=""
  [ -c "$term" ] && [ -r "$term" ] || term=/dev/tty
  opts=(-o ConnectTimeout=20 -o ServerAliveInterval=15 -o ServerAliveCountMax=4)
  [ -z "$port" ] || opts+=(-p "$port")
  if [ -n "$key" ]; then
    case $key in '~/'*) key=$HOME/${key#??} ;; esac
    [ -r "$key" ] || { rm -rf "$tmp"; cell_stop 2 "The SSH key $key cannot be read." "Der SSH-Schlüssel $key lässt sich nicht lesen."; }
    opts+=(-i "$key" -o IdentitiesOnly=yes)
  fi
  # Without a user it is root, which a new server has, unless ~/.ssh/config says.
  out=$(ssh -G "${opts[@]}" "$on" 2>/dev/null) || out=""
  case $on in *@*) ;; *) [ "$(awk '$1 == "user" {print $2}' <<<"$out")" != "$(id -un)" ] || on=root@$on ;; esac
  host=$(awk '$1 == "hostname" {print $2}' <<<"$out") port=$(awk '$1 == "port" {print $2}' <<<"$out")
  host=${host:-${on#*@}} port=${port:-22}
  # One connection for all of it, so a password is asked for once. Git's ssh on
  # Windows cannot do that.
  case $(uname) in MINGW* | MSYS* | CYGWIN*) ;; *) opts+=(-o ControlMaster=auto -o "ControlPath=$tmp/s" -o ControlPersist=60) ;; esac
  # shellcheck disable=SC2064 # the folder of this run
  trap "ssh -o 'ControlPath=$tmp/s' -O exit x >/dev/null 2>&1 || true; rm -rf '$tmp'" EXIT
  secret=$(cell_set CELL_SSH_PASSWORD)
  if [ -n "$secret" ]; then
    # ssh asks this instead of the terminal; the password stays in the environment.
    printf '#!/bin/sh\nprintf "%%s\\n" "$CELL_SSH_ANSWER"\n' >"$tmp/ask"
    chmod 700 "$tmp/ask"
    export CELL_SSH_ANSWER=$secret SSH_ASKPASS=$tmp/ask SSH_ASKPASS_REQUIRE=force DISPLAY=${DISPLAY:-:0}
    opts+=(-o NumberOfPasswordPrompts=1)
  elif ! on_terminal; then opts+=(-o BatchMode=yes); fi

  # Is it the right server? A known one ssh checks by itself.
  name=$host
  [ "$port" = 22 ] || name="[$host]:$port"
  known="" keys="" there=""
  ! awk '$1 == "proxyjump" || $1 == "proxycommand" {found = 1} END {exit !found}' <<<"$out" || there=1
  if [ -z "$print" ]; then
    if ssh-keygen -F "$name" >/dev/null 2>&1 || ssh-keygen -F "$name" -f /etc/ssh/ssh_known_hosts >/dev/null 2>&1; then known=1; fi
  fi
  if [ -z "$known" ]; then
    if [ -n "$there" ]; then
      # Only ssh gets through the machine in between: it notes the key it meets.
      ssh "${opts[@]}" -o ControlMaster=no -o ControlPath=none -o "UserKnownHostsFile=$tmp/met" -o GlobalKnownHostsFile=/dev/null \
        -o StrictHostKeyChecking=accept-new -o HashKnownHosts=no -o PreferredAuthentications=none "$on" true >/dev/null 2>&1 </dev/null || true
      keys=$(cat "$tmp/met" 2>/dev/null) || keys=""
    else keys=$(ssh-keyscan -T 15 -p "$port" "$host" 2>/dev/null | grep -v '^#') || keys=""; fi
    [ -n "$keys" ] || cell_stop 1 "$host does not answer on port $port. Is the address right, and is the server on? A firewall has to let SSH in." \
      "$host antwortet nicht auf Port $port. Stimmt die Adresse, und ist der Server an? Eine Firewall muss SSH durchlassen."
    : >"$tmp/known"
    prints=""
    while IFS= read -r v; do
      cmd=$(printf '%s\n' "$v" | ssh-keygen -lf - 2>/dev/null | awk '{print $2}') || continue
      case $v in *ssh-ed25519*) prints="$cmd $prints" ;; *) prints="$prints $cmd" ;; esac
      [ -n "$print" ] && [ "$print" != "$cmd" ] || printf '%s\n' "$v" >>"$tmp/known"
    done <<<"$keys"
    prints=$(awk '{print $1}' <<<"$prints")
    if [ -n "$print" ]; then
      [ -s "$tmp/known" ] || cell_stop 2 "$host has another fingerprint: $prints. Is it the right server?" "$host hat einen anderen Fingerabdruck: $prints. Ist es der richtige Server?"
      opts+=(-o "UserKnownHostsFile=$tmp/known" -o GlobalKnownHostsFile=/dev/null)
    elif on_terminal; then
      {
        printf '\n  %s\n\n    %s\n\n' "$(cell_say "You connect to this server for the first time. Its fingerprint:" "Du verbindest dich zum ersten Mal mit diesem Server. Sein Fingerabdruck:")" "$prints"
        printf '  %s\n' "$(cell_say "Your hoster shows it with the server. Connect? (y/n)" "Dein Hoster zeigt ihn beim Server an. Verbinden? (j/n)")"
      } >/dev/tty
      cell_ask
      case $answer in [YyJj]*) ;; *) cell_stop 2 "Not connected. Nothing was changed." "Nicht verbunden. Es wurde nichts geändert." ;; esac
      mkdir -p "$HOME/.ssh" && chmod 700 "$HOME/.ssh"
      # A last line without an end would swallow the new one.
      [ ! -s "$HOME/.ssh/known_hosts" ] || [ -z "$(tail -c 1 "$HOME/.ssh/known_hosts")" ] || echo >>"$HOME/.ssh/known_hosts"
      cell_host_key "$prints" <"$tmp/known" >>"$HOME/.ssh/known_hosts"
    else
      # Everything missing at once, not one per run.
      v=""
      cell_known ||
        v=$(cell_say " For a new installation the domain is missing too: --domain cell.example.com, or CELL_DOMAIN." " Für eine neue Installation fehlt auch die Domain: --domain cloud.example.com, oder CELL_DOMAIN.")
      cell_stop 2 "$host is new to this machine, and nobody is here to confirm it. Its fingerprint is $prints. If your hoster shows the same, add --fingerprint $prints, or CELL_SSH_FINGERPRINT.$v" \
        "$host ist diesem Rechner neu, und niemand ist hier, um ihn zu bestätigen. Sein Fingerabdruck ist $prints. Zeigt dein Hoster denselben, ergänze --fingerprint $prints, oder CELL_SSH_FINGERPRINT.$v"
    fi
  fi
  opts+=(-o StrictHostKeyChecking=yes)

  if on_terminal && [ -z "$secret" ]; then printf '\n' >/dev/tty; fi
  # In. A new server may want another password first, which only a person can give.
  for v in 1 2; do
    rc=0
    out=$(ssh "${opts[@]}" "$on" 'uname -s; id -u' 2>&1 </dev/null) || rc=$?
    # What a server says that lets one in is its own business.
    [ "$rc" != 0 ] || break
    case $out in
      *"IDENTIFICATION HAS CHANGED"*) cell_stop 2 "$host has another fingerprint than last time. Set up anew? Then run this and try again: ssh-keygen -R '$name'" \
        "$host hat einen anderen Fingerabdruck als beim letzten Mal. Neu aufgesetzt? Dann führe das aus und versuche es noch einmal: ssh-keygen -R '$name'" ;;
      *"assword change required"* | *"assword has expired"* | *"change your password"*)
        [ "$v" = 1 ] && [ -z "$secret" ] && on_terminal ||
          cell_stop 2 "The server wants a new password first. Sign in once: ssh $on" "Der Server will zuerst ein neues Passwort. Melde dich einmal an: ssh $on"
        printf '\n  %s\n\n' "$(cell_say "The server wants a password of your own first." "Der Server will zuerst ein eigenes Passwort von dir.")"
        ssh -tt "${opts[@]}" "$on" true <"$term" || true
        ssh "${opts[@]}" -O exit "$on" >/dev/null 2>&1 || true
        continue ;;
      *"Permission denied"* | *"Too many authentication"*) cell_stop 2 "$host does not let $on in. Check the user and the password, or name your key with --identity." \
        "$host lässt $on nicht hinein. Prüfe Benutzer und Passwort, oder nenne deinen Schlüssel mit --identity." ;;
    esac
    cell_stop 1 "No connection to $on: $(tail -n 1 <<<"$out")" "Keine Verbindung zu $on: $(tail -n 1 <<<"$out")"
  done
  case $out in *Linux*) ;; *) cell_stop 2 "$host runs no Linux. Eigen needs Ubuntu 24.04." "Auf $host läuft kein Linux. Eigen braucht Ubuntu 24.04." ;; esac
  if ! on_terminal && [ "$(tail -n 1 <<<"$out")" != 0 ]; then
    ssh "${opts[@]}" "$on" 'sudo -n true' >/dev/null 2>&1 </dev/null ||
      cell_stop 2 "$on needs a password for sudo, and nobody is here to type it. Use root, or allow sudo without one." \
        "$on braucht für sudo ein Passwort, und niemand ist hier, um es einzugeben. Nimm root, oder erlaube sudo ohne."
  fi
  if [ -t 1 ]; then printf '\n  \033[32m✓\033[0m  %-30s %s\n' "$(cell_say Connected Verbunden)" "$on"; else printf '  - %s %s\n' "$(cell_say "Connected to" "Verbunden mit")" "$on"; fi >&"$([ -n "${CELL_JSON:-}" ] && echo 2 || echo 1)"

  # The settings go along in a file only that user can read, never on a command
  # line. This run's come before the file's.
  local mine=" CELL_ON CELL_SSH_PORT CELL_SSH_KEY CELL_SSH_FINGERPRINT CELL_SSH_PASSWORD CELL_SSH_ANSWER CELL_SETTINGS_FILE CELL_VERSION CELL_NO_INPUT CELL_JSON " has=" "
  : >"$tmp/settings"
  while IFS= read -r v; do
    if [ -z "$v" ]; then continue; fi
    case $mine in *" $v "*) continue ;; esac
    [ -n "${!v}" ] || continue
    case ${!v} in *$'\n'*) cell_stop 2 "$v has more than one line." "$v hat mehr als eine Zeile." ;; esac
    printf '%s="%s"\n' "$v" "${!v}" >>"$tmp/settings"
    has="$has$v "
  done <<<"$(compgen -e | grep '^CELL_' || true)"
  if [ -n "${CELL_SETTINGS_FILE:-}" ]; then
    while IFS= read -r v || [ -n "$v" ]; do
      case "$mine$has" in *" ${v%%=*} "*) ;; *) printf '%s\n' "$v" >>"$tmp/settings" ;; esac
    done <"$CELL_SETTINGS_FILE"
  fi
  run=$(date +%s)-$$-$RANDOM
  while :; do
    rc=0
    there=$(ssh "${opts[@]}" "$on" 'umask 077; mkdir -p .cell-get && cd .cell-get && cat >get.sh && pwd' < <(
      printf '#!/usr/bin/env bash\nset -euo pipefail\n'
      declare -f cell_get on_terminal cell_say cell_stop cell_json cell_set cell_own cell_here
      printf 'cell_here\n')) || rc=$?
    if [ "$rc" = 0 ]; then
      cmd="CELL_FROM=ssh CELL_ATTACH=1 CELL_RUN=$run"
      if [ -s "$tmp/settings" ]; then
        # A run before gave its copy to root: a new one takes its place.
        ssh "${opts[@]}" "$on" 'umask 077; rm -f .cell-get/settings; cat >.cell-get/settings' <"$tmp/settings" || rc=$?
        cmd="$cmd CELL_SETTINGS_FILE=$(printf %q "$there/settings")"
      fi
      for v in LANG LC_ALL LC_MESSAGES NO_COLOR CELL_VERSION CELL_NO_INPUT CELL_JSON; do
        [ -z "${!v:-}" ] || cmd="$cmd $v=$(printf %q "${!v}")"
      done
      [ -z "$(cell_set CELL_VERSION)" ] || cmd="$cmd CELL_VERSION=$(printf %q "$(cell_set CELL_VERSION)")"
      cmd="env $cmd bash $(printf %q "$there/get.sh")"
    fi
    if [ "$rc" != 0 ]; then :
    elif on_terminal && [ -t 1 ]; then ssh -q -tt "${opts[@]}" "$on" "$cmd" <"$term" || rc=$?
    else ssh "${opts[@]}" "$on" "$cmd" </dev/null || rc=$?; fi
    # 255 is ssh's own: the connection is gone, and there it goes on.
    [ "$rc" = 255 ] && [ "$tries" -lt 20 ] || break
    tries=$((tries + 1))
    [ "$tries" -gt 1 ] || printf '%s\n\n  %s\n' "$([ ! -t 2 ] || printf '\033[?25h')" "$(cell_say "The connection broke. On the server it goes on. Connecting again ..." "Verbindung unterbrochen. Auf dem Server läuft es weiter. Verbindet neu ...")" >&2
    ssh "${opts[@]}" -O exit "$on" >/dev/null 2>&1 || true
    sleep $((tries < 6 ? tries * 2 : 15))
  done
  if [ "$rc" = 255 ]; then
    cell_stop 1 "No connection to $on. The same command goes on once there is one." "Keine Verbindung zu $on. Derselbe Befehl macht weiter, sobald es wieder eine gibt."
  fi
  ssh "${opts[@]}" "$on" 'rm -rf .cell-get' >/dev/null 2>&1 </dev/null || true
  exit "$rc"
}

# cell_here installs on this machine, as root.
cell_here() {
  local keep run
  [ "$(id -u)" -ne 0 ] || { cell_get; return; }
  command -v sudo >/dev/null || cell_stop 2 "Run this as root: this machine has no sudo." "Führe das als root aus: Auf diesem Rechner fehlt sudo."
  # Nobody is here to type its password.
  [ -z "${CELL_NO_INPUT:-}" ] || sudo -n true 2>/dev/null || cell_stop 2 "sudo needs a password here, and nobody is asked for it. Run this as root, or allow sudo without one." \
    "sudo braucht hier ein Passwort, und niemand wird danach gefragt. Führe das als root aus, oder erlaube sudo ohne."
  # Only root's own file may hold settings (settings_file).
  if [ "${CELL_FROM:-}" = ssh ] && [ -n "${CELL_SETTINGS_FILE:-}" ]; then sudo chown 0:0 "$CELL_SETTINGS_FILE" && sudo chmod 600 "$CELL_SETTINGS_FILE"; fi
  # sudo drops the environment: the settings go along by name.
  keep=$(compgen -e | grep -E '^(CELL_[A-Z0-9_]+|NO_COLOR|LANG|LC_ALL|LC_MESSAGES)$' | paste -sd, -) || keep=
  run=(sudo -p "$(printf '\n  %s ' "$(cell_say "Password of %u:" "Passwort von %u:")")" ${keep:+--preserve-env=$keep} bash -c "set -euo pipefail; $(declare -f cell_get on_terminal cell_say cell_stop cell_json cell_set cell_own); cell_get")
  # As what it prints to, where that is the terminal: sudo takes /dev/tty for
  # another one and keeps the command in the background (1.9.15, Ubuntu 24.04),
  # so the installer would show no progress and could not ask.
  if on_terminal; then
    if [ -t 1 ]; then exec "${run[@]}" <&1; else exec "${run[@]}" </dev/tty; fi
  fi
  exec "${run[@]}" </dev/null
}

cell_main() {
  local on answer=""
  cell_args "$@"
  if [ -n "${CELL_SETTINGS_FILE:-}" ] && [ ! -r "$CELL_SETTINGS_FILE" ] && [ -n "${CELL_ON:-}" ]; then
    cell_stop 2 "The settings file $CELL_SETTINGS_FILE cannot be read." "Die Datei $CELL_SETTINGS_FILE lässt sich nicht lesen."
  fi
  cell_own
  on=${CELL_ON:-}
  if [ -z "$on" ] && on_terminal && cell_elsewhere; then
    {
      printf '\n  \033[1m%s\033[0m\n\n' "$(cell_say "Where should Eigen run?" "Wo soll Eigen laufen?")"
      printf '  %s\n' "$(cell_say "The address of your server, as for SSH, such as root@203.0.113.7" "Die Adresse deines Servers, wie bei SSH, zum Beispiel root@203.0.113.7")"
      [ "$(uname)" != Linux ] || printf '  %s\n' "$(cell_say "Enter: this computer" "Enter: dieser Rechner")"
    } >/dev/tty
    while cell_ask && [ -z "$answer" ] && [ "$(uname)" != Linux ]; do :; done
    on=$answer
  fi
  if [ -n "$on" ]; then cell_remote "$on"; fi
  [ "$(uname)" = Linux ] || cell_stop 2 "Eigen runs on a Linux server. Name yours: --on root@203.0.113.7, or CELL_ON in the settings." \
    "Eigen läuft auf einem Linux-Server. Nenne deinen: --on root@203.0.113.7, oder CELL_ON in den Einstellungen."
  cell_here
}
cell_main "$@"
}
