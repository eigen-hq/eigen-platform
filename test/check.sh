#!/usr/bin/env bash
# Fast check of what changed (make check): format, vet, lint, unit tests and build, only for the
# packages the changed files sit in, never their dependents. Takes seconds, never starts a cell;
# what needs a test API server is left out (make test-pkg runs it, and main itself after the merge).
# Docs-only changes run nothing.
# Changed = uncommitted changes and untracked files against BASE. BASE is HEAD while something is
# uncommitted, else where the branch left main: after the commit it checks all the branch changed.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
if [ -z "${BASE:-}" ]; then
  BASE=HEAD
  [ -n "$(git status --porcelain)" ] || BASE=$(git merge-base HEAD origin/main 2>/dev/null || echo HEAD)
fi
CHANGED=$( { git diff --name-only --no-renames "$BASE"; git ls-files --others --exclude-standard; } | sort -u)
# Docs never need a check; prompt.md, the guide (docs/guide, embedded in the API) and other files
# under the code directories still count.
CODE=$(grep -vE '^docs/|^[^/]+\.md$' <<<"$CHANGED"; grep -E '^docs/guide/' <<<"$CHANGED" || true)
has() { grep -qE "$1" <<<"$CODE"; }
step() { printf '== %s\n' "$*"; }

if [ -z "$CODE" ]; then echo "check: nothing but docs changed, nothing to run"; exit 0; fi

if has '\.go$|^go\.(mod|sum)$|^(api|catalog|cmd|deploy|docs/guide|internal|test/e2e|test/apps)/'; then
  GOFILES=$(grep -E '\.go$' <<<"$CODE" | while read -r f; do [ -f "$f" ] && echo "$f"; done || true)
  if [ -n "$GOFILES" ]; then
    step gofmt
    BAD=$(gofmt -l $GOFILES)
    [ -z "$BAD" ] || { echo "gofmt needed: $BAD"; exit 1; }
  fi
  # Only the packages the changed files sit in (a non-Go file counts for the nearest package
  # above it, e.g. an embedded manifest); dependents are not checked. A go.mod change checks all.
  if has '^go\.(mod|sum)$'; then PKGS=./...; else
    PKGS=$(while read -r f; do
      # Files tested from another package. The agents' tasks (test/evals) go through the whole API and
      # the agents in two seconds.
      case $f in (test/apps/*|catalog/*) echo ./deploy ;; (deploy/base/identity-theme/*) printf "./internal/cell\n./test/e2e/signin\n" ;; (deploy/base/*) echo ./internal/cell ;; (api/openapi.yaml) printf "./internal/api\n./internal/agent\n./internal/cli\n" ;; (internal/api/*|internal/agent/*) echo ./test/evals ;; esac
      d=$(dirname "$f")
      while [ "$d" != . ] && ! compgen -G "$d/*.go" >/dev/null; do d=$(dirname "$d"); done
      [ "$d" = . ] || echo "./$d"
    done <<<"$CODE" | sort -u | grep -v '^\./test/e2e$' || true)
  fi
  if [ -n "$PKGS" ]; then
    step "go vet, golangci-lint, go test: $(echo $PKGS)"
    go vet $PKGS
    golangci-lint run $PKGS
    go test $PKGS
    # These passed without the tests that need a test API server: say so at the end.
    for p in $PKGS; do
      if grep -qsE 'KUBEBUILDER_ASSETS|apiserver\.For' "$p"/*_test.go; then NOTRUN="${NOTRUN:-} $p"; fi
    done
  fi
  # Every sentence has its German (E-1134). They are found in the whole source, so no package's own
  # tests see one that is missing (E-1336).
  if [ "$PKGS" != ./... ] && ! grep -qx ./internal/say <<<"$PKGS" && grep -E '^(api|internal)/' <<<"$CODE" | grep -v '_test\.go$' | grep -qE '\.go$|^api/openapi\.yaml$|^internal/say/'; then
    step every sentence has its German
    go test -run '^Test(Words|NothingRaw)$' ./internal/say
  fi
  # What cells store keeps its form or gets a step (E-670); an addition is noted in
  # internal/format/shapes by the tests, which is why their result is never cached.
  if has '^(api|deploy/(crd|base)|internal/(api|cell|format|keycloak))/|^deploy/(install|lib)\.sh$'; then
    step stored formats
    go test -count=1 -run '^TestFormats$' ./deploy ./internal/api
    [ -z "$(git status --porcelain internal/format/shapes)" ] || NOTED=1
  fi
  if has '^test/e2e/|^go\.(mod|sum)$'; then step go vet e2e; go vet -tags e2e ./test/e2e/...; fi
fi

# The guide names the console's pages and labels, the API's operations and the cell's agents: a change there
# without a line of Go left it behind until main ran everything.
if has '^console/src/|^api/openapi\.yaml$|^deploy/base/agent\.yaml$' && ! has '^docs/guide/'; then
  step the guide names what is there
  go test ./docs/guide
fi

# The console's German holds to the words people know, a test of internal/say: main turned red there after a change to the console alone.
if has '^console/i18n/'; then
  step "the console's German words"
  go test -run '^TestTheWordsPeopleKnow$' ./internal/say
fi

if has '^console/|^api/openapi\.yaml$|^(Dockerfile|\.dockerignore)$'; then
  step console
  ( cd console
    # Also when main brought other packages since the last install.
    if [ ! -d node_modules ] || [ package-lock.json -nt node_modules/.package-lock.json ] || has '^console/package(-lock)?\.json$'; then npm ci --no-audit --no-fund; fi
    npm run build )
  # The image runs these tests too, and there lies only what the Dockerfile copies for the console and
  # .dockerignore lets through. So once more in a folder with just that, or only main's build tells (E-1301).
  step "console's unit tests with the files the image has"
  IMAGE=$(mktemp -d)
  FROM=$(sed '/ AS build$/,$d' Dockerfile | awk '$1 == "COPY" && $2 !~ /^--/ { for (i = 2; i < NF; i++) print $i }')
  for f in $FROM; do
    while read -r let; do case $f in ("$let"|"$let"/*) echo "$f"; break ;; esac; done < <(sed -n 's/^!//p' .dockerignore)
  done | xargs git ls-files -co --exclude-standard -- | while read -r f; do [ ! -f "$f" ] || echo "$f"; done | tar -cf - -T - | tar -xf - -C "$IMAGE"
  ln -s "$PWD/console/node_modules" "$IMAGE/console/node_modules"
  ( cd "$IMAGE/console" && node --test --test-reporter=dot unit/*.test.ts ) ||
    { echo "passes in the repo, not in the image: a file the tests read is missing in the Dockerfile's COPY lines or in .dockerignore (tried in $IMAGE)"; exit 1; }
  rm -rf "$IMAGE"
fi

# What the pages do in a browser, on made-up data (30 s): a button with a new name turned main red there twice (E-1650).
if has '^console/(src|mock|tests)/|^console/package(-lock)?\.json$'; then
  step "console's pages in a browser"
  ( cd console && npx playwright install chromium && npm run --silent pages )
fi

# What people read or press changed: which stories meet it, for whoever changed it to walk them before main does.
if has '^(console/(src|i18n)|internal|deploy/base/identity-theme)/'; then WALK=$(node console/stories/touched.ts "$BASE"); fi

SH=$(grep -E '\.sh$' <<<"$CODE" | while read -r f; do [ -f "$f" ] && echo "$f"; done || true)
for f in $SH; do bash -n "$f"; done
# Unquoted, or as all that is in it, a folder whose name is missing or has a space in it is another one (E-1116).
if [ -n "$SH" ] || has '^Makefile$'; then
  if grep -nHE 'rm -[a-zA-Z]*r[^;|&]*( \$|\$\{?[A-Za-z_0-9]+\}?"?/"?\*)' $SH Makefile; then echo "a recursive rm names its folder in quotes, and never as all that is in one"; exit 1; fi
fi
if has '^deploy/(lib(_test)?|node|remove)\.sh$'; then step deploy/lib_test.sh; deploy/lib_test.sh; fi

[ -z "${NOTRUN:-}" ] || echo "check: left out the tests that need a test API server in$NOTRUN (make test-pkg PKG=<package> RUN=<tests> runs them, and main all of them after the merge)"
# Who builds does not judge what can lock people out, open a door or lose data (E-1326): ten lines and more
# in the files that decide on it. Keep the list short, each name on it costs a review.
RISKY=$(git diff --numstat --no-renames "$BASE" | awk '$1 + $2 >= 10 { print $3 }' | grep -E '^internal/api/(asked(_clear|_yes|_without)?|auth|gate|routes|access|rights|agentrights|asperson|callrules|ending|removal)\.go$|^internal/controller/(app_remove|removal|restore[a-z_]*|newrights)\.go$|^internal/format/steps\.go$|^deploy/(install|update|node|remove)\.sh$' || true)
[ -z "$RISKY" ] || printf 'check: before the merge an agent with a fresh context tries to break this (CLAUDE.md, "Who builds does not judge"):\n%s\n' "$(sed 's/^/  /' <<<"$RISKY")"
[ -z "${WALK:-}" ] || printf 'check: before the merge walk the stories that meet this, else main turns red with them and every deploy waits (5 min, 10 the first time; it starts Docker by itself, also where none runs):\n  %s\n' "$WALK"
[ -z "${NOTED:-}" ] || echo "check: internal/format/shapes changed with this: commit it along"
echo "check: ok"
