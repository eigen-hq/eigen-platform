#!/usr/bin/env bash
# The clients of Keycloak, the mail server and the backup gateway against the real ones, at the
# versions and with the settings a cell runs them with, in throwaway containers (Docker, 2 min):
#   test/live.sh [go test flags, such as -run TestLiveShared or -cover]
# Unit tests against stand-ins only show what we think these services answer.
# KEEP=1 leaves the containers running. *_IMAGE takes another image, such as a mirror's.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
WORK=$(mktemp -d)
NAMES="cell-live-identity cell-live-mail cell-live-s3"
cleanup() { [ -n "${KEEP:-}" ] || docker rm -f $NAMES >/dev/null 2>&1 || true; rm -rf "$WORK"; }
trap cleanup EXIT
docker rm -f $NAMES >/dev/null 2>&1 || true
pinned() { grep "^$1:" deploy/images.lock | cut -d@ -f1; }

# The realm and the theme as deploy/base/identity.yaml mounts them.
I=deploy/base/identity.yaml
mkdir -p "$WORK/realm" "$WORK/theme"
awk '/^  cell\.json: \|/ { on = 1; next } on && /^[^ ]/ { exit } on { sub(/^    /, ""); print }' $I |
  sed 's/\${CELL_DOMAIN}/cell.test/g' >"$WORK/realm/cell.json"
sed -nE 's/^ +- \{key: ([^,]+), path: ((login|email)\/[^}]+)\}$/\1 \2/p' $I | while read -r key path; do
  mkdir -p "$(dirname "$WORK/theme/$path")"
  sed 's/\${CELL_DOMAIN}/cell.test/g' "deploy/base/identity-theme/$key" >"$WORK/theme/$path"
done
# The mail server's settings, its DKIM key and its certificate.
mkdir -p "$WORK/mail" "$WORK/dkim" "$WORK/tls"
sed -nE "s/^  config\.json: '(.*)'$/\1/p" deploy/base/mail.yaml >"$WORK/mail/config.json"
openssl genrsa -out "$WORK/dkim/key" 2048 2>/dev/null
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=mail.cell.test -addext subjectAltName=DNS:mail.cell.test \
  -keyout "$WORK/tls/tls.key" -out "$WORK/tls/tls.crt" 2>/dev/null
chmod -R a+rX "$WORK"

docker run -d --name cell-live-identity -p 127.0.0.1:25433:8080 -v "$WORK/realm:/opt/keycloak/data/import:ro" -v "$WORK/theme:/opt/keycloak/themes/cell:ro" \
  -e cell_platform_token=throwaway -e cell_admin_password=throwaway-password -e KC_CACHE=local \
  "${IDENTITY_IMAGE:-$(pinned quay.io/keycloak/keycloak)}" start-dev --import-realm >/dev/null
docker run -d --name cell-live-mail -p 127.0.0.1:25434:8080 -p 127.0.0.1:25435:465 -p 127.0.0.1:25436:25 -p 127.0.0.1:25437:993 \
  --tmpfs /var/lib/stalwart:mode=1777 -v "$WORK/mail:/etc/stalwart:ro" -v "$WORK/dkim:/etc/stalwart-dkim:ro" -v "$WORK/tls:/etc/stalwart-tls:ro" \
  -e STALWART_RECOVERY_ADMIN=admin:throwaway "${MAIL_IMAGE:-$(pinned ghcr.io/eigen-hq/cell-mail)}" >/dev/null
docker run -d --name cell-live-s3 -p 127.0.0.1:25438:8080 "${RCLONE_IMAGE:-$(pinned rclone/rclone)}" \
  serve s3 /tmp --addr :8080 --auth-key cell-exports,s3cret >/dev/null
# Up once it answers; a container that ended never will.
up() {
  for _ in $(seq 120); do
    curl -s ${3:-} -o /dev/null --noproxy '*' "$2" && return
    [ "$(docker inspect -f '{{.State.Running}}' "$1")" = true ] || break
    sleep 1
  done
  echo "$1 does not start:" >&2; docker logs --tail 30 "$1" >&2; exit 1
}
up cell-live-s3 http://127.0.0.1:25438/
up cell-live-mail http://127.0.0.1:25434/
up cell-live-identity http://127.0.0.1:25433/realms/cell -f

export KEYCLOAK_TEST_URL=http://127.0.0.1:25433 KEYCLOAK_TEST_SECRET=throwaway S3_TEST_URL=http://127.0.0.1:25438 \
  STALWART_TEST_URL=http://127.0.0.1:25434 STALWART_TEST_PASSWORD=throwaway STALWART_TEST_SMTP=127.0.0.1:25435 \
  STALWART_TEST_MX=127.0.0.1:25436 STALWART_TEST_SMTP25=127.0.0.1:25436 STALWART_TEST_IMAP=127.0.0.1:25437 NO_PROXY="127.0.0.1,${NO_PROXY:-}"
go test -count=1 "$@" ./internal/keycloak ./internal/stalwart ./internal/s3
