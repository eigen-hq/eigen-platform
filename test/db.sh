#!/usr/bin/env bash
# What asks a database, against real ones at the versions a cell runs, in throwaway containers
# (Docker, 1 min): the platform's queries on its PostgreSQL, and what agents ask an app's own
# MariaDB or MySQL (E-603):
#   test/db.sh [a pattern of tests, such as TestDBActions]
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
NAMES="cell-db-test cell-db-mariadb cell-db-mysql"
cleanup() { docker rm -f -v $NAMES >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup
. test/images.sh
image() { loaded "$(grep "^$1" deploy/images.lock)"; }
# ready <container> <command...>: once it answers; a container that ended never will.
ready() {
  local name=$1
  shift
  for _ in $(seq 90); do
    docker exec "$name" "$@" >/dev/null 2>&1 && return
    [ "$(docker inspect -f '{{.State.Running}}' "$name")" = true ] || break
    sleep 1
  done
  echo "$name does not start:" >&2; docker logs --tail 30 "$name" >&2; exit 1
}

# The locale the cell runs, and the image that has the vector extension in it; it brings no start script.
docker run -d --name cell-db-test --tmpfs /tmp:mode=1777 -p 127.0.0.1:55432:5432 --entrypoint bash "$(image 'ghcr.io/cloudnative-pg/postgresql:.*-standard-')" -ec \
  'cd /usr/lib/postgresql/*/bin; echo throwaway >/tmp/pw; ./initdb -D /tmp/d -U postgres --pwfile=/tmp/pw -E UTF8 --locale=C; echo "host all all all scram-sha-256" >>/tmp/d/pg_hba.conf; exec ./postgres -D /tmp/d -c listen_addresses="*" -c unix_socket_directories=/tmp' >/dev/null
# An app's login may do what it likes in its own database, and nothing beside it.
docker run -d --name cell-db-mariadb -p 127.0.0.1:55433:3306 -e MARIADB_ROOT_PASSWORD=r -e MARIADB_DATABASE=wiki -e MARIADB_USER=wiki -e MARIADB_PASSWORD=w "$(image mariadb:)" >/dev/null
docker run -d --name cell-db-mysql -p 127.0.0.1:55434:3306 -e MYSQL_ROOT_PASSWORD=r -e MYSQL_DATABASE=wiki -e MYSQL_USER=wiki -e MYSQL_PASSWORD=w "$(image mysql:)" >/dev/null
ready cell-db-test pg_isready -U postgres -h 127.0.0.1
ready cell-db-mariadb mariadb-admin ping -h 127.0.0.1 -uwiki -pw
ready cell-db-mysql mysqladmin ping -h 127.0.0.1 -uwiki -pw

export CELL_TEST_DATABASE='postgres://postgres:throwaway@127.0.0.1:55432/postgres?sslmode=disable' \
  CELL_TEST_MARIADB='wiki:w@tcp(127.0.0.1:55433)/wiki?tls=skip-verify' CELL_TEST_MYSQL='wiki:w@tcp(127.0.0.1:55434)/wiki?tls=skip-verify'
go test -count=1 -run "${1:-^(TestDB|TestRunSQL$)}" ./internal/store ./internal/api ./internal/controller
