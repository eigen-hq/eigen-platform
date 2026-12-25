#!/usr/bin/env bash
# The way in, from an invitation to the apps, checked for everyone (E-1092): every page and mail of
# the identity in a browser, at the version and with the realm and theme a cell runs it with, in a
# throwaway container (Docker, 1 min):
#   test/signin.sh [playwright flags, such as -g "code" or --project=phone]
# IDENTITY_URL and IDENTITY_SECRET take one that runs already; MAIL_HOST is this computer as it sees it.
# KEEP=1 leaves the container running. IDENTITY_IMAGE takes another image, such as a mirror's.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
if [ -z "${IDENTITY_URL:-}" ]; then
  WORK=$(mktemp -d)
  trap '[ -n "${KEEP:-}" ] || docker rm -f cell-signin >/dev/null 2>&1 || true; rm -rf "$WORK"' EXIT
  docker rm -f cell-signin >/dev/null 2>&1 || true
  . test/identity.sh
  identity_start cell-signin 25439 --add-host=host.docker.internal:host-gateway
  up cell-signin http://127.0.0.1:25439/realms/cell -f
  export IDENTITY_URL=http://127.0.0.1:25439 IDENTITY_SECRET=throwaway
fi
export NO_PROXY="127.0.0.1,localhost,${NO_PROXY:-}"
cd console && npx playwright test --config a11y/signin/playwright.config.ts "$@"
