#!/usr/bin/env bash
# backup-storage.sh against real storages (E-1786): rclone plays the storage box, the
# WebDAV server and the S3 service on this computer. test/live.sh runs it with
# the rclone of the image a cell runs:
#   deploy/backup-storage_test.sh <rclone>
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
rclone=$1 tmp=$(mktemp -d)
source "$here/versions.env"
source "$here/lib.sh"
source "$here/backup-storage.sh"
servers=()
trap 'kill "${servers[@]}" 2>/dev/null; rm -rf "$tmp"' EXIT
failed=0
check() { if [ "$2" = "$3" ]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; failed=1; fi; }
refuse() { printf 'refused: %s\n' "$*"; exit 2; }
storage_tools() { cp "$rclone" "$1/rclone"; }

mkdir -p "$tmp/box" "$tmp/bin"
cp "$rclone" "$tmp/bin/rclone"
export PATH=$tmp/bin:$PATH RCLONE_CONFIG=/dev/null RCLONE_LOG_LEVEL=ERROR
ssh-keygen -q -t ed25519 -N '' -f "$tmp/mine"
ssh-keygen -q -t ed25519 -N 'secret' -f "$tmp/locked"
serve() { local port=$1; shift; rclone serve "$@" --addr "127.0.0.1:$port" --dir-cache-time 1ms >>"$tmp/log" 2>&1 & servers+=($!); }
serve 25451 sftp "$tmp/box" --user box --pass 'p;w "1' --authorized-keys "$tmp/mine.pub"
serve 25452 webdav "$tmp/box" --user box --pass 'p;w "1'
serve 25453 s3 "$tmp" --auth-key "AKIDbox,s3cret"
for port in 25451 25452 25453; do timeout 20 bash -c "until (: </dev/tcp/127.0.0.1/$port) 2>/dev/null; do sleep 0.1; done"; done

# lost <folder> <key> puts the sealed archive of a cell with this key there.
lost() {
  local seal=()
  for s in crypt crypt-salt; do seal+=("$(printf '%s:cell-identity:%s' "$s" "$2" | sha256sum | cut -c1-64 | tr -d '\n' | rclone obscure -)"); done
  echo wal | RCLONE_CONFIG_SEALED_TYPE=crypt RCLONE_CONFIG_SEALED_REMOTE="$tmp/box/$1/apps/cell-identity/crypt" RCLONE_CONFIG_SEALED_PASSWORD=${seal[0]} RCLONE_CONFIG_SEALED_PASSWORD2=${seal[1]} \
    rclone rcat sealed:postgres/crypt-1/wal
}
# opened <setting>... says what storage_open makes of the settings.
opened() (
  export "$@"
  rm -f "$tmp/recovery.env"
  rc=0
  storage_open "$tmp/recovery.env" || rc=$?
  case $rc in 1) echo "$storage_wrong"; return ;; 4) echo "for now: $storage_wrong"; return ;; esac
  CELL_TARGET_ROOT=$(sed -n 's/^CELL_TARGET_ROOT=//p' "$tmp/recovery.env") CELL_TARGET_PREFIX=$(sed -n 's/^CELL_TARGET_PREFIX=//p' "$tmp/recovery.env")
  root=$(target_value ROOT) prefix=$(target_value PREFIX)
  echo "$rc ${root%x} ${prefix%x} $(sed -n 's/^CELL_DOMAIN=//p' "$tmp/recovery.env")${storage_wrong:+: $storage_wrong}"
)
box=(CELL_BACKUP_SFTP_HOST=127.0.0.1 CELL_BACKUP_SFTP_PORT=25451 CELL_BACKUP_SFTP_USER=box 'CELL_BACKUP_SFTP_PASSWORD=p;w "1' CELL_DOMAIN=cell.example.com CELL_BACKUP_PASSWORD=old)
dav=(CELL_BACKUP_WEBDAV_URL=http://127.0.0.1:25452 CELL_BACKUP_WEBDAV_USER=box 'CELL_BACKUP_WEBDAV_PASSWORD=p;w "1' CELL_DOMAIN=cell.example.com CELL_BACKUP_PASSWORD=old)
s3=(CELL_BACKUP_S3_ENDPOINT=http://127.0.0.1:25453 CELL_BACKUP_S3_PRIVATE_NETWORK=true CELL_BACKUP_S3_BUCKET=box CELL_BACKUP_S3_ACCESS_KEY=AKIDbox CELL_BACKUP_S3_SECRET_KEY=s3cret CELL_DOMAIN=cell.example.com CELL_BACKUP_PASSWORD=old)
own=$(own_backup_folder cell.example.com old)

other="The storage holds backups of another cell. This one gets a folder of its own beside them."
none="There are no backups of a cell. Check the address and the user name, or look in another storage."
locked="There are backups, but this key does not open them. Copy the backup key again."
first=backups/first.example.com-0a1b2c
export TMPDIR=$tmp/temp
mkdir -p "$TMPDIR" "$tmp/box/photos/2026/summer/apps"
back=CELL_MOVE_IN=backups
check "an empty storage is a new cell's" "3   cell.example.com" "$(opened "${box[@]}")"
check "a folder nobody made yet too" "3   cell.example.com" "$(opened "${box[@]}" CELL_BACKUP_PREFIX=new/one)"
check "who wants a lost cell back hears it is not there" "$none" "$(opened "${box[@]}" $back)"
lost cell.example.com other
check "backups of another key stay, with a new cell beside them" "3   cell.example.com: $other" "$(opened "${box[@]}")"
check "whoever wants them back hears of the wrong key" "$locked" "$(opened "${box[@]}" $back)"
check "also when the folder is named" "$locked" "$(opened "${box[@]}" $back CELL_BACKUP_PREFIX=cell.example.com)"
check "what comes from an export is no lost cell" "3   cell.example.com" "$(opened "${box[@]}" CELL_MOVE_IN=newest)"
lost $first old
check "a new cell never takes over the folder of one with the same key" "3   cell.example.com: $other" "$(opened "${box[@]}")"
check "a bucket neither" "3 box  cell.example.com: $other" "$(opened "${s3[@]}")"
check "a lost cell is found, whatever its folder is called" "0 $first $first cell.example.com" "$(opened "${box[@]}" $back)"
check "with the domain it had, to look whether it still runs" first.example.com "$(sed -n 's/^CELL_LOST_DOMAIN=//p' "$tmp/recovery.env")"
check "which is the new one's too, if none is named" "0 $first $first first.example.com" "$(opened "${box[@]}" $back CELL_DOMAIN=)"
lost "$own" old
check "the cell's own folder needs no word" "0 $own $own cell.example.com" "$(opened "${box[@]}")"
find "$tmp/box/$own" -exec touch -d 2026-01-05 {} +
check "of two folders the one written to last counts" "0 $first $first cell.example.com" "$(opened "${box[@]}" $back)"
check "in S3 as well" "0 box/$first $first cell.example.com" "$(opened "${s3[@]}" $back)"
check "unless one is named" "0 $own $own cell.example.com" "$(opened "${box[@]}" $back CELL_BACKUP_PREFIX="$own")"
check "WebDAV" "0 $own $own cell.example.com" "$(opened "${dav[@]}")"
check "S3" "0 box/$own $own cell.example.com" "$(opened "${s3[@]}")"
check "an SSH key instead of the password" "0 $own $own cell.example.com" "$(opened "${box[@]}" CELL_BACKUP_SFTP_PASSWORD= CELL_BACKUP_SFTP_KEY_FILE="$tmp/mine")"
check "or in one line" "0 $own $own cell.example.com" "$(opened "${box[@]}" CELL_BACKUP_SFTP_PASSWORD= CELL_BACKUP_SFTP_KEY="$(base64 -w0 "$tmp/mine")")"
check "a key with a password of its own" "This is no SSH key the cell can use alone. It needs the private key, and one without a password of its own." "$(opened "${box[@]}" CELL_BACKUP_SFTP_PASSWORD= CELL_BACKUP_SFTP_KEY_FILE="$tmp/locked")"
wrong="The storage does not let this login in. Copy the user name and the password or key again."
check "a wrong password at a storage box" "$wrong" "$(opened "${box[@]}" CELL_BACKUP_SFTP_PASSWORD=x)"
check "at a WebDAV server" "$wrong" "$(opened "${dav[@]}" CELL_BACKUP_WEBDAV_PASSWORD=x)"
check "at an S3 service" "$wrong" "$(opened "${s3[@]}" CELL_BACKUP_S3_SECRET_KEY=x)"
check "a bucket that is not there" "The storage has no such bucket, share or folder. Copy its name again." "$(opened "${s3[@]}" CELL_BACKUP_S3_BUCKET=none-here)"
check "a storage that does not answer may do so later" "for now: No SFTP server answers at 127.0.0.1, port 25459. Check the address and the port: some providers have it on 23." "$(opened "${box[@]}" CELL_BACKUP_SFTP_PORT=25459)"
check "one that hangs too" "for now: The storage does not answer. Check its address and port." "$(rclone() { sleep 9; }; export -f rclone; storage_tools() { printf '#!/bin/sh\n[ "$1" = obscure ] || exec sleep 9\n' >"$1/rclone"; chmod +x "$1/rclone"; }; STORAGE_WAIT=1 opened "${dav[@]}")"
check "nothing of the login stays" "" "$(ls -A "$TMPDIR")"

# look <setting>... says what the installer does with the settings, on a machine
# with no storage so far.
look() (
  export "$@"
  recovery=$tmp/look/recovery.env storage=$tmp/look/storage.env lost="" kept=${KEPT:-}
  rm -rf "$tmp/look"
  mkdir "$tmp/look"
  storage_unset() { [ -z "${SET:-}" ]; }
  lines() { printf '%s ' "$1"; }
  die() { printf 'later: %s\n' "$*"; exit 1; }
  storage_look
  echo "lost=$lost $(ls "$tmp/look")"
)
looking="Looking for backups in the storage."
check "a lost cell comes back as with its sheet" "$looking lost=1 recovery.env" "$(look "${box[@]}")"
check "a new cell keeps its storage for a run after this one" "$looking $other lost= storage.env" "$(look "${box[@]}" CELL_DOMAIN=new.example.com)"
check "its bucket goes on as it was named" "$looking $other lost= " "$(look "${s3[@]}" CELL_DOMAIN=new.example.com)"
check "and need not be there yet" "$looking lost= " "$(look "${s3[@]}" CELL_BACKUP_S3_BUCKET=none-here)"
check "but for whoever wants a lost cell back" "$looking refused: The storage has no such bucket, share or folder. Copy its name again." "$(look "${s3[@]}" CELL_BACKUP_S3_BUCKET=none-here $back)"
check "who needs the key for it" "$looking refused: The storage of the backups needs these settings too: CELL_BACKUP_PASSWORD. CELL_BACKUP_PASSWORD is the backup key." "$(look "${s3[@]}" CELL_BACKUP_PASSWORD= $back)"
check "what may work later is no wrong setting" "$looking later: No SFTP server answers at 127.0.0.1, port 25459. Check the address and the port: some providers have it on 23." "$(look "${box[@]}" CELL_BACKUP_SFTP_PORT=25459)"
check "a cell with a storage keeps it" "This cell has its storage for backups already. Another one is set in the console, under Backups. lost= " "$(SET=1 look "${box[@]}")"
check "the region is read from the address" "fsn1 eu-central-3 us-east-1 us-east-1" "$(for a in https://fsn1.your-objectstorage.com https://s3.eu-central-3.ionoscloud.com/ https://192.168.1.20:9000 https://x.example.com/fsn1.example.com/a; do region_of "$a"; done | xargs)"

# The questions, as a person answers them at a terminal.
cat >"$tmp/play.sh" <<PLAY
set -euo pipefail
source "$here/lib.sh"; source "$here/backup-storage.sh"
storage_tools() { cp "$rclone" "\$1/rclone"; }
export CELL_SPEAKS=en
while ! storage_asks "$tmp/asked.env"; do echo "back with: \$(compgen -v CELL_BACKUP_ | xargs) \${CELL_BACKUP_PASSWORD:-}."; done
sed -n 's/^CELL_\(DOMAIN\|BACKUP_PASSWORD\)=/&/p' "$tmp/asked.env"
PLAY
clear=$'\x15\r'
answered() { rm -f "$tmp/asked.env"; python3 -I "$here/../test/terminal.py" "$tmp/rec" - "bash $tmp/play.sh" "$@" | grep -E '^(back|CELL_)' | paste -sd ' ' -; }
check "wrong answers stand there to be corrected" "CELL_DOMAIN=first.example.com CELL_BACKUP_PASSWORD=old" "$(answered 'Number' $'1\r' 'Server' $'sftp://127.0.0.1:25451\r' 'User name' $'box\r' 'Password' $'wrong\r' 'Backup key' $'mistyped\r' \
  'again.' '' 'Number' $'\r' 'Server' $'\r' 'User name' $'\r' 'Password' $'p;w "1\r' 'Backup key' $'\r' 'again.' '' 'Number' $'\r' 'Server' $'\r' 'User name' $'\r' 'Password' $'\r' 'Backup key' $'old\r')"
check "whoever goes back leaves nothing behind" "back with:  . CELL_DOMAIN=first.example.com CELL_BACKUP_PASSWORD=old" "$(answered 'Number' $'1\r' 'Server' $'127.0.0.1:25451\r' 'User name' $'box\r' 'Password' $'p;w "1\r' 'Backup key' $'mistyped\r' \
  'again.' '' 'Number' "$clear" 'Number' $'3\r' 'Address' $'http://127.0.0.1:25452\r' 'User name' $'box\r' 'Password' $'p;w "1\r' 'Backup key' $'old\r')"
check "a password after a key file that was not there" "CELL_DOMAIN=first.example.com CELL_BACKUP_PASSWORD=old" "$(answered 'Number' $'1\r' 'Server' $'127.0.0.1:25451\r' 'User name' $'box\r' 'Password' $'\r' 'SSH key' $'/nowhere\r' 'Backup key' $'old\r' \
  'on this server' '' 'Number' $'\r' 'Server' $'\r' 'User name' $'\r' 'Password' $'p;w "1\r' 'Backup key' $'\r')"
[ "$failed" = 0 ]
