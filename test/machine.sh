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
# not_throwaway says why these tests must not run on this machine, nothing for
# one that is made for them: they take it over, cut its power, fill its disk
# and delete files at the backup target, so a machine that holds anything of
# somebody's, or reaches a folder that others share, is not theirs (E-1116).
not_throwaway() {
  local shared
  [ "${CELL_TEST_MACHINE:-}" = throwaway ] || { echo "say that this machine is made for the test and holds nothing of anyone's: CELL_TEST_MACHINE=throwaway"; return; }
  shared=$(findmnt -rn -o FSTYPE,TARGET) || { echo "it does not say what is mounted on it"; return; }
  shared=$(grep -E '^(nfs4?|cifs|smb3|9p|virtiofs|ceph|glusterfs|fuse\.(rclone|sshfs|s3fs|gcsfuse|glusterfs|ceph[^ ]*)) ' <<<"$shared" | cut -d' ' -f2- | head -n 3 | paste -sd ' ')
  [ -z "$shared" ] || { echo "a folder that others share is mounted here: $shared"; return; }
  for d in ${CELL_TEST_HELD:-/var/lib/rancher /var/lib/longhorn /var/lib/cell /opt/cell}; do
    [ ! -e "$d" ] || { echo "a cell runs here, or did: $d"; return; }
  done
}
why=$(not_throwaway)
[ -z "$why" ] || { echo "nothing was touched: $why" >&2; exit 1; }
source "$root/deploy/versions.env"
domain=cell.test
work=$(mktemp -d)
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
log() { printf '\n\033[1m==> %s (%s min)\033[0m\n' "$*" "$((SECONDS / 60))"; }
kc() { kubectl --request-timeout=30s "$@"; }
# fail ends the test with what tells why; a test adds its own with
# fail_more.
fail_more() { :; }
fail() {
  echo "FAIL: $*" >&2
  kc -n cell-system get clusters.postgresql.cnpg.io,backups.postgresql.cnpg.io,scheduledbackups.postgresql.cnpg.io,objectstores.barmancloud.cnpg.io >&2 || true
  kc get clusters.postgresql.cnpg.io -A -o jsonpath='{range .items[*]}{.metadata.namespace}/{.metadata.name}{" "}{.status.phase}{" "}{.status.conditions}{"\n"}{end}' >&2 || true
  kc get pods -A --no-headers 2>/dev/null | grep -v 'Running\|Completed' >&2 || true
  not_ready >&2 || true
  kc -n cell-system logs deploy/cell-operator --tail=60 >&2 || true
  kc -n cell-system logs deploy/cell-api --tail=40 >&2 || true
  kc get apps.cell.internal,backups.cell.internal,restores.cell.internal,changerequests.cell.internal -A >&2 || true
  kc -n cell-system logs deploy/keycloak --tail=40 >&2 || true
  kc -n cell-system logs -l cnpg.io/cluster=identity-db --all-containers --tail=40 >&2 || true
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
# within <minutes> <what is wrong> <command...> waits for the command.
within() {
  local end=$((SECONDS + $1 * 60)) what=$2
  shift 2
  until "$@" >/dev/null 2>&1; do [ "$SECONDS" -lt "$end" ] || fail "$what"; sleep 5; done
}
rand() { openssl rand -hex 16; }

ip=$(ip -4 route get 192.0.2.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p')
echo "$ip auth.$domain api.$domain console.$domain" >>/etc/hosts

# target_new makes the backup target beside the cell, which outlives it, as a
# bucket at a provider does; target_up and target_down start and stop it.
target_new() {
  curl -fsSL -o "$work/rclone.zip" "https://github.com/rclone/rclone/releases/download/v$RCLONE_VERSION/rclone-v$RCLONE_VERSION-linux-$(dpkg --print-architecture).zip"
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

cell_install() {
  CELL_DOMAIN=$domain OPERATOR_IMAGE=$image "$root/deploy/install.sh" </dev/null || fail "the cell did not install"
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
# holds_note: the app has its file and its record.
holds_note() { [ "$(umami exec deploy/umami -c app -- cat /app/cell-geo/note.txt)" = "$note" ] && [ "$(app_sql 'select note from cell_note')" = "$note" ]; }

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
