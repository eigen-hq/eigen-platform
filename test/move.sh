#!/usr/bin/env bash
# A cell moves to a new server (E-1862), on two machines that never see each
# other, as a company does it: with the page for the new server and its code,
# the console's Start the move, and the installation command.
#
#   sudo CELL_TEST_MACHINE=throwaway test/move.sh <image> out <folder>   the old server
#   sudo CELL_TEST_MACHINE=throwaway test/move.sh <image> in <folder>    the new one
#
# CELL_TEST_SECOND=1: the old cell runs on two machines, with an app on the
# one that joined, and moves to one.
#
# CELL_TEST_BRIEF=1: only the two apps with data move, and nothing is called off
# before: for a mistake in the move itself, without what other runs have shown.
#
# <image> is the platform image of this commit, by digest. <folder> is what goes
# from the one to the other: the storage of the backups, which a provider
# would keep, and what the person has in their hands and their head.
# On the old one the move is called off once, and once somebody stays after
# all; on the new one everything must be there: accounts, two apps with data,
# one without that was built in the cell, the person's assistant, and a mailbox
# with its mail.
set -euo pipefail
part=${2:?out or in} over=${3:?the folder that goes along}
source "$(dirname "$0")/machine.sh"
source "$(dirname "$0")/second.sh"
two=${CELL_TEST_SECOND:-} brief=${CELL_TEST_BRIEF:-}
fail_more() {
  person ask GET /v0/move-out || true
  kc -n cell-system get configmap cell-move-out cell-end cell-move-in cell-programs cell-mail-backup cell-mail-dns -o yaml || true
  kc -n cell-system get pods,jobs || true
  kc -n cell-system logs deploy/mail --tail=40 || true
  journalctl -u cell-end --no-pager -n 60 || true
}

# Each server has a public address of its own, or the cell has no mail server
# (E-122); the storage has the same one for both.
storage=10.254.254.1
case $part in out) public=203.0.113.10 ;; in) public=203.0.113.20 ;; *) fail "out or in, not $part" ;; esac
ip link add cell-test type dummy
ip addr add "$public/32" dev cell-test
ip addr add "$storage/32" dev cell-test
ip link set cell-test up
sed -i "/ console\.$domain /d" /etc/hosts
echo "$public auth.$domain api.$domain console.$domain insights.$domain sealed.$domain hello.$domain mail.$domain" >>/etc/hosts
export CELL_INGRESS_IP=$public
ip=$storage

# mail_client <send|read> <subject>: the person's mail program.
mail_client() {
  python3 - "$1" "$2" "$(person name)@$domain" "$work/mail-password" "mail.$domain" "$work/ca.crt" <<'PY'
import imaplib, smtplib, ssl, sys, time
do, subject, user, secret, host, ca = sys.argv[1:7]
secret, tls = open(secret).read().strip(), ssl.create_default_context(cafile=ca)
if do == "send":
    s = smtplib.SMTP_SSL(host, 465, context=tls, timeout=30)
    s.login(user, secret)
    s.sendmail(user, [user], f"From: {user}\r\nTo: {user}\r\nSubject: {subject}\r\nDate: {time.strftime('%a, %d %b %Y %H:%M:%S +0000', time.gmtime())}\r\nMessage-ID: <{subject}@{host}>\r\n\r\nhello\r\n")
else:
    i = imaplib.IMAP4_SSL(host, 993, ssl_context=tls, timeout=30)
    i.login(user, secret)
    for box in "INBOX", '"Junk Mail"':
        if i.select(box, readonly=True)[0] == "OK" and i.search(None, "SUBJECT", f'"{subject}"')[1][0]:
            sys.exit(0)
    sys.exit("no mail with this subject")
PY
}
says_hello() { curl -fsS -m 10 --cacert "$work/ca.crt" "https://hello.$domain/" | grep -qx hello || person open "hello.$domain/" hello; }
all_there() {
  within 10 "the person cannot sign in" person sign-in
  within 30 "the app does not run" ready
  within 15 "the app has not its file or its record" holds_note
  within 30 "the second app does not run" sealed_up
  within 15 "the second app has not its note, its key or its bucket" holds_sealed
  [ -z "$brief" ] || return 0
  within 30 "the app without data, built in the cell, is not there" says_hello
  within 30 "the mail of before is not in the mailbox" mail_client read before
  within 30 "their assistant does not know what it was told" holds_own
}

if [ "$part" = in ]; then
  log "the new server: nothing but the page's code and the storage"
  # shellcheck source=/dev/null
  source "$over/known"
  mkdir -p "$work/target"
  tar -xf "$over/target.tar" -C "$work/target"
  cp "$over/person.json" "$over/code" "$work/"
  [ -n "$brief" ] || cp "$over/mail-password" "$work/"
  chmod 700 "$over/rclone"
  rclone=$over/rclone target_url=http://$storage:8098
  trap target_down EXIT
  target_up
  since=$SECONDS
  OPERATOR_IMAGE=$image python3 "$root/test/paste.py" "$work/code" "$root/deploy/install.sh" || fail "the new server did not take the cell"
  echo "the console is there after $(((SECONDS - since) / 60)) minutes"
  authority
  within 5 "the person cannot sign in as before" person sign-in
  log "everything comes by itself"
  all_there
  [ "$(kc get apps.cell.internal -o name | sed '/-rtest$/d' | sort | xargs)" = "$apps" ] || fail "other apps than before: $(kc get apps.cell.internal -o name | xargs), not $apps"
  arrived() { [ "$(kc -n cell-system get configmap cell-move-in -o jsonpath='{.data.done}')" = true ]; }
  within 20 "the move does not end" arrived
  echo "everything is there after $(((SECONDS - since) / 60)) minutes"
  log "mail comes in, and the backups go on"
  if [ -z "$brief" ]; then
    mail_client send after || fail "no mail can be sent on the new server"
    within 5 "a new mail does not arrive" mail_client read after
    mail_client read before || fail "the old mail went when a new one came"
  fi
  backup_now >/dev/null
  person ask GET /v0/move-out | python3 -c 'import json, sys; sys.exit(bool((json.load(sys.stdin).get("run") or {}).get("at")))' || fail "the new server takes itself for one that moves"
  log "passed: the cell runs on the new server"
  exit 0
fi

stopped() { [ -s /etc/cell/kept ] && [ ! -e /usr/local/bin/k3s ] && ! systemctl is-active --quiet cell-end; }
moving() { person ask GET /v0/move-out | field "run.$1"; }
# order: the same from the cell itself, also while nobody signs in.
order() { kc -n cell-system get configmap cell-move-out -o jsonpath="{.data.$1}"; }
start_move() { person ask POST /v0/move-out '{"domain":"'"$domain"'"}' >/dev/null || fail "the move could not be started"; }

log "the old server"
target_new
cell_install
person_new
if [ -n "$two" ]; then
  log "a second machine joins, for the first app"
  ip=$public second_new
  kc cordon -l node-role.kubernetes.io/control-plane
fi
log "people work here: two apps with data"
app_new
if [ -n "$two" ]; then
  # The second app brings the storage for buckets: half a disk, too much for
  # the small second machine.
  kc uncordon -l node-role.kubernetes.io/control-plane
  kc get pods -A -o wide --field-selector spec.nodeName="$second"
  [ -n "$(umami get pods -o name --field-selector spec.nodeName="$second")" ] || fail "the app does not run on the second machine"
fi
sealed_new
if [ -z "$brief" ]; then
  log "their assistant knows something of theirs"
  own_new
  log "an app without data, built in the cell"
  mkdir "$work/own"
  cat >"$work/own/Dockerfile" <<'OWN'
FROM mirror.gcr.io/library/busybox:1.37
RUN mkdir /www && echo hello >/www/index.html
USER 1000
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/www"]
OWN
  tar -czf "$work/own.tar.gz" -C "$work/own" Dockerfile
  d=$(person ask POST '/v0/deploys/upload?file=hello.tar.gz' "@$work/own.tar.gz" | field name) || fail "the app's files are not taken"
  stage_is() { [ "$(kc get deploys.cell.internal "$d" -o jsonpath='{.status.stage}')" = "$1" ]; }
  within 10 "the app's files are not understood" stage_is Understood
  person ask POST "/v0/deploys/$d/start" '{"name":"hello","mode":"company"}' >/dev/null || fail "the app cannot be started"
  within 20 "the app is not built" stage_is WaitingForApproval
  c=$(kc get deploys.cell.internal "$d" -o jsonpath='{.status.change}')
  person ask POST "/v0/changes/$c/approve" '{"revision":""}' >/dev/null || fail "the app cannot be installed"
  within 10 "the app does not run" stage_is Ready
  log "a mailbox with a mail in it"
  within 10 "the mail server is not there" kc -n cell-system rollout status deployment/mail --timeout=5s
  made() { person ask POST "/v0/users/$(person name)/mailbox"; }
  within 10 "the person gets no mailbox" made
  (umask 077; person ask POST "/v0/users/$(person name)/mailbox/passwords" '{"description":"laptop"}' | field secret >"$work/mail-password")
  [ -s "$work/mail-password" ] || fail "no mail password"
  within 5 "no mail can be sent" mail_client send before
fi
all_there
apps=$(kc get apps.cell.internal -o name | sed '/-rtest$/d' | sort | xargs)

log "the page for the new server"
person ask POST '/v0/emergency-sheet?for=move' >"$work/sheet.html" || fail "there is no page for the new server"
(umask 077; sed -n 's/.*<code id="code"[^>]*>\([^<]*\)<.*/\1/p' "$work/sheet.html" >"$work/code")
[ -s "$work/code" ] || fail "the page holds no code"

off() { [ -z "$(moving at)" ]; }
if [ -z "$brief" ]; then
  log "they start the move, and call it off"
  start_move
  [ "$(moving step)" = apps ] || fail "the move does not begin with the apps: $(moving step)"
  person ask DELETE /v0/move-out >/dev/null || fail "the move could not be called off"
  within 3 "the move goes on" off
  all_there
fi

log "they start it: the cell backs up, shuts and stops by itself"
since=$SECONDS shut=""
start_move
until stopped; do
  [ -n "$shut" ] || [ -z "$(order quiet 2>/dev/null)" ] || shut=$SECONDS
  why=$(order failed 2>/dev/null) || why=""
  [ -z "$why" ] || fail "the move stopped: $why"
  [ $((SECONDS - since)) -lt 3600 ] || fail "the cell does not stop"
  sleep 5
done
[ -n "$shut" ] || fail "the doors were never seen shut"
echo "it stopped after $(((SECONDS - since) / 60)) minutes, the apps were shut for $(((SECONDS - shut) / 60)) of them"

log "they stay after all: the installation command on the old server"
(unset "${!CELL_@}"; OPERATOR_IMAGE=$image "$root/deploy/install.sh" </dev/null) || fail "the old server does not come back"
authority
[ -z "$two" ] || within 10 "the second machine does not find back" second_ready
within 1 "the old server still takes itself for one that moves" off
all_there
[ -n "$brief" ] || mail_client send stayed || fail "no mail can be sent once they stay"

log "they move for good"
start_move
within 60 "the cell does not stop" stopped

log "what goes along: the storage, and what the person knows"
target_down
mkdir -p "$over"
tar -cf "$over/target.tar" -C "$work/target" .
cp "$work/person.json" "$work/code" "$rclone" "$over/"
[ -n "$brief" ] || cp "$work/mail-password" "$over/"
for v in target_auth note sealed sealed_bucket own own_image own_says apps brief; do printf '%s=%q\n' "$v" "${!v:-}"; done >"$over/known"
if [ -n "$two" ]; then
  log "they delete the old machines, as the page says"
  grep -q "<b>$second</b>" "$work/sheet.html" || fail "the page does not name the second machine"
  on_second "cell-remove --purge --yes" || fail "the second machine keeps something of the cell"
  cell-remove --purge --yes || fail "the old server keeps something of the cell"
fi
log "passed: the old server is done"
