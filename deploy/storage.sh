#!/usr/bin/env bash
# The storage of the backups, named by hand (E-1786): a storage box or another
# SFTP server, WebDAV, a share in the office (SMB) or S3, as the console takes
# them. Whoever has it and the key of the backups, but no emergency sheet, gets
# the lost cell back all the same: before anything is installed, rclone signs in
# there and finds the folder the key opens, and storage_open writes what the
# code of the sheet would have said. From there on one way leads back.
# Sourced after lib.sh.

# storage_named sets kind to the kind of storage the settings name, or to
# nothing, and tells whether they name one.
storage_named() {
  local kinds=()
  [ -z "${CELL_BACKUP_SFTP_HOST:-}" ] || kinds+=(sftp)
  [ -z "${CELL_BACKUP_WEBDAV_URL:-}" ] || kinds+=(webdav)
  [ -z "${CELL_BACKUP_SMB_HOST:-}" ] || kinds+=(smb)
  [ -z "${CELL_BACKUP_S3_ENDPOINT:-}" ] || kinds+=(s3)
  [ "${#kinds[@]}" -le 1 ] || refuse "The settings name more than one storage for the backups (${kinds[*]}). Leave one."
  kind=${kinds[0]:-}
  [ -n "$kind" ]
}

# storage_ok refuses settings of a storage no program could sign in with, or
# whose values rclone.conf reads as more than a value, as
# cell.TargetRequest.Check does.
storage_ok() {
  local v bad="[\"'\`%\\#;]" plain='^[A-Za-z0-9][A-Za-z0-9.-]*$' user='^[A-Za-z0-9_][A-Za-z0-9._@+-]{0,63}$'
  case $1 in
    sftp)
      [[ $CELL_BACKUP_SFTP_HOST =~ $plain || $CELL_BACKUP_SFTP_HOST =~ ^[0-9a-fA-F:]+$ ]] || refuse "CELL_BACKUP_SFTP_HOST is the name or address of the server, without sftp:// and without a port."
      [[ ${CELL_BACKUP_SFTP_USER:-} =~ $user ]] || refuse "CELL_BACKUP_SFTP_USER is the user name at the storage. It is missing, or holds something a user name has not."
      [ -n "${CELL_BACKUP_SFTP_PASSWORD:-}${CELL_BACKUP_SFTP_KEY:-}${CELL_BACKUP_SFTP_KEY_FILE:-}" ] || refuse "The storage lets nobody in without a password or an SSH key: set CELL_BACKUP_SFTP_PASSWORD, CELL_BACKUP_SFTP_KEY_FILE, or CELL_BACKUP_SFTP_KEY, which is the key's file in base64." ;;
    webdav)
      backup_endpoint_ok "$CELL_BACKUP_WEBDAV_URL" true && [[ ! $CELL_BACKUP_WEBDAV_URL =~ $bad ]] || refuse "CELL_BACKUP_WEBDAV_URL is the https address of the folder. Plain http works only for an address in your own network."
      [[ ${CELL_BACKUP_WEBDAV_VENDOR:=other} =~ ^(nextcloud|owncloud|other)$ ]] || refuse "CELL_BACKUP_WEBDAV_VENDOR is nextcloud, owncloud or other."
      [[ ${CELL_BACKUP_WEBDAV_USER:-} =~ $user ]] && [ -n "${CELL_BACKUP_WEBDAV_PASSWORD:-}" ] || refuse "CELL_BACKUP_WEBDAV_USER and CELL_BACKUP_WEBDAV_PASSWORD are the login of the storage. One of them is missing." ;;
    smb)
      private_ip "$CELL_BACKUP_SMB_HOST" || refuse "CELL_BACKUP_SMB_HOST is an address in your own network, such as 192.168.1.20. A share is not safe to reach over the internet."
      [[ ${CELL_BACKUP_SMB_SHARE:-} =~ ^[A-Za-z0-9._-]+$ ]] || refuse "CELL_BACKUP_SMB_SHARE is the name of the share, such as backups."
      [[ ${CELL_BACKUP_SMB_USER:-} =~ $user ]] && [ -n "${CELL_BACKUP_SMB_PASSWORD:-}" ] || refuse "CELL_BACKUP_SMB_USER and CELL_BACKUP_SMB_PASSWORD are the login of the share. One of them is missing."
      [[ ${CELL_BACKUP_SMB_DOMAIN:-x} =~ ^[A-Za-z0-9._-]{1,64}$ ]] || refuse "CELL_BACKUP_SMB_DOMAIN is the Windows domain. Leave it out if you are not sure." ;;
    s3)
      s3_env_ok
      [[ ${CELL_BACKUP_S3_BUCKET:-} =~ ^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$ ]] || refuse "CELL_BACKUP_S3_BUCKET is the name of the bucket, as your provider's page shows it."
      return ;;
  esac
  for v in CELL_BACKUP_SFTP_PORT CELL_BACKUP_SMB_PORT; do
    [[ ${!v:-1} =~ ^[0-9]{1,5}$ ]] && [ "${!v:-1}" -ge 1 ] && [ "${!v:-1}" -le 65535 ] || refuse "$v is a port, 1 to 65535."
  done
}

# storage_conf prints the rclone.conf of a storage of kind $1 as
# cell.TargetRequest.Conf writes it (storage_test.go compares them), for a
# gateway that finds the keys of an SFTP server where they are mounted.
storage_conf() {
  local pass=""
  sealed() { printf '%s' "$1" | rclone obscure -; }
  printf '[target]\ntype = %s\n' "$1"
  case $1 in
    sftp)
      printf 'host = %s\nuser = %s\nport = %s\n' "$CELL_BACKUP_SFTP_HOST" "$CELL_BACKUP_SFTP_USER" "${CELL_BACKUP_SFTP_PORT:-22}"
      if [ -n "${CELL_BACKUP_SFTP_PASSWORD:-}" ]; then
        pass=$(sealed "$CELL_BACKUP_SFTP_PASSWORD") || return
        printf 'pass = %s\n' "$pass"
      fi
      [ -z "${CELL_BACKUP_SFTP_KEY:-}" ] || printf 'key_file = /ssh/key\n'
      printf 'known_hosts_file = /ssh/known_hosts\nshell_type = none' ;;
    webdav)
      pass=$(sealed "$CELL_BACKUP_WEBDAV_PASSWORD") || return
      printf 'url = %s\nvendor = %s\nuser = %s\npass = %s' "$CELL_BACKUP_WEBDAV_URL" "$CELL_BACKUP_WEBDAV_VENDOR" "$CELL_BACKUP_WEBDAV_USER" "$pass" ;;
    smb)
      pass=$(sealed "$CELL_BACKUP_SMB_PASSWORD") || return
      printf 'host = %s\nuser = %s\nport = %s\npass = %s' "$CELL_BACKUP_SMB_HOST" "$CELL_BACKUP_SMB_USER" "${CELL_BACKUP_SMB_PORT:-445}" "$pass"
      [ -z "${CELL_BACKUP_SMB_DOMAIN:-}" ] || printf '\ndomain = %s' "$CELL_BACKUP_SMB_DOMAIN" ;;
    s3)
      printf 'provider = Other\nendpoint = %s\naccess_key_id = %s\nsecret_access_key = %s\nregion = %s\ndirectory_markers = true' \
        "${CELL_BACKUP_S3_ENDPOINT%/}" "$CELL_BACKUP_S3_ACCESS_KEY" "$CELL_BACKUP_S3_SECRET_KEY" "${CELL_BACKUP_S3_REGION:-us-east-1}" ;;
  esac
}

# storage_tools <folder> puts rclone there, the program every cell reaches its
# storage with, for this look alone.
storage_tools() {
  local missing=() sum=$RCLONE_SHA256_AMD64 arch=amd64
  [ "$(uname -m)" != aarch64 ] || { sum=$RCLONE_SHA256_ARM64 arch=arm64; }
  type -p python3 >/dev/null || missing+=(python3)
  type -p ssh-keyscan >/dev/null || missing+=(openssh-client)
  if [ "${#missing[@]}" -gt 0 ]; then
    apt_update
    DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 install -yq "${missing[@]}" >/dev/null
  fi
  fetch "https://github.com/rclone/rclone/releases/download/v$RCLONE_VERSION/rclone-v$RCLONE_VERSION-linux-$arch.zip" "$sum" >"$1/rclone.zip"
  python3 -I -c 'import sys, zipfile
z = zipfile.ZipFile(sys.argv[1])
sys.stdout.buffer.write(z.read(next(n for n in z.namelist() if n.endswith("/rclone"))))' "$1/rclone.zip" >"$1/rclone"
  rm -f "$1/rclone.zip"
  chmod 700 "$1/rclone"
}

# storage_run runs rclone at the storage; what it complains about is in $1/why.
storage_run() {
  local at=$1
  shift
  RCLONE_CONFIG=$at/rclone.conf timeout "${STORAGE_WAIT:-60}" rclone "$@" --contimeout 15s --timeout 30s --retries 2 --low-level-retries 2 2>"$at/why"
}

# storage_why says in words why rclone could not look into the storage.
storage_why() {
  case $(tr '[:upper:]' '[:lower:]' <"$1/why") in
    *"unable to authenticate"* | *accessdenied* | *invalidaccesskeyid* | *signaturedoesnotmatch* | *"401 "* | *"403 "* | *logon* | *"access is denied"* | *"access_denied"*)
      echo "The storage does not let this login in. Copy the user name and the password or key again." ;;
    *"no such host"*) echo "There is no server with this name. Copy the address of the storage again." ;;
    *"connection refused"* | *timeout* | *"timed out"* | *"no route"* | *unreachable* | *"deadline exceeded"*)
      echo "The storage does not answer at this address and port. A storage box takes SFTP on port 23." ;;
    *nosuchbucket* | *"bad network name"* | *"directory not found"*) echo "The storage has no such bucket, share or folder. Copy its name again." ;;
    *) echo "The storage could not be read: $(tail -n 1 "$1/why" | cut -c1-200)" ;;
  esac
}

# storage_opens tells whether the key of the backups opens those of a cell in
# folder $2: the names in the archive of its sign-in are sealed with it.
storage_opens() {
  local app=cell-identity pass salt
  pass=$(printf 'crypt:%s:%s' "$app" "$CELL_BACKUP_PASSWORD" | sha256sum | cut -c1-64 | tr -d '\n' | rclone obscure -)
  salt=$(printf 'crypt-salt:%s:%s' "$app" "$CELL_BACKUP_PASSWORD" | sha256sum | cut -c1-64 | tr -d '\n' | rclone obscure -)
  [ -n "$(RCLONE_CONFIG_SEALED_TYPE=crypt RCLONE_CONFIG_SEALED_REMOTE="target:$2/apps/$app/crypt" RCLONE_CONFIG_SEALED_PASSWORD=$pass RCLONE_CONFIG_SEALED_PASSWORD2=$salt \
    storage_run "$1" lsf sealed:)" ]
}

# storage_find prints the folder below $2 the key opens. Those it saw there
# are in $1/seen.
storage_find() {
  local at=$1 base=$2 d own=()
  : >"$at/seen"
  [ -z "${CELL_DOMAIN:-}" ] || own=("$(own_backup_folder "$CELL_DOMAIN" "$CELL_BACKUP_PASSWORD")" "$CELL_DOMAIN")
  for d in "${own[@]}" $(STORAGE_WAIT=180 storage_run "$at" lsf "target:$base" -R --dirs-only --max-depth 4 --exclude '/**/apps/*/*/**' | sed -nE 's|^(.+)/apps/cell-identity/$|\1|p' | grep -E '^[A-Za-z0-9._/-]+$' | tee "$at/seen"); do
    if storage_opens "$at" "${base:+$base/}$d"; then
      echo "$d"
      return
    fi
  done
  return 1
}

# storage_open <file> signs in at the storage of the settings and writes into
# the file what the code of an emergency sheet says (recovery_open). It returns
# 3 when the key opens no cell there, so it is the storage of a new one, and
# 1 when it could not look: $storage_wrong says why.
storage_open() {
  local kind at base="" folder="" conf="" root=""
  storage_wrong=""
  storage_named
  storage_ok "$kind"
  if [ -n "${CELL_BACKUP_SFTP_KEY_FILE:-}" ]; then
    [ -r "$CELL_BACKUP_SFTP_KEY_FILE" ] || { storage_wrong="There is no file $CELL_BACKUP_SFTP_KEY_FILE on this server."; return 1; }
    CELL_BACKUP_SFTP_KEY=$(base64 -w0 "$CELL_BACKUP_SFTP_KEY_FILE")
  fi
  at=$(mktemp -d)
  # In a shell of its own: the program and the login go with it, whatever happens.
  storage_wrong=$(
    umask 077
    trap 'rm -rf "$at"' EXIT
    storage_tools "$at" || { echo "The program that reaches the storage could not be downloaded. Run the same command again."; exit 1; }
    PATH=$at:$PATH
    case $kind in s3) base=$CELL_BACKUP_S3_BUCKET ;; smb) base=$CELL_BACKUP_SMB_SHARE ;; esac
    conf=$(storage_conf "$kind") || { echo "The storage could not be prepared: rclone does not run here."; exit 1; }
    printf '%s\n' "$conf" | sed "s|= /ssh/|= $at/|" >"$at/rclone.conf"
    : >"$at/known_hosts"
    if [ "$kind" = sftp ]; then
      ssh-keyscan -T 15 -p "${CELL_BACKUP_SFTP_PORT:-22}" "$CELL_BACKUP_SFTP_HOST" 2>/dev/null | grep -v '^#' >"$at/known_hosts" ||
        { echo "No SSH server answers at $CELL_BACKUP_SFTP_HOST, port ${CELL_BACKUP_SFTP_PORT:-22}. A storage box takes SFTP on port 23."; exit 1; }
      if [ -n "${CELL_BACKUP_SFTP_KEY:-}" ]; then
        printf '%s' "$CELL_BACKUP_SFTP_KEY" | base64 -d >"$at/key" 2>/dev/null && ssh-keygen -y -P '' -f "$at/key" >/dev/null 2>&1 ||
          { echo "This is no SSH key the cell can use alone. It needs the private key, and one without a password of its own."; exit 1; }
      fi
    fi
    storage_run "$at" lsf "target:$base" --max-depth 1 >/dev/null || { storage_why "$at"; exit 1; }
    # What comes from an export, or has no key yet, is no lost cell.
    if [ "${CELL_MOVE_IN:-backups}" = backups ]; then
      if [ -n "${CELL_BACKUP_PREFIX:-}" ]; then
        ! storage_opens "$at" "${base:+$base/}$CELL_BACKUP_PREFIX" || folder=$CELL_BACKUP_PREFIX
      else
        folder=$(storage_find "$at" "$base") || folder=""
        # A mistyped key would otherwise make an empty cell beside them.
        if [ -z "$folder" ] && grep -qE "^${CELL_DOMAIN:-.*}(-[0-9a-f]{6})?\$" "$at/seen"; then
          echo "Backups of ${CELL_DOMAIN:-a cell} are there, but this key does not open them. Copy the backup key again."
          exit 1
        fi
      fi
    fi
    # Into the file, line by line, as the sheet's code has them.
    b64() { base64 -w0; }
    root=${folder:-${CELL_BACKUP_PREFIX:-}}
    [ -n "$root" ] || root=$(own_backup_folder "$CELL_DOMAIN" "$CELL_BACKUP_PASSWORD")
    mkdir -p "$(dirname "$1")"
    {
      printf 'CELL_DOMAIN=%s\nCELL_BACKUP_PASSWORD=%s\n' "${CELL_DOMAIN:-}" "$CELL_BACKUP_PASSWORD"
      printf 'CELL_TARGET_CONF=%s\n' "$(printf '%s' "$conf" | b64)"
      printf 'CELL_TARGET_ROOT=%s\n' "$(printf '%s' "${base:+$base/}$root" | b64)"
      printf 'CELL_TARGET_PREFIX=%s\n' "$(printf '%s' "$root" | b64)"
      printf 'CELL_TARGET_HOST_KEYS=%s\n' "$(b64 <"$at/known_hosts")"
      printf 'CELL_TARGET_KEY=%s\n' "${CELL_BACKUP_SFTP_KEY:-}"
    } >"$1.new" && mv "$1.new" "$1" || { echo "This server's disk takes no file."; exit 1; }
    [ -n "$folder" ] || exit 3
  )
}
