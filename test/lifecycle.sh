#!/usr/bin/env bash
# The life of a cell from one end to the other (E-1430): this machine becomes
# a cell with a backup target, a person works in it, the installer runs once
# more and starts nothing of it again, and then it is
#   1. stopped from the console with its data kept, and brought back by the
#      installation alone, its data as an older release left it;
#   2. stopped again, with the removal killed in the middle, and brought back;
#   3. moved: its final export, the machine emptied, and a new cell with a
#      backup key of its own that brings everything in, their assistant too,
#      which nobody can read on the way, makes backups of its own in the same
#      storage and brings an app back from one;
#   4. deleted for good, with its backups and every export. The backups of the
#      cell before it stay as they were through all of it.
# The person signs in after each, under the same id, and finds what they wrote.
#
#   sudo CELL_TEST_MACHINE=throwaway test/lifecycle.sh <image>    on a fresh Ubuntu machine it may keep
#
# <image> is the platform image of this commit, by digest.
set -euo pipefail
source "$(dirname "$0")/machine.sh"
fail_more() {
  person ask GET /v0/end || true
  kc get restores.cell.internal -o custom-columns=NAME:.metadata.name,APP:.spec.app,PHASE:.status.phase,STEP:.status.step,SAYS:.status.message || true
  kc get apps.cell.internal -o custom-columns=NAME:.metadata.name,PHASE:.status.phase,HELD:.status.pausedBy,SAYS:'.status.conditions[*].message' || true
  systemctl list-units --all --plain 'cell-*' 'k3s*' || true
  kc -n cell-system get configmap cell-end cell-move-in cell-format -o yaml || true
  kc -n cell-system get pods -l app.kubernetes.io/name=cell-end -o wide || true
  journalctl -u cell-end --no-pager -n 60 || true
  cell-remove --check || true
}
stopped() { [ -s /etc/cell/kept ] && [ ! -e /usr/local/bin/k3s ] && ! systemctl is-active --quiet cell-end; }
# off: nothing of the cell runs, and its data is there.
off() {
  local left
  left=$(cell-remove --check) && fail "the kept data is not named: $left"
  ! grep -q 'On this machine, of the cell' <<<"$left" || fail "something else than the data stayed: $left"
  ! pgrep -f '/var/lib/rancher|containerd-shim|longhorn' >/dev/null || fail "something still runs: $(pgrep -af '/var/lib/rancher|containerd-shim|longhorn')"
  [ -f /var/lib/rancher/k3s/server/db/state.db ] && [ -n "$(ls /var/lib/longhorn/replicas)" ] || fail "the data is gone"
}
# back: the installation alone, as the console says it, brings all of it back.
back() {
  local since=$SECONDS
  (unset "${!CELL_@}"; OPERATOR_IMAGE=$image "$release/deploy/install.sh" </dev/null) || fail "the cell did not come back over its data"
  [ ! -e /etc/cell/kept ] || fail "the cell is back and its data still counts as left"
  authority
  within 5 "the person cannot sign in on the cell that came back" person sign-in
  within 15 "the app does not run again" ready
  within 10 "the app came back without its file or its record" holds_note
  [ -z "$(person ask GET /v0/end | field ordered)$(person ask GET /v0/end | field failed)" ] || fail "the order to end is still there"
  echo "back with everything after $(((SECONDS - since) / 60)) minutes"
}

log "a backup target beside the cell"
target_new
log "the first cell"
cell_install
log "someone works here"
person_new
app_new

log "their assistant forgets everything, and is brought back from its backup"
own_new
kept_at=$(backup_now "$own")
own_files "rm -r /opt/data/chats" || fail "the assistant could not forget"
person ask POST "/v0/apps/$own/restore" "$(printf '{"backup":"%s","reason":"it forgot"}' "$kept_at")" >/dev/null || fail "the assistant's backup could not be asked for"
within 15 "the assistant does not remember" holds_own

log "a backup from now, for later"
old=$(backup_now)
# pg_upgrade refuses a database that nobody may connect to: the app's stays
# where it is, whatever comes.
app_sql "create database odd" >/dev/null
app_sql "alter database odd allow_connections false" >/dev/null

log "the same release once more, as an update in which nothing is new: no part of the cell starts again"
# parts: what each part runs, a line for each setting. Another setting is a restart.
# The copies in which the platform tries a backup come and go by themselves.
parts() {
  kc get deployments,statefulsets,daemonsets,clusters.postgresql.cnpg.io -A -o json | python3 -c 'import json, sys
def lines(x, at):
    if isinstance(x, (dict, list)) and x:
        for k, v in x.items() if isinstance(x, dict) else enumerate(x): yield from lines(v, f"{at}.{k}")
    else: yield f"{at} {x}"
for i in json.load(sys.stdin)["items"]:
    m = i["metadata"]
    if m["namespace"].endswith("-rtest"): continue
    print(*lines(i["spec"].get("template", i["spec"]), "{}/{}/{}".format(m["namespace"], i["kind"], m["name"])), sep="\n")' | sort
}
was=$(parts)
(unset "${!CELL_@}"; OPERATOR_IMAGE=$image "$release/deploy/install.sh" </dev/null) || fail "the installer does not run a second time"
news=$(diff <(echo "$was") <(parts)) || fail "the same release starts parts of the cell again: $news"

log "1. they stop the cell in the console and keep the data"
now=$(kc -n cell-system get configmap cell-format -o jsonpath='{.data.format}')
# The first release left its data, every step of internal/format/steps.go
# behind: they all run at once. The order comes first: from then on the API
# takes the cell for one that is being updated, and changes nothing.
first=$(sed -n 's/^const First = //p' "$root/internal/format/format.go")
[ "$first" -lt "$now" ] || fail "no older form of the data to start from: $first, $now"
[ "$(person ask POST /v0/end '{"stays":"data","domain":"'"$domain"'"}' | field ordered.stays)" = data ] || fail "the order was not taken"
kc -n cell-system patch configmap cell-format --type merge -p "{\"data\":{\"format\":\"$first\"}}" >/dev/null
within 15 "the cell does not stop" stopped
! journalctl -u cell-end --no-pager | grep 'Not everything went' -A 5 || fail "the removal from the console did not end well"
off
log "1. months later, the installation of a release with the next major version of the database brings it back"
later_release
back
within 20 "the platform's databases do not get to the next major version" on_major 19 cell-system/identity-db cell-system/cell-db
log "1. the app's database does not get over, and goes on as before"
held() { [[ $(umami get cluster db -o jsonpath='{.metadata.annotations.cell\.internal/version-held}') == *" failed" ]]; }
within 20 "nothing says that the app's database stayed" held
within 10 "the app's database is not back on its own version, with a full copy" on_major 18 app-umami/db
within 10 "the app does not run on its own version" ready
holds_note || fail "the app lost its file or its record where the move failed"
person sign-in || fail "the person cannot sign in after the accounts moved"
[ "$(kc -n cell-system get configmap cell-format -o jsonpath='{.data.format}')" = "$now" ] || fail "the data did not move on to form $now"

log "1. they bring back the backup from before all that"
app_sql "update cell_note set note = 'later'" >/dev/null
person ask POST /v0/apps/umami/restore "$(printf '{"backup":"%s","reason":"as it was"}' "$old")" >/dev/null || fail "the old backup could not be asked for"
within 20 "the old backup does not come back" holds_note
within 20 "the app does not run on what came back" ready
within 20 "what came back does not get to the next major version" on_major 19
holds_note || fail "the old backup lost something on its way to the next major version"

log "1. another cell took its backups over, and this one is switched on again: it writes nothing there"
mine=$work/target/$(backups_at)/apps
[ -s "$mine/.holder" ] || fail "the folder does not say which cell writes there"
kc -n cell-system exec deployment/backup-gateway -c rclone -- sh -c 'echo "0000000000000000 2026-12-01T10:00:00Z" | rclone rcat "target:$(cat /target/root)/apps/.holder"' || fail "the folder could not be given to another cell"
kc -n cell-system delete configmap backup-target-status >/dev/null
kc -n cell-system rollout restart deployment/backup-gateway deployment/cell-operator >/dev/null
kc -n cell-system rollout status deployment/backup-gateway --timeout=5m >/dev/null || fail "the gateway does not start again"
sleep 45 # the one before it is gone
theirs() { find "$mine" -type f -exec sha256sum {} + | sort -k 2; }
stay=$(theirs)
elsewhere() { [[ $(person ask GET /v0/backup-target | field recheck.message) == "Another cell goes on with these backups (since 2026-12-01 10:00 UTC)"* ]]; }
within 10 "nothing says that another cell goes on with the backups: $(person ask GET /v0/backup-target)" elsewhere
app_sql "select pg_switch_wal()" >/dev/null
person ask POST /v0/backups '{"apps":["umami"]}' >/dev/null || echo "no backup is taken on"
sleep 120
[ "$(theirs)" = "$stay" ] || fail "it writes to the other cell's backups: $(diff <(echo "$stay") <(theirs) | head -n 20)"

log "2. the removal is killed in the middle"
timeout -s KILL 25 cell-remove --keep-data --yes || true
# What it had started ends by itself and holds the lock until then.
again() { cell-remove --keep-data --yes; }
within 5 "the removal does not go on where it was killed" again
off
log "2. the installation brings it back, and with it its backups"
back
[[ $(cat "$mine/.holder") != 0000* ]] || fail "the cell that came back over its data does not take its backups on again"
backup_now >/dev/null

log "3. they start with a second app, and take the final export"
sealed_new
folder=$(person ask POST /v0/exports '{"final":true}' | field folder)
[ -n "$folder" ] || fail "no export could be asked for"
exported() {
  case $(kc get exports.cell.internal -o jsonpath="{range .items[?(@.spec.folder=='$folder')]}{.status.phase}{end}") in
  Completed) ;;
  Failed) fail "the export is not complete: $(kc get exports.cell.internal -o yaml)" ;;
  *) return 1 ;;
  esac
}
within 20 "the export does not end" exported
[ -f "$work/target/cell-backups/exports/$folder/export.json" ] || fail "the export is not in the target: $(ls "$work/target/cell-backups" "$work/target/cell-backups/exports")"
part=$work/target/cell-backups/exports/$folder/apps/$own
[ -n "$(find "$part/files" -type f)" ] || fail "the assistant is not in the export"
! grep -rqF "$own_says" "$part" && [ -z "$(find "$part" -name "*$own_says*")" ] || fail "whoever reads the export reads what the assistant was told"
log "3. the old cell goes from its machine, the backups stay"
before=$(backups_at)
cell-remove --purge --yes || fail "the cell did not go"
[ ! -e /etc/cell ] && [ ! -e /var/lib/rancher ] && [ ! -e /var/lib/longhorn ] && [ ! -e /opt/cell ] || fail "something of the old cell is still here"
[ -n "$(find "$work/target/$before/apps" -type f | head -n 1)" ] || fail "the backups went with the machine"
former() { (cd "$work/target" && find "$before" -type f -exec sha256sum {} + | sort -k 2); }
stay=$(former)
log "3. a new cell brings it all in"
old_key=$CELL_BACKUP_PASSWORD
CELL_BACKUP_PASSWORD=$(rand)
CELL_MOVE_IN=newest CELL_MOVE_IN_KEY=$old_key cell_install
pt=$(kc -n cell-system get secret identity-platform -o jsonpath='{.data.token}' | base64 -d)
CELL_PLATFORM_SECRET=$pt person arrive "http://$(kc -n cell-system get svc keycloak -o jsonpath='{.spec.clusterIP}'):8080" || fail "the person's account did not come along"
person sign-in || fail "the person cannot sign in on the new cell"
within 30 "the app does not come along" ready
within 15 "the app came without its file or its record" holds_note
within 30 "the second app does not come along" sealed_up
within 15 "the second app came without its note, its key or its bucket" holds_sealed
within 30 "their assistant came without what it was told" holds_own
[ -z "$(kc -n cell-system get secret cell-move-in-key -o jsonpath='{.data.given}')" ] || fail "the old cell's backup key stays in the new one"
within 10 "the person does not get into the apps that came along" opens
moved() { [ "$(person ask GET /v0/move-in | field run.phase)" = Completed ]; }
within 10 "the move does not end" moved

log "3. the new cell makes backups of its own, and an app comes back from one"
new=$(backup_now)
backup_now sealed >/dev/null
app_sql "update cell_note set note = 'lost'" >/dev/null
umami exec deploy/umami -c app -- rm /app/cell-geo/note.txt || fail "the file could not be lost"
person ask POST /v0/apps/umami/restore "$(printf '{"backup":"%s","reason":"as it was"}' "$new")" >/dev/null || fail "the new cell's backup could not be asked for"
within 20 "the new cell's backup does not come back" holds_note
within 20 "the app does not run on what came back" ready
[ "$(former)" = "$stay" ] || fail "the new cell changed the backups of the old one: $(diff <(echo "$stay") <(former) | head -n 20)"
log "3. they send its backups into the old cell's folder, and it keeps its own beside them"
first=$(backups_at)
person ask PUT /v0/backup-target "$(printf '{"endpoint":"%s","region":"us-east-1","bucket":"cell-backups","accessKey":"%s","secretKey":"%s","privateNetwork":true,"prefix":"%s"}' \
  "$target_url" "$CELL_BACKUP_S3_ACCESS_KEY" "$CELL_BACKUP_S3_SECRET_KEY" "${before#*/}")" >/dev/null || fail "the old folder could not be asked for"
beside() { [[ $(backups_at) == "$before"-?????? ]] && [ "$(person ask GET /v0/backup-target | field check.state)" = passed ]; }
within 15 "the cell does not keep its backups beside the old ones: $(person ask GET /v0/backup-target)" beside
backup_now >/dev/null
[ "$(former)" = "$stay" ] || fail "the new cell changed the backups of the old one: $(diff <(echo "$stay") <(former) | head -n 20)"

log "4. everything goes, the backups and exports too"
person ask POST /v0/exports '{}' >/dev/null || fail "no second export could be asked for"
sleep 20
[ "$(person ask GET /v0/end | field exports)" = 2 ] || fail "the plan does not count both exports: $(person ask GET /v0/end)"
cell-remove --purge-backups --yes || fail "the cell did not go with its backups"
# What a cell kept before its backups moved stays there, too (E-403).
left=$(cd "$work/target" && find . \( -path "./$before" -o -path "./$first" \) -prune -o -type f -print | head -n 20)
[ -z "$left" ] || fail "the target still holds: $left"
[ "$(former)" = "$stay" ] || fail "the backups of the cell before it changed: $(diff <(echo "$stay") <(former) | head -n 20)"
[ ! -e /etc/cell ] && [ ! -e /var/lib/rancher ] && [ ! -e /var/lib/longhorn ] || fail "something of the cell is still here"

log "passed: stopped and brought back twice, moved, and deleted with its backups"
