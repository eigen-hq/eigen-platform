# Runs as root on the computer. What it installs is osquery, with the one
# question the Devices page needs written into its configuration here. The
# cell only takes the answers: osquery never asks it for another question.
host=CELL_DEVICE_HOST
etc=/etc/osquery
say() { printf '%s\n' "$*"; }
stop() { printf 'error: %s\n' "$1" >&2; shift; for l in "$@"; do printf '  %s\n' "$l" >&2; done; exit 1; }
ours() { grep -qsx -- "--tls_hostname=$host" $etc/osquery.flags; }
# Whole, not left half way by an install that was stopped.
installed() { if [ $kind = deb ]; then [ "$(dpkg-query -W -f '${Status}' osquery 2>/dev/null)" = "install ok installed" ]; else rpm -q osquery >/dev/null 2>&1; fi; }

[ "$(uname -s)" = Linux ] && command -v systemctl >/dev/null || stop "this computer cannot join yet" "Computers with Debian, Ubuntu, Fedora or a relative of them can."
if command -v dpkg >/dev/null; then kind=deb
elif command -v rpm >/dev/null; then kind=rpm
else stop "this computer cannot join yet" "Computers with Debian, Ubuntu, Fedora or a relative of them can."
fi

if [ "${1:-}" = remove ]; then
  ours || stop "this computer has not joined $host"
  systemctl disable --now osqueryd >/dev/null 2>&1 || true
  if [ $kind = deb ]; then off="dpkg --purge osquery"; elif installed; then off="rpm -e osquery"; else off=true; fi
  out=$($off 2>&1) || stop "osquery did not come off" "$out"
  rm -rf $etc /opt/osquery /var/osquery /var/log/osquery /etc/default/osqueryd /etc/sysconfig/osqueryd
  say "Done. This computer reports nothing any more, and osquery is gone from it."
  exit 0
fi

code=${CELL_DEVICE_CODE:-}
[[ $code =~ ^[a-z0-9]{20}$ ]] || stop "there is no code in the command" "Copy the whole line from the Devices page."
# Without a computer in it the call only asks whether the code still works:
# 200 while it does, 403 once a computer used it.
check() { curl -sS -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' -d "{\"enroll_secret\":\"$code\"}" "https://$host/v0/devices/enroll" 2>/dev/null || true; }
usable() {
  case $(check) in
    200) ;;
    403) stop "this code does not work any more" "A code is for one computer and one hour. Get a new line on the Devices page." ;;
    409) stop "your company has not switched devices on" "An admin does that on the Devices page." ;;
    *) stop "$host does not answer" "Check the internet connection and run the line again." ;;
  esac
}
usable
[ ! -e /opt/osquery ] || ours || stop "osquery is already on this computer, set up by someone else" "It would lose its settings, so nothing was changed."

version=5.24.1
base=https://github.com/osquery/osquery/releases/download/$version
case $kind-$(uname -m) in
  deb-x86_64) file=osquery_$version-1.linux_amd64.deb sum=c6a37aec1156712cce0fafeb01a3697a2b73a1863a2b39fc3473b07600aea68d ;;
  deb-aarch64) file=osquery_$version-1.linux_arm64.deb sum=6a14f55b8be802e1e9b10108295ce7df82437e02161f28030ce71711fbf27a64 ;;
  rpm-x86_64) file=osquery-$version-1.linux.x86_64.rpm sum=e0ba6a45327a5abdfa42b4ae9f37637af5c4006d588061940668358f80d59244 ;;
  rpm-aarch64) file=osquery-$version-1.linux.aarch64.rpm sum=e6cb11f99fde4329edfaf0000aa57997fe52365251848f9f47780e4446b8eea9 ;;
  *) stop "this computer's processor ($(uname -m)) is not supported" ;;
esac
for ca in /etc/ssl/certs/ca-certificates.crt /etc/pki/tls/certs/ca-bundle.crt /etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem ""; do [ ! -s "$ca" ] || break; done
[ -n "$ca" ] || stop "this computer has no list of trusted certificates" "Install the package ca-certificates and run the line again."

write_flags() {
cat >$etc/osquery.flags <<FLAGS
--tls_hostname=$host
--tls_server_certs=$ca
--host_identifier=uuid
--enroll_secret_path=$etc/cell.code
--enroll_tls_endpoint=/v0/devices/enroll
--config_plugin=filesystem
--config_path=$etc/osquery.conf
--logger_plugin=tls
--logger_tls_endpoint=/v0/devices/log
--logger_tls_period=10
--logger_min_status=3
--buffered_log_max=100
--enable_tables=CELL_DEVICE_TABLES
--disable_distributed=true
--disable_carver=true
--disable_events=true
--disable_extensions=true
FLAGS
}
if ! installed; then
  say "Getting osquery $version (about 30 MB) ..."
  dir=$(mktemp -d)
  trap 'rm -rf "$dir"' EXIT
  curl -fsSL --retry 3 -o "$dir/$file" "$base/$file" || stop "osquery did not download" "Check the internet connection and run the line again."
  echo "$sum  $dir/$file" | sha256sum -c --quiet >/dev/null 2>&1 || stop "the download is not the file we expected, so it was not installed" "Run the line again. If it stays, tell your admin."
  # Before the package: a join stopped from here on is still known as ours.
  install -d -m 0755 $etc
  write_flags
  if [ $kind = deb ]; then dpkg -i "$dir/$file" >/dev/null; else rpm -U --quiet --nosignature "$dir/$file"; fi
fi

# The hour may have run out on the way, and below a refused code means joined.
usable
systemctl stop osqueryd 2>/dev/null || true
(umask 077; printf '%s\n' "$code" >$etc/cell.code)
cat >$etc/osquery.conf <<'CONFIG'
CELL_DEVICE_CONFIG
CONFIG
write_flags
# A key from an earlier join would keep it from using the code.
rm -rf /var/osquery/osquery.db
systemctl enable osqueryd >/dev/null 2>&1
systemctl start osqueryd

say "Joining ..."
for _ in $(seq 30); do
  if [ "$(check)" = 403 ]; then
    say "Done. This computer belongs to your company's cell now; the Devices page shows it in a minute."
    exit 0
  fi
  sleep 2
done
stop "this computer did not get through to $host within a minute" "It keeps trying. What it says: journalctl -u osqueryd"
