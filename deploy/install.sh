#!/usr/bin/env bash
# Turns a fresh Ubuntu LTS machine into a cell, or updates it. Customers run
# it through get.sh (one command, the latest release); from a clone of the
# repo, run it as root directly:
#
#   CELL_DOMAIN=cell.example.com CELL_ACME_EMAIL=ops@example.com deploy/install.sh
#
# In a terminal it asks for the domain and the email when they are not set,
# and first for the code of an emergency sheet: with it, or CELL_RECOVERY_CODE,
# a lost cell comes back instead (E-905).
# Defaults: CELL_STORAGE=longhorn; CELL_TLS=acme with CELL_ACME_EMAIL, else
# selfsigned. CELL_INGRESS_IP is the cell's address for browsers and devices
# (default: the source address of the default route); CELL_NODE_IP the
# address other machines join on, in the network the machines share
# (default: CELL_INGRESS_IP; with a private network, its address there,
# E-57). CELL_PUBLIC_IP (bootstrap.sh): a router's address that forwards
# the apps' ports here; a name from the naming service points to it. CELL_INGRESS_IP6 is the cell's IPv6 address (default:
# the machine's stable one from the internet's space, found anew on every
# run, so an update takes a new one; "none" for none, which is kept, E-435,
# E-525). All other
# settings as in bootstrap.sh and node.sh. An address this script found
# itself follows when it changes later (address.sh, E-453).
#
# The platform image comes from ghcr.io (E-216): a release names it with its
# digest in IMAGE, a clone uses the image of its commit. OPERATOR_IMAGE
# names another one by digest; with OPERATOR_IMAGE_TAR (an image archive, docker save)
# it is imported instead of pulled. Idempotent: a second run changes nothing.
#
# The settings above (not the secrets) are kept in /etc/cell/install.env: a
# later run, as an update, needs none of them again. Command output goes to
# /var/log/cell-install.log; the terminal shows the steps.
#
# Without a person (E-474): CELL_SETTINGS_FILE names a file, root's alone,
# with the settings, secrets included, one KEY=VALUE per line; it goes once
# the cell is ready. The run ends with 0 (ready), 2 (refused: the same run
# fails again until a setting or the machine changes) or 1 (trying again can
# help), and keeps its state for a program in CELL_RESULT_FILE.
# docs/installation.md has the whole contract.
set -euo pipefail
# cloud-init and systemd start it without one.
export HOME=${HOME:-/root}
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/.." && pwd)
source "$here/versions.env"
source "$here/lib.sh"
[ "$(id -u)" -eq 0 ] || refuse "run as root (sudo)"
# One run at a time: a second one would change the cell under the first.
hold_lock /run/cell-install.lock || die "another installation is running: follow it with sudo tail -f /var/log/cell-install.log, or stop it with sudo pkill -f 'deploy/(install|bootstrap).sh' and run again"
export CELL_RESULT_FILE=/var/lib/cell/install.json CELL_STARTED_AT
CELL_STARTED_AT=$(date -u +%FT%TZ)
mkdir -p "${CELL_RESULT_FILE%/*}"
# get.sh writes the release into VERSION; a clone names its commit.
version=$(cat "$repo/VERSION" 2>/dev/null || git -c safe.directory="$repo" -C "$repo" describe --tags --always --dirty 2>/dev/null || echo dev)
export CELL_RELEASE=$version
settings=/etc/cell/install.env
[ -f "$settings" ] && action=Updating || action=Installing
# A file that is gone did its work: the cell has its settings.
if [ -n "${CELL_SETTINGS_FILE:-}" ]; then
  if [ -e "$CELL_SETTINGS_FILE" ] || [ "$action" = Installing ]; then settings_file "$CELL_SETTINGS_FILE"; else CELL_SETTINGS_FILE=""; fi
fi
settings_ok
saved=(CELL_DOMAIN CELL_APPS_DOMAIN CELL_TLS CELL_ACME_EMAIL CELL_ACME_SERVER CELL_STORAGE CELL_NODE_IP CELL_INGRESS_IP CELL_PUBLIC_IP CELL_NAMES_URL CELL_REPO CELL_UPDATES CELL_CONN_LIMIT CELL_DNS01_RESOLVERS)
# Data that stayed here when its cell was removed (E-1430): this run goes on
# with it, as an update of a cell that stood still.
kept=$(sed -n 's/^SINCE=//p' /etc/cell/kept 2>/dev/null) || kept=""
ui '\n  %s%s the cell%s %s%s%s\n\n' "$ui_bold" "$([ -n "$kept" ] && echo "Bringing back" || echo "$action")" "$ui_off" "$ui_dim" "$version" "$ui_off"
[ -z "$kept" ] || ui '  Nothing is lost: the apps, accounts and data that stayed here on %s come\n  back, and everyone signs in as before.\n  For an empty cell instead, stop here and run sudo cell-remove --purge first.\n\n' "$kept"

# A lost cell comes back with the code of its emergency sheet (E-905). It
# stays here until the cell is ready, so a run that stopped goes on with it.
recovery=/etc/cell/recovery.env
if [ -n "${CELL_RECOVERY_CODE:-}" ] && [ ! -f "$recovery" ]; then
  [ -z "$kept" ] || refuse "the data of a cell is still on this machine, since $kept. Install without the code to go on with it, or delete it with sudo cell-remove --purge and run this again"
  [ "$action" = Installing ] || refuse "a cell runs here already: a recovery code brings a lost cell back on a new server"
  recovery_open "$CELL_RECOVERY_CODE" "$recovery" || refuse "CELL_RECOVERY_CODE is not the whole code of an emergency sheet: copy it again, from its first to its last character"
elif [ "$action" = Installing ] && [ -t 0 ] && [ ! -f "$recovery" ] && [ -z "${CELL_DOMAIN:-}${CELL_NAME:-}${CELL_NAMES_LABEL:-}" ]; then
  ui '  Bringing back a cell you lost? Paste the code from your emergency sheet.\n  Setting up a new one? Just press Enter.\n\n'
  # With readline: the terminal alone cuts a line off at 4096 characters.
  while read -rep "  Code: " code && [ -n "${code//[[:space:]]/}" ]; do
    ! recovery_open "$code" "$recovery" || break
    ui '\n  This is not the whole code. Copy it again with the button on the sheet, or press\n  Enter to set up a new cell instead.\n\n'
  done
  unset code
  ui '\n'
fi
unset CELL_RECOVERY_CODE
[ ! -f "$recovery" ] || recovery_load "$recovery"
# The name a cell brings along from its old server (E-651, E-905).
names_moved /etc/cell/names.env
# Saved settings fill in what this run does not set.
load_settings "$settings"
[ ! -f "$recovery" ] || ui '  Bringing back %s with everything from its backups.\n\n' "${CELL_NAMES_DOMAIN:-${CELL_DOMAIN:-the lost cell}}"

: "${CELL_DOMAIN:=}"
domain_re='^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$'
if [ -t 0 ]; then
  for q in $(questions /etc/cell/names.env); do
    case $q in
      domain)
        until [[ $CELL_DOMAIN =~ $domain_re ]]; do
          read -rp "  Domain of the cell, e.g. cell.example.com: " CELL_DOMAIN
          CELL_DOMAIN=$(printf '%s' "$CELL_DOMAIN" | tr '[:upper:]' '[:lower:]' | tr -d ' ')
        done
        ;;
      email)
        read -rp "  Email for Let's Encrypt (empty: self-signed certificates): " CELL_ACME_EMAIL
        until [ -z "$CELL_ACME_EMAIL" ] || [[ $CELL_ACME_EMAIL == ?*@?*.?* ]]; do
          read -rp "  That is not an email address. Email (or empty): " CELL_ACME_EMAIL
        done
        ;;
    esac
  done
  ui '\n'
fi
[ -n "$CELL_DOMAIN" ] || [ -n "${CELL_NAME:-}" ] || [ -f /etc/cell/names.env ] ||
  refuse "no domain: run in a terminal to be asked, or set CELL_DOMAIN=<domain>"
[ -z "$CELL_DOMAIN" ] || [[ $CELL_DOMAIN =~ $domain_re ]] || refuse "CELL_DOMAIN=$CELL_DOMAIN is not a domain (lowercase, e.g. cell.example.com)"
[ -z "${CELL_ACME_EMAIL:-}" ] || email_ok "$CELL_ACME_EMAIL" || refuse "CELL_ACME_EMAIL=$CELL_ACME_EMAIL is not a mail address"
# Also on a domain of its own: the naming service checks the cell's ports from outside (E-538).
[ -z "${CELL_NAMES_URL:-}" ] || web_address_ok "$CELL_NAMES_URL" || refuse "CELL_NAMES_URL is the https address of the naming service"
if [ -z "$CELL_DOMAIN" ] && [ ! -f /etc/cell/names.env ]; then
  [ -n "${CELL_NAMES_URL:-}" ] && [ -n "${CELL_NAMES_KEY:-}" ] || refuse "CELL_NAME needs CELL_NAMES_URL (the naming service) and CELL_NAMES_KEY (a registration key)"
  web_address_ok "$CELL_NAMES_URL" || refuse "CELL_NAMES_URL is the https address of the naming service"
  [[ $CELL_NAME =~ ^[a-z0-9]([a-z0-9-]{0,28}[a-z0-9])?$ ]] || refuse "CELL_NAME: lowercase letters, digits and inner dashes, at most 30"
fi
[ -n "${CELL_ACME_EMAIL:-}" ] && : "${CELL_TLS:=acme}"
export CELL_DOMAIN CELL_ACME_EMAIL CELL_STORAGE=${CELL_STORAGE:-longhorn} CELL_TLS=${CELL_TLS:-selfsigned}
start=$(date +%s)

# The cell's own address (E-53) and the one other machines join on (E-44, E-57).
found4=$(route_ip4)
export CELL_INGRESS_IP=${CELL_INGRESS_IP:-$found4}
if [ -z "${CELL_NODE_IP:-}" ] && ! private_ip "$CELL_INGRESS_IP"; then
  # A public address and one private network next to it: the machines talk
  # in the private one.
  mapfile -t private < <(ip -o -4 addr show | private_addrs /sys/class/net)
  [ "${#private[@]}" -ne 1 ] || CELL_NODE_IP=${private[0]}
fi
export CELL_NODE_IP=${CELL_NODE_IP:-$CELL_INGRESS_IP}
# The cell's IPv6 address (E-435).
found6=$(own_ip6)
ingress_ip6 "$found6"

row() { ui '  %s%-13s%s %s\n' "$ui_dim" "$1" "$ui_off" "$2"; }
[ -z "$CELL_DOMAIN" ] || row Domain "$CELL_DOMAIN"
row Address "$CELL_INGRESS_IP${CELL_INGRESS_IP6:+, $CELL_INGRESS_IP6}"
[ "$CELL_NODE_IP" = "$CELL_INGRESS_IP" ] || row Machines "$CELL_NODE_IP (private network)"
case $CELL_TLS in
  acme) row Certificates "Let's Encrypt ($CELL_ACME_EMAIL)" ;;
  selfsigned) row Certificates "self-signed" ;;
esac
row Log /var/log/cell-install.log
ui '\n'
ui_start /var/log/cell-install.log

# Never two cells on the same backups: the lost one must really be gone
# (E-905). It answers where its name still points, or where it last was.
if [ -f "$recovery" ] && [ ! -f "$settings" ]; then
  step "The lost cell"
  name=${CELL_NAMES_DOMAIN:-$CELL_DOMAIN}
  for at in "${CELL_LOST_ADDRESS:-}" "$(getent ahostsv4 "api.$name" | awk 'NR == 1 {print $1}')"; do
    ! CELL_DOMAIN=$name lost_cell_answers "$at" ||
      die "the cell $name still runs, on the server with the address $at. Two cells on the same backups would ruin them. If it works again, you do not need a new one: open https://console.$name. If you want this server to take its place, switch the old one off first and run this again."
  done
fi

# Nor beside the server it moved to while its data waited here. A run after one
# that stopped in the middle finds this very cell, perhaps behind a proxy.
if [ -n "$kept" ] && ! systemctl is-active -q k3s; then
  name=$CELL_DOMAIN
  [ -n "$name" ] || name=$(sed -n 's/^CELL_NAMES_DOMAIN=//p' /etc/cell/names.env | tr -d "'\"")
  at=$(getent ahostsv4 "api.$name" | awk 'NR == 1 {print $1}') || true
  ! CELL_DOMAIN=$name lost_cell_answers "$at" ||
    die "the cell $name runs on another server now, with the address $at. Two of it would ruin its backups. If that one is the one you use, delete what is left here with sudo cell-remove --purge. If this one should take its place, switch the other one off first and run this again."
fi

if [ "$CELL_TLS" = acme ] && [ -n "$CELL_DOMAIN" ]; then
  step "DNS record"
  # Let's Encrypt asks for each host of the cell: without the wildcard the
  # install would wait on certificates that never come. Another address is
  # fine behind a router that forwards the ports.
  got=$(getent ahostsv4 "dns-check.$CELL_DOMAIN" | awk 'NR == 1 {print $1}') || true
  # Whoever starts machines by program knows the address only once the
  # machine is there, so the record may come after it (E-474). A person sees
  # the record to set at once; so does an update, whose cell runs already.
  # A lost cell's record still points at the lost server: the person changes
  # it now, and this goes on by itself (E-905). Not behind a router, whose
  # address stays, nor behind a proxy, which answers with its own.
  behind() { [ -z "$got" ] || { [ "$got" = "${CELL_LOST_ADDRESS:-}" ] && [ "$got" != "$CELL_INGRESS_IP" ] && ! private_ip "$CELL_INGRESS_IP"; }; }
  here() { [ "$got" = "$CELL_INGRESS_IP" ] || { [ -n "$got" ] && [ "$got" = "${CELL_PUBLIC_IP:-}" ]; }; }
  wait=0
  if [ -f "$recovery" ] && behind; then wait=3600; elif [ "$action" = Installing ] && [ ! -t 0 ]; then wait=900; fi
  if [ "$wait" -gt 0 ]; then
    dns_until=$((SECONDS + wait))
    until here || { [ -f "$recovery" ] && ! behind; } || [ "$SECONDS" -ge "$dns_until" ]; do
      progress "at your DNS provider, point *.$CELL_DOMAIN (A) to $CELL_INGRESS_IP. This goes on by itself, waiting up to $((wait / 60)) minutes (now: ${got:-none})"
      sleep 15
      ! command -v resolvectl >/dev/null || resolvectl flush-caches || true
      got=$(getent ahostsv4 "dns-check.$CELL_DOMAIN" | awk 'NR == 1 {print $1}') || true
    done
  fi
  [ -n "$got" ] || die "*.$CELL_DOMAIN has no DNS record. Add the record *.$CELL_DOMAIN A $CELL_INGRESS_IP at your DNS provider, wait a few minutes and run again."
  [ ! -f "$recovery" ] || ! behind ||
    die "*.$CELL_DOMAIN still points at the lost server ($got). Change the record to $CELL_INGRESS_IP at your DNS provider, wait a few minutes and run again: it remembers your code."
  # A proxy (Cloudflare) passes only the web ports: only a router that
  # forwards the apps' ports too may be the address apps announce (E-214).
  [ "$got" = "$CELL_INGRESS_IP" ] || [ "$got" = "${CELL_PUBLIC_IP:-}" ] ||
    note "points to $got, not $CELL_INGRESS_IP: fine only if $got forwards ports 80 and 443 here. Is it a router that forwards the apps' ports too? Run again with CELL_PUBLIC_IP=$got"
  # Let's Encrypt and devices go over IPv6 first where there is an AAAA
  # record: beside an A record that points here, one that points elsewhere
  # fails the certificates (E-435). A proxy or router in front answers
  # with its own.
  got6=$(getent ahosts "dns-check.$CELL_DOMAIN" | awk '$1 ~ /:/ && $1 !~ /^::ffff:/ {print $1; exit}') || true
  if [ -n "$got6" ] && [ "$got6" != "$CELL_INGRESS_IP6" ]; then
    if [ -n "$CELL_INGRESS_IP6" ]; then fix="set it to $CELL_INGRESS_IP6, the cell's IPv6 address, or remove it"
    else fix="remove it: the cell answers on no IPv6 address"; fi
    [ "$got" != "$CELL_INGRESS_IP" ] || die "*.$CELL_DOMAIN AAAA points to $got6, not to the cell: $fix at your DNS provider, wait a few minutes and run again"
    note "*.$CELL_DOMAIN AAAA points to $got6, not to the cell: fine only if $got6 forwards to it; else $fix"
  elif [ -z "$got6" ] && [ -n "$CELL_INGRESS_IP6" ]; then
    note "add the record *.$CELL_DOMAIN AAAA $CELL_INGRESS_IP6 too, so devices on IPv6 reach the cell directly"
  fi
fi

# The image of this release or commit (E-216). Only main and release tags
# are built by themselves; another commit needs the workflow run by hand.
if [ -n "${OPERATOR_IMAGE:-}" ]; then
  # A tag may name another image later, which a rerun would not roll out.
  [ -n "${OPERATOR_IMAGE_TAR:-}" ] || [[ $OPERATOR_IMAGE == *@sha256:* ]] ||
    refuse "OPERATOR_IMAGE needs a digest (name@sha256:...), as a pulled tag may change"
else
  [ -z "${OPERATOR_IMAGE_TAR:-}" ] || refuse "OPERATOR_IMAGE_TAR needs OPERATOR_IMAGE, the name of the image in it"
  if [ -f "$repo/IMAGE" ]; then
    OPERATOR_IMAGE=$(cat "$repo/IMAGE")
  else
    commit=$(git -c safe.directory="$repo" -C "$repo" rev-parse HEAD 2>/dev/null) ||
      refuse "$repo is neither a release (no IMAGE file) nor a git clone: install with get.sh, or set OPERATOR_IMAGE"
    [ -z "$(git -c safe.directory="$repo" -C "$repo" status --porcelain)" ] ||
      refuse "the clone has uncommitted changes, which the image of commit ${commit:0:12} does not hold: commit and push them, or set OPERATOR_IMAGE"
    OPERATOR_IMAGE=$PLATFORM_IMAGE:$commit
  fi
fi
export OPERATOR_IMAGE

step "Installer tools"
export DEBIAN_FRONTEND=noninteractive
missing=()
for p in curl git openssl perl python3; do dpkg -s "$p" >/dev/null 2>&1 || missing+=("$p"); done
if [ "${#missing[@]}" -gt 0 ]; then
  progress "installing ${missing[*]}"
  apt_update
  touch /run/cell-packages-known
  # Whoever installs now is done first: what they bring is not the cell's.
  apt-get -o DPkg::Lock::Timeout=600 install -qq
  # cell-remove takes off what the cell added with what they pulled in, and
  # only that (E-615).
  was=$(dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | awk '$1 == "ii" {print $2}' | sort)
  apt-get -o DPkg::Lock::Timeout=600 install -yq "${missing[@]}"
  mkdir -p /var/lib/cell
  comm -13 <(echo "$was") <(dpkg-query -W -f '${db:Status-Abbrev} ${Package}\n' | awk '$1 == "ii" {print $2}' | sort) >>/var/lib/cell/packages
fi
# What the steps below download comes while the ones before them wait (E-1120).
ahead '/(cert-manager|cloudnative-pg)/'
[ -s "/var/lib/cell/flux-$FLUX_VERSION.yaml" ] || ahead /fluxcd/
if [ -n "${CELL_MAIL_HOST:-}" ]; then
  step "Mail server $CELL_MAIL_HOST"
  mail_ok
fi

# An address from the naming service (E-55): registered once, kept in
# /etc/cell/names.env (root only); an install points it at this cell.
names=/etc/cell/names.env foundpublic=""
# The operator sends the same each day (internal/controller/namesaddress.go).
names_at="\"address\":\"${CELL_PUBLIC_IP:-$CELL_INGRESS_IP}\"${CELL_INGRESS_IP6:+,\"address6\":\"$CELL_INGRESS_IP6\"}"
if [ -z "$CELL_DOMAIN" ] && [ ! -f "$names" ]; then
  step "Cell address $CELL_NAME from $CELL_NAMES_URL"
  reg=$(curl -sS --max-time 60 -w '\n%{http_code}' -H @<(printf 'Authorization: Bearer %s\n' "$CELL_NAMES_KEY") -H 'Content-Type: application/json' \
    -d "{\"name\":\"$CELL_NAME\",$names_at}" "$CELL_NAMES_URL/v0/cells") || die "the naming service $CELL_NAMES_URL did not answer"
  code=${reg##*$'\n'} reg=${reg%$'\n'*}
  case $code in
    2??) ;;
    400 | 401 | 403) refuse "the naming service refused the registration ($code): $reg" ;;
    *) die "the naming service did not register the cell ($code): $reg" ;;
  esac
  mkdir -p /etc/cell
  # The answer becomes a file that later runs source as root: only checked
  # values, quoted.
  (umask 077 && exec python3 -c 'import json, re, shlex, sys
r = json.load(sys.stdin)
r["url"] = sys.argv[1]
want = {"url": r"https://[A-Za-z0-9.:/-]+", "label": r"[a-z0-9-]+", "domain": r"[a-z0-9.-]+", "token": r"[0-9a-f]{64}"}
for k, pattern in want.items():
    if not isinstance(r.get(k), str) or not re.fullmatch(pattern, r[k]):
        sys.exit("the naming service answered an invalid " + k)
    print("CELL_NAMES_" + k.upper() + "=" + shlex.quote(r[k]))' "$CELL_NAMES_URL" <<<"$reg" >"$names.new") ||
    die "could not keep the registration (see the line above)"
  mv "$names.new" "$names" || die "could not keep the registration in $names"
fi
if [ -f "$names" ]; then
  # shellcheck source=/dev/null
  source "$names"
  export CELL_NAMES_URL CELL_NAMES_LABEL CELL_NAMES_TOKEN CELL_DOMAIN=$CELL_NAMES_DOMAIN CELL_TLS=names
  step "Cell address $CELL_DOMAIN"
  foundpublic=$(seen_ip4 "$CELL_NAMES_URL")
  # From its first day on the operator tells the address: it knows whether the
  # cell moved, and leaves the name to the new server then (E-632).
  told=""
  if [ -f /etc/rancher/k3s/k3s.yaml ]; then
    told=$(KUBECONFIG=/etc/rancher/k3s/k3s.yaml kubectl -n cell-system get configmap cell-names-address \
      --ignore-not-found --request-timeout=10s -o 'jsonpath={.data.at}') || told=unknown
  fi
  [ -n "$told" ] || curl -fsS -o /dev/null --max-time 60 -X PUT -H @<(printf 'Authorization: Bearer %s\n' "$CELL_NAMES_TOKEN") -H 'Content-Type: application/json' \
    -d "{$names_at}" "$CELL_NAMES_URL/v0/cells/$CELL_NAMES_LABEL" || die "the naming service did not take this machine's address"
fi
# What runs well before the update has to run well after it (E-750).
ran=$(ran_before "$repo")
K3S_VERSION=$K3S_VERSION K3S_INSTALL_SHA256=$K3S_INSTALL_SHA256 K3S_SHA256_AMD64=$K3S_SHA256_AMD64 K3S_SHA256_ARM64=$K3S_SHA256_ARM64 GVISOR_VERSION=$GVISOR_VERSION GVISOR_SHA256_AMD64=$GVISOR_SHA256_AMD64 GVISOR_SHA256_ARM64=$GVISOR_SHA256_ARM64 "$here/node.sh"
mkdir -p /etc/cell
save_settings "$settings" "${saved[@]}"
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
progress "waiting for the machine"
retry kubectl wait node --all --for=condition=Ready --timeout=10s >/dev/null
# On a new cell its largest images come already now, more than a third of all
# it downloads (E-1120): the storage and the sign-in ask for theirs only once
# smaller parts run, and everything else waits for them.
if [ "$action" = Installing ]; then
  large=("$(grep -m1 '^quay.io/keycloak/keycloak:' "$here/images.lock")")
  [ "$CELL_STORAGE" != longhorn ] || large+=("docker.io/longhornio/longhorn-"{manager,instance-manager}":v${LONGHORN_VERSION#v}")
  # The platform's own too: bootstrap.sh waits for it before its first pod.
  [ -n "${OPERATOR_IMAGE_TAR:-}" ] || large+=("$OPERATOR_IMAGE")
  for image in "${large[@]}"; do (trap - ERR && exec k3s crictl pull "$image") </dev/null >/dev/null 2>&1 & done
fi

[ "$action" = Installing ] && [ -z "${OPERATOR_IMAGE_TAR:-}" ] || step "Platform image in the cluster"
images=/var/lib/rancher/k3s/agent/images
if [ -n "${OPERATOR_IMAGE_TAR:-}" ]; then
  # k3s imports archives from its images folder, also while it runs, and
  # shares them with the other machines of the cell (E-42); an image loaded
  # with ctr import alone is not shared.
  mkdir -p "$images"
  cmp -s "$OPERATOR_IMAGE_TAR" "$images/cell-operator.tar" || cp "$OPERATOR_IMAGE_TAR" "$images/cell-operator.tar"
  # containerd lists short names in full (cell-operator:x is
  # docker.io/library/cell-operator:x).
  full=$OPERATOR_IMAGE
  first=${full%%/*}
  if [ "$first" = "$full" ]; then full=docker.io/library/$full
  elif [[ $first != *[.:]* && $first != localhost ]]; then full=docker.io/$full; fi
  has_image() { k3s ctr -n k8s.io images ls -q | grep -qxF "$full"; }
  retry has_image
elif [ "$action" != Installing ]; then
  platform_image_here
fi

# The ingress takes the cell's address, which node.sh checked.
CELL_JOIN_SERVER=$CELL_NODE_IP "$here/bootstrap.sh"
# k3s pins the images it imports, so the kubelet never removes the platform
# images of earlier releases (E-104); pulled ones it removes once unused.
# Only now: until the bootstrap rolled out this one, the pods of the release
# before ran on theirs.
if [ -n "${OPERATOR_IMAGE_TAR:-}" ]; then
  k3s crictl images --no-trunc | old_images "${full%:*}" "${full##*:}" | xargs -r k3s crictl rmi >/dev/null
fi
# A cell that takes over from another one brings it in by itself, its people
# first (E-650).
if [ -n "${CELL_MOVE_IN:-}" ]; then
  step "Move in"
  move_in
fi
# The first person can come in only now that everything stands: one mail, with
# a link that works (E-474).
if [ -n "${CELL_ADMIN_EMAIL:-}" ]; then
  step "First invite"
  invite_first
fi
if [ "$action" = Updating ]; then
  # Before the machines take this release, while get.sh can still go back.
  step "Apps and sign-in"
  progress "waiting for the console, the sign-in and the apps that ran before"
  wrong=$(release_works "$ran") || {
    # Without a release before, stopping here would only leave it half done.
    [ ! -d "$repo.old" ] || die "the release does not work here: $wrong"
    note "$wrong"
  }
fi
step_end

ui '\n  %s%s✓ Cell ready%s %sin %s%s\n\n' "$ui_bold" "$ui_ok" "$ui_off" "$ui_dim" "$(duration $(($(date +%s) - start)))" "$ui_off"
ui '  %-11s %s\n' Console "https://console.$CELL_DOMAIN"
ui '  %-11s %s\n' "Start page" "https://start.$CELL_DOMAIN, for everyone who works here"
[ -z "${CELL_INVITED:-}" ] || ui '  %-11s %s\n' Invite "sent to $CELL_ADMIN_EMAIL"
if [ -f "$recovery" ]; then ui '  %-11s %s\n' Apps "come back by themselves with their data: watch them in the console under Backups"
elif [ -n "$kept" ]; then ui '  %-11s %s\n' Back "with the people, the apps and the data from before; the apps start one after the other"
elif [ -n "${CELL_MOVED:-}" ]; then ui '  %-11s %s\n' Moving "the people are here; the apps come in with their data, see the console under Backups"; fi
if [ "${CELL_HOSTING:-}" = none ]; then
  ui '  %-11s %s\n' "Handed over" "the host's plan and support account are gone. Still here, and only you know whose:"
  still_hosts /root/.ssh/authorized_keys | while IFS= read -r line; do ui '              %s\n' "$line"; done
fi
# The first person makes an account of their own (E-681). A cell from before
# that link keeps the built-in admin it was given.
found=0
first_link /etc/cell/login-shown || found=$?
[ "$found" != 1 ] || die "could not make the link for the first account (Secret cell-system/cell-first-link)"
# A cell that started with a lost one's accounts (E-871) has people already:
# the API took the link away, and the built-in admin has its old password.
if [ "$found" = 2 ] && [ ! -f /etc/cell/login-shown ] && [ -n "$(kubectl -n cell-system get cluster identity-db -o jsonpath='{.metadata.annotations.cell\.internal/restored-from}')" ]; then
  ui '  %-11s %s\n' "Sign in" "as before: the accounts, passwords and second factors came back from the backup"
  touch /etc/cell/login-shown
fi
# Each password is shown once, after the first run that completes with it.
[ -f /etc/cell/login-shown ] || ui '  %-11s %s\n' User admin
show_once /etc/cell/login-shown Password cell-system identity-admin password \
  "Shown only now. The first sign-in replaces it." ||
  die "could not read the first login password (Secret cell-system/identity-admin)"
target=$(secret_value cell-system backup-target rclone.conf) || die "could not read the backup target (Secret cell-system/backup-target)"
if [ -n "$target" ]; then
  ui '  %-11s %s\n' Backups "on, to $(secret_value cell-system backup-target root)"
else
  ui '  %-11s %s\n' Backups "${ui_err}not set up yet${ui_off}: add a target in the console under Backups"
fi
# Who came back with a code has the key (E-905).
[ ! -f "$recovery" ] || touch /etc/cell/backup-shown
show_once /etc/cell/backup-shown "Backup key" cell-system backup-target password \
  "Shown only now. You need it to bring a lost cell back. The emergency sheet holds it too, with all else you need then: get it in the console under Backups." ||
  die "could not read the backup key (Secret cell-system/backup-target)"
# The machines that joined get this update's node.sh, one after the other
# (E-213); the same script as the join command's (deploy/deploy.go). Only
# now, once the release passed all its checks: an update that goes back to
# the release before leaves them as they were, so their k3s is never newer
# than the server's and their watchdog (E-212) never runs under an operator
# that does not mail what it did. Not waited for: a machine that is away
# must not stop the update; the health checks report it.
step "Machines"
BASE_DIR=$here/base
node_script() { cat "$here/versions.env" "$here/ui.sh" "$here/remove.sh" "$here/node.sh"; }
NODE_SCRIPT_CHECKSUM=$(node_script | sha256sum | cut -d' ' -f1)
export NODE_SCRIPT_CHECKSUM BUSYBOX_VERSION NODE_SCRIPT_RUN=yes
{ kubectl -n cell-system create configmap "cell-node-$NODE_SCRIPT_CHECKSUM" --from-file=node.sh=<(node_script) --dry-run=client -o yaml
  echo 'immutable: true'; } | kubectl apply --server-side -f - >/dev/null
# A new DaemonSet starts on all machines at once, and Kubernetes replaces
# pods that are not ready all at once too. So it starts with pods that
# only wait, and runs the script only once all of them are ready; until
# then the health checks report the machine and the next update tries
# again.
run=$(kubectl -n cell-system get ds cell-node --ignore-not-found -o jsonpath='{.metadata.annotations.cell\.internal/node-script-run}')
if [ "$run" != yes ]; then
  NODE_SCRIPT_RUN=no apply node-update.yaml
  kubectl -n cell-system rollout status ds/cell-node --timeout=2m >/dev/null ||
    { NODE_SCRIPT_RUN=no; note "a machine is not ready: the machines get node.sh with the next update"; }
fi
apply node-update.yaml
# From here on the machines take this release: nothing may fail the update
# and send the server back. The scripts the DaemonSet's revisions name
# stay: pods that wait for their turn start with them.
{ revisions=$(kubectl -n cell-system get controllerrevisions -l app.kubernetes.io/name=cell-node -o yaml) &&
  kubectl -n cell-system get configmap -o name | sed 's,^configmap/,,' |
  awk 'NR == FNR { used[$0]; next } /^cell-node-/ && !($0 in used)' \
    <(echo "cell-node-$NODE_SCRIPT_CHECKSUM"; grep -o 'cell-node-[0-9a-f]\{64\}' <<<"$revisions") - |
    xargs -r kubectl -n cell-system delete configmap >/dev/null; } ||
  note "could not remove the scripts of earlier releases: the next update tries again"
# The machine's watchdog (node.sh) only with a release that passed all its
# checks: under the release an update goes back to, nobody mails what it did
# (E-212).
systemctl enable --now -q cell-watchdog.timer || note "could not turn on the watchdog: the next update tries again"
# From now on the cell's addresses follow the machine's (E-453): what this
# run used, and what it found.
printf '%s\n' "node=$CELL_NODE_IP" "ip4=$CELL_INGRESS_IP" "ip6=$CELL_INGRESS_IP6" "public=${CELL_PUBLIC_IP:-}" \
  "found4=$found4" "found6=$found6" "foundpublic=$foundpublic" >/etc/cell/addresses
# This one and the next run the installer. One that hangs for good would keep its
# timer from ever starting it again, so systemd stops it (E-1244): after six
# hours, more than an update and its way back take on a slow machine and a slow
# line. For an update that is the power going out, wherever it was: the next
# start goes on from there (E-1052).
printf '[Unit]\nDescription=Takes a new address of the cell\n\n[Service]\nType=oneshot\nTimeoutStartSec=6h\nEnvironment=HOME=/root\nExecStart="%s/address.sh"\n' "$here" >/etc/systemd/system/cell-address.service
printf '[Unit]\nDescription=Looks for a new address of the cell, every 3 minutes\n\n[Timer]\nOnBootSec=2min\nOnUnitInactiveSec=3min\n\n[Install]\nWantedBy=timers.target\n' >/etc/systemd/system/cell-address.timer
{ systemctl daemon-reload && systemctl enable --now -q cell-address.timer; } || note "could not turn on the look for a new address: the next update tries again"
# The platform's next releases come by themselves (E-750).
printf '[Unit]\nDescription=Installs the release of the platform whose time has come\n\n[Service]\nType=oneshot\nTimeoutStartSec=6h\nEnvironment=HOME=/root\n%s\n' "$(update_start "$repo")" >/etc/systemd/system/cell-update.service
printf '[Unit]\nDescription=Looks whether a release of the platform is due, every 2 minutes\n\n[Timer]\nOnBootSec=3min\nOnUnitInactiveSec=2min\n\n[Install]\nWantedBy=timers.target\n' >/etc/systemd/system/cell-update.timer
{ systemctl daemon-reload && systemctl enable --now -q cell-update.timer; } || note "could not turn on the updates of the platform: run the installation again"
step_end
# Releases before E-1120 left Flux's program here. Only now: one of them
# that takes over again after a failed update needs it (E-1052).
rm -f /usr/local/bin/flux
# Nor what they had Kubernetes know that nothing here uses (E-1121, E-1223).
gateway=gateway.networking.k8s.io groups=groupsnapshot.storage.k8s.io
{ drop_kinds {backendtlspolicies,gatewayclasses,gateways,grpcroutes,httproutes,listenersets,referencegrants,tcproutes,tlsroutes,udproutes}.$gateway &&
  drop_kinds {volumegroupsnapshotclasses,volumegroupsnapshotcontents,volumegroupsnapshots}.$groups; } ||
  note "could not take unused kinds away: the next update tries again"
# The secrets this run got are in the cell now: their file goes.
[ -z "${CELL_SETTINGS_FILE:-}" ] || rm -f "$CELL_SETTINGS_FILE"
rm -f "$recovery" /etc/cell/kept
report ready
ui '\n'
