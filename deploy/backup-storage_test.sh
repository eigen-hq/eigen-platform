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
  [ "$rc" != 1 ] || { echo "$storage_wrong"; return; }
  CELL_TARGET_ROOT=$(sed -n 's/^CELL_TARGET_ROOT=//p' "$tmp/recovery.env") CELL_TARGET_PREFIX=$(sed -n 's/^CELL_TARGET_PREFIX=//p' "$tmp/recovery.env")
  root=$(target_value ROOT) prefix=$(target_value PREFIX)
  echo "$rc ${root%x} ${prefix%x} $(sed -n 's/^CELL_DOMAIN=//p' "$tmp/recovery.env")${storage_wrong:+: $storage_wrong}"
)
box=(CELL_BACKUP_SFTP_HOST=127.0.0.1 CELL_BACKUP_SFTP_PORT=25451 CELL_BACKUP_SFTP_USER=box 'CELL_BACKUP_SFTP_PASSWORD=p;w "1' CELL_DOMAIN=cell.example.com CELL_BACKUP_PASSWORD=old)
dav=(CELL_BACKUP_WEBDAV_URL=http://127.0.0.1:25452 CELL_BACKUP_WEBDAV_USER=box 'CELL_BACKUP_WEBDAV_PASSWORD=p;w "1' CELL_DOMAIN=cell.example.com CELL_BACKUP_PASSWORD=old)
s3=(CELL_BACKUP_S3_ENDPOINT=http://127.0.0.1:25453 CELL_BACKUP_S3_PRIVATE_NETWORK=true CELL_BACKUP_S3_BUCKET=box CELL_BACKUP_S3_ACCESS_KEY=AKIDbox CELL_BACKUP_S3_SECRET_KEY=s3cret CELL_DOMAIN=cell.example.com CELL_BACKUP_PASSWORD=old)
own=$(own_backup_folder cell.example.com old)

mkdir -p "$tmp/box/photos/2026/summer/apps"
other="There are backups another key locks. This cell gets a folder of its own beside them."
mkdir -p "$tmp/box/photos/2026/summer/apps"
check "an empty storage is a new cell's" "3   cell.example.com" "$(opened "${box[@]}")"
check "who wants a lost cell back hears it is not there" "There are no backups of a cell. Check the address and the user name, or look in another storage." "$(opened "${box[@]}" CELL_MOVE_IN=backups)"
lost cell.example.com other
check "backups of another key stay, with a new cell beside them" "3   cell.example.com: $other" "$(opened "${box[@]}")"
check "whoever wants them back hears of the wrong key" "There are backups, but this key does not open them. Copy the backup key again." "$(opened "${box[@]}" CELL_MOVE_IN=backups)"
check "what comes from an export is no lost cell" "3   cell.example.com" "$(opened "${box[@]}" CELL_MOVE_IN=newest)"
check "a bucket stays a new cell's" "3 box  cell.example.com: $other" "$(opened "${s3[@]}")"
lost backups/first.example.com-0a1b2c old
check "the folder is found, whatever it is called" "0 backups/first.example.com-0a1b2c backups/first.example.com-0a1b2c cell.example.com" "$(opened "${box[@]}")"
check "and tells the domain" "0 backups/first.example.com-0a1b2c backups/first.example.com-0a1b2c first.example.com" "$(opened "${box[@]}" CELL_DOMAIN=)"
lost "$own" old
check "the cell's own comes first" "0 $own $own cell.example.com" "$(opened "${box[@]}" CELL_MOVE_IN=backups)"
check "the one that is named goes before it" "0 backups/first.example.com-0a1b2c backups/first.example.com-0a1b2c cell.example.com" "$(opened "${box[@]}" CELL_BACKUP_PREFIX=backups/first.example.com-0a1b2c)"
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
check "a wrong port" "No SFTP server answers at 127.0.0.1, port 25459. Check the address and the port: some providers have it on 23." "$(opened "${box[@]}" CELL_BACKUP_SFTP_PORT=25459)"
check "nothing of the login stays" "" "$(find /tmp -maxdepth 2 -name rclone.conf -newer "$tmp/mine" 2>/dev/null)"
[ "$failed" = 0 ]
