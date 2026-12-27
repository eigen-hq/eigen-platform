#!/usr/bin/env bash
# The loss of a cell's only machine (E-871): this machine becomes a cell with
# a backup target, a person with a password and a second factor works on it,
# then the whole cell goes. A new one installed with the same target and
# backup key must let the same person in, with the same password and second
# factor, in the same role and under the same id, by which apps know them.
# What someone set on the first cell must be set on the new one (E-872).
# The new one knows only the emergency sheet (E-905): its code is pasted at the
# installer's question, as a person does it, and the app they worked in comes
# back by itself with its files, its database and its keys.
#
#   sudo CELL_TEST_MACHINE=throwaway test/restore.sh <image> [sftp]    on a fresh Ubuntu machine it may keep
#
# <image> is the platform image of this commit, by digest. The target is an
# S3 server on this machine beside the cell, which outlives it, as a bucket
# at a provider does. With `sftp` it is a storage box, which someone enters
# once the cell runs.
set -euo pipefail
source "$(dirname "$0")/machine.sh"
fail_more() {
  kc -n cell-system get configmap cell-move-in cell-found-backups -o yaml || true
  kc -n cell-system logs deploy/keycloak -c database --tail=20 || true
  person ask GET /v0/backup-target || true
  tail -n 20 "$work/sshd.log" 2>/dev/null || true
}

log "a backup target beside the cell"
if [ "${2:-}" = sftp ]; then
  box_new
  stored=/srv/box/files/backups
else
  target_new
  stored=$work/target/cell-backups/$domain
fi

log "the first cell"
cell_install

log "someone works here, with a password and a second factor of their own"
person_new
if [ "${2:-}" = sftp ]; then
  log "they enter their storage box for the backups"
  box_enter
fi

log "someone sets the cell up: a model provider, the company's name, an agent that asks first"
llm=sk-$(rand)
kc -n cell-system create secret generic cell-agent-llm --from-literal=order=anthropic --from-literal=anthropic.provider=anthropic --from-literal=anthropic.apiKey="$llm" >/dev/null
kc -n cell-system patch configmap cell-company --type merge -p '{"data":{"name":"Bakery Berg"}}' >/dev/null
since=$(date -u +%FT%TZ)
kc patch agents.cell.internal ops --type merge -p '{"spec":{"askFirst":["restart"]}}' >/dev/null
settings() { kc -n cell-system get configmap cell-settings-backup -o jsonpath="{.data.$1}"; }
copied() { [[ $(settings saved) > $since ]]; }
within 8 "what was set does not reach the target" copied

log "they work in an app that keeps files, a database and a key of its own"
app_new
app_key() { umami get secret -o json | python3 -c 'import json,sys; print(sorted((s["metadata"]["name"], s["data"]["password"]) for s in json.load(sys.stdin)["items"] if s["metadata"]["name"].endswith("admin") and "password" in s.get("data", {})))'; }
key=$(app_key)
[[ $key == *admin* ]] || fail "the app has no key of its own: $key"
backup_now >/dev/null

log "they open a copy of the app from that backup"
umami exec deploy/umami -c app -- sh -c 'echo later >/app/cell-geo/note.txt'
copy=$(person ask POST /v0/apps/umami/copy '{"reason":"a look into the backup"}') || fail "no copy could be asked for"
copy=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["name"])' "$copy")
opened() {
  case $(kc get changerequest "$copy" -o jsonpath='{.status.phase}') in
  Succeeded) ;;
  Failed) fail "the copy did not come up: $(kc get changerequest "$copy" -o jsonpath='{.status.message}')" ;;
  *) return 1 ;;
  esac
}
within 20 "the copy does not come up" opened
# Done means with its data: nobody opens an empty copy (E-908).
[ "$(kc -n app-umami-copy exec deploy/umami-copy -c app -- cat /app/cell-geo/note.txt)" = "$note" ] || fail "the copy is done without the backup's files"
[ "$(kc -n app-umami-copy exec "$(kc -n app-umami-copy get cluster db -o jsonpath='{.status.currentPrimary}')" -c postgres -- psql -U postgres -d "$(umami get cluster db -o jsonpath='{.spec.bootstrap.*.database}')" -Atc 'select note from cell_note')" = "$note" ] || fail "the copy is done without the backup's database"
[ "$(umami exec deploy/umami -c app -- cat /app/cell-geo/note.txt)" = later ] || fail "the copy changed its original"
umami exec deploy/umami -c app -- sh -c "echo $note >/app/cell-geo/note.txt"
person ask DELETE '/v0/apps/umami-copy?deleteData=true' >/dev/null || fail "the copy could not be removed"

log "someone keeps the emergency sheet"
person ask POST /v0/emergency-sheet >"$work/sheet.html" || fail "there is no emergency sheet"
sed -n 's/.*<code id="code"[^>]*>\([^<]*\)<.*/\1/p' "$work/sheet.html" >"$work/code"
[ -s "$work/code" ] || fail "the sheet holds no code"
echo "its code has $(wc -c <"$work/code") characters"

log "the database of the sign-in reaches the backup target"
completed() { kc -n cell-system get backups.postgresql.cnpg.io -o jsonpath='{range .items[*]}{.spec.cluster.name}={.status.phase}{"\n"}{end}' | grep -qx "$1=completed"; }
within 10 "no base backup of the accounts" completed identity-db
within 10 "no base backup of the platform's records" completed cell-db

log "a cell from before its accounts were in the backup: a running database gains its archive"
idb() { kc -n cell-system get cluster identity-db -o jsonpath="$1"; }
archiver() { [ "$(kc -n cell-system get pods -l cnpg.io/cluster=identity-db,cnpg.io/podRole=instance -o jsonpath='{range .items[*]}{.spec.initContainers[*].name}{end}' | grep -c plugin-barman-cloud)" = "$1" ] &&
  kc -n cell-system wait --for=condition=Ready pod -l cnpg.io/cluster=identity-db,cnpg.io/podRole=instance --timeout=1s; }
kc -n cell-system scale deployment cell-operator --replicas=0 >/dev/null
kc -n cell-system wait --for=delete pod -l app.kubernetes.io/name=cell-operator --timeout=120s >/dev/null || fail "the operator does not stop"
kc -n cell-system patch cluster identity-db --type json -p '[{"op":"remove","path":"/spec/plugins"}]' >/dev/null
kc -n cell-system delete scheduledbackups.postgresql.cnpg.io identity-db-daily >/dev/null
kc -n cell-system delete backups.postgresql.cnpg.io identity-db-base >/dev/null
within 10 "the database does not restart without its archive" archiver 0
kc -n cell-system scale deployment cell-operator --replicas=1 >/dev/null
# holds_base: the target holds a base backup of the database's archive now.
holds_base() {
  local sn
  sn=$(idb '{.spec.plugins[0].parameters.serverName}')
  [ -n "$sn" ] && [ -n "$(kc -n cell-system get objectstores.barmancloud.cnpg.io identity-db-backup -o jsonpath="{.status.serverRecoveryWindow.$sn.firstRecoverabilityPoint}")" ]
}
within 10 "a database that gains its archive gets no base backup" holds_base
[ "$(kc -n cell-system get backups.postgresql.cnpg.io identity-db-base -o jsonpath='{.status.phase}')" = completed ] || fail "the first base backup is not the platform's"
person sign-in || fail "the person cannot sign in after the database restarted"

primary=$(kc -n cell-system get cluster identity-db -o jsonpath='{.status.currentPrimary}')
sql() { kc -n cell-system exec "$primary" -c postgres -- psql -U postgres -Atc "$1"; }
# What was written since goes with the next file of the log, at the latest
# after 5 minutes; now, for the test.
wal=$(sql "select pg_walfile_name(pg_switch_wal())")
archived() { [ "$(sql "select last_archived_wal >= '$wal' from pg_stat_archiver")" = t ]; }
within 5 "the last changes do not reach the target" archived
[ -d "$stored/apps/cell-identity/crypt" ] || fail "nothing at apps/cell-identity in the target"
# Encrypted before it leaves the cell: neither the person nor a name of the
# database's files is to be read there.
! grep -rqa "$(person name)" "$stored" || fail "the target holds the person's name in the clear"
! grep -rqa "$llm" "$stored" || fail "the target holds the provider's key in the clear"
[ -z "$(find "$stored/apps/cell-identity" -name '*backup.info*' -o -name '*0000000100000000*')" ] || fail "the target shows the names of the files"

log "the machine is lost"
cell-remove --purge --yes || fail "the cell did not go"
[ ! -e /etc/cell ] && [ ! -e /var/lib/rancher ] && [ ! -e /var/lib/longhorn ] || fail "something of the first cell is still here"

# Over the bucket it is also months later: the release that is installed then
# has the next major version of the database (E-1431).
[ "${2:-}" = sftp ] || later_release
log "a new cell from the emergency sheet alone, its code pasted into the terminal"
lost=$SECONDS
unset "${!CELL_@}"
OPERATOR_IMAGE=$image python3 "$root/test/paste.py" "$work/code" "$release/deploy/install.sh" || fail "the cell did not install from its sheet"
echo "the cell is back after $(((SECONDS - lost) / 60)) minutes"
[ ! -e /etc/cell/recovery.env ] || fail "the code is still on the machine"
authority
from=$(kc -n cell-system get cluster identity-db -o jsonpath='{.metadata.annotations.cell\.internal/restored-from}')
[ -n "$from" ] || fail "the new cell began without the accounts of the lost one"
[ "$(kc -n cell-system get secret identity-platform -o jsonpath='{.data.token}' | base64 -d)" != "$pt" ] || fail "the new cell has the lost one's secret: this proves nothing"
person sign-in || fail "the person cannot sign in on the new cell"
[ -z "$(kc -n cell-system get secret cell-first-link --ignore-not-found -o name)" ] || fail "the link for a first admin is still open"
[[ $(settings from) == 2* && -z $(settings missing) ]] || fail "the settings did not come back whole: $(kc -n cell-system get configmap cell-settings-backup -o jsonpath='{.data}')"
[ "$(kc -n cell-system get secret cell-agent-llm -o jsonpath='{.data.anthropic\.apiKey}' | base64 -d)" = "$llm" ] || fail "the provider's key did not come back"
[ "$(kc -n cell-system get configmap cell-company -o jsonpath='{.data.name}')" = "Bakery Berg" ] || fail "the company's name did not come back"
[ "$(kc get agents.cell.internal ops -o jsonpath='{.spec.askFirst}')" = '["restart"]' ] || fail "the agent does not ask first any more"
within 10 "no base backup of the accounts from the new cell" completed identity-db
healthy() { ! kc -n cell-system get configmap cell-health -o jsonpath='{.data}' | grep -q 'identity-db-backup'; }
within 5 "the new cell warns about the backup of the accounts" healthy

log "the app comes back by itself, with what it held"
within 30 "the app does not come back by itself" ready
within 15 "the app came back without its files or its database" holds_note
[ "$(app_key)" = "$key" ] || fail "the app has other keys than before"
if [ "${2:-}" != sftp ]; then
  within 20 "the databases do not get to the next major version" on_major 19
  holds_note || fail "the app lost its file or its record on the way to the next major version"
  person sign-in || fail "the person cannot sign in after the accounts moved"
fi
echo "everything is back after $(((SECONDS - lost) / 60)) minutes"

log "passed: the accounts came back from $from, what was set from $(settings from), the app with its data"
