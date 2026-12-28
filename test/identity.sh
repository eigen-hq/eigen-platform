# The cell's identity in a throwaway container, for the tests that need the real one (test/live.sh,
# test/signin.sh): sourced, with the folder WORK for its files.
. test/images.sh
pinned() { grep "^$1:" deploy/images.lock | cut -d@ -f1; }

# identity_start <container> <port> [docker run flags]: the realm and the theme as
# deploy/base/identity.yaml mounts them.
identity_start() {
  local name=$1 port=$2 I=deploy/base/identity.yaml key path
  shift 2
  mkdir -p "$WORK/realm" "$WORK/theme"
  awk '/^  cell\.json: \|/ { on = 1; next } on && /^[^ ]/ { exit } on { sub(/^    /, ""); print }' $I |
    sed 's/\${CELL_DOMAIN}/cell.test/g' >"$WORK/realm/cell.json"
  sed -nE 's/^ +- \{key: ([^,]+), path: ((login|email)\/[^}]+)\}$/\1 \2/p' $I | while read -r key path; do
    mkdir -p "$(dirname "$WORK/theme/$path")"
    sed 's/\${CELL_DOMAIN}/cell.test/g' "deploy/base/identity-theme/$key" >"$WORK/theme/$path"
  done
  chmod -R a+rX "$WORK"
  docker run -d --name "$name" -p "127.0.0.1:$port:8080" "$@" -v "$WORK/realm:/opt/keycloak/data/import:ro" -v "$WORK/theme:/opt/keycloak/themes/cell:ro" \
    -e cell_platform_token=throwaway -e cell_admin_password=throwaway-password -e KC_CACHE=local \
    -e "$(sed -nE 's/.*\{name: (KC_FEATURES), value: "([^"]+)"\}$/\1=\2/p' $I)" \
    "$(loaded "${IDENTITY_IMAGE:-$(pinned quay.io/keycloak/keycloak)}")" start-dev --import-realm >/dev/null
}

# Up once it answers; a container that ended never will.
up() {
  for _ in $(seq 120); do
    curl -s ${3:-} -o /dev/null --noproxy '*' "$2" && return
    [ "$(docker inspect -f '{{.State.Running}}' "$1")" = true ] || break
    sleep 1
  done
  echo "$1 does not start:" >&2; docker logs --tail 30 "$1" >&2; exit 1
}
