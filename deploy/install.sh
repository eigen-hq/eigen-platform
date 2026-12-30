#!/usr/bin/env bash
# Turns a fresh Ubuntu LTS machine into a cell, or updates it. Customers run
# it through get.sh (one command, the latest release); from a clone of the
# repo, run it as root directly:
#
#   CELL_DOMAIN=cell.example.com deploy/install.sh
#
# In a terminal it asks one thing, the domain, when it is not set. The code of
# an emergency sheet is an answer too: with it, or CELL_RECOVERY_CODE, a lost
# cell comes back instead (E-905). Then it shows the DNS record to set and goes
# on by itself once it is there (E-1640).
# Defaults: CELL_STORAGE=longhorn; CELL_TLS=acme, or selfsigned for a name no
# public authority knows (cell.test, office.internal). CELL_INGRESS_IP is the cell's address for browsers and devices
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
# A language the server does not have is no news to anybody.
export PERL_BADLANG=0
# cloud-init and systemd start it without one.
export HOME=${HOME:-/root}
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/.." && pwd)
source "$here/versions.env"
source "$here/lib.sh"
source "$here/backup-storage.sh"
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
asks="" lead="Installing the cell"
[ "$action" = Installing ] || lead="Updating the cell"
if [ -z "${CELL_NO_INPUT:-}" ] && [ -t 0 ] && ui_shown; then asks=1; fi
[ -z "$kept" ] || lead="Bringing back the cell"
ui_head "$(told "$lead")" "$version"
# Until ui_start has an end of its own.
trap ui_gone EXIT
# Whoever closed this window comes back with the same command (watch.sh).
(umask 077 && printf '%s\n' "$CELL_STEP_FILE" >/run/cell-install.view)
# lines <text> prints a text of its own between the parts of the way.
lines() { if [ -n "$ui_tty" ]; then ui '  %s\n\n' "$(told "$1" | ui_wrap)"; else ui '  %s\n\n' "$1"; fi; }
[ -z "$kept" ] || lines "Nothing is lost: the apps, accounts and data that stayed here on $kept come back, and everyone signs in as before. For an empty cell instead, stop here and run sudo cell-remove --purge first."

# Before anything is asked: nobody sets a DNS record for a server that is too
# small.
if [ -n "$asks" ] && [ "$action" = Installing ] && [ -z "$kept" ] && [ ! -e /etc/systemd/system/k3s.service ]; then
  machine_fits "${cell_needs[@]}"
  ui_fact "This server" "$(told "$(machine_is)")"
  ui_notes
  export CELL_FITS=1
fi

# A lost cell comes back with the code of its emergency sheet (E-905). It
# stays here until the cell is ready, so a run that stopped goes on with it.
recovery=/etc/cell/recovery.env
if [ -n "${CELL_RECOVERY_CODE:-}" ] && [ ! -f "$recovery" ]; then
  [ -z "$kept" ] || refuse "the data of a cell is still on this machine, since $kept. Install without the code to go on with it, or delete it with sudo cell-remove --purge and run this again"
  [ "$action" = Installing ] || refuse "a cell runs here already: a recovery code brings a lost cell back on a new server"
  recovery_open "$CELL_RECOVERY_CODE" "$recovery" || refuse "CELL_RECOVERY_CODE is not the whole code of an emergency sheet: copy it again, from its first to its last character"
elif [ "$action" = Installing ] && [ -t 0 ] && [ ! -f "$recovery" ] && [ -z "${CELL_DOMAIN:-}${CELL_NAME:-}${CELL_NAMES_LABEL:-}" ]; then
  # One question, two answers: the domain of a new cell, or the code of a lost one.
  asked=$(printf '\n  %s%s%s\n  %s\n  %s%s%s' "$ui_bold" "$(told "Which domain should your cell have?")" "$ui_off" \
    "$(told "Best a part of a domain you own, such as cell.example.com. Your website and mail stay as they are." | ui_wrap)" \
    "$ui_dim" "$(told "Moving or restoring? Paste your code. ? for help" | ui_wrap)" "$ui_off")
  ui '%s\n' "$asked"
  read -r _ cols <<<"$(ui_size)"
  rows=$(($(wc -l <<<"$asked") + 1))
  asking
  # With readline: the terminal alone cuts a line off at 4096 characters.
  while ui '\n' && read -rep "$ui_hue  > $ui_off" answer; do
    rows=$((rows + 1 + (${#answer} + 4) / cols + 1))
    CELL_DOMAIN=$(domain_of "$answer")
    if [ -n "$CELL_DOMAIN" ]; then break; fi
    if recovery_open "$answer" "$recovery"; then break; fi
    case $(tr -d '[:space:]' <<<"$answer" | tr '[:upper:]' '[:lower:]') in
      '?' | help)
        help=$(printf '\n  %s\n  %s' "$(ui_row Code "$(told "It is on your emergency sheet.")")" "$(ui_row "$(told "No code")" "$(told "Type backup. The storage's login and the backup key are enough.")")")
        ui '%s\n' "$help"
        rows=$((rows + $(wc -l <<<"$help")))
        continue ;;
      backup | backups)
        if storage_asks "$recovery"; then break; fi
        continue ;;
    esac
    rows=$((rows + 1))
    if [ -z "${answer//[[:space:]]/}" ]; then ui '  %s\n' "$(told "A domain you own, or a part of it, such as cell.example.com." | ui_wrap)"
    elif [ "${#answer}" -gt 100 ]; then ui '  %s\n' "$(told "This is not the whole code. Copy it again with the button on the sheet." | ui_wrap)"
    else ui '  %s\n' "$(told "This is not a domain. It looks like cell.example.com." | ui_wrap)"; fi
  done
  asked
  unset answer
  # The question is answered: only the answer stays.
  if [ -n "$ui_tty" ] && [ "$rows" -lt "$(ui_size | cut -d' ' -f1)" ]; then ui '\033[%sA\r\033[J' "$((rows - 1))"; else ui '\n'; fi
  if [ -n "$ui_tty" ] && [ -n "$CELL_DOMAIN" ]; then ui_fact Domain "$CELL_DOMAIN"; fi
fi
unset CELL_RECOVERY_CODE
# Without the sheet, the storage and the key of the backups lead back too
# (E-1786). A new cell's own storage waits in a file of its own, for a run after
# one that stopped.
storage=/etc/cell/backup-storage.env
if [ ! -f "$recovery" ] && storage_named && { [ "$kind" != s3 ] || [ -n "${CELL_BACKUP_PASSWORD:-}" ]; }; then
  if [ "$action" = Installing ] && [ -z "$kept" ]; then
    lines "Looking for backups in the storage."
    found=0
    storage_open "$recovery" || found=$?
    case $found in
      0) ;;
      3)
        [ -z "$storage_wrong" ] || lines "$storage_wrong"
        # An S3 bucket goes to bootstrap.sh as it was named.
        if [ "$kind" = s3 ]; then rm -f "$recovery"; else mv "$recovery" "$storage"; fi ;;
      *) [ -n "$storage_wrong" ] || exit 2; refuse "$storage_wrong" ;;
    esac
  elif [ "$kind" != s3 ] && [ ! -f "$storage" ]; then
    lines "This cell has its storage for backups already. Another one is set in the console, under Backups."
  fi
fi
[ ! -f "$recovery" ] || recovery_load "$recovery"
[ ! -f "$storage" ] || recovery_load "$storage" new
# The name a cell brings along from its old server (E-651, E-905).
names_moved /etc/cell/names.env
# Saved settings fill in what this run does not set.
load_settings "$settings"
[ ! -f "$recovery" ] || [ -z "$ui_tty" ] || ui '\n'
[ ! -f "$recovery" ] || lines "Restoring ${CELL_NAMES_DOMAIN:-${CELL_DOMAIN:-the lost cell}} from its backups."

: "${CELL_DOMAIN:=}"
[ -n "$CELL_DOMAIN" ] || [ -n "${CELL_NAME:-}" ] || [ -f /etc/cell/names.env ] ||
  refuse "no domain: run in a terminal to be asked, or set CELL_DOMAIN=<domain>"
[ -z "$CELL_DOMAIN" ] || domain_ok "$CELL_DOMAIN" || refuse "CELL_DOMAIN=$CELL_DOMAIN is not a domain (lowercase, e.g. cell.example.com)"
[ -z "${CELL_ACME_EMAIL:-}" ] || email_ok "$CELL_ACME_EMAIL" || refuse "CELL_ACME_EMAIL=$CELL_ACME_EMAIL is not a mail address"
# Also on a domain of its own: the naming service checks the cell's ports from outside (E-538).
[ -z "${CELL_NAMES_URL:-}" ] || web_address_ok "$CELL_NAMES_URL" || refuse "CELL_NAMES_URL is the https address of the naming service"
if [ -z "$CELL_DOMAIN" ] && [ ! -f /etc/cell/names.env ]; then
  [ -n "${CELL_NAMES_URL:-}" ] && [ -n "${CELL_NAMES_KEY:-}" ] || refuse "CELL_NAME needs CELL_NAMES_URL (the naming service) and CELL_NAMES_KEY (a registration key)"
  web_address_ok "$CELL_NAMES_URL" || refuse "CELL_NAMES_URL is the https address of the naming service"
  [[ $CELL_NAME =~ ^[a-z0-9]([a-z0-9-]{0,28}[a-z0-9])?$ ]] || refuse "CELL_NAME: lowercase letters, digits and inner dashes, at most 30"
fi
# Certificates of a public authority, unless none can give one for such a name.
if [ -z "${CELL_TLS:-}" ]; then
  CELL_TLS=acme
  ! home_name "$CELL_DOMAIN" || CELL_TLS=selfsigned
fi
export CELL_DOMAIN CELL_ACME_EMAIL=${CELL_ACME_EMAIL:-} CELL_STORAGE=${CELL_STORAGE:-longhorn} CELL_TLS
# What the people here read (E-1130): whoever sets it up in German has a
# company that reads German, until somebody says otherwise. A cell that comes
# back or moves in brings its own along.
[ "$action" != Installing ] || [ -z "$asks" ] || [ -f "$recovery" ] || [ -n "${CELL_MOVE_IN:-}" ] || export CELL_LANGUAGE=${CELL_LANGUAGE:-$CELL_SPEAKS}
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

# Whoever reads a log wants to know with what it ran; at the terminal it stands
# where it matters.
if [ -z "$ui_tty" ]; then
  row() { ui '  %-13s %s\n' "$1" "$2"; }
  [ -z "$CELL_DOMAIN" ] || row Domain "$CELL_DOMAIN"
  row Address "$CELL_INGRESS_IP${CELL_INGRESS_IP6:+, $CELL_INGRESS_IP6}"
  [ "$CELL_NODE_IP" = "$CELL_INGRESS_IP" ] || row Machines "$CELL_NODE_IP (private network)"
  case $CELL_TLS in
    acme) row Certificates "Let's Encrypt" ;;
    selfsigned) row Certificates "self-signed" ;;
  esac
  row Log /var/log/cell-install.log
  ui '\n'
fi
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
  dns_points
  step_end
fi

# What is ahead, for whoever sits there.
if [ -n "$ui_tty" ]; then
  if [ "$action" = Installing ] && [ -z "$kept" ]; then
    parts=(System 25 "Starts your apps, and starts them again when one fails."
      "Storage and databases" 120 "Your data lives here, on your own server."
      "Security and sign-in" 120 "One account for all apps, with a second factor."
      "Apps and agents" 8 "Agents look after updates, backups and repairs."
      "Starting everything" 20 "")
    [ -z "${CELL_MOVE_IN:-}" ] || parts+=(Restore 120 "")
    [ -z "${CELL_ADMIN_EMAIL:-}" ] || parts+=(Invite 10 "")
    parts+=("Finishing up" 5 "")
  else
    parts=(System 0 "" "Storage and databases" 0 "" "Security and sign-in" 0 "" "Apps and agents" 0 "" Check 0 "" "Finishing up" 0 "")
  fi
  ui_say ""
  plan "${parts[@]}"
fi

phase "System"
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
  phase "Restore"
  step "Move in"
  move_in
fi
# The first person can come in only now that everything stands: one mail, with
# a link that works (E-474).
if [ -n "${CELL_ADMIN_EMAIL:-}" ]; then
  phase "Invite"
  step "First invite"
  invite_first
fi
if [ "$action" = Updating ]; then
  # Before the machines take this release, while get.sh can still go back.
  phase "Check"
  step "Apps and sign-in"
  progress "waiting for the console, the sign-in and the apps that ran before"
  wrong=$(release_works "$ran") || {
    # Without a release before, stopping here would only leave it half done.
    [ ! -d "$repo.old" ] || die "the release does not work here: $wrong"
    note "$wrong"
  }
fi
phase "Finishing up"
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
phase_end

# What there is to say comes last, on a screen that stays. The machines have the
# release by now, so nothing here may send the server back.
took=$(duration $(($(date +%s) - start)))
# says <name> <text> prints a line of what the cell has now.
says() {
  local text
  text=$(told "$2")
  [[ $2 != https://* ]] || text=$(ui_link "$2")
  if [ -n "$ui_tty" ]; then ui '  %s\n' "$(ui_row "$1" "$text")"; else ui '  %s%s\n' "$(ui_pad "$1" 12)" "$text"; fi
}
if [ -z "$ui_tty" ]; then ui '\n  ✓ Cell ready in %s\n\n' "$took"
else
  ready="Your cell is ready"
  [ "$action" = Installing ] || ready="Your cell is up to date"
  [ ! -f "$recovery" ] && [ -z "$kept" ] || ready="Your cell is back"
  ui '\n  %s%s%s  %s%s  %s%s%s\n\n' "$ui_ok" "$ui_yes" "$ui_off" "$ui_bold" "$(told "$ready")" "$ui_off$ui_dim" "$took" "$ui_off"
fi
# The first person makes an account of their own (E-681): the one thing to do
# now, so a new cell's terminal shows nothing beside it. A cell from before that
# link keeps the built-in admin it was given.
found=0
first_link /etc/cell/login-shown || found=$?
[ "$found" != 1 ] || lines "The link to your account could not be made. Run the same command again."
if [ "$found" = 2 ] || [ -z "$ui_tty" ]; then
  says Console "https://console.$CELL_DOMAIN"
  says "Start page" "https://start.$CELL_DOMAIN"
  says Assistant "https://assistant.$CELL_DOMAIN"
fi
[ -z "${CELL_INVITED:-}" ] || says Invite "sent to $CELL_ADMIN_EMAIL"
if [ -f "$recovery" ]; then says Apps "come back one after the other with their data. The console shows them under Backups."
elif [ -n "$kept" ]; then says Apps "start one after the other, with the data from before"
elif [ -n "${CELL_MOVED:-}" ]; then says Apps "move in with their data. The console shows them under Backups."; fi
if [ "${CELL_HOSTING:-}" = none ]; then
  says "Handed over" "the host's plan and support account are gone. Still here, and only you know whose:"
  still_hosts /root/.ssh/authorized_keys | while IFS= read -r line; do ui '              %s\n' "$line"; done
fi
# A cell that started with a lost one's accounts (E-871) has people already:
# the API took the link away, and the built-in admin has its old password.
if [ "$found" = 2 ] && [ ! -f /etc/cell/login-shown ] && [ -n "$(kubectl -n cell-system get cluster identity-db -o jsonpath='{.metadata.annotations.cell\.internal/restored-from}')" ]; then
  says "Sign in" "as before, with the same password and second factor"
  touch /etc/cell/login-shown
fi
# Each password is shown once, after the first run that completes with it.
[ -f /etc/cell/login-shown ] || says User admin
show_once /etc/cell/login-shown Password cell-system identity-admin password \
  "Shown only now. The first sign-in replaces it." ||
  lines "The password could not be read. Run the same command again."
target=$(secret_value cell-system backup-target rclone.conf) || target=""
if [ -n "$target" ]; then
  says Backups "on, to $(secret_value cell-system backup-target root)"
  # Who came back with a code has the key (E-905). Without a target it opens
  # nothing yet: whoever gives one in the console gets it with the emergency
  # sheet there (E-1640).
  [ ! -f "$recovery" ] || touch /etc/cell/backup-shown
  show_once /etc/cell/backup-shown "Backup key" cell-system backup-target password \
    "Shown only now. Nobody can restore a lost cell without it. The emergency sheet holds it too: the console has it under Backups." ||
    lines "The backup key could not be read. Run the same command again."
elif [ -z "$ui_tty" ]; then
  says Backups "not set up yet: the console asks for a place"
fi
[ "$CELL_TLS" != selfsigned ] || [ "$action" = Updating ] || [ -z "$ui_tty" ] || lines "Your browser warns the first time: no public authority vouches for $CELL_DOMAIN."
# The secrets this run got are in the cell now: their file goes.
[ -z "${CELL_SETTINGS_FILE:-}" ] || rm -f "$CELL_SETTINGS_FILE"
rm -f "$recovery" "$storage" /etc/cell/kept
report ready
ui '\n'
