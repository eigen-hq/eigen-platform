#!/usr/bin/env bash
# Installs the cell base services into the cluster of the current kubeconfig.
# Idempotent: a second run changes nothing. Shared by the local cell
# (local-up.sh) and the VM installer (install.sh).
#
# Configuration (environment):
#   CELL_DOMAIN        apps live under <subdomain>.CELL_DOMAIN (required)
#   CELL_APPS_DOMAIN   people's own apps live under <name>.CELL_APPS_DOMAIN, another
#                      registrable domain whose wildcard points at the cell (E-500)
#   CELL_TLS           selfsigned (default) | acme
#   CELL_ACME_EMAIL    who the authority may write to (optional)
#   CELL_ACME_SERVER   default: Let's Encrypt production
#   CELL_INGRESS_IP    the only address the ingress takes 80/443 on (E-53;
#                      default 127.0.0.1: the local cell, where k3d forwards)
#   CELL_INGRESS_IP6   the cell's IPv6 address, where it takes them too
#                      (E-435; install.sh finds it; empty: none)
#   CELL_PUBLIC_IP     where devices reach CELL_INGRESS_IP, when a router in
#                      front of it forwards (1:1 NAT); apps announce it for
#                      their own ports (E-214) and the mesh relay, and a name
#                      from the naming service points to it (E-449); default
#                      CELL_INGRESS_IP
#   CELL_STORAGE       local-path (default) | longhorn
#   CELL_JOIN_SERVER   address more machines join the cell on (optional; without
#                      it, the cell takes no more machines, as the local one)
#   OPERATOR_IMAGE     operator and API image, pulled or imported by install.sh (required)
#   BRIDGE_IMAGE       loopback bridge image, needed for *.localhost cells
#   Backup target (optional; the console sets every kind, E-121):
#   CELL_BACKUP_S3_ENDPOINT, CELL_BACKUP_S3_BUCKET, CELL_BACKUP_S3_ACCESS_KEY,
#   CELL_BACKUP_S3_SECRET_KEY (CELL_BACKUP_S3_REGION optional)
#                      an S3 bucket, over https; plain http only with
#                      CELL_BACKUP_S3_PRIVATE_NETWORK=true and an IP address
#                      of a private network as the endpoint's host (E-68)
#   CELL_BACKUP_PASSWORD  encrypts the backups (default: the stored one, else
#                      a new one); keep it outside the cell, a restore into a
#                      new cell needs it
#   CELL_BACKUP_PREFIX path in the target (default: CELL_DOMAIN and a mark of
#                      the backup key, a folder of this cell's own)
#   CELL_TLS=names     certificates through the naming service (E-55), with
#   CELL_NAMES_URL, CELL_NAMES_LABEL, CELL_NAMES_TOKEN  from the cell's
#                      registration (install.sh does it, CELL_NAME)
#   CELL_DNS01_RESOLVERS  resolvers for the DNS-01 check (default 1.1.1.1:53,9.9.9.9:53)
#   CELL_NAMES_ZONE    run the naming service in this cell (only the cell that
#                      serves others) for this zone, with its own DNS servers
#                      on port 53 (E-443): ns1 on this machine, ns2 on a
#                      second machine with a public address; the zone's
#                      registrar delegates it to them with glue records
#   CELL_NAMES_COPIES  outside DNS servers that hold a copy of that zone, so
#                      it answers while this cell is down (E-452): their host
#                      names (they join the zone's nameservers) and the
#                      addresses to tell of a change, separated by spaces;
#                      kept until set anew, empty for none. Their transfer
#                      key "copies" (hmac-sha256) is in the Secret
#                      names-copies; it ends when the setting is emptied
#   CELL_NAMES_BLOCKED in that cell: the labels (acme-x1y2z3, separated by
#                      spaces) it takes away from their cells for good
#                      (E-453); kept until set anew, empty for none
#   CELL_NAMES_PORT_CONTROL in that cell: host:port of a server known to
#                      take port 25 (any mail server's MX), which proves the
#                      checker of cells' ports gets out on 25 itself (E-538);
#                      without it a port 25 that does not answer is unknown
#   CELL_LLM_API_KEY   the customer's Anthropic key for the model gateway
#                      (optional; an admin can set a provider in the console,
#                      and without one agent tasks wait). Set, it replaces the
#                      provider on every run; unset, the provider stays.
#   CELL_AGENT_MODEL   the Anthropic model (default: claude-sonnet-5-6)
#   CELL_MAIL_HOST, CELL_MAIL_PORT, CELL_MAIL_USERNAME, CELL_MAIL_PASSWORD,
#   CELL_MAIL_FROM, CELL_MAIL_TLS
#                      the mail server the cell sends through (E-474), as an
#                      admin sets it in the console. Set, it replaces theirs;
#                      unset, theirs stays. install.sh checks it first.
#   CELL_PLAN_NAME, CELL_PLAN_URL, CELL_SUPPORT_NAME, CELL_SUPPORT_EMAIL
#                      the hosting profile (E-473), only on a cell somebody
#                      hosts for its company: where the plan is managed, and
#                      who supports it. Kept until set anew, empty for none
#   CELL_PLAN_BACKUPS  true: the backup target of CELL_BACKUP_S3_* is part of
#                      the plan and ends with it (E-651)
#   CELL_BOOKING_URL, CELL_BOOKING_TOKEN
#                      where the cell asks its host for one more machine, and
#                      what it shows there (E-660)
#   CELL_HOSTING       none: the host hands the cell over; its profile and its
#                      support account go (E-651)
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=versions.env
source "$here/versions.env"

: "${CELL_DOMAIN:?CELL_DOMAIN must be set}"
: "${OPERATOR_IMAGE:?OPERATOR_IMAGE must be set}"
export BRIDGE_IMAGE=${BRIDGE_IMAGE:-}
export CELL_JOIN_SERVER=${CELL_JOIN_SERVER:-}
export CELL_DOMAIN KEYCLOAK_VERSION OAUTH2_PROXY_VERSION LONGHORN_VERSION OPERATOR_IMAGE RESTIC_VERSION BARMAN_PLUGIN_VERSION RCLONE_VERSION AGENTGATEWAY_VERSION POSTGRES_VERSION PGVECTOR_VERSION STALWART_VERSION MAIL_IMAGE VICTORIAMETRICS_VERSION VICTORIALOGS_VERSION BLACKBOX_VERSION VALKEY_VERSION KNOT_VERSION GARAGE_VERSION LIVEKIT_VERSION MARIADB_VERSION MYSQL_VERSION PGBOUNCER_VERSION SPEECH_VERSION TTS_VERSION ZOT_VERSION BUILDKIT_VERSION RAILPACK_VERSION OSV_SCANNER_VERSION TRIVY_VERSION LLAMA_CPP_VERSION SEARXNG_VERSION CLAMAV_VERSION BUSYBOX_VERSION FALCO_VERSION CROWDSEC_VERSION TRAEFIK_VERSION TRAEFIK_DIGEST BOUNCER_PLUGIN_VERSION ANUBIS_VERSION RELAY_NGINX_VERSION RELAY_COREDNS_VERSION VANDELAY_VERSION
export CELL_TLS=${CELL_TLS:-selfsigned}
export CELL_ACME_EMAIL=${CELL_ACME_EMAIL:-}
export CELL_ACME_SERVER=${CELL_ACME_SERVER:-https://acme-v02.api.letsencrypt.org/directory}
export CELL_INGRESS_IP=${CELL_INGRESS_IP:-127.0.0.1}
export CELL_INGRESS_IP6=${CELL_INGRESS_IP6:-}
# The cell's addresses in the forms the manifests take (E-435): a list for
# externalIPs, one for the machine's port reporter, the mesh router's routes.
export CELL_INGRESS_IPS="\"$CELL_INGRESS_IP\"${CELL_INGRESS_IP6:+, \"$CELL_INGRESS_IP6\"}"
export CELL_ADDRESSES="$CELL_INGRESS_IP${CELL_INGRESS_IP6:+ $CELL_INGRESS_IP6}"
export CELL_ROUTES="$CELL_INGRESS_IP/32${CELL_INGRESS_IP6:+,$CELL_INGRESS_IP6/128}"
# What a cell's own CA signs for: people's own apps have a domain of theirs (E-1446).
export CELL_DOMAINS="$CELL_DOMAIN${CELL_APPS_DOMAIN:+, $CELL_APPS_DOMAIN}"
CELL_STORAGE=${CELL_STORAGE:-local-path}

BASE_DIR="$here/base"
# shellcheck source=lib.sh
source "$here/lib.sh"
case $CELL_DOMAIN in *.localhost | localhost) [ -n "$BRIDGE_IMAGE" ] || refuse "BRIDGE_IMAGE must be set for *.localhost cells" ;; esac
# One wildcard certificate for the apps (E-422) needs DNS-01, which the
# naming service writes for its cells; no provider's API (E-434).
wildcard=
[ "$CELL_TLS" != names ] || wildcard=true
# Where it is, the platform's services serve it too, and the cell asks Let's
# Encrypt for one certificate in all (E-604). Elsewhere each asks for its
# own: its Ingress through cert-manager's annotation, the others through
# own_cert.
export CELL_SERVICE_TLS="" CELL_SERVICE_ISSUER="cert-manager.io/cluster-issuer: cell"
[ -z "$wildcard" ] || CELL_SERVICE_TLS=cell-wildcard CELL_SERVICE_ISSUER=""
own_cert() { [ -n "$CELL_SERVICE_TLS" ] || CELL_SERVICE=$1 retry apply tls-service.yaml; }
# A target named here is checked before anything changes; a stored one stays
# as it is (E-68).
[ -z "${CELL_BACKUP_S3_ENDPOINT:-}" ] || s3_env_ok

# Namespaces first, with a label owned by our own field manager. Without an
# owned field, the next server-side apply would rewrite their managed fields.
for ns in cert-manager cnpg-system cell-system; do
  printf 'apiVersion: v1\nkind: Namespace\nmetadata:\n  name: %s\n  labels:\n    app.kubernetes.io/part-of: cell\n' "$ns"
  echo ---
done | kubectl apply --server-side --field-manager=cell-bootstrap -f - >/dev/null
# Before any pod that names one (E-601).
apply priority.yaml
apply lean.yaml

# On a new cell nothing runs that a part which fails could harm, so the parts
# start side by side (E-1120): each step waits only for what the next ones
# need, and the rest is waited for at the end. An update takes one part after
# the other.
new_cell=""
[ -n "$(kubectl get crd apps.cell.internal --ignore-not-found -o name)" ] || new_cell=1
waits=()
rolled_out() { kubectl -n cell-system rollout status "$1" --timeout=5m >/dev/null; }
# later <command>... waits now, or at the end on a new cell.
later() { if [ -n "$new_cell" ]; then waits+=("$(printf '%q ' "$@")"); else "$@"; fi; }

# k3s installs its ingress as soon as it runs. On a new cell its settings are
# there before, so it comes once, with this release's image (E-1227).
ingress_settings() {
  if [ "$CELL_INGRESS_IP" != 127.0.0.1 ]; then
    # The bouncer's key, the same for CrowdSec and the ingress, and the token
    # the API registers with as CrowdSec's machine (E-541).
    ensure_secret cell-system cell-crowdsec Opaque bouncer="$(rand)" registration="$(rand)$(rand)"
    ensure_secret kube-system cell-crowdsec Opaque key="$(secret_value cell-system cell-crowdsec bouncer)"
    retry apply ingress-address.yaml
  else
    retry apply ingress-metrics.yaml
  fi
}
[ -z "$new_cell" ] || ingress_settings

# What Longhorn is made of. It takes longest to come up, so on a new cell it
# starts first.
storage_parts() {
  snapshotter client/config/crd | without_group groupsnapshot.storage.k8s.io | kubectl apply -f - >/dev/null
  # The kustomization sets the controller's image tag itself (v8.6.0 for v8.7.0).
  snapshotter deploy/kubernetes/snapshot-controller |
    pin_images strict | on_server | kubectl -n kube-system apply -f - >/dev/null
  disk_tools_here
  apply storage-longhorn.yaml
  # On a new cell Longhorn finds them when it starts for the first time.
  if [ -n "$new_cell" ]; then
    retry longhorn_settings storage-longhorn-images.yaml
    # Longhorn makes its helpers, which every volume waits for, half a minute
    # later: their images come meanwhile (E-1224).
    ! command -v k3s >/dev/null || (trap - ERR && longhorn_helpers) </dev/null >/dev/null 2>&1 &
  fi
}
longhorn_helpers() {
  retry kubectl -n longhorn-system get deployment longhorn-driver-deployer -o 'jsonpath={range .spec.template.spec.containers[0].env[*]}{.name}={.value}{"\n"}{end}' |
    sed -n 's/^CSI_[A-Z_]*_IMAGE=//p' | xargs -r -n 1 -P 3 k3s crictl pull
}
# Its kinds come with the chart. Longhorn wrote the settings of a running cell
# itself, so they are taken over.
longhorn_settings() {
  local f
  for f in storage-longhorn-settings.yaml "$@"; do render "$f"; echo ---; done | kubectl apply --server-side --force-conflicts --field-manager=cell-bootstrap -f - >/dev/null
}
# What the volumes need of a new cell's first machine is still on its way
# (node.sh). Longhorn would start without it, end and wait.
disk_tools_here() {
  local state end=$(($(date +%s) + 1200))
  while state=$(cat /run/cell-node.tools 2>/dev/null); do
    [ "$state" != failed ] && [ "$(date +%s)" -lt "$end" ] ||
      die "the packages the storage needs did not install; run the installer again:"$'\n'"$(tail -n 5 /run/cell-node.tools.log 2>/dev/null)"
    sleep 0.5
  done
}
storage_pid=""
if [ -n "$new_cell" ] && [ "$CELL_STORAGE" = longhorn ]; then
  # Its step does it again if this fails, and then says why.
  (trap - ERR && storage_parts) &
  storage_pid=$!
fi

phase "Storage and databases"
step "Certificates and databases"
progress "downloading components"
cm=$(fetch "https://github.com/cert-manager/cert-manager/releases/download/$CERT_MANAGER_VERSION/cert-manager.yaml" "$CERT_MANAGER_SHA256" | pin_images strict)
if [ "$CELL_TLS" = names ]; then
  # DNS-01 checks ask public resolvers: the cluster DNS answers every cell
  # host with the ingress (below), also the challenge records.
  export CELL_DNS01_RESOLVERS=${CELL_DNS01_RESOLVERS:-1.1.1.1:53,9.9.9.9:53}
  cm=$(perl -pe 's{^(\s*)- --max-concurrent-challenges=60\n}{$1- --max-concurrent-challenges=60\n$1- --dns01-recursive-nameservers-only\n$1- --dns01-recursive-nameservers=$ENV{CELL_DNS01_RESOLVERS}\n}' <<<"$cm")
  grep -q -- '^ *- --dns01-recursive-nameservers-only$' <<<"$cm" || die "could not point cert-manager at public resolvers"
fi
on_server <<<"$cm" | kubectl apply --server-side -f - >/dev/null
fetch "https://github.com/cloudnative-pg/cloudnative-pg/releases/download/v$CNPG_VERSION/cnpg-$CNPG_VERSION.yaml" "$CNPG_SHA256" |
  pin_images strict | on_server | kubectl apply --server-side -f - >/dev/null
wait_ready cert-manager cert-manager 10
later wait_ready CloudNativePG cnpg-system 10
# The databases' backups (barman-cloud plugin).
progress "database backup plugin"
# The plugin's sidecar image sits base64-encoded in a Secret and stays tag-pinned (E-76).
barman=$(fetch "https://github.com/cloudnative-pg/plugin-barman-cloud/releases/download/v$BARMAN_PLUGIN_VERSION/manifest.yaml" "$BARMAN_PLUGIN_SHA256" | pin_images strict | on_server)
# Each attempt applies the whole manifest again.
apply_barman() { kubectl apply --server-side -f - <<<"$barman" >/dev/null; }
retry apply_barman
later wait_ready CloudNativePG cnpg-system 10

case $CELL_STORAGE in longhorn) step "Storage (Longhorn $LONGHORN_VERSION)" ;; *) step "Storage ($CELL_STORAGE)" ;; esac
case $CELL_STORAGE in
  local-path) ;; # k3s default StorageClass, no snapshots
  longhorn)
    progress "snapshot controller"
    longhorn_kept
    if [ -z "$storage_pid" ] || ! wait "$storage_pid"; then storage_parts; fi
    longhorn_runs 20
    wait_ready Longhorn longhorn-system 20
    if [ -z "$new_cell" ]; then longhorn_alone; wait_ready Longhorn longhorn-system 10; fi
    retry longhorn_settings
    retry apply storage-longhorn-classes.yaml
    # Longhorn is the default StorageClass, also where k3s's own stays (node.sh).
    if [ -n "$(kubectl get storageclass local-path --ignore-not-found -o name)" ]; then
      kubectl annotate storageclass local-path storageclass.kubernetes.io/is-default-class=false --overwrite >/dev/null
    fi
    ;;
  *) refuse "unknown CELL_STORAGE=$CELL_STORAGE" ;;
esac

# App ports open on the cell's address (E-214); the local cell has none, as
# k3d forwards only 80 and 443 to it.
address=
[ "$CELL_INGRESS_IP" = 127.0.0.1 ] || address=$CELL_INGRESS_IP
kubectl apply -f - >/dev/null <<EOF
apiVersion: v1
kind: ConfigMap
metadata:
  name: cell-config
  namespace: cell-system
data:
  domain: "$CELL_DOMAIN"
  tls: "$CELL_TLS"
  # Who hears from Let's Encrypt: the emergency sheet names it (E-905).
  acmeEmail: "${CELL_ACME_EMAIL:-}"
  storage: "$CELL_STORAGE"
  address: "$address"
  publicAddress: "${CELL_PUBLIC_IP:-$address}"
  address6: "${address:+$CELL_INGRESS_IP6}"
  appsDomain: "${CELL_APPS_DOMAIN:-}"
  # The naming service, which also checks the cell's ports from outside,
  # and the public resolvers that say whether a device's name is public
  # (E-538).
  namesUrl: "${CELL_NAMES_URL:-}"
  publicResolvers: "${CELL_DNS01_RESOLVERS:-1.1.1.1:53,9.9.9.9:53}"
  # What runs here, where newer releases are and whether this cell takes
  # them before the others (E-750).
  release: "${CELL_RELEASE:-}"
  releases: "$(printf "$PLATFORM_RELEASES" "${CELL_REPO:-eigen-hq/eigen-platform}")"
  updates: "${CELL_UPDATES:-}"
EOF

# The backup target: an S3 bucket from the environment, the lost cell's from
# its recovery code (E-905), or any kind from the console (the operator writes
# it here). Only the backup gateway holds it
# (E-47); apps get keys of their own. Without a target the secret still holds the password and the gateway
# key, and the gateway runs: setting a target then changes nothing else.
step "Backups"
s3_vars=(CELL_BACKUP_S3_ENDPOINT CELL_BACKUP_S3_BUCKET CELL_BACKUP_S3_ACCESS_KEY CELL_BACKUP_S3_SECRET_KEY)
backup_password_kept
stored_backup_target
# Without one given, the stored password, else a new one (install.sh shows
# it once). A new password for an existing repository would lock it.
[ -n "${CELL_BACKUP_PASSWORD:-}" ] || CELL_BACKUP_PASSWORD=$(secret_value cell-system backup-target password)
[ -n "$CELL_BACKUP_PASSWORD" ] || CELL_BACKUP_PASSWORD=$(rand)
s3_set=0
for v in "${s3_vars[@]}"; do [ -n "${!v:-}" ] && s3_set=$((s3_set + 1)); done
prefix=${CELL_BACKUP_PREFIX:-${CELL_BACKUP_S3_PREFIX:-}}
# The lost cell's folder goes on, also at another place that is named (E-905).
if [ -z "$prefix" ] && [ -n "${CELL_TARGET_PREFIX:-}" ]; then
  prefix=$(target_value PREFIX) || refuse "the recovery code does not say where the backups are"
  prefix=${prefix%x}
fi
[ -n "$prefix" ] || prefix=$(own_backup_folder "$CELL_DOMAIN" "$CELL_BACKUP_PASSWORD")
conf="" root="" where="" login=()
if [ -n "$stored" ]; then
  where="the stored target"
  conf=$stored
  root=$(secret_value cell-system backup-target root)
  prefix=$(secret_value cell-system backup-target prefix)
elif [ "$s3_set" -eq "${#s3_vars[@]}" ]; then
  where="$CELL_BACKUP_S3_ENDPOINT/$CELL_BACKUP_S3_BUCKET"
  conf=$(printf '[target]\ntype = s3\nprovider = Other\nendpoint = %s\naccess_key_id = %s\nsecret_access_key = %s\nregion = %s\ndirectory_markers = true\n' \
    "$CELL_BACKUP_S3_ENDPOINT" "$CELL_BACKUP_S3_ACCESS_KEY" "$CELL_BACKUP_S3_SECRET_KEY" "${CELL_BACKUP_S3_REGION:-us-east-1}")
  root="$CELL_BACKUP_S3_BUCKET/$prefix"
elif [ "$s3_set" -ne 0 ]; then
  refuse "an S3 backup target needs all of: ${s3_vars[*]}"
elif [ -n "${CELL_TARGET_CONF:-}" ]; then
  # The lost cell's place, whatever kind it is (E-905).
  { conf=$(target_value CONF) && root=$(target_value ROOT); } || refuse "the recovery code does not say where the backups are"
  conf=${conf%x} root=${root%x} where="the lost cell's: $root"
  if [ -n "${CELL_TARGET_PREFIX:-}" ]; then
    prefix=$(target_value PREFIX) || refuse "the recovery code does not say where the backups are"
    prefix=${prefix%x}
  else
    # A new cell's own storage, named at the install (E-1786).
    root=${root:+$root/}$prefix where=$root
  fi
  for kv in knownHosts=HOST_KEYS privateKey=KEY; do
    value=$(target_value "${kv#*=}") || refuse "the recovery code does not say how to sign in where the backups are"
    [ -z "${value%x}" ] || login+=("${kv%%=*}=${value%x}")
  done
fi
# A cell with a gateway keeps its target; one named again goes through
# the operator's checked switch (E-69), below.
keep_live_backup_target
if [ -n "$conf" ]; then note "target: $where"; else echo "no target yet"; fi
changed=unchanged
if [ -z "$backup_kept" ]; then
  # The gateway key derives every app's key: made once, kept.
  key=$(secret_value cell-system backup-target gatewayKey)
  [ -n "$key" ] || key=$(rand)
  changed=$(backup_target_manifest "$conf" root="$root" gatewayKey="$key" password="$CELL_BACKUP_PASSWORD" \
    prefix="$prefix" "${login[@]}" | apply_secret)
fi
gw=$(render backup-gateway.yaml | kubectl apply -f -)
# rclone keeps an app's backend while its key is in use (WAL archiving uses
# it every few seconds), so a new target or proxy script needs a restart.
if [[ $changed != *unchanged* ]] || configured "$gw" configmap/backup-gateway; then
  kubectl -n cell-system rollout restart deployment/backup-gateway >/dev/null
fi
# The platform's databases look for a lost cell's archive in the target and
# write their own to it from their first minute.
target_answers() {
  wait_ready "Backup gateway" cell-system 10 backup-gateway
  wait_ready CloudNativePG cnpg-system 10
}
if [ -n "$conf" ]; then target_answers; else later target_answers; fi
# One cell writes to a folder (E-1785): this one now, if it is new or comes
# back over its kept data. An update takes nothing: the cell may have come
# back elsewhere meanwhile. Where the target takes no file now, the operator
# does it once it does. What the gateway opened before goes with a restart.
if [ -n "$conf" ] && { [ -n "$new_cell" ] || [ -e /etc/cell/kept ]; }; then
  kubectl -n cell-system annotate secret backup-target --overwrite cell.internal/takes-folder=true >/dev/null
  held=""
  for _ in 1 2 3; do
    held=$(timeout 90 kubectl -n cell-system exec deployment/backup-gateway -c rclone -- sh /proxy/hold take 2>/dev/null) && break
    sleep 2
  done
  if [ "$held" = ours ]; then
    kubectl -n cell-system annotate secret backup-target cell.internal/takes-folder- >/dev/null
  else
    note "the backup target takes no file now; backups start once it does"
  fi
  if [ -z "$new_cell" ]; then
    kubectl -n cell-system patch deployment backup-gateway -p "$(printf '{"spec":{"template":{"metadata":{"annotations":{"cell.internal/backup-folder":"ours since %s"}}}}}' "$(date -u +%FT%TZ)")" >/dev/null
    target_answers
  fi
fi

step "Ingress"
[ -n "$new_cell" ] || ingress_settings
retry apply tls-options.yaml
if [ "$CELL_INGRESS_IP" != 127.0.0.1 ]; then
  apply ingress-guards.yaml
  ingress_on() { [ "$(kubectl -n kube-system get svc traefik -o jsonpath='{.spec.externalIPs[0]}')" = "$CELL_INGRESS_IP" ]; }
  retry ingress_on
fi

case $CELL_TLS in
  acme) step "Certificates from Let's Encrypt" ;;
  names) step "Certificates through the naming service" ;;
  *) step "Certificates (self-signed)" ;;
esac
case $CELL_TLS in
  selfsigned) retry apply issuer-selfsigned.yaml ;;
  acme)
    retry apply issuer-acme.yaml
    ;;
  names)
    : "${CELL_NAMES_URL:?CELL_TLS=names needs CELL_NAMES_URL}" "${CELL_NAMES_LABEL:?CELL_TLS=names needs CELL_NAMES_LABEL}"
    : "${CELL_NAMES_TOKEN:?CELL_TLS=names needs CELL_NAMES_TOKEN}"
    export CELL_NAMES_URL CELL_NAMES_LABEL CELL_NAMES_TOKEN
    data_manifest cert-manager cell-names url="$CELL_NAMES_URL" label="$CELL_NAMES_LABEL" token="$CELL_NAMES_TOKEN" | apply_secret >/dev/null
    # ponytail: the operator adds app hosts to the same secret; a write of
    # it racing this one can drop an app's host until its next reconcile.
    # "" is the cell domain itself: the wildcard's challenge (E-422), the
    # one certificate the platform's services take too (E-604).
    accounts=$(names_accounts_manifest "")
    apply_secret <<<"$accounts" >/dev/null
    retry apply issuer-names.yaml
    ;;
  *) refuse "unknown CELL_TLS=$CELL_TLS" ;;
esac
if [ "$CELL_TLS" != selfsigned ]; then
  forget_limited
  # After a failed attempt cert-manager waits an hour before the next; a new
  # run (say after a firewall fix) tries at once. This run applies the
  # platform's certificates again, and Ingresses recreate theirs; the
  # foreground deletion also removes the old challenges.
  kubectl get certificate -n cell-system --no-headers -o custom-columns=NAME:.metadata.name,FAILED:.status.lastFailureTime |
    awk '$2 != "<none>" {print $1}' |
    while read -r name; do kubectl -n cell-system delete certificate "$name" --cascade=foreground --timeout=2m >/dev/null; done
fi
[ -z "$wildcard" ] || retry apply tls-wildcard.yaml

# The secrets of the sign-in, which the operator reads at its start and gives
# the sign-in's database (E-871); the sign-in itself comes after it.
ensure_secret cell-system identity-db-credentials kubernetes.io/basic-auth \
  username=keycloak password="$(rand)"
# A new cell gets a link from which the first person makes an account of
# their own (E-681); install.sh shows it. Before the built-in account, so a
# run cut off between the two still leaves one.
firstpw=$(secret_value cell-system identity-admin password)
[ -n "$firstpw" ] || ensure_secret cell-system cell-first-link Opaque token="$(link_token)"
# The built-in admin's password, replaced at the first sign-in, and the secret
# of the platform's own client (E-77), each created once.
ensure_secret cell-system identity-admin Opaque password="$(rand)"
ensure_secret cell-system identity-platform Opaque token="$(rand)"
# The MCP gateway's client exchanges a person's token for an app's (E-445).
ensure_secret cell-system cell-mcp-client Opaque client-secret="$(rand)"

step "App delivery (Flux $FLUX_VERSION)"
# Flux may write anywhere (cluster-admin), and namespace admins may write
# HelmReleases. A release that names no ServiceAccount therefore runs as its
# namespace's helm-deployer (only app namespaces have one, E-45), and
# releases use sources of their own namespace only. It runs once an app comes
# as a chart (E-1129).
flux=$(flux_manifest |
  perl -0777 -pe 's{(- --enable-leader-election\n)((?:(?!\n---\n).)*?image: ghcr\.io/fluxcd/helm-controller:)}{$1        - --default-service-account=helm-deployer\n        - --no-cross-namespace-refs=true\n$2}s')
flux=$(pin_images strict <<<"$flux" | on_server | keep_pods flux-system source-controller helm-controller)
grep -q -- '^ *- --default-service-account=helm-deployer$' <<<"$flux" || die "could not lock helm-controller to the apps' deployers"
kubectl apply --server-side -f - <<<"$flux" >/dev/null
later wait_ready Flux flux-system 10

step "Cluster DNS"
# Pods reach cell hosts (e.g. the OIDC issuer) through the ingress, like
# browsers do, without hairpin NAT or public DNS. Only addresses: the other
# records of the domain (the mail server's TXT, E-84) come from its DNS. The
# domain itself and www are a website elsewhere, never the cell (E-151).
# Copies of apps (namespaces app-<name>-copy and -rtest, E-318) find the
# identity at Keycloak itself, the one address of the cell they reach;
# CoreDNS knows a pod's namespace by its address (pods verified). Apps find
# the mail server at its own name, mail.<domain>, inside the cell (E-446):
# its certificate holds that name, and the cell's machines are not theirs
# to reach (E-419). Elsewhere the name stays public, as the record check
# of the mail server reads it (E-120).
domain_re=$(printf '%s' "$CELL_DOMAIN" | sed 's/[.]/\\./g')
# The PTR of a public cell address comes from public DNS, as receivers see
# it: k3s would answer it with the machine's name (NodeHosts), and the own
# mail server's record check (E-120) would never find its name.
ptr=
if ! private_ip "$CELL_INGRESS_IP" && [ "$CELL_INGRESS_IP" != 127.0.0.1 ]; then
  ptr="
    $(awk -F. '{print $4 "." $3 "." $2 "." $1}' <<<"$CELL_INGRESS_IP").in-addr.arpa:53 {
      errors
      forward . /etc/resolv.conf
      cache 30
    }"
fi
# A pod tries a name with fewer than five dots with each search domain
# first, the machine's own last. That try left the cell, also for the cell's
# own names, and without an answer (the internet is away) many images take
# the name itself for unreachable (musl): apps lost their database (E-1058).
searched=
for d in $(sed -n 's/^search[[:space:]]//p' /etc/resolv.conf); do
  [[ $d =~ ^[A-Za-z0-9][A-Za-z0-9.-]*$ ]] || continue
  d=${d%.}
  searched="$searched
      match (^|\\.)$domain_re\\.${d//./\\.}\\.\$"
done
# What an app wrote into its data names its database inside the cell
# (Nextcloud's config.php): in a copy the original's names, app-<name>, are
# the copy's own (E-476). The copy's network policy keeps it off the
# original whatever the DNS says.
copies=
for s in copy rtest; do
  copies="$copies
    cluster.local:53 {
      view original-$s {
        expr metadata('kubernetes/client-namespace') matches '^app-.+-$s\$' && name() endsWith '.' + trimSuffix(metadata('kubernetes/client-namespace'), '-$s') + '.svc.cluster.local.'
      }
      metadata
      errors
      rewrite name regex ^(.+)\.app-([^.]+)\.svc\.cluster\.local\.?\$ {1}.app-{2}-$s.svc.cluster.local answer auto
      kubernetes cluster.local {
        pods verified
      }
    }"
done
# The hosts the cell serves answer with the ingress, every other name of
# the domain as public DNS says (E-538): the operator writes them into key
# served.hosts, which CoreDNS reads every 5 seconds and this file leaves to it.
# The hosts plugin answers a host it knows with nothing for any other type,
# so what is no address (MX, TXT) asks public DNS in a block before it (E-634).
served_hosts=served.hosts
dns=$(kubectl apply -f - <<EOF
apiVersion: v1
kind: ConfigMap
metadata:
  name: coredns-custom
  namespace: kube-system
data:
  # Every outside name the cell answers, one line per lookup, and every one
  # the own apps' DNS refuses (below): the log store keeps them and the API
  # reads them to show where apps go (E-512). k3s imports *.override into
  # its default block, the one that forwards outside names; NXDOMAIN, such
  # as the search path's tries, stays out. The cell's own names answer in a
  # block of their own (cluster.server), so the log holds only outside ones.
  log.override: |
    log . "cell-out {remote} {type} {name} {rcode}" {
      class success
    }
  # The cell's own names with something behind them: nobody outside is asked.
  search.override: |
    template ANY ANY {
      match \.cluster\.local\..+\.\$$searched
      rcode NXDOMAIN
      fallthrough
    }
  cluster.server: |
    cluster.local:53 {
      errors
      kubernetes cluster.local {
        pods insecure
      }
      cache 30
      loadbalance
    }
  cell.server: |
    $CELL_DOMAIN:53 {
      view copies {
        expr type() in ['A', 'AAAA'] && name() == 'auth.$CELL_DOMAIN.' && metadata('kubernetes/client-namespace') matches '^app-.+-(copy|rtest)\$'
      }
      metadata
      errors
      rewrite name regex ^auth\.$domain_re\.?\$ keycloak.cell-system.svc.cluster.local answer auto
      kubernetes cluster.local {
        pods verified
      }
    }
    $CELL_DOMAIN:53 {
      view mailboxes {
        expr type() in ['A', 'AAAA'] && name() == 'mail.$CELL_DOMAIN.' && metadata('kubernetes/client-namespace') matches '^app-'
      }
      metadata
      errors
      rewrite name regex ^mail\.$domain_re\.?\$ mail.cell-system.svc.cluster.local answer auto
      kubernetes cluster.local {
        pods verified
      }
    }
    $CELL_DOMAIN:53 {
      view records {
        expr !(type() in ['A', 'AAAA', 'HTTPS', 'SVCB'])
      }
      errors
      forward . /etc/resolv.conf
      cache 30
    }
    $CELL_DOMAIN:53 {
      errors
      hosts /etc/coredns/custom/$served_hosts {
        ttl 30
        no_reverse
        fallthrough
      }
      forward . /etc/resolv.conf
      cache 30
    }$ptr$copies
  inside.server: |
    cluster.local:5353 {
      errors
      kubernetes cluster.local
      cache 30
    }
    $CELL_DOMAIN:5353 {
      errors
      rewrite name regex ^auth\.$domain_re\.?\$ keycloak.cell-system.svc.cluster.local answer auto
      rewrite name regex ^mail\.$domain_re\.?\$ mail.cell-system.svc.cluster.local answer auto
      rewrite name regex ^mcp\.$domain_re\.?\$ traefik.kube-system.svc.cluster.local answer auto
      kubernetes cluster.local
    }
    .:5353 {
      log . "cell-shut {remote} {type} {name} {rcode}"
      template ANY ANY {
        rcode NXDOMAIN
      }
    }
EOF
)
# A new cell's platform hosts until the operator writes the list.
if [ -z "$(kubectl -n kube-system get configmap coredns-custom -o jsonpath='{.data.served\.hosts}')" ]; then
  ingress=$(kubectl -n kube-system get svc traefik -o jsonpath='{.spec.clusterIP}')
  seed=$(for h in auth console start api mcp mesh models turn names; do printf '%s %s.%s\\n' "$ingress" "$h" "$CELL_DOMAIN"; done)
  kubectl -n kube-system patch configmap coredns-custom --type merge -p "{\"data\":{\"$served_hosts\":\"$seed\"}}" >/dev/null
fi
# People's own apps that reach nothing outside ask here (E-491): no name
# from outside the cell, so a question for one carries nothing out. The
# cell's identity, mail server and MCP gateway answer at their own names,
# for a person's assistant (E-503); its policy reaches them, others' none.
kubectl apply -f - >/dev/null <<'EOF'
apiVersion: v1
kind: Service
metadata:
  name: cell-inside-dns
  namespace: kube-system
  labels: {app.kubernetes.io/part-of: cell}
spec:
  clusterIP: 10.43.0.53
  selector: {k8s-app: kube-dns}
  ports:
    - {name: dns, port: 53, protocol: UDP, targetPort: 5353}
    - {name: dns-tcp, port: 53, protocol: TCP, targetPort: 5353}
EOF
# Cluster DNS stays with the platform on the first machine (E-240): on a
# machine that dies, no name in the cell would resolve. k3s ships it, so
# each run sets this again.
kubectl -n kube-system patch deployment coredns --type merge \
  -p '{"spec":{"template":{"spec":{"nodeSelector":{"node-role.kubernetes.io/control-plane":"true"}}}}}' >/dev/null
case $dns in *unchanged*) ;; *) kubectl -n kube-system rollout restart deployment/coredns >/dev/null ;; esac
later wait_ready "Name lookup (CoreDNS)" kube-system 10 coredns

# From here on a new cell mostly waits: for the storage, then for the sign-in.
# Three images are asked for only after that, when nothing else is left to do,
# so they come meanwhile (E-1234).
images_ahead() {
  local image images=("ghcr.io/cloudnative-pg/postgresql:$POSTGRES_VERSION-minimal-trixie")
  [ "$CELL_INGRESS_IP" = 127.0.0.1 ] || images+=("headscale/headscale:$HEADSCALE_VERSION")
  for image in "${images[@]}" "cr.agentgateway.dev/agentgateway:$AGENTGATEWAY_VERSION"; do
    k3s crictl pull "$(pin_images <<<"$image")" || true
  done
}
[ -z "$new_cell" ] || ! command -v k3s >/dev/null || (trap - ERR && images_ahead) </dev/null >/dev/null 2>&1 &

# The registry the cell builds into and its accounts: the builder's (E-188),
# whose password cell-system holds for the operator and the API, and the
# keeper's, who deletes (E-1057), for the operator alone. cell-build holds
# both for the registry, which reads them only at start.
step "Registry (Zot $ZOT_VERSION)"
apply sandbox.yaml
ensure_secret cell-system registry-builder Opaque password="$(rand)"
ensure_secret cell-system registry-keeper Opaque password="$(rand)"
apply build.yaml
registry_pw=$(secret_value cell-system registry-builder password)
[ -n "$registry_pw" ] || die "secret cell-system/registry-builder holds no password"
keeper_pw=$(secret_value cell-system registry-keeper password)
[ -n "$keeper_pw" ] || die "secret cell-system/registry-keeper holds no password"
changed=$(data_manifest cell-build registry-builder password="$registry_pw" keeper="$keeper_pw" | apply_secret)
unset registry_pw keeper_pw
case $changed in *unchanged*) ;; *) kubectl -n cell-build rollout restart deployment/cell-registry >/dev/null ;; esac
later wait_ready Registry cell-build 10 cell-registry

phase "Security and sign-in"
step "Operator"
# A new cell's machine loads it since Kubernetes runs (install.sh).
! command -v k3s >/dev/null || platform_image_here
# What the cell stores comes into this release's format before its CRDs:
# the API server hides a field its CRD no longer names (E-670).
progress "the cell's data"
bring_format
# The step before may have opened the CRDs' schemas: these are what counts.
kubectl apply --server-side --force-conflicts -f "$here/crd/" >/dev/null
# Only a cell whose mail leaves from its own public address has its own mail
# server (E-122): receivers check that address (SPF, PTR). It is the route's
# source (pod traffic is masqueraded), not always the ingress address.
src=
[ "$CELL_INGRESS_IP" = 127.0.0.1 ] || src=$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1)}') || src=
mail_ip=$(mail_address "$CELL_INGRESS_IP" "$src")
# The operator reads it at its start to give apps their mail logins (E-341).
mail_admin=""
if [ -n "$mail_ip" ] && [ -z "$(kubectl -n cell-system get secret cell-mail-admin --ignore-not-found -o name)" ]; then
  mail_admin=new
  ensure_secret cell-system cell-mail-admin Opaque password="$(rand)"
fi
apply operator.yaml
# The API was ended for the cell's data, or takes no changes any more, and
# people wait for it. It has all it needs, so it comes now and not a minute
# later in its own step (E-1580).
[ -z "$api_next" ] || apply api.yaml
apply host-ports.yaml
# The object storage the operator starts for the first app with a bucket (E-300).
apply bucket.yaml
if [ -n "$backup_request" ]; then
  wait_ready Operator cell-system 10 cell-operator
  request_backup_target
else
  later wait_ready Operator cell-system 10 cell-operator
fi
if [ -n "${CELL_MAIL_HOST:-}" ]; then
  data_manifest cell-system cell-mail host="$CELL_MAIL_HOST" port="$CELL_MAIL_PORT" username="${CELL_MAIL_USERNAME:-}" \
    password="${CELL_MAIL_PASSWORD:-}" from="$CELL_MAIL_FROM" tls="$CELL_MAIL_TLS" | apply_secret >/dev/null
fi
# The hosting profile (E-473): the API reads it and makes the support account.
# CELL_HOSTING=none hands the cell over (E-651): the API takes the account
# and the rest of the profile away, and the next run the empty ConfigMap.
profile=()
if [ "${CELL_HOSTING:-}" = none ]; then
  [ -z "$(kubectl -n cell-system get configmap cell-hosting --ignore-not-found -o name)" ] || profile=(over=true)
  # What the company booked at the host goes with it.
  kubectl -n cell-system delete secret/cell-hosting configmap/cell-bookings --ignore-not-found >/dev/null
else
  [ "${CELL_PLAN_BACKUPS:-}" != true ] || CELL_PLAN_BACKUPS="${CELL_BACKUP_S3_ENDPOINT%/}/$CELL_BACKUP_S3_BUCKET"
  [ "${CELL_PLAN_BACKUPS:-}" != false ] || CELL_PLAN_BACKUPS=""
  for kv in planName=CELL_PLAN_NAME planURL=CELL_PLAN_URL planBackups=CELL_PLAN_BACKUPS bookingURL=CELL_BOOKING_URL supportName=CELL_SUPPORT_NAME supportEmail=CELL_SUPPORT_EMAIL; do
    key=${kv%%=*} var=${kv#*=}
    if [ -n "${!var+set}" ]; then value=${!var}; else value=$(config_value cell-system cell-hosting "$key"); fi
    [ -z "$value" ] || profile+=("$key=$value")
  done
fi
if [ "${#profile[@]}" -gt 0 ]; then
  config_manifest cell-system cell-hosting "${profile[@]}" | kubectl apply -f - >/dev/null
else
  kubectl -n cell-system delete configmap cell-hosting --ignore-not-found >/dev/null
fi
# What the cell shows its host when it asks for one more machine (E-660), and
# where the API keeps how far each one is.
[ -z "${CELL_BOOKING_TOKEN:-}" ] || data_manifest cell-system cell-hosting bookingToken="$CELL_BOOKING_TOKEN" | apply_secret >/dev/null
keep_config cell-bookings
# The company's name and language, unless an admin set them already (E-544, E-1130).
company

step "Identity (Keycloak $KEYCLOAK_VERSION)"
# The login pages and mails in the console's look; server-side apply keeps
# the font out of the size-limited last-applied annotation. The mails'
# words, in each language, name the cell.
theme=$(mktemp -d)
cp "$BASE_DIR"/identity-theme/* "$theme"
for f in "$theme"/email.messages_*; do render "identity-theme/${f##*/}" >"$f"; done
kubectl -n cell-system create configmap identity-theme --from-file="$theme" --dry-run=client -o yaml |
  kubectl apply --server-side --field-manager=cell-bootstrap -f - >/dev/null
IDENTITY_THEME_SUM=$(cat "$theme"/* | shasum | cut -c1-12)
rm -rf "$theme"
export IDENTITY_THEME_SUM
IDENTITY_STRATEGY=$(identity_strategy)
export IDENTITY_STRATEGY
retry apply identity.yaml

# What needs no sign-in comes up beside it (E-1224).
cacert=()
if [ "$CELL_TLS" = selfsigned ]; then
  ca=$(mktemp)
  trap 'rm -f "$ca"' EXIT
  ca_ready() { secret_value cert-manager cell-ca ca.crt >"$ca" && [ -s "$ca" ]; }
  retry ca_ready
  cacert=(--cacert "$ca")
  # The mesh and the probes trust it (E-310), loopback cells too.
  kubectl -n cell-system create configmap cell-ca --from-file=ca.crt="$ca" --dry-run=client -o yaml |
    kubectl apply -f - >/dev/null
fi
# The mesh (E-56) only on a cell with an address of its own: its devices need
# the cell's relay. On a new cell it comes up beside the sign-in and waits for
# it by itself (E-1128).
export HEADSCALE_VERSION TAILSCALE_VERSION
export CELL_RELAY_IP=${CELL_PUBLIC_IP:-$CELL_INGRESS_IP} CELL_RELAY_IP6=${CELL_INGRESS_IP6:-none}
if [ -n "$new_cell" ] && [ "$CELL_INGRESS_IP" != 127.0.0.1 ]; then
  ensure_secret cell-system mesh-oidc Opaque client_secret="$(rand)"
  apply_stopped mesh.yaml cell-mesh-router
fi

# Every machine sends its load to the store; nothing dials the machines
# (E-87). node.sh turns off the metrics server k3s brings.
step "Metrics (VictoriaMetrics $VICTORIAMETRICS_VERSION)"
apply metrics.yaml
later wait_ready Metrics cell-system 10 cell-metrics cell-probes cell-probes-inside
later rolled_out ds/cell-metrics-collector

# The apps' logs, for the checks on a change (E-317).
step "Logs (VictoriaLogs $VICTORIALOGS_VERSION)"
apply logs.yaml
later wait_ready Logs cell-system 10 cell-logs
later rolled_out ds/cell-logs-collector

# The TURN server for the apps' calls (E-252), like the mesh only on a cell
# with an address of its own.
if [ "$CELL_INGRESS_IP" != 127.0.0.1 ]; then
  step "TURN server (coturn $COTURN_VERSION)"
  # The apps' secrets, one per app, which the operator adds (E-257).
  ensure_secret cell-system cell-turn Opaque
  TURN_EXTERNAL_IP="${CELL_PUBLIC_IP:-$CELL_INGRESS_IP}/$CELL_INGRESS_IP"
  # On IPv6 too (E-435): its address, and the site around it closed like
  # the private IPv4 networks, where the company's devices are.
  TURN_ARGS6=""
  if [ -n "$CELL_INGRESS_IP6" ]; then
    site=$(python3 -c 'import ipaddress, sys; n = ipaddress.ip_network(sys.argv[1] + "/48", strict=False); print(f"{n[0]}-{n[-1]}")' "$CELL_INGRESS_IP6")
    TURN_ARGS6=$(printf '%s\n' "--listening-ip=$CELL_INGRESS_IP6" "--relay-ip=$CELL_INGRESS_IP6" "--allowed-peer-ip=$CELL_INGRESS_IP6" "--denied-peer-ip=$site" |
      awk 'NR > 1 {printf "\n            "} {printf "- %s", $0}')
  fi
  export COTURN_VERSION TURN_EXTERNAL_IP TURN_ARGS6
  own_cert turn
  apply_stopped turn.yaml cell-turn
  later wait_ready "TURN server" cell-system 10 cell-turn
fi

step "Protection"
apply web.yaml
apply scan.yaml
# The edge's detection (E-541), beside an ingress with an address of its own.
# CrowdSec reads its configuration only at start.
if [ "$CELL_INGRESS_IP" != 127.0.0.1 ]; then
  out=$(render crowdsec.yaml | kubectl apply -f -)
  if configured "$out" configmap/cell-crowdsec; then kubectl -n cell-system rollout restart deployment/cell-crowdsec >/dev/null; fi
fi
# The sensor for apps that run (E-515) and the key it posts with.
ensure_secret cell-system cell-sensor Opaque key="$(rand)"
out=$(render sensor.yaml | kubectl apply -f -)
# Falco reads its rules only at start.
if configured "$out" configmap/cell-sensor-falco; then kubectl -n cell-system rollout restart daemonset/cell-sensor >/dev/null; fi
# Both run once an admin or an app wants them and there is room (E-700).
apply_stopped speech.yaml cell-speech cell-tts
# Runs only while a company moves over from Microsoft or Google (E-960).
apply_stopped mover.yaml cell-mover

step "Platform database"
retry apply cell-db.yaml

step "Login page"
# The operator makes the database, and changes it on an update: one that does
# not come up is the cause, and named as such.
wait_ready Operator cell-system 10 cell-operator
progress "starting its database"
database_serves identity-db "the database of the sign-in"
if [ "$CELL_TLS" = selfsigned ]; then
  progress "waiting for the login page"
else
  progress "certificate, then login page"
fi
# The realm's discovery document answers once the realm is imported.
login_ready() {
  curl -fsS -o /dev/null --max-time 10 "${cacert[@]}" --resolve "auth.$CELL_DOMAIN:443:$CELL_INGRESS_IP" \
    "https://auth.$CELL_DOMAIN/realms/cell/.well-known/openid-configuration"
}
# Keycloak serves the certificate to copies itself (E-318), so it starts
# only once the certificate is there: auth's own, or the wildcard, the one
# the whole installation waits for then (E-604).
certhost=auth.$CELL_DOMAIN
[ -z "$wildcard" ] || certhost=$CELL_DOMAIN
for i in $(seq 600); do
  login_ready 2>/dev/null && break
  why=""
  # A failed query is tried again with the next round; its error is in the log.
  [ "$CELL_TLS" = selfsigned ] || [ $((i % 2)) = 1 ] || why=$(acme_reason "$certhost") || why=""
  case $why in
    invalid:*) cert_failed "${why#invalid: }" ;;
    limit:*) cert_limit "${why#limit: }" ;;
  esac
  if [ "$i" -eq 600 ]; then
    [ -z "$why" ] || cert_failed "${why#*: }"
    login_ready || die "https://auth.$CELL_DOMAIN did not answer within 10 minutes: kubectl -n cell-system get pods,certificates"
  fi
  sleep 1
done
wait_ready Keycloak cell-system 10 keycloak
identity_whole
# Apps give up their own certificates only once the wildcard serves.
kubectl -n cell-system patch configmap cell-config --type merge -p "{\"data\":{\"wildcard\":\"$wildcard\"}}" >/dev/null
# The platform's client signs in with its secret; the secret goes in on
# stdin, not the command line.
ptoken=$(secret_value cell-system identity-platform token)
[ -n "$ptoken" ] || die "secret cell-system/identity-platform has no token"
platform_ready() {
  printf 'data = "grant_type=client_credentials&client_id=cell-platform&client_secret=%s"\n' "$ptoken" |
    curl -fsS -o /dev/null --max-time 10 -K - "${cacert[@]}" --resolve "auth.$CELL_DOMAIN:443:$CELL_INGRESS_IP" \
      "https://auth.$CELL_DOMAIN/realms/cell/protocol/openid-connect/token"
}
progress "the platform's client"
retry platform_ready || die "Keycloak does not accept the platform's secret: kubectl -n cell-system logs deployment/keycloak"

phase "Apps and agents"
if [ -z "$mail_ip" ]; then
  if private_ip "$CELL_INGRESS_IP"; then
    echo "  No public address of its own (behind NAT): the cell sends mail through a server the admin sets." >&2
  elif [ "$CELL_INGRESS_IP" != 127.0.0.1 ]; then
    echo "  Mail leaves this server from $src, not from the cell's address $CELL_INGRESS_IP: the cell sends mail through a server the admin sets." >&2
  fi
  no_mail_server
else
  step "Mail server (Stalwart $STALWART_VERSION)"
  # The DKIM key is made once and never leaves the cell; the API shows the
  # DNS records from ConfigMap cell-mail-dns (E-84). The API sets the server
  # up with its recovery admin (E-120).
  # An operator that ran before it was there starts again to read it.
  [ -z "$mail_admin" ] || [ -n "$new_cell" ] || kubectl -n cell-system rollout restart deployment/cell-operator >/dev/null
  if [ -z "$(secret_value cell-system cell-mail-dkim key)" ]; then
    key=$(openssl genrsa 2048 2>/dev/null) && [ -n "$key" ] || die "could not make the mail server's DKIM key"
    kubectl -n cell-system create secret generic cell-mail-dkim --from-file=key=<(printf '%s\n' "$key") >/dev/null
    unset key
  fi
  dkim=$(secret_value cell-system cell-mail-dkim key | openssl rsa -pubout -outform DER 2>/dev/null | base64 | tr -d '\n')
  [ -n "$dkim" ] || die "secret cell-system/cell-mail-dkim holds no RSA key"
  kubectl -n cell-system create configmap cell-mail-dns --from-literal=domain="$CELL_DOMAIN" \
    --from-literal=address="$mail_ip" --from-literal=selector=mail --from-literal=dkim="$dkim" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null
  # Its public ports (25, 465, 993) are on the address its mail leaves with.
  export CELL_MAIL_IP=$mail_ip
  own_cert mail
  apply_stopped mail.yaml mail
  later wait_ready "Mail server" cell-system 10 mail
fi

database_serves cell-db "the platform database"

step "Platform API"
database_serves cell-db "the platform database"
apply change-approval.yaml
# The API makes the mesh's login client at start.
mesh_new=0
if [ "$CELL_INGRESS_IP" != 127.0.0.1 ] && [ -z "$(secret_value cell-system mesh-oidc client_secret)" ]; then
  ensure_secret cell-system mesh-oidc Opaque client_secret="$(rand)"
  mesh_new=1
fi
apply api.yaml
[ "$mesh_new" = 0 ] || kubectl -n cell-system rollout restart deployment/cell-api >/dev/null
later wait_ready "Platform API" cell-system 10 cell-api

# The naming service, in the cell that runs it for others (E-55). A rerun
# without the settings keeps the stored ones; keys and secret stay.
names_zone=${CELL_NAMES_ZONE:-$(secret_value cell-system names NAMES_ZONE)}
if [ -n "$names_zone" ]; then
  step "Naming service"
  # Its own DNS server writes the zone (E-443); the key between them is
  # made here once.
  names_tsig=$(secret_value cell-system names NAMES_DNS_SECRET)
  [ -n "$names_tsig" ] || names_tsig=$(rand)$(rand)
  # The secondary's key: it may read the zone, never change it.
  names_xfr=$(secret_value cell-system names-xfr NAMES_DNS_XFR)
  [ -n "$names_xfr" ] || names_xfr=$(rand)$(rand)
  data_manifest cell-system names-xfr NAMES_DNS_XFR="$names_xfr" | kubectl apply -f - >/dev/null
  names_keys=$(secret_value cell-system names NAMES_KEYS)
  [ -n "$names_keys" ] || names_keys=$(rand)
  names_secret=$(secret_value cell-system names NAMES_SECRET)
  [ -n "$names_secret" ] || names_secret=$(rand)$(rand)
  names_blocked=${CELL_NAMES_BLOCKED-$(secret_value cell-system names NAMES_BLOCKED)}
  names_control=${CELL_NAMES_PORT_CONTROL-$(secret_value cell-system names NAMES_PORT_CONTROL)}
  # ns1 on this machine; ns2 on the first other machine whose own address
  # is public, so the zone stays reachable while one machine is down.
  ns1_ip=${CELL_PUBLIC_IP:-$CELL_INGRESS_IP} ns1_ip6=${CELL_INGRESS_IP6#none}
  ns2_node="" ns2_ip="" ns2_ip6=""
  while IFS='|' read -r node ip ip6; do
    ip=${ip%% *} ip6=${ip6%% *}
    # A machine writes its own addresses: only an address goes on. IPv6
    # only on a cell that runs it (E-435): else nothing answers there.
    [[ $ip6 =~ ^[0-9a-fA-F:]+$ ]] && [ -n "$CELL_INGRESS_IP6" ] || ip6=""
    if [ -n "$ip" ] && ! private_ip "$ip" && [[ ! $ip =~ ^(100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.|127\.|169\.254\.) ]]; then
      ns2_node=$node ns2_ip=$ip ns2_ip6=${ip6#none}
      break
    fi
  done < <(kubectl get nodes -l '!node-role.kubernetes.io/control-plane' -o jsonpath='{range .items[*]}{.metadata.name}|{.status.addresses[?(@.type=="InternalIP")].address}|{.metadata.annotations.cell\.internal/addresses6}{"\n"}{end}')
  names_ns="ns1=$ns1_ip${ns1_ip6:+,$ns1_ip6}${ns2_ip:+ ns2=$ns2_ip${ns2_ip6:+,$ns2_ip6}}"
  names_copies=${CELL_NAMES_COPIES-$(secret_value cell-system names NAMES_COPIES)}
  names_copy_ips=""
  for c in $names_copies; do
    case $c in *:* | *.*[0-9]) names_copy_ips+="${names_copy_ips:+ }$c" ;; *) names_ns+=" $c" ;; esac
  done
  if [ -n "$names_copies" ]; then
    names_copies_xfr=$(secret_value cell-system names-copies NAMES_COPIES_XFR)
    data_manifest cell-system names-copies NAMES_COPIES_XFR="${names_copies_xfr:-$(rand)$(rand)}" | kubectl apply -f - >/dev/null
  else
    kubectl -n cell-system delete secret names-copies --ignore-not-found >/dev/null
  fi
  # On the server side: it tells a port's UDP and TCP entries apart, where
  # kubectl's own merge drops one of two that come new (an address over IPv6).
  names_dns() { render names-dns.yaml | new_claims | kubectl apply --server-side --force-conflicts -f - >/dev/null; }
  changed=$(data_manifest cell-system names NAMES_ZONE="$names_zone" NAMES_DNS_SERVER=cell-names-dns.cell-system.svc.cluster.local:53 \
    NAMES_DNS_SECRET="$names_tsig" NAMES_DNS_KEY="hmac-sha256:names:$names_tsig" NAMES_NAMESERVERS="$names_ns" NAMES_COPIES="$names_copies" \
    NAMES_KEYS="$names_keys" NAMES_SECRET="$names_secret" NAMES_BLOCKED="$names_blocked" NAMES_PORT_CONTROL="$names_control" | kubectl apply -f -)
  export CELL_NAMES_ZONE=$names_zone CELL_NAMES_NS_IP=$ns1_ip
  # The secondary first: the primary notifies it once its Service exists.
  if [ -n "$ns2_node" ]; then
    NAMES_DNS=cell-names-dns-2 NAMES_DNS_ROLE=secondary NAMES_DNS_NODE="kubernetes.io/hostname: $ns2_node" NAMES_DNS_PEER="" NAMES_DNS_COPIES="" \
      NAMES_DNS_KEY='{name: names-xfr, key: NAMES_DNS_XFR}' NAMES_DNS_PORTS=$(dns_ports "$ns2_ip" "$ns2_ip6") names_dns
  else
    kubectl -n cell-system delete deployment,service,pvc cell-names-dns-2 --ignore-not-found >/dev/null
  fi
  NAMES_DNS=cell-names-dns NAMES_DNS_ROLE=primary NAMES_DNS_NODE='node-role.kubernetes.io/control-plane: "true"' NAMES_DNS_PEER="$ns2_ip $names_copies" NAMES_DNS_COPIES=$names_copy_ips \
    NAMES_DNS_KEY='{name: names, key: NAMES_DNS_SECRET}' NAMES_DNS_PORTS=$(dns_ports "$CELL_INGRESS_IP" "$ns1_ip6") names_dns
  apply names.yaml
  case $changed in *unchanged*) ;; *) kubectl -n cell-system rollout restart deployment/cell-names >/dev/null ;; esac
  wait_ready "Naming service" cell-system 10 cell-names-dns ${ns2_node:+cell-names-dns-2} cell-names
fi

# mesh_joins waits for the mesh and brings the cell's router into it. One that
# sleeps because no device is in it (E-1468) stays asleep, unless the cell's
# address is another one now.
mesh_joins() {
  local router_url id key asleep
  # A cell that moved to another domain (E-151): the router's state names
  # the old mesh address, and once logged in it never takes the new one.
  # It starts over: its node goes and it logs in with a new key.
  router_url=$(kubectl -n cell-system get secret mesh-router-state -o json | python3 -c '
import base64, json, sys
d = json.load(sys.stdin).get("data") or {}
p = base64.b64decode(d.get("_current-profile", "")).decode()
print(json.loads(base64.b64decode(d[p])).get("ControlURL", "") if p in d else "")')
  # It gets ten more minutes before it sleeps, so not while this looks at it.
  kubectl -n cell-system annotate deployment/cell-mesh cell.internal/unused-since- >/dev/null
  asleep=$(kubectl -n cell-system get deployment cell-mesh -o 'jsonpath={.spec.replicas}')
  if [ "$asleep" = 0 ]; then
    [ "$router_url" != "https://mesh.$CELL_DOMAIN" ] || return 0
    kubectl -n cell-system scale deployment/cell-mesh --replicas=1 >/dev/null
  fi
  wait_ready Mesh cell-system 10 cell-mesh
  if [ -n "$router_url" ] && [ "$router_url" != "https://mesh.$CELL_DOMAIN" ]; then
    # Stopped first, so it cannot write its old state back.
    kubectl -n cell-system scale deployment/cell-mesh-router --replicas=0 >/dev/null
    kubectl -n cell-system delete pod -l app.kubernetes.io/name=cell-mesh-router --wait --timeout=2m >/dev/null
    for id in $(kubectl -n cell-system exec deployment/cell-mesh -c headscale -- headscale nodes list -o json |
      python3 -c 'import json, sys; print(*[n["id"] for n in json.load(sys.stdin) if "tag:cell" in (n.get("tags") or [])])'); do
      kubectl -n cell-system exec deployment/cell-mesh -c headscale -- headscale nodes delete --identifier "$id" --force >/dev/null
    done
    kubectl -n cell-system delete secret mesh-router >/dev/null
    kubectl -n cell-system patch secret mesh-router-state --type json -p '[{"op": "remove", "path": "/data"}]' >/dev/null
  fi
  # The router's first login: a one-time key, made once. Its state then
  # lives in mesh-router-state.
  # ponytail: a lost state needs the mesh-router secret deleted and a rerun.
  if [ -z "$(secret_value cell-system mesh-router authkey)" ]; then
    key=$(kubectl -n cell-system exec deployment/cell-mesh -- headscale preauthkeys create --tags tag:cell --expiration 1h) ||
      die "could not make the mesh router's key"
    [ -n "$key" ] || die "the mesh made an empty key for its router"
    data_manifest cell-system mesh-router authkey="$key" | kubectl apply -f - >/dev/null
  fi
  kubectl -n cell-system scale deployment/cell-mesh-router --replicas=1 >/dev/null
  wait_ready "Mesh router" cell-system 10 cell-mesh-router
  # Running is not joined: the cell is in the mesh once its route is served.
  mesh_joined() {
    kubectl -n cell-system exec deployment/cell-mesh -c headscale -- headscale nodes list-routes -o json |
      python3 -c 'import json, sys; sys.exit(not any(sys.argv[1] in (n.get("subnet_routes") or []) for n in json.load(sys.stdin)))' "$CELL_INGRESS_IP/32"
  }
  RETRY_ATTEMPTS=71 retry mesh_joined || die "the cell's router did not join the mesh: kubectl -n cell-system logs deployment/cell-mesh-router"
}
if [ "$CELL_INGRESS_IP" != 127.0.0.1 ]; then
  step "Mesh (Headscale $HEADSCALE_VERSION)"
  if [ -n "$new_cell" ]; then
    # It came up beside the sign-in, with all its settings (E-1234). Its router
    # takes longest of what is left, so it goes first.
    waits=(mesh_joins "${waits[@]}")
  else
    if [ -n "$(kubectl -n cell-system get deployment cell-mesh-router --ignore-not-found -o name)" ]; then
      out=$(render mesh.yaml | new_claims | kubectl apply -f -)
      # Headscale reads its configuration (relay address, policy) only at start.
      if configured "$out" configmap/cell-mesh; then kubectl -n cell-system rollout restart deployment/cell-mesh >/dev/null; fi
    else
      # The router starts once it has its key, below.
      apply_stopped mesh.yaml cell-mesh-router
    fi
    mesh_joins
  fi
fi

step "Model gateway and ops agent"
if [ -n "${CELL_LLM_API_KEY:-}" ]; then
  # Replaced as a whole by one Anthropic provider named anthropic (E-280):
  # providers an admin set in the console go. An agent's own model of
  # another provider would go with them (E-201); a model the cell runs
  # (cell-<name>) stays (E-230).
  own=$(kubectl get agents.cell.internal -o jsonpath='{range .items[*]}{.metadata.name}={.spec.model}{"\n"}{end}' |
    awk -F= '$2 != "" && $2 !~ /^(anthropic\/|cell-)/ { printf "%s ", $1 }')
  [ -z "$own" ] || refuse "agents ${own% } use models of providers set in the console; give them another model under Agents, or install without CELL_LLM_API_KEY"
  llm_args=(order=anthropic anthropic.provider=anthropic anthropic.apiKey="$CELL_LLM_API_KEY")
  [ -n "${CELL_AGENT_MODEL:-}" ] && llm_args+=(anthropic.model="$CELL_AGENT_MODEL")
  llm=$(secret_manifest cell-system cell-agent-llm Opaque "${llm_args[@]}")
  if kubectl -n cell-system get secret cell-agent-llm -o name >/dev/null 2>&1; then
    kubectl replace -f - <<<"$llm" >/dev/null
  else
    kubectl create -f - <<<"$llm" >/dev/null
  fi
fi
apply models.yaml
apply agent.yaml
# Up only once the operator made the agents' accounts and Deployments and
# the gateway's configuration (Secrets cell-agent-<name>, cell-models), which
# needs sign-in: it is waited for here too, as it may have gone down since its
# step (E-622). The gateway reloads its configuration and an agent asks for
# the provider: a new key needs no restart.
later wait_ready "Sign-in, model gateway and agents" cell-system 10 keycloak cell-models cell-agent-ops cell-agent-packer

step "MCP gateway"
apply mcp.yaml
# Up once the operator wrote its configuration (ConfigMap cell-mcp), which
# needs sign-in as well.
later wait_ready "Sign-in and MCP gateway" cell-system 10 keycloak cell-mcp

if [ -n "$new_cell" ]; then
  phase "Starting everything"
  step "Everything comes up"
  for command in "${waits[@]}"; do eval "$command"; done
fi
step_end
