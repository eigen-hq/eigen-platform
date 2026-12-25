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
. test/identity.sh

# The mail server's settings, its DKIM key and its certificate.
mkdir -p "$WORK/mail" "$WORK/dkim" "$WORK/tls"
sed -nE "s/^  config\.json: '(.*)'$/\1/p" deploy/base/mail.yaml >"$WORK/mail/config.json"
openssl genrsa -out "$WORK/dkim/key" 2048 2>/dev/null
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=mail.cell.test -addext subjectAltName=DNS:mail.cell.test \
  -keyout "$WORK/tls/tls.key" -out "$WORK/tls/tls.crt" 2>/dev/null
chmod -R a+rX "$WORK"

identity_start cell-live-identity 25433
docker run -d --name cell-live-mail -p 127.0.0.1:25434:8080 -p 127.0.0.1:25435:465 -p 127.0.0.1:25436:25 -p 127.0.0.1:25437:993 \
  --tmpfs /var/lib/stalwart:mode=1777 -v "$WORK/mail:/etc/stalwart:ro" -v "$WORK/dkim:/etc/stalwart-dkim:ro" -v "$WORK/tls:/etc/stalwart-tls:ro" \
  -e STALWART_RECOVERY_ADMIN=admin:throwaway "${MAIL_IMAGE:-$(pinned ghcr.io/eigen-hq/cell-mail)}" >/dev/null
docker run -d --name cell-live-s3 -p 127.0.0.1:25438:8080 "${RCLONE_IMAGE:-$(pinned rclone/rclone)}" \
  serve s3 /tmp --addr :8080 --auth-key cell-exports,s3cret >/dev/null
up cell-live-s3 http://127.0.0.1:25438/
up cell-live-mail http://127.0.0.1:25434/
up cell-live-identity http://127.0.0.1:25433/realms/cell -f

export KEYCLOAK_TEST_URL=http://127.0.0.1:25433 KEYCLOAK_TEST_SECRET=throwaway S3_TEST_URL=http://127.0.0.1:25438 \
  STALWART_TEST_URL=http://127.0.0.1:25434 STALWART_TEST_PASSWORD=throwaway STALWART_TEST_SMTP=127.0.0.1:25435 \
  STALWART_TEST_MX=127.0.0.1:25436 STALWART_TEST_SMTP25=127.0.0.1:25436 STALWART_TEST_IMAP=127.0.0.1:25437 NO_PROXY="127.0.0.1,${NO_PROXY:-}"
go test -count=1 "$@" ./internal/keycloak ./internal/stalwart ./internal/s3
