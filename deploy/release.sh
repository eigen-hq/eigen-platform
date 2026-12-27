#!/usr/bin/env bash
# Signs and publishes a release of the platform (E-65):
#
#   make release VERSION=v0.3.0
#
# The tag must exist here and on GitHub, on the commit to release, and
# the workflow platform-image must have built that commit (E-216). The
# release carries cell-<version>.tar.gz (git archive of the tag),
# cell-<version>.image (the platform image of the commit, by digest),
# SHA256SUMS and SHA256SUMS.sig; get.sh installs it only when the
# signature matches its key. The private key never enters the repo:
# CELL_RELEASE_KEY, default ~/.config/cell/release-signing-key. Its notes are
# docs/releases/<version>.md of the tag, or GitHub's list without that file.
#
# Publishing is the last thing a person does (E-750). It waits for the update
# test of the commit and refuses without it. The release comes out as a
# pre-release: only cells set to CELL_UPDATES=early take it, our own
# production. Once it ran well there, or at once while we have none, the
# workflow releases (promote, asked here and every hour) makes it the latest, which every other cell and every new
# installation follows, and takes that back when it goes wrong somewhere.
# URGENT="<why>" marks one that closes a hole: the cells take it in their next
# window instead of spreading over days, and it is tried for a shorter time.
#
# Longhorn and Kubernetes refuse to skip a version, so a cell that was off or
# held for long goes in steps (E-1067): cell-<version>.from names the oldest
# release that may go straight to this one and the one an older cell takes
# first. It is there only when some release may not, and nobody writes it:
# deploy/versions.env of the releases says it.
#
#   deploy/release.sh build <version> <dir> [release...]   only the files, nothing published
#   deploy/release.sh publish <version>       the files, then gh release create
#   deploy/release.sh promote                 the newest release to everyone, or back
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
key=${CELL_RELEASE_KEY:-$HOME/.config/cell/release-signing-key}
fail() { echo "error: $*" >&2; exit 1; }
sha256() { (sha256sum "$1" 2>/dev/null || shasum -a 256 "$1") | awk '{print $1}'; }

# minors <commit> prints the versions no update may skip, at most one ahead of
# what runs: "1 13" for Longhorn 1.13.0, one line each.
minors() { git -C "$root" show "$1:deploy/versions.env" | sed -nE 's/^(LONGHORN|K3S)_VERSION=v?([0-9]+)\.([0-9]+)\..*/\1 \2 \3/p' | sort; }

# one_step <minors> <minors>: whether an update goes from the first to the
# second. A release without one of them has nothing to skip.
one_step() { join <(echo "$1") <(echo "$2") | awk '$2 != $4 || $5 - $3 > 1 {exit 1}'; }

# from <version> <commit> [release...] prints which of the releases may go to
# version in one step: "<the oldest that may> <the one older ones take first>",
# nothing when all may. First comes the newest that the next older one reaches:
# what was wrong with those before it is mended there.
from() {
  local v=$1 to r at t may=()
  to=$(minors "$2")
  shift 2
  while read -r r; do
    [ -n "$r" ] && [ "$r" != "$v" ] && [ "$(printf '%s\n' "$r" "$v" | sort -V | head -n 1)" = "$r" ] || continue
    at=$(minors "refs/tags/$r") || fail "the tag $r is missing here: git fetch --tags"
    if one_step "$at" "$to"; then may+=("$r"); continue; fi
    [ ${#may[@]} -gt 0 ] || fail "no release can be updated to $v: Longhorn or Kubernetes moved by more than one version since $r. Release the one between first"
    for t in "${may[@]}"; do one_step "$at" "$(minors "refs/tags/$t")" && break; done
    echo "${may[*]: -1} $t"
    return
  done < <(printf '%s\n' "$@" | sort -rV)
}

# build <version> <dir> [release...] writes the signed release files of the tag
# to dir; the releases are those the cells may run.
build() {
  local v=$1 out=$2 file=cell-$1.tar.gz commit image digest steps
  shift 2
  [[ $v =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]] || fail "VERSION=$v is no version (vX.Y.Z)"
  commit=$(git -C "$root" rev-parse -q --verify "refs/tags/$v^{commit}") || fail "tag $v is missing: tag the commit to release"
  # The key as the release carries it.
  git -C "$root" show "$commit:deploy/release-signers" >"$out/signers" || fail "$v has no deploy/release-signers"
  [ -f "$key" ] || fail "no signing key at $key (CELL_RELEASE_KEY)"
  git -C "$root" archive --format=tar.gz --prefix="cell-$v/" -o "$out/$file" "$commit"
  # The image by digest: the signature then covers what the cell runs.
  image=$(git -C "$root" show "$commit:deploy/versions.env" | sed -n 's/^PLATFORM_IMAGE=//p') || true
  [ -n "$image" ] || fail "deploy/versions.env at $v names no PLATFORM_IMAGE"
  digest=$(docker buildx imagetools inspect "$image:$commit" | awk '/^Digest:/ {print $2}') && [ -n "$digest" ] ||
    fail "no image $image:$commit: wait for the workflow platform-image, or run it on the tag"
  echo "$image:$commit@$digest" >"$out/cell-$v.image"
  local files=("$file" "cell-$v.image")
  if [ -n "${URGENT:-}" ]; then
    printf '%s\n' "$URGENT" | tr -d '\r' | head -n 1 | cut -c1-200 >"$out/cell-$v.urgent"
    files+=("cell-$v.urgent")
  fi
  steps=$(from "$v" "$commit" "$@")
  if [ -n "$steps" ]; then
    echo "$steps" >"$out/cell-$v.from"
    files+=("cell-$v.from")
  fi
  for a in "${files[@]}"; do printf '%s  %s\n' "$(sha256 "$out/$a")" "$a"; done >"$out/SHA256SUMS"
  ssh-keygen -Y sign -q -f "$key" -n cell-release "$out/SHA256SUMS"
  # The check get.sh makes: a release it would refuse is not published.
  ssh-keygen -Y verify -f "$out/signers" -I cell-release -n cell-release -s "$out/SHA256SUMS.sig" <"$out/SHA256SUMS" >/dev/null ||
    fail "the signature does not match deploy/release-signers at $v: another key?"
  rm "$out/signers"
}

publish() {
  local v=$1 commit remote live installer released
  # Not local: the EXIT trap runs after publish has returned.
  out=$(mktemp -d)
  trap 'rm -rf "$out"' EXIT
  # Only what every cell may take is a step on the way.
  released=$(gh api "repos/{owner}/{repo}/releases?per_page=100" --jq '.[] | select(.draft or .prerelease | not) | .tag_name | select(test("^v[0-9]+\\.[0-9]+\\.[0-9]+$"))') ||
    fail "could not ask GitHub for the releases"
  # shellcheck disable=SC2086 # one word each
  build "$v" "$out" $released
  commit=$(git -C "$root" rev-parse "refs/tags/$v^{commit}")
  tested "$commit"
  # Cells pull without credentials: the image must be public on ghcr.io.
  local ref name token
  ref=$(cat "$out/cell-$v.image")
  name=${ref%%:*}
  name=${name#ghcr.io/}
  token=$(curl -fsS "https://ghcr.io/token?scope=repository:$name:pull" | sed -n 's/.*"token":"\([^"]*\)".*/\1/p') &&
    curl -fsSo /dev/null -H "Authorization: Bearer $token" \
      -H 'Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json' \
      "https://ghcr.io/v2/$name/manifests/${ref##*@}" ||
    fail "${ref%@*} cannot be pulled without credentials: set the package cell-operator public on GitHub (package settings, visibility)"
  # On GitHub the tag points at the archived commit (with an annotated tag
  # the last line is the commit it points at).
  remote=$(git -C "$root" ls-remote origin "refs/tags/$v" "refs/tags/$v^{}" | awk 'END {print $1}')
  [ "$remote" = "$commit" ] || fail "tag $v on GitHub is ${remote:-missing}, here $commit: push the tag"
  # The installer customers run must know the key, or it refuses the release.
  installer=$(curl -fsSL https://get.eigen-platform.com)
  live=$(sed -n "s/^signers='\(.*\)'$/\1/p" <<<"$installer")
  [ "$live" = "$(git -C "$root" show "$commit:deploy/release-signers" | grep -v '^#')" ] ||
    fail "get.eigen-platform.com has another release key: update its copy of get.sh (branch pages) first"
  # Notes written for this release, else GitHub's list of pull requests.
  local notes=(--generate-notes)
  if git -C "$root" show "$commit:docs/releases/$v.md" >"$out/notes.md" 2>/dev/null; then notes=(--notes-file "$out/notes.md"); fi
  local files=("$out/cell-$v.tar.gz" "$out/cell-$v.image" "$out/SHA256SUMS" "$out/SHA256SUMS.sig")
  [ -z "${URGENT:-}" ] || files+=("$out/cell-$v.urgent")
  [ ! -f "$out/cell-$v.from" ] || files+=("$out/cell-$v.from")
  gh release create "$v" --verify-tag --prerelease "${notes[@]}" "${files[@]}"
  # GitHub starts the hourly runs hours late, so this one is asked for.
  gh workflow run releases.yml || echo "the workflow releases did not start: its next hourly run looks at $v"
  echo "$v is out for our own production. The workflow releases gives it to everyone once it ran well there, or at once while we have none."
}

# tested <commit> waits until the update test passed on it: a release that
# breaks a running cell, or that it cannot go back from, is none (E-750).
tested() {
  local runs said="" until=$((SECONDS + 3 * 3600))
  while :; do
    runs=$(gh api "repos/{owner}/{repo}/actions/workflows/update-test.yml/runs?head_sha=$1&per_page=20" \
      --jq '.workflow_runs[] | [.conclusion // "running", .html_url] | @tsv') || fail "could not ask GitHub for the update test"
    ! grep -q '^success' <<<"$runs" || return 0
    grep -q '^running' <<<"$runs" || {
      [ -z "$runs" ] || fail "the update test failed: $(awk 'NR == 1 {print $2}' <<<"$runs")"
      [ "$SECONDS" -lt 300 ] || fail "no update test ran on $1: push the tag, or start the workflow update-test on it"
    }
    [ "$SECONDS" -lt "$until" ] || fail "the update test does not end: $runs"
    [ "$said" ] || echo "waiting for the update test, about an hour: $(awk 'NR == 1 {print $2}' <<<"$runs")"
    said=1
    sleep 30
  done
}

# promote gives the newest release to everyone, or takes it back, as the
# address RELEASE_VERDICT says of it: {"verdict": "go" | "wait" | "stop",
# "why": ...}. No answer changes nothing. GitHub's own marks are the only
# state: a pre-release is for early cells, the latest for all.
promote() {
  local all latest newest before asked
  : "${RELEASE_VERDICT:?RELEASE_VERDICT is the address that says how a release does}"
  # verdict <version> <urgent> prints the answer and keeps it in $asked.
  verdict() {
    asked=$(curl -fsS --max-time 30 "$RELEASE_VERDICT/$1${2:+?urgent=1}" | jq -r 'select(.verdict | IN("go", "wait", "stop")) | .verdict + " " + (.why // "")') && [ -n "$asked" ] ||
      { asked="wait no answer from $RELEASE_VERDICT"; echo "::warning::$1: no answer, so nothing changes"; }
    echo "$1: $asked"
  }
  mark() { gh api -X PATCH "repos/{owner}/{repo}/releases/$(jq -r --arg v "$1" '.[] | select(.tag == $v) | .id' <<<"$all")" -F "prerelease=$2" -f "make_latest=$3" >/dev/null; }
  all=$(gh api "repos/{owner}/{repo}/releases?per_page=50" --jq '[.[] | select(.draft | not) | select(.tag_name | test("^v[0-9]+\\.[0-9]+\\.[0-9]+$"))
    | {id, tag: .tag_name, pre: .prerelease, urgent: ([.assets[].name | endswith(".urgent")] | any), n: (.tag_name[1:] | split(".") | map(tonumber))}] | sort_by(.n)')
  latest=$(gh api "repos/{owner}/{repo}/releases/latest" --jq .tag_name) || latest=""
  newest=$(jq -r '.[-1] | select(.pre) | .tag' <<<"$all")
  if [ -n "$newest" ]; then
    verdict "$newest" "$(jq -r '.[-1] | select(.urgent) | "urgent"' <<<"$all")"
    if [[ $asked == go\ * ]]; then
      mark "$newest" false true
      echo "::notice::$newest is the latest now: every cell takes it over the next nights"
      return 0
    fi
  fi
  [ -n "$latest" ] || return 0
  verdict "$latest" ""
  [[ $asked == stop\ * ]] || return 0
  # The newest one before it that everyone had.
  before=$(jq -r --arg v "$latest" '(map(.tag) | index($v)) as $at | [.[:$at][] | select(.pre | not)] | last | .tag // ""' <<<"$all")
  [ -n "$before" ] || { echo "::warning::$latest should stop, and there is no release before it"; return 0; }
  mark "$before" false true
  mark "$latest" true false
  echo "::warning::$latest is taken back (${asked#stop }): $before is the latest again"
}

case ${1:-} in
  build)
    [ $# -ge 3 ] || fail "usage: $0 build <version> <dir> [release...]"
    build "${@:2}"
    ;;
  publish)
    [ $# -eq 2 ] || fail "usage: $0 publish <version>"
    publish "$2"
    ;;
  promote) promote ;;
  *) fail "usage: $0 build <version> <dir> | publish <version> | promote" ;;
esac
