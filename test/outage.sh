#!/usr/bin/env bash
# What a cell must live through without anyone's help (E-1058): this machine
# becomes a cell where someone works in an app, then things go wrong, one
# after the other, each as a company meets it:
#   older     Longhorn and Kubernetes one version back, which the next
#             installation brings up to date while the app runs; only first
#   crowded   an update changes the sign-in while apps asked for all the memory
#   parts     every part of the platform is killed, one after the other
#   power     the power goes, and comes back while the internet is away
#   target    the backup target is away until the app's database runs full
#   database  something fills the database's volume to the last byte
#   disk      the power goes while the disk is fuller than new data may make it
#   full      the disk runs full, and someone makes room again
#   damaged   the backup target loses files of the app's backups
#   failing   one of two mirrored disks fails, and another one meets damage
#   memory    the app takes more memory than it may, then others take all the
#             machine has, for ten minutes, and all the processes it can have
#   build     an app of one's own is built: its build has to make room for
#             another app, and the power goes while it begins again
#   builds    two apps of one's own are built at once, and everything is backed
#             up, on a machine with memory left for one build
#   broken    the app's database is destroyed, and someone brings the app back
#             from its backup
#   second    a second machine, which the app runs on, loses its power and comes
#             back, then never comes back; only by itself
# After each, and with nobody touching the cell, the person signs in, the app
# runs and holds what it held.
#
#   sudo CELL_TEST_MACHINE=throwaway test/outage.sh <image> [part...]    on a fresh Ubuntu machine it may keep
#
# <image> is the platform image of this commit, by digest. Without parts it
# runs them all but `second`, in this order.
set -euo pipefail
source "$(dirname "$0")/machine.sh"
source "$(dirname "$0")/second.sh"
shift
parts=${*:-older crowded parts power target database disk full damaged failing memory build builds broken}
fail_more() {
  df -h /
  kc get configmap -n cell-system cell-health -o jsonpath='{.data}' | head -c 6000
  kc get nodes -o jsonpath='{range .items[*]}{.metadata.name}{" "}{.status.conditions}{"\n"}{end}'
  kc -n longhorn-system get volumes.longhorn.io,replicas.longhorn.io,nodes.longhorn.io
  kc get events -A --sort-by=.lastTimestamp | tail -n 40
  kc get nodes,pods -A -o wide
  kc get restores.cell.internal -A -o yaml | tail -n 80
  journalctl -u k3s --no-pager -n 40
}

# whole: every part of the cell runs. Pods of jobs that ended do not count.
whole() {
  [ -z "$(kc get deployments,statefulsets,daemonsets -A -o json | python3 -c '
import json, sys
for o in json.load(sys.stdin)["items"]:
    s = o.get("status", {})
    want = s.get("desiredNumberScheduled", 0) if o["kind"] == "DaemonSet" else o["spec"].get("replicas", 1)
    if s.get("numberReady", s.get("readyReplicas", 0)) < want:
        print(o["metadata"]["namespace"], o["metadata"]["name"])')" ]
}
# Only the right password with a code nobody used yet: the tries with wrong
# ones that `sign-in` makes, once every few seconds, lock the person out.
signs_in() { person ask GET /v0/whoami; }
# back <minutes> <after what> waits until everything is as it was, and says
# how long the person could not sign in and how long the app was away.
back() {
  local since=$SECONDS
  within "$1" "nobody can sign in $2" signs_in
  echo "sign-in after $((SECONDS - since)) s"
  within "$1" "the app does not run $2" ready
  within 5 "the app lost its file or its record $2" holds_note
  echo "the app after $((SECONDS - since)) s"
  within "$1" "a part of the cell does not run $2" whole
  echo "everything after $((SECONDS - since)) s"
}

# internet_away: pods reach only private networks, and the machine none of
# the image registries. Packets are dropped, as on a dead line. The rest of
# the machine keeps its own way out, which this test's log takes.
registries="ghcr.io pkg-containers.githubusercontent.com docker.io registry-1.docker.io auth.docker.io production.cloudflare.docker.com quay.io cdn.quay.io registry.k8s.io gcr.io public.ecr.aws raw.githubusercontent.com"
internet_away() {
  iptables -t mangle -N outage
  for net in 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 169.254.0.0/16 224.0.0.0/4 100.64.0.0/10; do iptables -t mangle -A outage -d "$net" -j RETURN; done
  iptables -t mangle -A outage -j DROP
  iptables -t mangle -I FORWARD -s 10.42.0.0/16 -j outage
  for r in $registries; do echo "192.0.2.1 $r # outage"; done >>/etc/hosts
}
internet_back() {
  iptables -t mangle -D FORWARD -s 10.42.0.0/16 -j outage
  iptables -t mangle -F outage
  iptables -t mangle -X outage
  sed -i '/# outage$/d' /etc/hosts
}

# fill <percent> fills the machine's disk up to so much.
fill() {
  local size used
  read -r size used < <(df --output=size,used -k / | tail -1)
  local more=$((size * $1 / 100 - used))
  [ "$more" -le 0 ] || fallocate -l "${more}K" /var/lib/outage.fill
  df -h / | tail -1
}
unfill() { rm -f /var/lib/outage.fill; df -h / | tail -1; }

db_pod() { umami get cluster db -o jsonpath='{.status.currentPrimary}'; }
db_exec() { umami exec "$(db_pod)" -c postgres -- "$@"; }
db_used() { db_exec df --output=pcent /var/lib/postgresql/data | tail -1 | tr -dc 0-9; }

# crash <namespace>/<label> kills the container's own processes, not the pod:
# a crash, not a deletion.
crash() {
  local pid
  [ -n "$(kc -n "${1%%/*}" get pods -l "${1#*/}" -o name)" ] || fail "no pod is ${1}: the test looks for something that is not there"
  echo "- $1"
  for pid in $(kc -n "${1%%/*}" get pods -l "${1#*/}" -o jsonpath='{range .items[*].status.containerStatuses[*]}{.containerID}{"\n"}{end}' | sed 's|containerd://||' | xargs -n1 -r k3s crictl inspect -o go-template --template '{{.info.pid}}' 2>/dev/null); do
    kill -KILL "$pid" 2>/dev/null || true
  done
}

parts_die() {
  log "every part of the platform is killed, one after the other"
  local p i said=
  for p in cell-system/app.kubernetes.io/name=cell-operator cell-system/app.kubernetes.io/name=cell-api cell-system/app.kubernetes.io/name=keycloak \
    cell-system/cnpg.io/cluster=identity-db cell-system/cnpg.io/cluster=cell-db kube-system/app.kubernetes.io/name=traefik kube-system/k8s-app=kube-dns \
    cnpg-system/app.kubernetes.io/name=cloudnative-pg app-umami/cnpg.io/cluster=db; do
    crash "$p"
  done
  back 10 "after its parts were killed"
  # Who wants to sign in while only the sign-in is away reads so (E-1061).
  crash cell-system/app.kubernetes.io/name=keycloak
  for i in {1..120}; do
    said=$(curl -sk -m 5 -H 'Accept: text/html' "https://auth.$domain/realms/cell" | grep -o '<h1>.*</h1>' || true)
    [ -z "$said" ] || break
    sleep 0.5
  done
  echo "at the sign-in's address: ${said:-nothing to read}"
  [ -n "$said" ] || fail "whoever wants to sign in while the sign-in restarts reads nothing"
  back 10 "after the sign-in was killed"
}

power_goes() {
  log "the power goes, and comes back while the internet is away"
  internet_away
  power_cut
  power_back
  back 15 "after a power cut without internet"
  internet_back
}

target_goes() {
  log "the backup target is away until the app's database runs full"
  app_sql "create table filler (x text)" >/dev/null
  target_down
  # Each file of the log has 16 MB, closed every five minutes in a database
  # that is written to.
  local i=0 was
  next_file() { app_sql "insert into filler values ('$i'); select pg_switch_wal()" >/dev/null 2>&1 || true; }
  next_file
  archiving() { [ "$(umami get cluster db -o jsonpath='{.status.conditions[?(@.type=="ContinuousArchiving")].status}')" = "$1" ]; }
  within 10 "the database does not say that its log stays here" archiving False
  # The platform waits an hour before it gives up the minutes; the hour is
  # over now.
  umami get cluster db -o json | python3 -c 'import json, sys
s = json.load(sys.stdin)["status"]
for c in s["conditions"]:
    if c["type"] == "ContinuousArchiving": c["lastTransitionTime"] = "2020-01-01T00:00:00Z"
print(json.dumps({"status": {"conditions": s["conditions"]}}))' >"$work/patch"
  umami patch cluster db --subresource=status --type merge --patch-file "$work/patch" >/dev/null
  was=$(db_used)
  for i in $(seq 600); do
    [ "$(db_used 2>/dev/null || echo 0)" -lt 86 ] || break
    next_file
  done
  [ "$i" -lt 600 ] || fail "the database's volume does not fill: $was % to $(db_used) %"
  echo "its volume went from $was % to $(db_used) % in $i files"
  makes_room() { local u; u=$(db_used) && [ "$u" -lt 60 ]; }
  within 20 "the log fills the database's volume and nothing stops it" makes_room
  back 10 "while the backup target is away"
  echo "its volume is at $(db_used) % again"
  log "the backup target is back"
  target_up
  based() {
    local sn
    sn=$(umami get cluster db -o jsonpath='{.spec.plugins[0].parameters.serverName}')
    [ -n "$sn" ] && [ -n "$(umami get objectstores.barmancloud.cnpg.io -o jsonpath="{.items[0].status.serverRecoveryWindow.$sn.firstRecoverabilityPoint}")" ]
  }
  within 45 "the database is not backed up again" based
  back 5 "after the backup target came back"
}

database_full() {
  log "something fills the database's volume to the last byte"
  local had
  size() { umami get pvc -l cnpg.io/cluster=db -o jsonpath='{.items[0].status.capacity.storage}'; }
  had=$(size)
  app_sql "create table if not exists filler (x text)" >/dev/null
  db_exec sh -c 'f=$(df --output=avail -B1 /var/lib/postgresql/data | tail -1); fallocate -l "$f" /var/lib/postgresql/data/filler || dd if=/dev/zero of=/var/lib/postgresql/data/filler bs=1M; true' >/dev/null 2>&1 || true
  app_sql "insert into filler select repeat('x', 1000) from generate_series(1, 100000)" >/dev/null 2>&1 || true
  app_sql "select pg_switch_wal()" >/dev/null 2>&1 || true
  echo "its volume is at $(db_used 2>/dev/null || echo '?') %"
  larger() { local now; now=$(size) && [ -n "$now" ] && [ "$now" != "$had" ]; }
  within 25 "a full database gets no more room" larger
  echo "its volume grew from $had to $(size)"
  back 15 "after its database ran full"
  db_exec rm -f /var/lib/postgresql/data/filler
}

disk_high() {
  log "the power goes while the disk is at 84 %"
  fill 84
  sleep 60
  power_cut
  power_back
  back 20 "after a power cut with a disk at 84 %"
  unfill
}

disk_full() {
  log "the disk runs full"
  fill 98
  sleep 300
  # Whoever makes room must get in.
  within 5 "nobody can sign in while the disk is full" signs_in
  kc get pods -A --no-headers | grep -v 'Running\|Completed' || true
  log "someone makes room again"
  unfill
  back 20 "after the disk was full"
}

# app_says <jsonpath> prints something of the app's status, note_app <merge
# patch> changes it: the days between two restore tests are over now.
app_says() { kc get app umami -o jsonpath="{.status.$1}"; }
note_app() { kc patch app umami --subresource=status --type merge -p "{\"status\":$1}" >/dev/null; }
packs() { find "$work/target" -type f -path '*umami*' -regex '.*/data/[0-9a-f][0-9a-f]/[0-9a-f]*'; }

target_damaged() {
  log "the backup target loses files of the app's backups"
  local n at
  tested() { [ -n "$(app_says restoreTest.at)" ]; }
  within 40 "the app's backup was never tried out" tested
  [ "$(app_says restoreTest.passed)" = true ] || fail "the restore test failed before anything was damaged: $(app_says restoreTest)"
  n=$(packs | wc -l)
  [ "$n" -gt 0 ] || { find "$work/target" -type f | head -50; fail "no file of the app's backups at the target"; }
  packs | xargs rm
  echo "$n files are gone"
  at=$(date -u +%FT%TZ)
  note_app '{"restoreTest":null}'
  found() { [ "$(app_says restoreTest.passed)" != true ] && [[ $(app_says restoreTest.message) =~ "volumes: "|"the app's keys: " ]]; }
  within 40 "the restore test does not find that files are gone" found
  echo "found: $(app_says restoreTest.message | head -c 300)"
  mended() {
    kc get backups.cell.internal -o json | python3 -c 'import json, sys
sys.exit(not any(b["spec"]["app"] == "umami" and b["metadata"]["creationTimestamp"] > sys.argv[1] and b["status"].get("phase") == "Completed" and "damage in" in b["status"].get("message", "")
    for b in json.load(sys.stdin)["items"]))' "$at"
  }
  within 20 "no backup repaired what is gone" mended
  kc get backups.cell.internal -o jsonpath='{range .items[*]}{.metadata.name}{": "}{.status.message}{"\n"}{end}' | grep umami | tail -n 3
  note_app '{"restoreTest":{"at":"2020-01-01T00:00:00Z"}}'
  whole_again() { [ "$(app_says restoreTest.passed)" = true ]; }
  within 40 "the repaired backup does not come back" whole_again
  back 5 "after its backups were damaged"
}

disks_fail() {
  log "one of two mirrored disks fails, and another one meets damage"
  local a b c node
  apt-get install -yq mdadm >/dev/null 2>&1 || fail "mdadm could not be installed"
  for f in a b c; do truncate -s 64M "$work/disk-$f"; done
  a=$(losetup -f --show "$work/disk-a") b=$(losetup -f --show "$work/disk-b") c=$(losetup -f --show "$work/disk-c")
  mdadm --create /dev/md77 --run --level=1 --raid-devices=2 --metadata=1.2 "$a" "$b" || fail "no mirrored disks could be made"
  mkfs.ext4 -q "$c" && mkdir -p "$work/mnt" && mount "$c" "$work/mnt"
  node=$(kc get nodes -o jsonpath='{.items[0].metadata.name}')
  says() { kc get node "$node" -o jsonpath='{.metadata.annotations.cell\.internal/disks}'; }
  warned() { person ask GET /v0/health | grep -q "disk-failing/$node"; }
  fine() { [ "$(says)" = none ]; }
  calm() { person ask GET /v0/health >"$work/health" && ! grep -q "disk-failing/" "$work/health"; }
  within 15 "the machine does not say that its disks are fine" fine
  mdadm /dev/md77 --fail "$b"
  echo 1 >"/sys/fs/ext4/${c##*/}/trigger_fs_error"
  broken() { [[ $(says) == *raid:md77* && $(says) == *"errors:${c##*/}:"* ]]; }
  within 5 "the machine does not say that its disks fail" broken
  within 10 "nobody is warned that disks fail" warned
  says; echo
  log "the disk is replaced"
  mdadm /dev/md77 --remove "$b" && mdadm --zero-superblock "$b" && mdadm /dev/md77 --add "$b"
  umount "$work/mnt" && { e2fsck -fy "$c" >/dev/null || true; } && mount "$c" "$work/mnt"
  within 5 "the machine still says that its disks fail" fine
  within 10 "the warning stays" calm
  umount "$work/mnt"
  mdadm --stop /dev/md77
  losetup -d "$a" "$b" "$c"
}

# versions_before makes the cell that is installed next one of before: with
# Longhorn and Kubernetes one minor version back, as an update finds them that
# brings a new one.
versions_before() {
  local lh k3s arch
  cp "$root/deploy/versions.env" "$work/versions.env"
  arch=$(dpkg --print-architecture)
  one_back() { sed -nE "s/^$1=v?([0-9]+)\.([0-9]+)\..*/\1 \2/p" "$work/versions.env" | awk '{print $1 "." $2 - 1}'; }
  lh=$(curl -fsSL https://charts.longhorn.io/index.yaml | sed -n 's/^    version: //p' | grep -F "$(one_back LONGHORN_VERSION)." | grep -E '^[0-9.]+$' | sort -V | tail -n 1)
  k3s=$(curl -fsS -o /dev/null -w '%{redirect_url}' "https://update.k3s.io/v1-release/channels/v$(one_back K3S_VERSION)")
  k3s=${k3s##*/} k3s=${k3s//%2B/+}
  [ -n "$lh" ] && [ -n "$k3s" ] || fail "no version before was found: Longhorn '$lh', Kubernetes '$k3s'"
  sed -i -E \
    -e "s/^(LONGHORN_VERSION)=.*/\1=$lh/" -e "s/^(K3S_VERSION)=.*/\1=$k3s/" \
    -e "s/^(K3S_INSTALL_SHA256)=.*/\1=$(curl -fsSL "https://raw.githubusercontent.com/k3s-io/k3s/$k3s/install.sh" | sha256sum | cut -d' ' -f1)/" \
    -e "s/^(K3S_SHA256_${arch^^})=.*/\1=$(curl -fsSL "https://github.com/k3s-io/k3s/releases/download/${k3s/+/%2B}/sha256sum-$arch.txt" | awk '$2 == "k3s" || $2 == "k3s-arm64" {print $1}')/" \
    "$root/deploy/versions.env"
  grep -E '^(LONGHORN|K3S)_' "$root/deploy/versions.env"
}

older_updates() {
  log "the update brings a new Longhorn and a new Kubernetes, while someone works"
  local engine
  cp "$work/versions.env" "$root/deploy/versions.env"
  # A volume no pod ever opened lies on no machine yet, and follows only then:
  # those of the services that sleep (cell-scan-engine).
  engines() {
    local on
    on=$(kc -n longhorn-system get replicas.longhorn.io --no-headers -o custom-columns='V:.spec.volumeName,N:.spec.nodeID' | awk '$2 != "" && $2 != "<none>" {print $1}')
    kc -n longhorn-system get volumes.longhorn.io --no-headers -o custom-columns='N:.metadata.name,S:.status.state,I:.status.currentImage' | grep -wF "$on"
  }
  engines
  cell_install
  back 15 "after the update"
  [ "$(kc get nodes -o jsonpath='{.items[0].status.nodeInfo.kubeletVersion}')" = "$K3S_VERSION" ] || fail "Kubernetes is not $K3S_VERSION"
  # The volumes too, or the version after the next cannot open them (E-1067).
  engine=$(kc -n longhorn-system get settings.longhorn.io default-engine-image -o jsonpath='{.value}')
  [[ $engine == *":v$LONGHORN_VERSION" ]] || fail "Longhorn's volumes would run $engine"
  followed() { engines >"$work/engines" && [ -s "$work/engines" ] && ! grep -vF " $engine" "$work/engines"; }
  within 15 "volumes stay on the Longhorn before" followed
  engines
  back 5 "after its volumes followed"
}

# An update brings the sign-in's new form up beside the old one, also where
# the apps asked for all the memory there is, and stops no app for it (E-1252),
# not even while a scan or a build waits for the same room (E-1454).
crowded_updates() {
  log "an update changes the sign-in while apps asked for all the memory"
  local free was now asker worst gone
  asks() { kc -n cell-system get pods -l app.kubernetes.io/name=keycloak -o jsonpath='{range .items[*]}{.metadata.name} {.spec.containers[0].resources.requests.memory} {.status.containerStatuses[0].resources.requests.memory}{"\n"}{end}'; }
  crowd() { kc -n outage get pods -l app=crowd -o jsonpath='{.items[*].metadata.name} {.items[*].status.phase}'; }
  # stopped: what the machine stopped for the room of something else.
  stopped() { kc get events -A --field-selector reason=Preempting -o custom-columns=NS:.metadata.namespace,POD:.involvedObject.name,AT:.lastTimestamp --no-headers; }
  free=$(source "$root/deploy/lib.sh" >/dev/null 2>&1; mib_unasked)
  [ "${free:-0}" -gt 600 ] || fail "the machine says $free MiB are left to ask for"
  kc create namespace outage >/dev/null
  kc apply -f - >/dev/null <<CROWD
apiVersion: apps/v1
kind: Deployment
metadata: {name: crowd, namespace: outage}
spec:
  selector: {matchLabels: {app: crowd}}
  template:
    metadata: {labels: {app: crowd}}
    spec:
      containers:
        - name: crowd
          image: $(umami get deploy umami -o jsonpath='{.spec.template.spec.containers[?(@.name=="app")].image}')
          command: [node, -e, "setInterval(()=>{},1000)"]
          resources: {requests: {cpu: 10m, memory: $((free - 400))Mi}}
CROWD
  kc -n outage rollout status deploy/crowd --timeout=3m || fail "nothing asks for the memory"
  # It finds no room yet, but does as soon as the sign-in lends its part.
  kc apply -f - >/dev/null <<WAITS
apiVersion: apps/v1
kind: Deployment
metadata: {name: waits, namespace: outage}
spec:
  selector: {matchLabels: {app: waits}}
  template:
    metadata: {labels: {app: waits}}
    spec:
      priorityClassName: cell-background
      terminationGracePeriodSeconds: 5
      containers:
        - name: waits
          image: $(umami get deploy umami -o jsonpath='{.spec.template.spec.containers[?(@.name=="app")].image}')
          command: [node, -e, "setInterval(()=>{},1000)"]
          resources: {requests: {cpu: 10m, memory: 900Mi}}
WAITS
  waits() { [ "$(kc -n outage get pods -l app=waits -o jsonpath='{.items[*].status.conditions[?(@.type=="PodScheduled")].reason}')" = Unschedulable ]; }
  within 1 "there is room for what should wait for it" waits
  was=$(asks) crowd=$(crowd) gone=$(stopped)
  # Someone asks the sign-in twice a second.
  (while :; do
    [ "$(curl -sk -m 3 -o /dev/null -w '%{http_code}' "https://auth.$domain/realms/cell")" != 200 ] || date +%s
    sleep 0.5
  done) >"$work/asked" &
  asker=$!
  echo "/* another look */" >>"$root/deploy/base/identity-theme/cell.css"
  cell_install
  date +%s >>"$work/asked"
  alone() { [ "$(asks | wc -l)" = 1 ]; }
  within 2 "the old sign-in stays beside the new one" alone
  now=$(asks)
  echo "the sign-in before: $was; after: $now"
  [ "${now%% *}" != "${was%% *}" ] || fail "the sign-in did not change, so nothing was tried"
  [ "${now#* }" = "${was#* }" ] || fail "the new sign-in asks for another part of the memory"
  [ "$(crowd)" = "$crowd" ] || fail "an app was stopped for the sign-in: $crowd, now $(crowd)"
  # Nothing new: the sign-in stays, lends nothing, and nothing goes for it.
  cell_install
  kill "$asker"
  date +%s >>"$work/asked"
  [ "$(asks)" = "$now" ] || fail "the sign-in that stays asks for another part of the memory: $(asks)"
  [ "$(crowd)" = "$crowd" ] || fail "an app was stopped for a sign-in that stays: $crowd, now $(crowd)"
  [ "$(stopped)" = "$gone" ] || fail "something was stopped for the sign-in: $(stopped)"
  worst=$(awk 'NR > 1 && $1 - last > worst {worst = $1 - last} {last = $1} END {print worst + 0}' "$work/asked")
  echo "the longest the sign-in did not answer: $worst s, asked $(wc -l <"$work/asked") times"
  [ "$worst" -le 5 ] || fail "the sign-in did not answer for $worst s during an update"
  kc delete namespace outage >/dev/null
  back 10 "after an update on a crowded machine"
}

# critical lists the containers a person needs to sign in and to be helped,
# with how often each started. A pod stopped for room has another name. One an
# update replaced is not among them: it still ends what it had begun, for up to
# five minutes (E-1242), and its end is no loss.
critical() {
  kc get pods -A -o json | python3 -c '
import json, sys
for p in json.load(sys.stdin)["items"]:
    if "deletionTimestamp" not in p["metadata"] and p["spec"].get("priorityClassName", "").startswith("system-") and p["metadata"]["namespace"] != "longhorn-system" and p["status"]["phase"] == "Running":
        for c in p["status"].get("containerStatuses", []):
            print(p["metadata"]["namespace"], p["metadata"]["name"], c["name"], c["restartCount"])' | sort
}
# eats <ms> has a program in a pod of its own, as an app gets it but without
# a limit, take 64 MB every so many milliseconds until it is stopped, and
# begin again.
eats() {
  kc create namespace outage --dry-run=client -o yaml | kc apply -f - >/dev/null
  kc apply -f - >/dev/null <<EATER
apiVersion: apps/v1
kind: Deployment
metadata: {name: eater, namespace: outage}
spec:
  selector: {matchLabels: {app: eater}}
  template:
    metadata: {labels: {app: eater}}
    spec:
      terminationGracePeriodSeconds: 1
      containers:
        - name: eater
          image: $(umami get deploy umami -o jsonpath='{.spec.template.spec.containers[?(@.name=="app")].image}')
          command: [node, -e, "let a=[];setInterval(()=>a.push(Buffer.alloc(64<<20,1)),$1)"]
          resources: {requests: {cpu: 10m, memory: 128Mi}}
EATER
}
# works_on <minutes>: the person can work all the time; says the longest they
# had to wait.
works_on() {
  local end=$((SECONDS + $1 * 60)) last=$SECONDS worst=0
  while [ "$SECONDS" -lt "$end" ]; do
    if signs_in >/dev/null 2>&1; then last=$SECONDS; fi
    [ $((SECONDS - last)) -le "$worst" ] || worst=$((SECONDS - last))
    sleep 2
  done
  free -m | sed -n 2p
  echo "the longest nobody could work: $worst s"
  [ "$worst" -le 60 ] || fail "nobody could work for $worst s"
}

memory_short() {
  log "the app takes more memory than it may"
  local before
  umami exec deploy/umami -c app -- node -e 'let a=[];setInterval(()=>a.push(Buffer.alloc(64<<20,1)),50)' || true
  back 5 "after the app took more memory than it may"
  log "others take all the memory of the machine, at once"
  before=$(critical)
  [ -n "$before" ] || fail "nothing is critical: the test looks for something that is not there"
  eats 20
  works_on 5
  log "others take all the memory of the machine, slowly"
  eats 1000
  works_on 5
  kc -n outage get pods | sed -n 1,12p
  kc -n outage get deploy eater -o jsonpath='{.status}{"\n"}'
  diff <(echo "$before") <(critical) || fail "something everybody needs was stopped for memory"
  short() { kc -n cell-system get configmap cell-health -o jsonpath='{.data}' | grep -q 'pressure/\|evicted/'; }
  within 10 "nobody is told that the machine is short of memory" short
  log "something starts processes without end"
  mkdir -p /var/lib/outage
  gcc -static -O1 -pthread -o /var/lib/outage/threads -x c - <<'THREADS' || fail "the program that starts processes was not built"
#include <pthread.h>
#include <stdio.h>
#include <unistd.h>
static void *wait_(void *x) { pause(); return x; }
int main(void) {
  pthread_attr_t a; pthread_t t; int n = 0;
  pthread_attr_init(&a); pthread_attr_setstacksize(&a, 16384);
  while (n < 1000000 && !pthread_create(&t, &a, wait_, 0)) n++;
  printf("%d\n", n); fflush(stdout);
  for (;;) pause();
}
THREADS
  kc -n outage delete deploy eater --wait=false >/dev/null
  kc -n outage run threads --restart=Never --image=busybox --overrides='{"spec":{"containers":[{"name":"threads","image":"'"$(umami get deploy umami -o jsonpath='{.spec.template.spec.containers[?(@.name=="app")].image}')"'","command":["/outage/threads"],"volumeMounts":[{"name":"o","mountPath":"/outage"}]}],"volumes":[{"name":"o","hostPath":{"path":"/var/lib/outage"}}]}}' >/dev/null
  # The machine takes no new pods for some minutes after it was short of memory.
  local n
  got() { n=$(kc -n outage logs threads 2>/dev/null) && [ -n "$n" ]; }
  within 12 "the program that starts processes never ran" got
  works_on 2
  echo "it got $n processes, the machine has $(ps -eLf | wc -l) and could have $(cat /proc/sys/kernel/threads-max)"
  [ "${n:-0}" -gt 10000 ] && [ "$n" -le 16384 ] || fail "nothing held it at 16384 processes: ${n:-none}"
  kc delete namespace outage >/dev/null
  back 15 "after the machine ran out of memory"
  log "a program beside the cell takes all the memory of the machine"
  systemd-run -q --wait --collect -u outage-eater python3 -c '
import time
a = []
while True:
    a.append(bytearray(b"x" * (64 << 20)))
    time.sleep(0.2)' || true
  back 15 "after a program beside the cell took all memory"
}

build_stops() {
  log "an app of one's own is built, and its build has to make room"
  local d said
  mkdir -p "$work/own"
  cat >"$work/own/Dockerfile" <<'OWN'
FROM public.ecr.aws/docker/library/busybox:1.37
RUN sleep 60
RUN mkdir /www && echo hello >/www/index.html
USER 1000
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/www"]
OWN
  tar -czf "$work/own.tar.gz" -C "$work/own" Dockerfile
  d=$(person ask POST '/v0/deploys/upload?file=hello.tar.gz' "@$work/own.tar.gz") || fail "the app's files are not taken"
  d=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["name"])' "$d")
  deploy_says() { kc get deploys.cell.internal "$d" -o jsonpath="{.status.$1}"; }
  stage_is() { [ "$(deploy_says stage)" = "$1" ]; }
  within 10 "the app's files are not understood" stage_is Understood
  person ask POST "/v0/deploys/$d/start" '{"name":"hello","mode":"personal"}' >/dev/null || fail "the app cannot be started"
  # In the middle: BuildKit runs, and the Job's part that builds with it. That
  # one comes before the Job's last container, so its pod is still Pending.
  building() {
    [ "$(kc -n cell-build get pods -l app.kubernetes.io/name=cell-build-daemon -o jsonpath='{.items[*].status.phase}')" = Running ] &&
      [ -n "$(kc -n cell-build get pods -l "batch.kubernetes.io/job-name=$d-build" -o jsonpath='{.items[*].status.initContainerStatuses[?(@.name=="build")].state.running.startedAt}')" ]
  }
  within 15 "the app is not built" building
  sleep 15
  # What the scheduler does to it for an app that needs the room.
  said=$(kc -n cell-build get pods -l app.kubernetes.io/name=cell-build-daemon -o jsonpath='{.items[0].metadata.name}') || fail "the build ended before it could be stopped: $(kc get deploys.cell.internal "$d" -o jsonpath='{.status}')"
  echo '{"apiVersion":"policy/v1","kind":"Eviction","metadata":{"name":"'"$said"'","namespace":"cell-build"}}' |
    kc create --raw "/api/v1/namespaces/cell-build/pods/$said/eviction" -f - >/dev/null || fail "the build cannot be stopped"
  again() { [ "$(deploy_says cutOff)" = "$1" ] && building; }
  within 10 "a build that made room does not begin again" again 1
  log "the power goes while it is built again"
  sleep 15
  power_cut
  power_back
  within 15 "a build does not begin again after a power cut" again 2
  within 30 "the app is not there after its build was stopped twice" stage_is Ready
  back 15 "after a build was stopped twice"
}

# own_app <name> <MB> has an app of one's own built that takes so much memory for
# a minute while it is, and prints its deploy.
own_app() {
  local d
  mkdir -p "$work/$1"
  cat >"$work/$1/Dockerfile" <<OWN
FROM public.ecr.aws/docker/library/busybox:1.37
RUN --mount=type=tmpfs,target=/t dd if=/dev/zero of=/t/$1 bs=1M count=$2 && sleep 60
RUN mkdir /www && echo hello >/www/index.html
USER 1000
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/www"]
OWN
  tar -czf "$work/$1.tar.gz" -C "$work/$1" Dockerfile
  d=$(person ask POST "/v0/deploys/upload?file=$1.tar.gz" "@$work/$1.tar.gz") || fail "the files of $1 are not taken"
  python3 -c 'import json,sys; print(json.loads(sys.argv[1])["name"])' "$d"
}
builds_at_once() {
  log "two apps are built at once, on a machine with memory for one"
  local node one two big left take off was batch t0
  says() { kc get deploys.cell.internal "$1" -o jsonpath="{.status.$2}"; }
  stage() { says "$1" summary; tail -n 3 "$work/builds.log" 2>/dev/null; [ "$(says "$1" stage)" = "$2" ]; }
  node=$(kc get nodes -l node-role.kubernetes.io/control-plane -o jsonpath='{.items[0].metadata.name}')
  # In MiB: what the kubelet has left, and where it begins to stop pods.
  left() { kc get --raw "/api/v1/nodes/$node/proxy/stats/summary" | python3 -c 'import json,sys; print(json.load(sys.stdin)["node"]["memory"]["availableBytes"] >> 20)'; }
  line=$(awk '$1 == "MemTotal:" {m = $2 / 1024 * 0.04; if (m < 256) m = 256; if (m > 1024) m = 1024; printf "%d", 2 * m}' /proc/meminfo)
  one=$(own_app one 800) two=$(own_app two 800) big=$(own_app big 3500)
  for d in "$one" "$two" "$big"; do within 10 "the app's files are not understood" stage "$d" Understood; done
  # As on a small machine: the rest of the memory is somebody else's for good.
  left=$(left)
  [ "$left" -gt $((line + 1500)) ] || fail "only $left MiB are left to begin with"
  # What it takes pushes other memory to the disk, so it takes a few tries.
  take=$((left - line - 1500))
  for _ in 1 2 3 4 5 6; do
    systemd-run -q --collect -u outage-holder -p LimitMEMLOCK=infinity python3 -c '
import ctypes, sys, time
a = bytearray(b"x") * (int(sys.argv[1]) << 20)
ctypes.CDLL(None).mlockall(3)
time.sleep(36000)' "$take"
    sleep 90 # until all have settled, and the cell knows
    left=$(left)
    echo "taken: $take MiB, left: $left MiB, the machine stops pods below $line"
    off=$((left - line - 1500))
    [ "${off#-}" -gt 400 ] || break
    systemctl stop outage-holder
    take=$((take + off))
  done
  storage() { kc -n longhorn-system get pods -o json | python3 -c '
import json, sys
for p in json.load(sys.stdin)["items"]:
    print(p["metadata"]["name"], [c["restartCount"] for c in p["status"].get("containerStatuses", [])])' | sort; }
  was=$(critical; storage)
  t0=$(date -u +%FT%TZ)
  for d in "$one" "$two"; do person ask POST "/v0/deploys/$d/start" "{\"name\":\"$([ "$d" = "$one" ] && echo one || echo two)\",\"mode\":\"personal\"}" >/dev/null || fail "the app cannot be started"; done
  begun() { kc -n cell-build get pods -l app.kubernetes.io/name=cell-build-daemon -o jsonpath='{.items[*].metadata.name}' | grep -q .; }
  within 15 "nothing is built" begun
  sleep 20
  batch=$(person ask POST /v0/backups '{"apps":["umami"]}') || fail "the backup could not be asked for"
  (while sleep 10; do echo "$(date -u +%T) left $(left) swap $(awk '$1=="SwapTotal:"{t=$2} $1=="SwapFree:"{f=$2} END{printf "%d", (t-f)/1024}' /proc/meminfo) builds: $(kc -n cell-build get pods -l app.kubernetes.io/name=cell-build-daemon -o jsonpath='{range .items[*]}{.metadata.name}={.status.phase}/{.spec.containers[0].resources.limits.memory} {end}') one: $(says "$one" summary) two: $(says "$two" summary) backup: $(kc get backups.cell.internal -o jsonpath='{range .items[*]}{.status.phase} {.status.message}; {end}' | tail -c 120)"; done) >"$work/builds.log" 2>&1 &
  watcher=$!
  works_on 5
  within 15 "the first app is not there" stage "$one" Ready
  within 15 "the second app is not there" stage "$two" Ready
  kill "$watcher" || true
  cat "$work/builds.log"
  ! grep -q "Running/.*Running/" "$work/builds.log" || fail "two builds ran at once, and there was memory for one"
  noted() { person ask GET "/v0/backups?batch=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["batch"])' "$batch")" | python3 -c 'import json,sys; b=json.load(sys.stdin); sys.exit(not b or any(x["phase"] != "Completed" for x in b))'; }
  within 10 "the backup does not complete" noted
  kc get events -A --field-selector reason=Evicted -o json | python3 -c '
import json, sys
bad = [e["metadata"]["namespace"] + "/" + e["involvedObject"]["name"] for e in json.load(sys.stdin)["items"] if (e.get("lastTimestamp") or e["metadata"]["creationTimestamp"]) >= sys.argv[1]]
print("stopped for memory:", bad)
sys.exit(bool(bad))' "$t0" || fail "something had to go for the builds"
  diff <(echo "$was") <(critical; storage) || fail "a part everybody needs was stopped"
  # More comes free by and by, so this one takes nearly all a build may.
  log "a build takes more memory than there is, and gets it once there is"
  person ask POST "/v0/deploys/$big/start" '{"name":"big","mode":"personal"}' >/dev/null || fail "the app cannot be started"
  lacks() { kc get deploys.cell.internal "$big" -o jsonpath='{.status}'; [ -n "$(says "$big" buildMemory)" ] && [ -n "$(says "$big" needsMemory)" ]; }
  within 15 "a build that ran out of memory does not wait for more" lacks
  says "$big" summary
  signs_in >/dev/null || fail "nobody can sign in beside it"
  systemctl stop outage-holder
  within 20 "the build does not begin again once there is memory" stage "$big" Ready
  back 15 "after three apps were built"
}

app_broken() {
  log "the app's database is destroyed"
  local c
  db_exec sh -c 'find /var/lib/postgresql/data/pgdata/base /var/lib/postgresql/data/pgdata/global -type f -exec truncate -s 0 {} +' || fail "the database cannot be destroyed"
  crash app-umami/cnpg.io/cluster=db
  crash app-umami/cell.internal/app=umami
  not_there() { ! ready; }
  within 10 "the app runs without its database" not_there
  log "someone brings it back from its backup"
  c=$(person ask POST /v0/apps/umami/restore '{"reason":"the visitors of the bakery are gone"}') || fail "a broken app cannot be brought back"
  c=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["name"])' "$c")
  change_ended() { [[ $(kc get changerequests.cell.internal "$c" -o jsonpath='{.status.phase}') =~ ^(Succeeded|Failed|RolledBack|Rejected)$ ]]; }
  within 45 "bringing it back does not end" change_ended
  kc get changerequests.cell.internal "$c" -o jsonpath='{.status.phase}{": "}{.status.message}{"\n"}'
  [ "$(kc get changerequests.cell.internal "$c" -o jsonpath='{.status.phase}')" = Succeeded ] || fail "a broken app does not come back from its backup"
  back 10 "after its database was destroyed"
}

second_dies() {
  log "the second machine loses its power, with the app on it"
  local since on
  on=$(umami get pods -o jsonpath='{range .items[*]}{.spec.nodeName}{"\n"}{end}' | sort -u | xargs)
  [ "$on" = "$second" ] || fail "the app runs on '$on', not on the second machine alone"
  since=$SECONDS
  second_off
  within 2 "nobody can sign in without the second machine" signs_in
  within 3 "the cell does not notice that the second machine is gone" second_silent
  echo "noticed after $((SECONDS - since)) s"
  # What someone changes meanwhile is kept: the platform's database goes on.
  changes() { person ask PATCH "/v0/nodes/$(kc get nodes -l node-role.kubernetes.io/control-plane -o jsonpath='{.items[0].metadata.name}')" '{"site":"office"}'; }
  within 3 "nothing can be changed without the second machine" changes
  echo "changes go on after $((SECONDS - since)) s"
  told() { person ask GET /v0/health >"$work/health" && grep -q "machine/$second" "$work/health"; }
  within 10 "nobody is told that the second machine does not answer" told
  # Every part of the platform has at least one pod that works.
  served() { [ -z "$(kc get deployments -A -o jsonpath='{range .items[?(@.spec.replicas>0)]}{.metadata.namespace}/{.metadata.name} {.status.readyReplicas}{"\n"}{end}' | grep -v '^app-' | awk '!$2')" ]; }
  within 12 "a part of the platform does not run without the second machine" served
  log "its power is back"
  second_on
  back 15 "after the second machine came back"
}

second_gone() {
  log "the second machine never comes back"
  local since
  second_off
  within 3 "the cell does not notice that the second machine is gone" second_silent
  ! person ask POST "/v0/nodes/$second/gone" >/dev/null 2>&1 || fail "a machine is given up at once"
  # Half an hour passes.
  since=$(date -u -d '-31 minutes' +%FT%TZ)
  kc patch node "$second" --subresource=status -p "{\"status\":{\"conditions\":[{\"type\":\"Ready\",\"lastTransitionTime\":\"$since\"}]}}" >/dev/null || fail "the time could not be moved"
  since=$SECONDS
  person ask POST "/v0/nodes/$second/gone" || fail "the machine cannot be given up"
  within 25 "the app does not come back from its backup" ready
  within 5 "the app lost its file or its record" holds_note
  echo "the app after $((SECONDS - since)) s"
  signs_in || fail "nobody can sign in"
  within 10 "a part of the platform does not run" served
  kc get restores.cell.internal -A
  kc get nodes,pods -A -o wide | grep -v Completed
}

log "a backup target beside the cell"
target_new
log "the cell"
[[ " $parts " != *" older "* ]] || versions_before
cell_install
log "someone works here, in an app"
person_new
if [[ " $parts " == *" second "* ]]; then
  log "a second machine joins, and the app goes there"
  second_new
  kc cordon -l node-role.kubernetes.io/control-plane
  app_new
  kc uncordon -l node-role.kubernetes.io/control-plane
else
  app_new
fi
batch=$(person ask POST /v0/backups '{"apps":["umami"]}') || fail "the backup could not be asked for"
batch=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["batch"])' "$batch")
noted() { person ask GET "/v0/backups?batch=$batch" | python3 -c 'import json,sys; b=json.load(sys.stdin); sys.exit(not b or any(x["phase"] != "Completed" for x in b))'; }
within 15 "the app's backup does not complete" noted
within 10 "a part of the cell does not run" whole

for part in $parts; do
  case $part in
  older) older_updates ;;
  crowded) crowded_updates ;;
  parts) parts_die ;;
  power) power_goes ;;
  target) target_goes ;;
  database) database_full ;;
  disk) disk_high ;;
  full) disk_full ;;
  damaged) target_damaged ;;
  failing) disks_fail ;;
  memory) memory_short ;;
  build) build_stops ;;
  builds) builds_at_once ;;
  broken) app_broken ;;
  second)
    second_dies
    second_gone
    ;;
  *) echo "no such part: $part" >&2; exit 1 ;;
  esac
done
log "passed: $parts"
