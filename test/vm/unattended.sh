#!/usr/bin/env bash
# An installation without a person (E-474), run locally with Lima and
# Docker, no account anywhere: one fresh Ubuntu 24.04 VM gets the cloud-init
# file of docs/installation.md as its user data and does the rest.
#   - with a wrong setting it reports what is wrong, that trying again does
#     not help, and has installed nothing
#   - with the right ones it goes from nothing to the invite in the mailbox,
#     and reports every step to an address of ours
#   - the settings file is gone, and no secret is in a log or in the result
# What differs from a machine at a provider: the release comes from this
# checkout, not from get.sh; the address is private, so certificates are
# self-signed and no DNS record is asked for; and the mail server (Mailpit on
# this machine, TLS and a login) has a certificate of a test CA, which the
# VM and, by a patch of its copy of identity.yaml, the identity trust.
# Usage: test/vm/unattended.sh [keep]   (keep: leave the VM and the mailbox)
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
limactl=$root/bin/lima/bin/limactl
vm=cell-unattended
domain=cell.test
relay=host.lima.internal
log() { printf '\033[1m==> %s\033[0m\n' "$*"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
on() { "$limactl" shell --workdir / "$vm" sudo "$@"; }

[ -x "$limactl" ] || { echo "missing $limactl, run: make lima" >&2; exit 1; }
tmp=$(mktemp -d)
cleanup() {
  [ -z "${receiver:-}" ] || kill "$receiver" 2>/dev/null || true
  [ "${keep:-}" = keep ] || { "$limactl" delete -f "$vm" >/dev/null 2>&1 || true; docker rm -f cell-unattended-mail >/dev/null 2>&1 || true; rm -rf "$tmp"; }
}
keep=${1:-}
trap cleanup EXIT
"$limactl" delete -f "$vm" >/dev/null 2>&1 || true
docker rm -f cell-unattended-mail >/dev/null 2>&1 || true

image=registry.cell.internal/cell-operator:vm-test
if [ -z "${SKIP_BUILD:-}" ]; then
  docker build -q -t "$image" "$root" >/dev/null
  mkdir -p "$root/.cell"
  docker save "$image" -o "$root/.cell/operator.tar"
fi

log "a mail server and an address that takes the reports, on this machine"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=unattended test CA" -keyout "$tmp/ca.key" -out "$tmp/ca.crt" 2>/dev/null
openssl req -newkey rsa:2048 -nodes -subj "/CN=$relay" -keyout "$tmp/tls.key" -out "$tmp/tls.csr" 2>/dev/null
openssl x509 -req -in "$tmp/tls.csr" -CA "$tmp/ca.crt" -CAkey "$tmp/ca.key" -CAcreateserial -days 2 \
  -extfile <(printf 'subjectAltName=DNS:%s\n' "$relay") -out "$tmp/tls.crt" 2>/dev/null
mailpw=$(openssl rand -hex 12) token=$(openssl rand -hex 12) backuppw=$(openssl rand -hex 12)
printf 'cell-42:%s\n' "$mailpw" >"$tmp/auth"
chmod 644 "$tmp"/*
docker run -d --name cell-unattended-mail -p 127.0.0.1:15870:1025 -p 127.0.0.1:15880:8025 -v "$tmp:/t:ro" axllent/mailpit:v1.34.1 \
  --smtp-tls-cert /t/tls.crt --smtp-tls-key /t/tls.key --smtp-auth-file /t/auth --smtp-require-starttls >/dev/null
cat >"$tmp/receiver.py" <<'PY'
import http.server, sys
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers["Content-Length"]))
        ok = self.headers.get("Authorization") == "Bearer " + sys.argv[2]
        if ok:
            with open(sys.argv[1], "ab") as f: f.write(body.replace(b"\n", b" ") + b"\n")
        self.send_response(204 if ok else 401); self.end_headers()
    def log_message(self, *a): pass
http.server.HTTPServer(("127.0.0.1", 15890), H).serve_forever()
PY
python3 "$tmp/receiver.py" "$tmp/reports" "$token" &
receiver=$!

log "a fresh VM: Ubuntu 24.04"
"$limactl" start --name="$vm" --tty=false --cpus=4 --memory=8 --disk=80 --mount-none --network=lima:user-v2 template:ubuntu-24.04 >/dev/null 2>&1
# What get.sh leaves in /opt/cell.
"$limactl" copy -r "$root/deploy" "$vm:/tmp/"
"$limactl" copy "$root/.cell/operator.tar" "$vm:/tmp/operator.tar"
"$limactl" copy "$tmp/ca.crt" "$vm:/tmp/ca.crt"
on bash -c 'mkdir -p /opt/cell && mv /tmp/deploy /opt/cell/ && mv /tmp/operator.tar /opt/ && echo v0.0.0-unattended >/opt/cell/VERSION &&
  cp /tmp/ca.crt /usr/local/share/ca-certificates/unattended.crt && update-ca-certificates >/dev/null 2>&1'
on python3 - <<'PY'
import re
p = "/opt/cell/deploy/base/identity.yaml"
s = open(p).read()
ca = "".join("    " + l + "\n" for l in open("/tmp/ca.crt").read().splitlines())
s = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: unattended-ca\n  namespace: cell-system\ndata:\n  ca.crt: |\n" + ca.replace("    ", "    ") + "---\n" + s
s = s.replace("            - name: KC_HTTP_ENABLED\n", "            - name: KC_TRUSTSTORE_PATHS\n              value: /etc/unattended/ca.crt\n            - name: KC_HTTP_ENABLED\n", 1)
s = s.replace("            - {name: realm, mountPath:", "            - {name: unattended, mountPath: /etc/unattended, readOnly: true}\n            - {name: realm, mountPath:", 1)
s = s.replace("        - name: realm\n          configMap:", "        - name: unattended\n          configMap: {name: unattended-ca}\n        - name: realm\n          configMap:", 1)
open(p, "w").write(s)
PY
gateway=$(on getent ahostsv4 "$relay" | awk 'NR == 1 {print $1}')

# first_boot <settings to change, a sed script> gives the VM the documented
# file as the user data of a new machine and boots it: cloud-init then runs
# as on a first start.
boots=0
first_boot() {
  boots=$((boots + 1))
  sed -n '/^#cloud-config$/,/^```$/p' "$root/docs/installation.md" | sed '/^```$/d' | sed \
    -e "s|CELL_DOMAIN=.*|CELL_DOMAIN=$domain|" -e '/CELL_ACME_EMAIL=/d' -e '/CELL_BACKUP_S3_/d' \
    -e "s|CELL_MAIL_HOST=.*|CELL_MAIL_HOST=$relay|" -e "s|CELL_MAIL_PASSWORD=.*|CELL_MAIL_PASSWORD=$mailpw\n      CELL_MAIL_PORT=15870|" \
    -e "s|CELL_BACKUP_PASSWORD=.*|CELL_BACKUP_PASSWORD=$backuppw|" \
    -e "s|CELL_RESULT_URL=.*|CELL_RESULT_URL=http://$gateway:15890/cells/42/result|" -e "s|CELL_RESULT_TOKEN=.*|CELL_RESULT_TOKEN=$token|" \
    -e "s|curl -fsSL --retry 5 .*|OPERATOR_IMAGE=$image OPERATOR_IMAGE_TAR=/opt/operator.tar /opt/cell/deploy/install.sh|" \
    -e "$1" >"$tmp/user-data"
  : >"$tmp/reports"
  "$limactl" copy "$tmp/user-data" "$vm:/tmp/user-data"
  on bash -c 'mkdir -p /var/lib/cloud/seed/nocloud && install -m 600 /tmp/user-data /var/lib/cloud/seed/nocloud/user-data && rm /tmp/user-data &&
    echo "instance-id: unattended-'"$boots"'" >/var/lib/cloud/seed/nocloud/meta-data &&
    printf "datasource_list: [NoCloud]\ndatasource: {NoCloud: {fs_label: null}}\n" >/etc/cloud/cloud.cfg.d/99-unattended.cfg'
  # The connection goes with the machine.
  on systemctl reboot >/dev/null 2>&1 || true
}
# reported <minutes> waits for the last report and prints it.
reported() {
  local end=$((SECONDS + $1 * 60)) last=""
  until [[ $last == *'"state": "ready"'* || $last == *'"state": "failed"'* ]]; do
    [ "$SECONDS" -lt "$end" ] || { on tail -n 30 /var/log/cell-install.log /var/log/cloud-init-output.log >&2 || true; fail "no result after $1 minutes, the last report: $last"; }
    sleep 5
    last=$(tail -n 1 "$tmp/reports")
  done
  echo "$last"
}
get() { python3 -c "import json, sys; d = json.load(sys.stdin); print($1)"; }

log "a wrong setting: the mail server refuses the password"
first_boot 's|CELL_MAIL_USERNAME=.*|CELL_MAIL_USERNAME=cell-41|'
result=$(reported 10)
get 'd["state"], d["error"]' <<<"$result"
[ "$(get 'd["state"], d["error"]["retry"], "refuses the login" in d["error"]["message"]' <<<"$result")" = "failed False True" ] || fail "not reported as a wrong setting: $result"
sleep 5
on test ! -e /etc/systemd/system/k3s.service || fail "the refused run installed something"
on test -s /root/cell.env || fail "the settings are gone after a failure: the same command could not go on"
on cloud-init status --long | head -3 || true

log "the right settings: from nothing to the invite"
start=$SECONDS
first_boot ''
result=$(reported 60)
echo "${result}" | python3 -m json.tool
[ "$(get 'd["state"]' <<<"$result")" = ready ] || fail "the installation failed"
echo "ready after $(((SECONDS - start) / 60))m $(((SECONDS - start) % 60))s, the reboot included; $(wc -l <"$tmp/reports" | tr -d ' ') reports"
sleep 3
on test ! -e /root/cell.env || fail "the settings file is still there"
[ "$(on stat -c '%a %U' /var/lib/cell/install.json)" = "600 root" ] || fail "others may read the result"

log "the mailbox"
curl -fsS http://127.0.0.1:15880/api/v1/messages | get '"\n".join(m["To"][0]["Address"] + ": " + m["Subject"] for m in d["messages"])'
[ "$(curl -fsS http://127.0.0.1:15880/api/v1/messages | get 'd["total"], d["messages"][0]["To"][0]["Address"]')" = "1 anna@example.com" ] || fail "not one mail to the first person"
id=$(curl -fsS http://127.0.0.1:15880/api/v1/messages | get 'd["messages"][0]["ID"]')
text=$(curl -fsS "http://127.0.0.1:15880/api/v1/message/$id" | get 'd["Text"]')
sed 's/key=[^ ]*/key=.../' <<<"$text"
link=$(grep -o 'https://auth[^ ]*' <<<"$text" | tr -d '\r')
[ -n "$link" ] || fail "the mail holds no link"

log "no secret where others or a log can show it"
password=$(on k3s kubectl -n cell-system get secret identity-admin -o 'jsonpath={.data.password}' | base64 -d)
first=$(on k3s kubectl -n cell-system get secret cell-first-link -o 'jsonpath={.data.token}' | base64 -d)
[ -n "$first" ] || fail "no link for the first account"
for f in /var/log/cell-install.log /var/log/cloud-init-output.log /var/log/cloud-init.log /var/lib/cell/install.json /etc/cell/install.env; do
  for secret in "$mailpw" "$backuppw" "$token" "$password" "$first" "${link##*key=}"; do
    ! on grep -qF -- "$secret" "$f" || fail "$f holds a secret"
  done
done
! grep -qF -e "$mailpw" -e "$backuppw" -e "$password" -e "$first" "$tmp/reports" || fail "a report holds a secret"
echo "ok"

log "the cell: the profile, the support account, its certificates"
on k3s kubectl -n cell-system get configmap cell-hosting cell-first-admin -o 'jsonpath={range .items[*]}{.data}{"\n"}{end}'
on k3s kubectl get certificates -A --no-headers
[ "$keep" != keep ] || echo "left running: $vm, the mailbox at http://127.0.0.1:15880, files in $tmp"
log "ok"
