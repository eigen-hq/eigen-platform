#!/usr/bin/env bash
# Somebody at a Mac installs on a server over SSH (E-1871), with what every Mac
# has: bash 3.2, its own ps, sed and ssh. Not what an installation does there,
# which first.sh shows, but that each question comes, takes its answer, and the
# server's part has the terminal.
#
#   CELL_TEST_MACHINE=throwaway test/mac.sh [folder for the recordings]
#
# The server is the same Mac, with an SSH of its own that says it is Linux. So
# it ends where the installer needs a program only Linux has.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
# It makes a user and an SSH server (test/throwaway.sh asks for more, on Linux).
[ "${CELL_TEST_MACHINE:-}" = throwaway ] || { echo "say that this Mac is made for the test: CELL_TEST_MACHINE=throwaway" >&2; exit 1; }
[ "$(uname)" = Darwin ] || { echo "this is no Mac" >&2; exit 1; }
work=$(mktemp -d /tmp/cell-mac.XXXXXX)
chmod 755 "$work"
records=${1:-$work}
mkdir -p "$records"
fail() { echo "FAIL: $*" >&2; exit 1; }

WORD=$(openssl rand -hex 12)Aa1
sudo sysadminctl -addUser customer -password "$WORD" -home /Users/customer >/dev/null 2>&1
sudo createhomedir -c -u customer >/dev/null 2>&1 || true
sudo dseditgroup -o edit -a customer -t user com.apple.access_ssh || true
echo 'customer ALL=(ALL) ALL' | sudo tee /etc/sudoers.d/customer >/dev/null
mkdir "$work/bin"
printf '#!/bin/sh\necho Linux\n' >"$work/bin/uname"
# shellcheck disable=SC2016 # the server's shell reads it
printf '#!/bin/sh\nPATH=%s:$PATH\nexport PATH\neval "$SSH_ORIGINAL_COMMAND"\n' "$work/bin" >"$work/as-linux"
chmod 755 "$work/bin/uname" "$work/as-linux"
ssh-keygen -q -t ed25519 -N '' -f "$work/host"
printf 'Port 2222\nListenAddress 127.0.0.1\nHostKey %s\nUsePAM yes\nPasswordAuthentication yes\nKbdInteractiveAuthentication no\nPidFile none\nLogLevel VERBOSE\nAcceptEnv LANG LC_*\nForceCommand %s\n' "$work/host" "$work/as-linux" >"$work/sshd"
sudo chown root "$work/host" "$work/sshd"
sudo /usr/sbin/sshd -f "$work/sshd" -E "$work/sshd.log"
SERVER=customer@127.0.0.1:2222

# As in the Mac's own terminal: nothing of Homebrew, and LC_CTYPE as it says it.
cp "${GET:-$root/get.sh}" "$work/get.sh"
mac=(env -u CELL_TEST_MACHINE -u LC_ALL PATH=/usr/bin:/bin:/usr/sbin:/sbin LANG=en_US.UTF-8 LC_CTYPE=UTF-8)

echo "==> a script is told all that is missing"
rc=0
said=$("${mac[@]}" /bin/bash -c "cat $work/get.sh | /bin/bash -s -- --json --on $SERVER" </dev/null) || rc=$?
echo "$said"
[ "$rc" = 2 ] || fail "it ends with $rc instead of 2"
for part in --fingerprint --domain SHA256: '"retry": false'; do grep -qF -- "$part" <<<"$said" || fail "it does not say $part"; done

echo "==> somebody at the terminal, who names the server when asked"
# The last question is sudo's on the server: what is typed here arrives there.
rc=0
screen=$("${mac[@]}" "$(command -v python3)" -I "$root/test/terminal.py" "$records/mac.cast" - "cat $work/get.sh | /bin/bash" \
  "  > " "$SERVER"$'\r' "  > " $'y\r' "assword:" "$WORD"$'\r' "Password of customer:" "$WORD"$'\r') || rc=$?
printf '%s\n' "$screen"
# What the server says to it, when it goes wrong.
fail() { sudo tail -n 40 "$work/sshd.log" >&2 2>/dev/null || true; echo "FAIL: $*" >&2; exit 1; }
[ "$rc" = 1 ] || fail "it ends with $rc instead of 1"
for part in "Where should Eigen run?" "Its fingerprint:" "Connected" "flock is missing"; do grep -qF -- "$part" <<<"$screen" || fail "the terminal does not show: $part"; done
! grep -iE 'setlocale|unbound variable|command not found|syntax error|illegal|usage:' <<<"$screen" || fail "the terminal shows what is nobody's to read"
echo "==> all as it should be"
