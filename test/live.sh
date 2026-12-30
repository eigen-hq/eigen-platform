#!/usr/bin/env bash
# The clients of Keycloak, the mail server, its malware scanner, the backup gateway and the metrics
# store against the real ones, at the versions and with the settings a cell runs them with, in throwaway containers
# (Docker, 2 min):
#   test/live.sh [go test flags, such as -run TestLiveShared or -cover]
# Unit tests against stand-ins only show what we think these services answer.
# KEEP=1 leaves the containers running. *_IMAGE takes another image, such as a mirror's.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
WORK=$(mktemp -d)
NAMES="cell-live-identity cell-live-identity-db cell-live-mail cell-live-clamd cell-live-s3 cell-live-metrics"
gone() { docker rm -f -v $NAMES >/dev/null 2>&1 || true; docker network rm cell-live >/dev/null 2>&1 || true; }
cleanup() { [ -n "${KEEP:-}" ] || gone; rm -rf "$WORK"; }
trap cleanup EXIT
gone
. test/identity.sh

# The mail server's settings, its DKIM key and its certificate.
mkdir -p "$WORK/mail" "$WORK/dkim" "$WORK/tls" "$WORK/clamd" "$WORK/signatures"
sed -nE "s/^  config\.json: '(.*)'$/\1/p" deploy/base/mail.yaml >"$WORK/mail/config.json"
openssl genrsa -out "$WORK/dkim/key" 2048 2>/dev/null
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=mail.cell.test -addext subjectAltName=DNS:mail.cell.test \
  -keyout "$WORK/tls/tls.key" -out "$WORK/tls/tls.crt" 2>/dev/null
# ClamAV knows the test file alone (EICAR, by its hash): a cell loads 3.6 million signatures.
awk '/^  clamd\.conf: \|/ { on = 1; next } on && !/^    / { exit } on { sub(/^    /, ""); print }' deploy/base/scan.yaml >"$WORK/clamd/clamd.conf"
echo 44d88612fea8a8f36de82e1278abb02f:68:Eicar-Test-Signature >"$WORK/signatures/test.hdb"
chmod -R a+rX "$WORK"

# The sign-in on its own PostgreSQL, with what the cell says about its connections (E-1455).
docker network create cell-live >/dev/null
docker run -d --name cell-live-identity-db --network cell-live --entrypoint bash "$(loaded "${POSTGRES_IMAGE:-$(grep '^ghcr.io/cloudnative-pg/postgresql:.*-minimal-' deploy/images.lock)}")" -ec \
  'cd /usr/lib/postgresql/*/bin; [ -d ~/d ] || { ./initdb -D ~/d -U keycloak -E UTF8 --locale=C; echo "host all all all trust" >>~/d/pg_hba.conf; }; exec ./postgres -D ~/d -c listen_addresses="*" -c unix_socket_directories=/tmp' >/dev/null
answers='until docker exec cell-live-identity-db pg_isready -q -h /tmp -U keycloak; do sleep 0.2; done'
timeout 60 sh -c "$answers"
docker exec cell-live-identity-db createdb -h /tmp -U keycloak keycloak
identity_start cell-live-identity 25433 --network cell-live -e KC_DB=postgres -e KC_DB_URL=jdbc:postgresql://cell-live-identity-db:5432/keycloak \
  -e KC_DB_USERNAME=keycloak -e KC_DB_PASSWORD=throwaway $(sed -nE 's/^ +- \{name: (QUARKUS_[A-Z_]+), value: ([^}]+)\}$/-e \1=\2/p' deploy/base/identity.yaml)
# Its data stays when it starts again, which a new listener takes.
docker run -d --name cell-live-mail -p 127.0.0.1:25434:8080 -p 127.0.0.1:25435:465 -p 127.0.0.1:25436:25 -p 127.0.0.1:25437:993 \
  -p 127.0.0.1:25439:2525 -p 127.0.0.1:25440:587 -v /var/lib/stalwart -v "$WORK/mail:/etc/stalwart:ro" -v "$WORK/dkim:/etc/stalwart-dkim:ro" -v "$WORK/tls:/etc/stalwart-tls:ro" \
  -e STALWART_RECOVERY_ADMIN=admin:throwaway "$(loaded "${MAIL_IMAGE:-$(pinned ghcr.io/eigen-hq/cell-mail)}")" >/dev/null
docker run -d --name cell-live-clamd -p 127.0.0.1:25441:3310 --tmpfs /tmp:mode=1777 -v "$WORK/clamd:/settings:ro" -v "$WORK/signatures:/signatures:ro" \
  --entrypoint clamd "$(loaded "${CLAMAV_IMAGE:-$(pinned clamav/clamav-debian)}")" --config-file=/settings/clamd.conf >/dev/null
docker run -d --name cell-live-s3 -p 127.0.0.1:25438:8080 "$(loaded "${RCLONE_IMAGE:-$(pinned rclone/rclone)}")" \
  serve s3 /tmp --addr :8080 --auth-key cell-exports,s3cret >/dev/null
docker run -d --name cell-live-metrics -p 127.0.0.1:25444:8428 "$(loaded "${METRICS_IMAGE:-$(pinned victoriametrics/victoria-metrics)}")" \
  "$(grep -o -m1 'retentionPeriod=.*' deploy/base/metrics.yaml | sed 's/^/-/')" >/dev/null
up cell-live-s3 http://127.0.0.1:25438/
up cell-live-metrics http://127.0.0.1:25444/health
up cell-live-mail http://127.0.0.1:25434/
up cell-live-identity http://127.0.0.1:25433/realms/cell -f

# Whether a database still copies its backup, the operator tells by the name of the archiver's session
# (askBackup in internal/controller/backup_lost.go, E-1255).
docker run --rm --entrypoint python3 "$(loaded "${BARMAN_IMAGE:-$(pinned ghcr.io/cloudnative-pg/plugin-barman-cloud-sidecar)}")" -c \
  'import barman.clients.cloud_backup as b, sys; "barman_cloud_backup" in open(b.__file__).read() or sys.exit("the archiver calls its session something else")'

# Where the mail server reaches this computer: the tests play the company's mail provider and its
# sign-in, and run the scanner's front.
here=host.docker.internal
[ "$(uname)" != Linux ] || here=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.Gateway}}{{end}}' cell-live-mail)
export STALWART_TEST_APPS=127.0.0.1:25439 STALWART_TEST_OWN=127.0.0.1:25440 STALWART_TEST_CLAMD=127.0.0.1:25441 \
  STALWART_TEST_RELAY=$here:25442 STALWART_TEST_SCANNER=$here:25443 STALWART_TEST_ISSUER_HOST=$here STALWART_TEST_RESTART='docker restart cell-live-mail'
export KEYCLOAK_TEST_URL=http://127.0.0.1:25433 KEYCLOAK_TEST_SECRET=throwaway S3_TEST_URL=http://127.0.0.1:25438 METRICS_TEST_URL=http://127.0.0.1:25444 \
  KEYCLOAK_TEST_RESTART_DATABASE="docker restart -t 5 cell-live-identity-db && timeout 60 sh -c '$answers'" \
  STALWART_TEST_URL=http://127.0.0.1:25434 STALWART_TEST_PASSWORD=throwaway STALWART_TEST_SMTP=127.0.0.1:25435 \
  STALWART_TEST_MX=127.0.0.1:25436 STALWART_TEST_SMTP25=127.0.0.1:25436 STALWART_TEST_IMAP=127.0.0.1:25437 NO_PROXY="127.0.0.1,${NO_PROXY:-}"
go test -count=1 "$@" ./internal/keycloak ./internal/stalwart ./internal/s3 ./internal/health
# The installer looks for a lost cell's backups with the program a cell uses (E-1786).
if [ "$(uname)" = Linux ]; then
  docker cp -q cell-live-s3:/usr/local/bin/rclone "$WORK/rclone"
  deploy/backup-storage_test.sh "$WORK/rclone"
fi
RESTIC_TEST_IMAGE=$(loaded "restic/restic:$(sed -n 's/^RESTIC_VERSION=//p' deploy/versions.env)") RCLONE_TEST_CONTAINER=cell-live-s3 go test -count=1 -run '^TestLive' ./internal/controller
