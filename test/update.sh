#!/usr/bin/env bash
# The update test every release passes before anyone gets it (E-750): this
# machine becomes a cell on the release before, with people, an app and its
# data, and then updates itself twice, through the same timer, operator and
# get.sh a customer's cell uses:
#   1. to a release that does not come up: it goes back by itself, says so,
#      and everything is there as before
#   2. to this commit, in the update window, with nobody asking for it, while
#      someone keeps the console and the start page open
#
# With `power` instead of the first, the power goes twice in the middle of the
# second, and the update goes on by itself each time the machine is back.
#
#   sudo CELL_TEST_MACHINE=throwaway test/update.sh <image> [power]    on a fresh Ubuntu machine it may keep
#
# <image> is the platform image of this commit, by digest. The releases come
# from a server on this machine and are signed with a key made here: nothing
# is published, and only their addresses and the key differ from real ones.
# Until a release before this one can update itself, this commit is both.
set -euo pipefail
source "$(dirname "$0")/machine.sh"
mode=${2:-}
repo=eigen-hq/eigen-platform
bad=v98.0.0 good=v99.0.0
fail_more() {
  echo "--- cell-platform-updates"
  kc -n cell-system get configmap cell-platform-updates -o jsonpath='{.data}' || true
  for f in /var/lib/cell/update.log /var/lib/cell/install-failed.json /var/lib/cell/install.json; do echo "--- $f"; tail -n 40 "$f" || true; done
  journalctl -u cell-update --no-pager -n 40 || true
  echo "--- the cell's health"
  kc -n cell-system get configmap cell-health -o jsonpath='{.data}' 2>/dev/null | head -c 6000 || true
  kc get alerts || true
}

from=http://$ip:8099
pub=$work/pub
mkdir -p "$pub"
ssh-keygen -q -t ed25519 -N '' -C '' -f "$work/key"
signers="cell-release namespaces=\"cell-release\" $(cut -d' ' -f1,2 "$work/key.pub")"

# make_release <version> <folder of its files> <image> publishes it here.
make_release() {
  local v=$1 src=$2 to=$pub/$repo/releases/download/$1
  sed -i "s|https://github.com/\$repo/|$from/\$repo/|g; s|^signers='.*'\$|signers='$signers'|" "$src/get.sh"
  echo "$signers" >"$src/deploy/release-signers"
  sed -i "s|^PLATFORM_RELEASES=.*|PLATFORM_RELEASES=$from/%s/releases|" "$src/deploy/versions.env"
  grep -q "$from" "$src/get.sh" && grep -q "$from" "$src/deploy/versions.env" || fail "$v would ask GitHub for its releases"
  mkdir -p "$to"
  tar czf "$to/cell-$v.tar.gz" -C "$src" --transform "s|^\.|cell-$v|" .
  echo "$3" >"$to/cell-$v.image"
  (cd "$to" && sha256sum "cell-$v.tar.gz" "cell-$v.image" >SHA256SUMS && ssh-keygen -Y sign -q -f "$work/key" -n cell-release SHA256SUMS)
  echo "$v" >>"$pub/versions"
}
# this <folder> puts the files of this commit there.
this() { mkdir -p "$1" && git -c safe.directory="$root" -C "$root" archive HEAD | tar x -C "$1"; }

# What GitHub answers: /latest, the feed of all releases and their files.
cat >"$work/server.py" <<'PY'
import http.server, os, sys
root, repo = sys.argv[1], sys.argv[2]
class H(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *a): super().__init__(*a, directory=root)
    def answer(self):
        base = "/" + repo + "/releases"
        versions = open(root + "/versions").read().split()
        if self.path == base + "/latest":
            self.send_response(302); self.send_header("Location", base + "/tag/" + versions[-1]); self.send_header("Content-Length", "0"); self.end_headers(); return True
        body = None
        if self.path.startswith(base + "/tag/"): body = b"ok"
        if self.path == base + ".atom":
            links = "".join('<entry><link rel="alternate" href="http://x/%s/tag/%s"/></entry>' % (base, v) for v in reversed(versions))
            body = ('<feed xmlns="http://www.w3.org/2005/Atom">' + links + "</feed>").encode()
        if body is None: return False
        self.send_response(200); self.send_header("Content-Length", str(len(body))); self.end_headers()
        if self.command == "GET": self.wfile.write(body)
        return True
    def do_GET(self): self.answer() or super().do_GET()
    def do_HEAD(self): self.answer() or super().do_HEAD()
http.server.ThreadingHTTPServer(("0.0.0.0", 8099), H).serve_forever()
PY
python3 "$work/server.py" "$pub" "$repo" >"$work/server.log" 2>&1 &
server=$!
trap 'kill "$server" 2>/dev/null || true' EXIT

log "the release before"
base="" src=$work/base
for v in $(git ls-remote --tags --refs "https://github.com/$repo" 'v*' | sed 's|.*refs/tags/||' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -rV | head -n 5); do
  [ "$(git -c safe.directory="$root" -C "$root" rev-parse -q --verify "refs/tags/$v^{commit}" || true)" != "$(git -c safe.directory="$root" -C "$root" rev-parse HEAD)" ] || continue
  dl=https://github.com/$repo/releases/download/$v
  rm -rf "$src" && mkdir -p "$src"
  { curl -fsSL "$dl/cell-$v.tar.gz" | tar xz -C "$src" --strip-components=1 && was=$(curl -fsSL "$dl/cell-$v.image"); } 2>/dev/null || continue
  [ ! -f "$src/deploy/update.sh" ] || base=$v
  break
done
if [ -z "$base" ]; then
  base=v97.0.0 was=$image
  rm -rf "$src" && this "$src"
  echo "no release before this one updates itself: starting from this commit"
fi
make_release "$base" "$src" "$was"
echo "starting from $base"
CELL_DOMAIN=$domain CELL_UPDATES=early CELL_VERSION=$base bash "$src/get.sh" </dev/null || fail "$base did not install"
[ "$(cat /opt/cell/VERSION)" = "$base" ] || fail "$(cat /opt/cell/VERSION) runs, not $base"
systemctl is-active -q cell-update.timer || fail "the timer that takes the updates does not run"

log "someone works here: an admin, a note and an app with data"
# An admin machine account, made in the identity as the platform does.
keycloak() { echo "http://$(kc -n cell-system get svc keycloak -o jsonpath='{.spec.clusterIP}'):8080"; }
get() { python3 -c "import json,sys; print(json.load(sys.stdin)$1)"; }
login() { curl -fsS "$(keycloak)/realms/cell/protocol/openid-connect/token" "$@" | get '["access_token"]'; }
pt=$(login -u "cell-platform:$(kc -n cell-system get secret identity-platform -o jsonpath='{.data.token}' | base64 -d)" -d grant_type=client_credentials)
adm() { curl -fsS -H "Authorization: Bearer $pt" -H 'Content-Type: application/json' "$(keycloak)/admin/realms/cell/$1" "${@:2}"; }
pw=$(openssl rand -hex 16)
adm users -d '{"username":"update-admin","enabled":true,"attributes":{"cell-machine":["true"]}}' >/dev/null
uid=$(adm 'users?exact=true&username=update-admin' | get '[0]["id"]')
adm "users/$uid/groups/$(adm 'groups?exact=true&search=cell-admins' | get '[0]["id"]')" -X PUT >/dev/null
adm "users/$uid/reset-password" -X PUT -d "{\"type\":\"password\",\"value\":\"$pw\",\"temporary\":false}" >/dev/null
kc -n cert-manager get secret cell-ca -o jsonpath='{.data.ca\.crt}' | base64 -d >"$work/ca.crt"
web() { curl -fsS --max-time 20 --cacert "$work/ca.crt" --resolve "$1.$domain:443:$ip" "https://$1.$domain$2" "${@:3}"; }
api() { web api "$1" -H "Authorization: Bearer $token" -H 'Content-Type: application/json' "${@:2}"; }
sign_in() { token=$(login -d grant_type=password -d client_id=cell-api -d username=update-admin --data-urlencode "password=$pw" -d 'scope=openid profile'); }
sign_in
api /v0/notes -d '{"text":"Written before the update."}' >/dev/null
kc apply -f - >/dev/null <<'YAML'
apiVersion: cell.internal/v1alpha1
kind: App
metadata: {name: keeper}
spec:
  title: Keeps something
  version: 3.14-alpine
  source:
    image:
      repository: python
      command: ["python3", "-m", "http.server", "8080", "--directory", "/data"]
  needs:
    volumes:
      - {name: data, size: 64Mi, mountPath: /data}
  access: {subdomain: keeper, port: 8080, auth: {mode: proxy}}
  health: {path: /, timeoutSeconds: 300}
YAML
in_app() { kc -n app-keeper exec deploy/keeper -c app -- sh -c "$1"; }
ready() { [ "$(kc get app keeper -o jsonpath='{.status.phase}')" = Ready ]; }
within 10 "the app does not start" ready
in_app 'echo "written before the update" > /data/note'

# all_there checks what somebody would miss.
all_there() {
  within 5 "nobody can sign in" sign_in
  within 5 "the console does not answer" web console /
  api /v0/notes | grep -q 'Written before the update' || fail "the note is gone"
  within 10 "the app does not run" ready
  [ "$(in_app 'cat /data/note')" = "written before the update" ] || fail "the app's data is gone"
  [ ! -d /opt/cell.old ] || fail "the release before still waits in /opt/cell.old"
  echo "ok: sign-in, console, note, app and its data"
}
view() { api /v0/platform-update | get "$1"; }
state() { kc -n cell-system get configmap cell-platform-updates -o jsonpath='{.data.result}' | python3 -c 'import json, sys; r = json.load(sys.stdin); print(r["version"], r["state"])'; }
begun() { [[ $(state) == "$1 "* ]]; }
ended() { [[ $(state) == "$1 "* && $(state) != *" running" ]]; }

# look_again lets the operator look for a release now, not in up to an hour.
look_again() {
  kc -n cell-system get configmap cell-platform-updates -o json | python3 -c 'import json, sys
st = json.loads((json.load(sys.stdin).get("data") or {}).get("state") or "{}")
st["looked"] = "2020-01-01T00:00:00Z"
print(json.dumps({"data": {"state": json.dumps(st)}}))' >"$work/patch"
  kc -n cell-system patch configmap cell-platform-updates --type merge --patch-file "$work/patch" >/dev/null
}
offered() { [ "$(view '.get("latest", "")')" = "$1" ]; }
# watch <page> notes every second whether it answers, and longest <page> is the
# most seconds in a row in which it did not.
watch() {
  while :; do
    if web "$1" / --max-time 5 >/dev/null 2>&1; then echo "$SECONDS up"; else echo "$SECONDS away"; fi
    sleep 1
  done >"$work/$1.seen"
}
longest() { awk '$2 == "up" { since = "" } $2 == "away" { if (since == "") since = $1; if ($1 - since > most) most = $1 - since } END { print most + 0 }' "$work/$1.seen"; }

if [ "$mode" != power ]; then
  log "a release that does not come up: an admin takes it"
  src=$work/bad
  this "$src"
  # An image that is there and runs nothing of ours: the worst a release can
  # be. The machine has it already, as every pod needs it.
  pause=$(k3s crictl images -o json | python3 -c 'import json, sys; print(next(d for i in json.load(sys.stdin)["images"] for d in i.get("repoDigests", []) if "pause" in d))')
  make_release "$bad" "$src" "$pause"
  # Held first, so that the window does not take it before the admin does.
  api /v0/platform-update -X PUT -d '{"do":"hold"}' >/dev/null
  look_again
  within 5 "the cell does not see $bad" offered "$bad"
  [ "$(view '["state"]')" = held ] || fail "the cell does not hold: $(view '["says"]')"
  api /v0/platform-update -X PUT -d '{"do":"now"}' >/dev/null
  within 10 "the update to $bad does not begin" begun "$bad"
  within 60 "the update to $bad did not end" ended "$bad"
  [ "$(state)" = "$bad wentBack" ] || fail "after $bad: $(state)"
  [ "$(cat /opt/cell/VERSION)" = "$base" ] || fail "$(cat /opt/cell/VERSION) runs, not $base"
  all_there
  echo "it says: $(view '["says"]')"
fi

log "this commit: it comes by itself in the update window"
src=$work/good
this "$src"
make_release "$good" "$src" "$image"
api /v0/platform-update -X PUT -d '{"do":"auto"}' >/dev/null
api /v0/update-settings -X PUT -d '{"start":0,"hours":24}' >/dev/null
watch console & watchers=$!
watch start & watchers+=" $!"
trap 'kill "$server" $watchers 2>/dev/null || true' EXIT
look_again
within 20 "the update to $good does not come by itself" begun "$good"
if [ "$mode" = power ]; then
  half() { [ -d /opt/cell.old ]; }
  # Early, while the release is unpacked and k3s may be replaced, and late,
  # while the platform's parts are.
  for after in 15 150; do
    within 15 "the update to $good does not get to its files" half
    sleep "$after"
    half || fail "the update was done before the power went a second time: the test cuts too late"
    log "the power goes, $after seconds in"
    tail -n 3 /var/lib/cell/update.log
    power_cut
    power_back
    log "the power is back"
  done
fi
within 60 "the update to $good did not end" ended "$good"
[ "$(state)" = "$good updated" ] || fail "after $good: $(state)"
[ "$(cat /opt/cell/VERSION)" = "$good" ] || fail "$(cat /opt/cell/VERSION) runs, not $good"
all_there
up_to_date() { [ "$(view '["version"]') $(view '["state"]')" = "$good current" ]; }
within 5 "the cell does not say it is up to date" up_to_date
kill $watchers
for page in console start; do
  echo "$page: away for $(longest "$page") seconds in a row at most"
  # The release before may have to end the platform while the cell's data gets
  # another form (E-1580): that takes seconds and not minutes.
  [ "$mode" = power ] || [ "$(longest "$page")" -lt 60 ] || fail "$page was away for $(longest "$page") seconds in a row: $(grep -m 1 -B 1 -A 3 away "$work/$page.seen" | tr '\n' ' ')"
done
in_history=$(view '["history"]')
[[ ($mode == power || $in_history == *wentBack*) && $in_history == *updated* ]] || fail "the history says $in_history"

log "what the storage of the release before elected for nobody, it elects no more"
# The rule meets Longhorn's helpers only when they change (E-1127).
elects=$(kc -n longhorn-system get deployment -o json | python3 -c 'import json, sys
print(*(d["metadata"]["name"] for d in json.load(sys.stdin)["items"] if d["spec"]["replicas"] == 1 and any("--leader-election" in c.get("args", []) for c in d["spec"]["template"]["spec"]["containers"])))')
[ -z "$elects" ] || fail "still electing: $elects"

log "a key to the AI models holds at once, and stops at once when it is removed"
# A real machine decides this: left alone, its kubelet brings a changed
# Secret into the running gateway about once a minute (E-875).
asked() {
  curl -s -o /dev/null -w '%{http_code}' --max-time 5 --cacert "$work/ca.crt" --resolve "models.$domain:443:$ip" "https://models.$domain/v1/chat/completions" \
    -H "Authorization: Bearer $1" -H 'Content-Type: application/json' -d '{"model":"default","messages":[{"role":"user","content":"Hello"}]}' || true
}
# No provider is set, so a key that is let in still gets no answer: only 401
# says that it is refused.
refused() { [ "$(asked "$1")" = 401 ]; }
let_in() { local code; code=$(asked "$1"); [[ $code != 401 && $code != 000 ]]; }
# seconds <what> <command...> counts until it holds, 20 at most.
seconds() {
  local from=$SECONDS what=$1
  shift
  until "$@"; do [ $((SECONDS - from)) -lt 20 ] || fail "$what after 20 seconds"; sleep 1; done
  echo "$((SECONDS - from))"
}
for i in 1 2 3; do
  key=$(api /v0/models/keys -d "{\"name\":\"laptop-$i\"}" | get '["key"]')
  took=$(seconds "a new key is not let in" let_in "$key") || exit 1
  api "/v0/models/keys/laptop-$i" -X DELETE >/dev/null
  gone=$(seconds "a removed key still works" refused "$key") || exit 1
  echo "let in after $took s, refused after $gone s"
done

log "another model is taken without a restart, which would cut answers off"
gateway() { kc -n cell-system get pods -l app.kubernetes.io/name=cell-models -o jsonpath='{range .items[*]}{.metadata.uid}{.status.containerStatuses[0].restartCount}{end}'; }
runs=$(gateway)
kc -n cell-system create secret generic cell-agent-llm --from-literal=order=anthropic --from-literal=anthropic.apiKey="sk-$(rand)" >/dev/null
chosen() { kc -n cell-system get configmap cell-models-status -o jsonpath='{.data.models\.json}' | grep -q '"configured":true'; }
took=$(seconds "the gateway does not take another model" chosen) || exit 1
[ "$(gateway)" = "$runs" ] || fail "the gateway started again for another model"
echo "taken after $took s, by the same gateway"

log "a service with nothing behind it refuses an app's call at once"
# A real machine decides this too: the rules that do it are its own (E-1235).
kc -n app-keeper create service clusterip nobody --tcp=80 >/dev/null
said=$(in_app 'python3 -c "
import socket
try: socket.create_connection((\"nobody\", 80), 10)
except OSError as e: print(type(e).__name__)"')
[ "$said" = ConnectionRefusedError ] || fail "the app's call ended with ${said:-an answer}"

if [ "$mode" = power ]; then log "passed: $base updated itself to $good, though the power went twice"
else log "passed: $base went back from $bad and updated itself to $good"; fi
