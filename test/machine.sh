# What the tests of a whole cell on a machine of its own share (restore.sh,
# outage.sh, update.sh): the machine becomes a cell with a backup target beside it, and
# someone works there. Sourced, with the platform image as $1: the image of
# this commit, by digest.
# shellcheck shell=bash disable=SC2034 # what the tests read
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
source "$root/test/throwaway.sh"
image=${1:?usage: $0 <image>@sha256:<digest>}
[[ $image == *@sha256:* ]] || { echo "the image needs a digest" >&2; exit 1; }
[ "$(id -u)" -eq 0 ] || { echo "run as root" >&2; exit 1; }
source "$root/deploy/versions.env"
domain=cell.test
work=$(mktemp -d)
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
log() { printf '\n\033[1m==> %s (%s min)\033[0m\n' "$*" "$((SECONDS / 60))"; }
kc() { kubectl --request-timeout=30s "$@"; }
# fail ends the test with what tells why, also from a command whose words
# within throws away; a test adds its own with fail_more.
exec {told}>&2
fail_more() { :; }
fail() {
  exec 2>&"$told"
  echo "FAIL: $*" >&2
  kc -n cell-system get clusters.postgresql.cnpg.io,backups.postgresql.cnpg.io,scheduledbackups.postgresql.cnpg.io,objectstores.barmancloud.cnpg.io >&2 || true
  kc get clusters.postgresql.cnpg.io -A -o jsonpath='{range .items[*]}{.metadata.namespace}/{.metadata.name}{" "}{.status.phase}{" "}{.status.conditions}{"\n"}{end}' >&2 || true
  kc get pods -A --no-headers 2>/dev/null | grep -v 'Running\|Completed' >&2 || true
  not_ready >&2 || true
  # Why an image does not come, a volume is not there or a pod finds no room.
  kc get events -A --field-selector type=Warning --sort-by=.lastTimestamp --no-headers \
    -o custom-columns=NS:.metadata.namespace,OF:.involvedObject.name,WHY:.reason,SAYS:.message 2>/dev/null | tail -n 40 >&2 || true
  # Whether the network's fence keeps up with new pods (E-307).
  journalctl -u k3s --since -4h --no-pager 2>/dev/null | grep -i 'network polic\|netpol\|ipset' | tail -n 20 >&2 || true
  kc -n cell-system logs deploy/cell-operator --tail=60 >&2 || true
  kc -n cell-system logs deploy/cell-api --tail=40 >&2 || true
  kc get apps.cell.internal,backups.cell.internal,restores.cell.internal,changerequests.cell.internal -A >&2 || true
  kc -n cell-system logs deploy/keycloak --tail=40 >&2 || true
  kc -n cell-system logs -l cnpg.io/cluster=identity-db --all-containers --tail=40 >&2 || true
  kc get jobs -A -l cnpg.io/jobRole=major-upgrade -o yaml >&2 || true
  kc get pods -A -l cnpg.io/jobRole=major-upgrade --no-headers 2>/dev/null | while read -r ns pod _; do kc -n "$ns" logs "$pod" --all-containers --tail=60 </dev/null >&2 || true; done
  [ -z "${release:-}" ] || on_major 19 >&2 || true
  fail_more >&2 || true
  exit 1
}
# not_ready shows the last words of every container that should run and does
# not, from its run before too.
not_ready() {
  local ns pod name
  kc get pods -A -o json | python3 -c '
import json, sys
for p in json.load(sys.stdin)["items"]:
    if p["status"]["phase"] == "Succeeded": continue
    for c in p["status"].get("initContainerStatuses", []) + p["status"].get("containerStatuses", []):
        if not c["ready"] and not c["state"].get("terminated", {}).get("reason") == "Completed":
            print(p["metadata"]["namespace"], p["metadata"]["name"], c["name"])' | head -n 12 | while read -r ns pod name; do
    echo "--- $ns/$pod $name, before and now"
    kc -n "$ns" logs "$pod" -c "$name" --previous --tail=25 </dev/null || true
    kc -n "$ns" logs "$pod" -c "$name" --tail=25 </dev/null || true
  done
}
# within <minutes> <what is wrong> <command...> waits for the command, which it
# tries every 5 seconds, or every $every.
within() {
  local end=$((SECONDS + $1 * 60)) what=$2
  shift 2
  until "$@" >"$work/try.log" 2>&1; do
    [ "$SECONDS" -lt "$end" ] || fail "$what. The last try said: $(tail -c 1500 "$work/try.log")"
    sleep "${every:-5}"
  done
}
rand() { openssl rand -hex 16; }
# field <a.b> prints one field of the JSON it reads, nothing when it is not there.
field() { python3 -c 'import json, sys
v = json.load(sys.stdin)
for k in sys.argv[1].split("."): v = (v or {}).get(k)
print("" if v is None else v)' "$1"; }

ip=$(ip -4 route get 192.0.2.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p')
echo "$ip auth.$domain api.$domain console.$domain insights.$domain sealed.$domain" >>/etc/hosts

# target_new makes the backup target beside the cell, which outlives it, as a
# bucket at a provider does; target_up and target_down start and stop it.
target_new() {
  curl -fsSL --retry 5 --retry-connrefused -o "$work/rclone.zip" "https://github.com/rclone/rclone/releases/download/v$RCLONE_VERSION/rclone-v$RCLONE_VERSION-linux-$(dpkg --print-architecture).zip"
  python3 -m zipfile -e "$work/rclone.zip" "$work/rclone"
  rclone=$(echo "$work"/rclone/*/rclone)
  chmod +x "$rclone"
  mkdir -p "$work/target/cell-backups"
  export CELL_BACKUP_S3_ENDPOINT=http://$ip:8098 CELL_BACKUP_S3_BUCKET=cell-backups CELL_BACKUP_S3_REGION=us-east-1 CELL_BACKUP_S3_PRIVATE_NETWORK=true
  CELL_BACKUP_S3_ACCESS_KEY=$(rand) CELL_BACKUP_S3_SECRET_KEY=$(rand) CELL_BACKUP_PASSWORD=$(rand)
  export CELL_BACKUP_S3_ACCESS_KEY CELL_BACKUP_S3_SECRET_KEY CELL_BACKUP_PASSWORD
  # The value is a list in CSV: quoted, the pair is one entry of it.
  target_auth="\"$CELL_BACKUP_S3_ACCESS_KEY,$CELL_BACKUP_S3_SECRET_KEY\"" target_url=$CELL_BACKUP_S3_ENDPOINT
  trap target_down EXIT
  target_up
}
# Without its key it answers 403.
answers() { [ "$(curl -s -m 5 -o /dev/null -w '%{http_code}' "$target_url/")" = 403 ]; }
target_up() {
  RCLONE_AUTH_KEY=$target_auth "$rclone" serve s3 "$work/target" --addr ":8098" >>"$work/s3.log" 2>&1 &
  s3=$!
  for _ in {1..20}; do ! answers || break; sleep 1; done
  answers || { cat "$work/s3.log" >&2; fail "the backup target does not run"; }
}
target_down() { kill "$s3" 2>/dev/null || true; }

# box_new makes the target a storage box instead, as many small companies rent
# one: SFTP with a key, and nothing but files. Someone enters it in the cell
# with box_enter.
box_new() {
  useradd -M -d / -s /usr/sbin/nologin box
  usermod -p '*' box # without a password, not locked
  # sshd locks someone in only below folders that nobody else may write to,
  # which /tmp is not.
  mkdir -p /srv/box/files /run/sshd
  chown box /srv/box/files
  ssh-keygen -q -t ed25519 -N '' -f "$work/box-host"
  ssh-keygen -q -t ed25519 -N '' -f "$work/box-key"
  # sshd reads it as box, who cannot look into $work.
  install -m 644 "$work/box-key.pub" /srv/box-key.pub
  cat >"$work/sshd" <<SSHD
Port 8022
HostKey $work/box-host
AuthorizedKeysFile /srv/box-key.pub
StrictModes no
UsePAM no
PasswordAuthentication no
AllowUsers box
PidFile none
ChrootDirectory /srv/box
Subsystem sftp internal-sftp
ForceCommand internal-sftp
SSHD
  /usr/sbin/sshd -D -e -f "$work/sshd" >"$work/sshd.log" 2>&1 &
  box=$!
  trap 'kill "$box" 2>/dev/null || true' EXIT
}
box_enter() {
  person ask PUT /v0/backup-target "$(python3 -c 'import json, sys
print(json.dumps({"type": "sftp", "host": sys.argv[1], "port": 8022, "user": "box", "prefix": "files/backups", "privateKey": open(sys.argv[2]).read()}))' "$ip" "$work/box-key")" || fail "the storage box could not be entered"
  box_taken() { person ask GET /v0/backup-target | python3 -c 'import json, sys; sys.exit(json.load(sys.stdin)["check"]["state"] != "passed")'; }
  within 10 "the cell does not reach the storage box" box_taken
}

# later_release has the installer be a later release's from here on, which has
# the next major version of PostgreSQL (E-1431): this one with its images
# exchanged. Once we run 19 ourselves, it is the turn of 20 here.
release=$root
later_release() {
  release=$work/later
  [ "${POSTGRES_VERSION%%.*}" = 18 ] || fail "later_release leads from PostgreSQL 18 to 19, and this release has $POSTGRES_VERSION"
  mkdir "$release"
  tar -C "$root" --exclude=./.git --exclude=./bin --exclude=./console -cf - . | tar -C "$release" -xf -
  local pg=ghcr.io/cloudnative-pg/postgresql pgvector=ghcr.io/cloudnative-pg/pgvector d=$release/deploy
  cat >>"$d/images.lock" <<LOCK
$pg:19.0-minimal-trixie@sha256:fadec19fa20bff42f0bdeeb340b990b1f82fcd15510b8dcc942f9f362a893206
$pg:19.0-standard-trixie@sha256:3cf030e4f55fe5cc8f1ca8b8cd8ae0de8f6a3e532500a6d6e4c13131e99f559c
$pgvector:1.0.0-19-trixie@sha256:aec92589c266c6795fedaa2e3b91bdbc6f6027d5bf9f5753c25aa421b9933731
LOCK
  sed -i "/name: POSTGRES_BEFORE/{n;s#\"\"#\"$pg:$POSTGRES_VERSION-standard-trixie $pg:$POSTGRES_VERSION-minimal-trixie $pgvector:$PGVECTOR_VERSION\"#}" "$d/base/operator.yaml"
  sed -i 's/^POSTGRES_VERSION=.*/POSTGRES_VERSION=19.0/; s/^PGVECTOR_VERSION=.*/PGVECTOR_VERSION=1.0.0-19-trixie/' "$d/versions.env"
  grep -q "BEFORE" "$d/base/operator.yaml" && grep -q "value: \"$pg:$POSTGRES_VERSION-standard" "$d/base/operator.yaml" || fail "the later release does not know the images from before"
}
# on_major <major> [<namespace>/<database>...]: the accounts, the platform's
# records and the app's, or those named, are all on it, and each has a full copy of its own in the target since.
on_major() {
  local c ns name sn major=$1
  shift
  [ $# -gt 0 ] || set -- cell-system/identity-db cell-system/cell-db app-umami/db
  for c in "$@"; do
    ns=${c%/*} name=${c#*/}
    [ "$(kc -n "$ns" exec "$(kc -n "$ns" get cluster "$name" -o jsonpath='{.status.currentPrimary}')" -c postgres -- psql -U postgres -Atc 'show server_version_num' | cut -c1-2)" = "$major" ] || { echo "$c is not on $major"; return 1; }
    sn=$(kc -n "$ns" get cluster "$name" -o jsonpath='{.spec.plugins[0].parameters.serverName}')
    [ -n "$(kc -n "$ns" get objectstores.barmancloud.cnpg.io -o jsonpath="{.items[*].status.serverRecoveryWindow.$sn.firstRecoverabilityPoint}")" ] || { echo "$c has no full copy in $sn"; return 1; }
  done
}

cell_install() {
  CELL_DOMAIN=$domain OPERATOR_IMAGE=$image "$release/deploy/install.sh" </dev/null || fail "the cell did not install"
  authority
}
authority() { kc -n cert-manager get secret cell-ca -o jsonpath='{.data.ca\.crt}' | base64 -d >"$work/ca.crt"; }

person() { python3 "$root/test/person.py" "$domain" "$work/ca.crt" "$work/person.json" "$@"; }
# person_new: someone works here, with a password and a second factor of
# their own.
person_new() {
  pt=$(kc -n cell-system get secret identity-platform -o jsonpath='{.data.token}' | base64 -d)
  CELL_PLATFORM_SECRET=$pt person make "http://$(kc -n cell-system get svc keycloak -o jsonpath='{.spec.clusterIP}'):8080" || fail "the person could not be made"
  person sign-in || fail "the person cannot sign in on the first cell"
}

# The app they work in keeps files, a database and a key of its own.
umami() { kc -n app-umami "$@"; }
ready() { kc wait --for=condition=Ready app/umami --timeout=1s; }
app_sql() { umami exec "$(umami get cluster db -o jsonpath='{.status.currentPrimary}')" -c postgres -- psql -U postgres -d "$(umami get cluster db -o jsonpath='{.spec.bootstrap.*.database}')" -Atc "$1"; }
app_new() {
  person ask POST /v0/apps '{"catalog":"umami","reason":"the visitors of the bakery"}' >/dev/null || fail "the app could not be asked for"
  within 15 "the app does not run" ready
  note=$(rand)
  umami exec deploy/umami -c app -- sh -c "echo $note >/app/cell-geo/note.txt" || fail "no file could be written"
  app_sql "create table cell_note as select '$note'::text as note" >/dev/null || fail "nothing could be written to the app's database"
}
# backups_at: where in the storage the cell keeps its backups, with the bucket.
backups_at() { kc -n cell-system get secret backup-target -o jsonpath='{.data.root}' | base64 -d; }
# backup_now [<app>...] backs the app up, or those named, and prints the first
# backup's name.
backup_now() {
  local batch
  batch=$(person ask POST /v0/backups "$(python3 -c 'import json,sys; print(json.dumps({"apps": sys.argv[1:] or ["umami"]}))' "$@")") || fail "the backup could not be asked for"
  batch=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["batch"])' "$batch")
  noted() { person ask GET "/v0/backups?batch=$batch" | python3 -c 'import json,sys; b=json.load(sys.stdin); sys.exit(not b or any(x["phase"] != "Completed" for x in b))'; }
  within 15 "the app's backup does not complete" noted
  person ask GET "/v0/backups?batch=$batch" | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["name"])'
}
# holds_note: the app has its file and its record.
holds_note() { [ "$(umami exec deploy/umami -c app -- cat /app/cell-geo/note.txt)" = "$note" ] && [ "$(app_sql 'select note from cell_note')" = "$note" ]; }

# The other app they work in opens its data only with what the cell made for
# it (E-501), and has a key that a person entered and a bucket: sealed.yaml.
sealed_up() { kc wait --for=condition=Ready app/sealed --timeout=1s; }
# bucket <app> <bucket|accessKeyId|secretAccessKey>: what the cell gave an app
# for its bucket.
bucket() { kc -n "app-$1" get secret cell-bucket -o jsonpath="{.data.$2}" | base64 -d; }
# letter <app> [<curl's options>...]: the one object in an app's bucket.
letter() {
  local app=$1
  shift
  curl -sS -m 20 --fail-with-body --aws-sigv4 aws:amz:us-east-1:s3 --user "$(bucket "$app" accessKeyId):$(bucket "$app" secretAccessKey)" "$@" \
    "http://$(kc -n cell-system get svc cell-s3 -o jsonpath='{.spec.clusterIP}'):3900/$(bucket "$app" bucket)/letter"
}
# keeps <app>: its note, once it could read it, the key someone entered and what
# is in its bucket.
keeps() {
  # shellcheck disable=SC2016 # for the shell in the app
  kc -n "app-$1" exec "deploy/$1" -c app -- sh -c 'cat /tmp/note && echo "$OUTSIDE_KEY"' && letter "$1"
}
sealed_new() {
  person ask POST /v0/apps "$(python3 -c 'import json,sys; print(json.dumps({"manifestYaml": open(sys.argv[1]).read(), "reason": "a note under seal"}))' "$root/test/sealed.yaml")" >/dev/null || fail "the second app could not be asked for"
  within 15 "the second app does not run" sealed_up
  person ask PUT /v0/apps/sealed/credentials '{"values":{"OUTSIDE_KEY":"entered by a person"}}' >/dev/null || fail "no key could be entered for the second app"
  letter sealed -X PUT -d "in the bucket" || fail "nothing could be written to the second app's bucket"
  keyed() { sealed=$(keeps sealed) && [[ $sealed == ?*"entered by a person"*"in the bucket" ]]; }
  within 5 "the second app does not run with the key someone entered" keyed
  sealed_bucket=$(bucket sealed bucket)
}
# holds_sealed: the second app has all of it, in the bucket its data knows.
holds_sealed() { [ "$(keeps sealed)" = "$sealed" ] && [ "$(bucket sealed bucket)" = "$sealed_bucket" ]; }
# opens: the person gets into both apps with their account of the cell. The
# first signs people in itself, before the second stands the cell's sign-in.
opens() { person open "insights.$domain/login" umami.auth && person open "sealed.$domain/" open; }

# The person's own assistant (E-1669), for the test an app that only keeps
# what it was told. Nobody signs it in, so it rests, as one does that just
# moved: it takes its data all the same.
own_new() {
  own=assistant-$(field name <"$work/person.json")
  own_image=mariadb@$(sed -n 's/.*"12.3.4": //p' "$root/test/sealed.yaml")
  kc create -f - >/dev/null <<YAML || fail "the assistant could not be made"
apiVersion: cell.internal/v1alpha1
kind: App
metadata: {name: $own}
spec:
  title: Mika
  version: "12.3.4"
  owner: ${own#assistant-}
  assistant: {}
  digests: {"12.3.4": "${own_image#*@}"}
  source: {image: {repository: mariadb, command: [sleep, infinity]}}
  needs:
    volumes: [{name: data, size: 1Gi, mountPath: /opt/data}]
    credentials: [{name: CELL_SIGNIN, description: Its sign-in as its person}]
  access: {subdomain: $own, port: 8080, auth: {mode: proxy}}
YAML
  within 10 "the assistant has no volume" own_files true
  own_says=told-to-mika-alone-$(rand)
  own_files "mkdir -p /opt/data/chats && echo $own_says >/opt/data/chats/$own_says.md && chmod 600 /opt/data/chats/$own_says.md" || fail "the assistant could not be told anything"
}
# own_files <command> runs it beside the assistant's files.
own_files() {
  local claim
  claim=$(kc -n "app-$own" get pvc -o jsonpath='{.items[0].metadata.name}') && [ -n "$claim" ] || return 1
  kc -n "app-$own" delete pod look --ignore-not-found --wait >/dev/null 2>&1 || true
  kc -n "app-$own" create -f - >/dev/null <<YAML || return 1
apiVersion: v1
kind: Pod
metadata: {name: look}
spec:
  restartPolicy: Never
  securityContext: {runAsNonRoot: true, runAsUser: 10000, fsGroup: 10000, seccompProfile: {type: RuntimeDefault}}
  volumes: [{name: data, persistentVolumeClaim: {claimName: $claim}}]
  containers:
    - name: look
      image: $own_image
      command: [sh, -c, "$1"]
      securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
      volumeMounts: [{name: data, mountPath: /opt/data}]
YAML
  kc -n "app-$own" wait --for=jsonpath='{.status.phase}'=Succeeded pod/look --timeout=120s >/dev/null || return 1
  kc -n "app-$own" logs look
  kc -n "app-$own" delete pod look --wait >/dev/null
}
# holds_own: the assistant knows what it was told, and nobody else can read it.
# Its group may: a pod that mounts a volume gives its group each file on it.
holds_own() {
  local found
  found=$(own_files "cat /opt/data/chats/$own_says.md && stat -c %a /opt/data/chats/$own_says.md")
  echo "its files say: $found"
  [[ $found == "$own_says"$'\n'6?0 ]]
}

# A power cut is every program of the cell killed at once and its mounts gone:
# a machine that went off for real would take the test along.
power_cut() {
  # Killed first, so nothing of it is told to stop; the watchdog must not
  # take the test for a broken machine.
  systemctl stop cell-watchdog.timer cell-update.timer
  systemctl kill -s KILL cell-update 2>/dev/null || true
  systemctl kill -s KILL k3s || true
  timeout 300 k3s-killall.sh >"$work/killall.log" 2>&1 || true
  # A machine that boots has no iSCSI sessions; their servers are dead. And
  # what the cell noted for this run of the machine only is gone.
  timeout 60 iscsiadm -m session -u >/dev/null 2>&1 || true
  rm -rf /run/cell-*
  sleep 5
}
power_back() { systemctl start --no-block k3s; systemctl start cell-watchdog.timer cell-update.timer; }
