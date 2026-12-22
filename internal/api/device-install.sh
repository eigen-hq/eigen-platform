# Runs as root on the computer: gets the same package the page offers and
# lets the system's own installer put it in place.
host=CELL_DEVICE_HOST
stop() { printf 'error: %s\n' "$1" >&2; shift; for l in "$@"; do printf '  %s\n' "$l" >&2; done; exit 1; }
other="Computers with Debian, Ubuntu, Fedora or a relative of them can."

[ "$(uname -s)" = Linux ] && command -v systemctl >/dev/null || stop "this computer cannot join yet" "$other"
if command -v apt-get >/dev/null; then kind=deb
elif command -v dnf >/dev/null; then kind=rpm
else stop "this computer cannot join yet" "$other"
fi
case $(uname -m) in
  x86_64) arch=amd64 ;;
  aarch64) arch=arm64 ;;
  *) stop "this computer's processor ($(uname -m)) is not supported" ;;
esac
code=${CELL_DEVICE_CODE:-}
[[ $code =~ ^[a-z0-9]{20}$ ]] || stop "there is no code in the command" "Copy the whole line from the Devices page."

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
chmod 755 "$dir"
pkg=$dir/company-computer.$kind
status=$(curl -sS -o "$pkg" -w '%{http_code}' "https://$host/v0/devices/packages/$kind/$arch?code=$code") || status=000
case $status in
  200) ;;
  303) stop "this line does not work any more" "It is for one computer and one hour. Get a new one on the Devices page." ;;
  *) stop "$host does not answer" "Check the internet connection and run the line again." ;;
esac
if [ $kind = deb ]; then
  out=$(DEBIAN_FRONTEND=noninteractive apt-get install -y "$pkg" 2>&1) || stop "the program did not install" "$(tail -n 3 <<<"$out")"
else
  out=$(dnf install -y "$pkg" 2>&1) || stop "the program did not install" "$(tail -n 3 <<<"$out")"
fi
for _ in $(seq 30); do
  if [ -s /var/lib/cell-device/state.json ]; then
    echo "Done. This computer belongs to your company now; the Devices page shows it."
    exit 0
  fi
  sleep 1
done
stop "the program is installed, but does not get through to $host yet" "It keeps trying. What it says: journalctl -u cell-device"
