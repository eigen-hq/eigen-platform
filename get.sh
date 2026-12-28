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
fail() { printf '\n  error: %s\n\n' "$*" >&2; exit 1; }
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
  run_install || rc=$?
  if [ "$rc" -eq 0 ]; then
    rm -rf "$dir.old"
    # Its programs run now, only what every run applies again stays.
    (load "$dir" "$dir") 2>/dev/null || true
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
for c in curl tar flock; do command -v "$c" >/dev/null || fail "$c is missing (apt-get install $c)"; done
[ ! -d "$dir/.git" ] || fail "$dir is a git clone: run deploy/install.sh there"
# One run at a time, from before the release in $dir is replaced to the end
# of the installer and of going back; the installer keeps this lock (fd 8).
exec 8>/run/cell-install.lock
flock -n 8 || fail "another installation is running: follow it with sudo tail -f /var/log/cell-install.log, or stop it with sudo pkill -f 'deploy/(install|bootstrap).sh' and run again"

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
# reading the terminal would stop it for good).
on_terminal() {
  local fg
  fg=$(ps -o pgid=,tpgid= -p $$ 2>/dev/null | awk '{print ($1 == $2)}') || fg=0
  [ "$fg" = 1 ] && { true </dev/tty; } 2>/dev/null
}

if [ "$(id -u)" -ne 0 ]; then
  command -v sudo >/dev/null || { printf '\n  error: run this as root (sudo is missing)\n\n' >&2; exit 1; }
  # sudo drops the environment: the settings go along by name.
  keep=$(compgen -e | grep -E '^(CELL_[A-Z0-9_]+|NO_COLOR|LANG|LC_ALL|LC_MESSAGES)$' | paste -sd, -) || keep=
  run=(sudo ${keep:+--preserve-env=$keep} bash -c "set -euo pipefail; $(declare -f cell_get on_terminal); cell_get")
  # As what it prints to, where that is the terminal: sudo takes /dev/tty for
  # another one and keeps the command in the background (1.9.15, Ubuntu 24.04),
  # so the installer would show no progress and could not ask.
  if on_terminal; then
    if [ -t 1 ]; then exec "${run[@]}" <&1; else exec "${run[@]}" </dev/tty; fi
  fi
  exec "${run[@]}" </dev/null
fi
cell_get
}
