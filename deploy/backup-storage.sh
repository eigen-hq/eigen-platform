#!/usr/bin/env bash
# The storage of the backups, named by hand (E-1786): a storage box or another
# SFTP server, WebDAV, a share in the office (SMB) or S3, as the console takes
# them. Whoever has it and the key of the backups, but no emergency sheet, gets
# the lost cell back all the same: before anything is installed, rclone signs in
# there and finds the folder the key opens, and storage_open writes what the
# code of the sheet would have said. From there on one way leads back.
# Sourced after lib.sh.

# storage_unset tells whether no storage is set on this machine so far: it is
# new, or an installation stopped before that.
storage_unset() {
  local out
  [ -f /etc/rancher/k3s/k3s.yaml ] || return 0
  ! out=$(KUBECONFIG=/etc/rancher/k3s/k3s.yaml kubectl -n cell-system get secret backup-target -o name --request-timeout=10s 2>&1) || return 1
  [[ $out == *NotFound* ]]
}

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
  local v missing="" bad="[\"'\`%\\#;]" plain='^[A-Za-z0-9][A-Za-z0-9.-]*$' user='^[A-Za-z0-9_][A-Za-z0-9._@+-]{0,63}$'
  # All that is missing at once: whoever fills in a file reads one answer.
  case $1 in
    sftp) set -- "$1" CELL_BACKUP_SFTP_USER CELL_BACKUP_PASSWORD ;;
    webdav) set -- "$1" CELL_BACKUP_WEBDAV_USER CELL_BACKUP_WEBDAV_PASSWORD CELL_BACKUP_PASSWORD ;;
    smb) set -- "$1" CELL_BACKUP_SMB_SHARE CELL_BACKUP_SMB_USER CELL_BACKUP_SMB_PASSWORD CELL_BACKUP_PASSWORD ;;
    s3) set -- "$1" CELL_BACKUP_S3_BUCKET CELL_BACKUP_S3_ACCESS_KEY CELL_BACKUP_S3_SECRET_KEY $([ "${CELL_MOVE_IN:-}" != backups ] || echo CELL_BACKUP_PASSWORD) ;;
  esac
  for v in "${@:2}"; do [ -n "${!v:-}" ] || missing+="${missing:+, }$v"; done
  [ "$1" != sftp ] || [ -n "${CELL_BACKUP_SFTP_PASSWORD:-}${CELL_BACKUP_SFTP_KEY:-}${CELL_BACKUP_SFTP_KEY_FILE:-}" ] ||
    missing+="${missing:+, }CELL_BACKUP_SFTP_PASSWORD (or CELL_BACKUP_SFTP_KEY_FILE)"
  [ -z "$missing" ] || refuse "The storage of the backups needs these settings too: $missing. CELL_BACKUP_PASSWORD is the backup key."
  case $1 in
    sftp)
      [[ $CELL_BACKUP_SFTP_HOST =~ $plain || $CELL_BACKUP_SFTP_HOST =~ ^[0-9a-fA-F:]+$ ]] || refuse "CELL_BACKUP_SFTP_HOST is the name or address of the server, without sftp:// and without a port."
      [[ ${CELL_BACKUP_SFTP_USER:-} =~ $user ]] || refuse "CELL_BACKUP_SFTP_USER is no user name." ;;
    webdav)
      backup_endpoint_ok "$CELL_BACKUP_WEBDAV_URL" true && [[ ! $CELL_BACKUP_WEBDAV_URL =~ $bad ]] || refuse "CELL_BACKUP_WEBDAV_URL is the https address of the folder. Plain http works only for an address in your own network."
      [[ ${CELL_BACKUP_WEBDAV_VENDOR:=other} =~ ^(nextcloud|owncloud|other)$ ]] || refuse "CELL_BACKUP_WEBDAV_VENDOR is nextcloud, owncloud or other."
      [[ ${CELL_BACKUP_WEBDAV_USER:-} =~ $user ]] || refuse "CELL_BACKUP_WEBDAV_USER is no user name." ;;
    smb)
      private_ip "$CELL_BACKUP_SMB_HOST" || refuse "CELL_BACKUP_SMB_HOST is an address in your own network, such as 192.168.1.20. A share is not safe to reach over the internet."
      [[ ${CELL_BACKUP_SMB_SHARE:-} =~ ^[A-Za-z0-9._-]+$ ]] || refuse "CELL_BACKUP_SMB_SHARE is the name of the share, such as backups."
      [[ ${CELL_BACKUP_SMB_USER:-} =~ $user ]] || refuse "CELL_BACKUP_SMB_USER is no user name."
      [[ ${CELL_BACKUP_SMB_DOMAIN:-x} =~ ^[A-Za-z0-9._-]{1,64}$ ]] || refuse "CELL_BACKUP_SMB_DOMAIN is the Windows domain. Leave it out if you are not sure." ;;
    s3)
      s3_env_ok
      [ -n "${CELL_BACKUP_S3_REGION:-}" ] || export CELL_BACKUP_S3_REGION=$(region_of "$CELL_BACKUP_S3_ENDPOINT")
      [[ ${CELL_BACKUP_S3_BUCKET:-} =~ ^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$ ]] || refuse "CELL_BACKUP_S3_BUCKET is the name of the bucket, as your provider's page shows it."
      return ;;
  esac
  for v in CELL_BACKUP_SFTP_PORT CELL_BACKUP_SMB_PORT; do
    [[ ${!v:-1} =~ ^[0-9]{1,5}$ ]] && [ "${!v:-1}" -ge 1 ] && [ "${!v:-1}" -le 65535 ] || refuse "$v is a port, 1 to 65535."
  done
}

# region_of reads the region from an address that names it, as
# cell.TargetRequest.Check does (regionOf).
region_of() {
  local host=${1#*://} l labels
  host=${host%%/*} host=${host%%:*}
  IFS=. read -ra labels <<<"$host"
  for l in "${labels[@]:0:$((${#labels[@]} > 2 ? ${#labels[@]} - 2 : 0))}"; do
    if [[ $l =~ ^([a-z]{2}(-[a-z]+)+-[0-9]{1,3}|[a-z]{3}[0-9])$ ]]; then echo "$l"; return; fi
  done
  echo us-east-1
}

# storage_conf prints the rclone.conf of a storage of kind $1 as
# cell.TargetRequest.Conf writes it (backup_storage_test.go compares them), for a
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
    apt_update >/dev/null 2>&1
    DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 install -yq "${missing[@]}" >/dev/null 2>&1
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
  local at=$1 rc=0
  shift
  # In the foreground: Ctrl-C ends it at once.
  RCLONE_CONFIG=$at/rclone.conf timeout --foreground "${STORAGE_WAIT:-60}" rclone "$@" --contimeout 15s --timeout 30s --retries 2 --low-level-retries 2 --use-server-modtime 2>"$at/why" || rc=$?
  [ "$rc" != 124 ] || echo "timed out" >>"$at/why"
  return "$rc"
}

# storage_why says in words why rclone could not look into the storage. It
# returns 4 when another try may help.
storage_why() {
  case $(tr '[:upper:]' '[:lower:]' <"$1/why") in
    *"unable to authenticate"* | *accessdenied* | *invalidaccesskeyid* | *signaturedoesnotmatch* | *"401 "* | *"403 "* | *logon* | *"access is denied"* | *"access_denied"*)
      echo "The storage does not let this login in. Copy the user name and the password or key again." ;;
    *"no such host"*) echo "There is no server with this name. Copy the address of the storage again." ;;
    *"connection refused"* | *timeout* | *"timed out"* | *"no route"* | *unreachable* | *"deadline exceeded"*)
      echo "The storage does not answer. Check its address and port."
      return 4 ;;
    *nosuchbucket* | *"bad network name"* | *"directory not found"*) echo "The storage has no such bucket, share or folder. Copy its name again." ;;
    *)
      echo "The storage could not be read: $(tail -n 1 "$1/why" | cut -c1-200)"
      return 4 ;;
  esac
}

# storage_opens tells whether the key of the backups opens those of a cell in
# folder $2: the names in the archive of its sign-in are sealed with it. It
# returns 2 when it could not look.
storage_opens() {
  local app=cell-identity pass salt names
  pass=$(printf 'crypt:%s:%s' "$app" "$CELL_BACKUP_PASSWORD" | sha256sum | cut -c1-64 | tr -d '\n' | rclone obscure -)
  salt=$(printf 'crypt-salt:%s:%s' "$app" "$CELL_BACKUP_PASSWORD" | sha256sum | cut -c1-64 | tr -d '\n' | rclone obscure -)
  names=$(RCLONE_CONFIG_SEALED_TYPE=crypt RCLONE_CONFIG_SEALED_REMOTE="target:$2/apps/$app/crypt" RCLONE_CONFIG_SEALED_PASSWORD=$pass RCLONE_CONFIG_SEALED_PASSWORD2=$salt \
    storage_run "$1" lsf sealed:) || grep -qi "directory not found" "$1/why" || return 2
  [ -n "$names" ]
}

# storage_find prints the folder below $2 the key opens: the cell's own, or its
# domain's. Only who wants a lost cell back is looked for in every folder: a
# new cell may have the storage and the key of one that runs, and must not take
# its folder over. Of several the one written to last counts, as a cell whose
# folder was changed left the old one behind. What it saw is in $1/seen.
storage_find() {
  local at=$1 base=$2 d last="" folder="" at_last rc folders=()
  : >"$at/seen"
  [ -z "${CELL_DOMAIN:-}" ] || folders=("$(own_backup_folder "$CELL_DOMAIN" "$CELL_BACKUP_PASSWORD")" "$CELL_DOMAIN")
  STORAGE_WAIT=180 storage_run "$at" lsf "target:$base" -R --dirs-only --max-depth $([ "${CELL_MOVE_IN:-}" = backups ] && echo 5 || echo 3) --exclude '/**/apps/*/*/**' |
    sed -nE 's|^(.+)/apps/cell-identity/$|\1|p' | grep -E '^[A-Za-z0-9._/-]+$' >"$at/seen" || true
  if [ "${CELL_MOVE_IN:-}" = backups ]; then
    while IFS= read -r d; do [[ " ${folders[*]} " == *" $d "* ]] || folders+=("$d"); done <"$at/seen"
  fi
  for d in "${folders[@]}"; do
    rc=0
    storage_opens "$at" "${base:+$base/}$d" || rc=$?
    case $rc in 0) ;; 1) continue ;; *) return "$rc" ;; esac
    at_last=$(STORAGE_WAIT=180 storage_run "$at" lsf "target:${base:+$base/}$d/apps/cell-identity/crypt" -R --files-only --format t | sort | tail -n 1) || at_last=""
    if [ -z "$folder" ] || [[ $at_last > $last ]]; then folder=$d last=$at_last; fi
  done
  [ -n "$folder" ] && echo "$folder"
}

# storage_open <file> signs in at the storage of the settings and writes into
# the file what the code of an emergency sheet says (recovery_open). It returns
# 3 when the key opens no cell there, so it is the storage of a new one, 1 when
# something named is wrong, and 4 when another try may help. $storage_wrong says
# why, or what else is there.
storage_open() {
  local kind at base="" folder="" conf="" root="" theirs="" rc=0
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
    # A terminal that closes is an end too.
    trap 'exit 129' HUP
    trap 'rm -rf "$at"' EXIT
    storage_tools "$at" || { echo "The program that reaches the storage could not be downloaded. Run the same command again."; exit 4; }
    PATH=$at:$PATH
    case $kind in s3) base=$CELL_BACKUP_S3_BUCKET ;; smb) base=$CELL_BACKUP_SMB_SHARE ;; esac
    conf=$(storage_conf "$kind") || { echo "The storage could not be prepared: rclone does not run here."; exit 1; }
    printf '%s\n' "$conf" | sed "s|= /ssh/|= $at/|" >"$at/rclone.conf"
    : >"$at/known_hosts"
    if [ "$kind" = sftp ]; then
      ssh-keyscan -T 15 -p "${CELL_BACKUP_SFTP_PORT:-22}" "$CELL_BACKUP_SFTP_HOST" 2>/dev/null | grep -v '^#' >"$at/known_hosts" ||
        { echo "No SFTP server answers at $CELL_BACKUP_SFTP_HOST, port ${CELL_BACKUP_SFTP_PORT:-22}. Check the address and the port: some providers have it on 23."; exit 4; }
      if [ -n "${CELL_BACKUP_SFTP_KEY:-}" ]; then
        printf '%s' "$CELL_BACKUP_SFTP_KEY" | base64 -d >"$at/key" 2>/dev/null && ssh-keygen -y -P '' -f "$at/key" >/dev/null 2>&1 ||
          { echo "This is no SSH key the cell can use alone. It needs the private key, and one without a password of its own."; exit 1; }
      fi
    fi
    # A login may reach the named folder alone, and a new one is not there yet.
    root=${base:+$base/}${CELL_BACKUP_PREFIX:-}
    storage_run "$at" lsf "target:$root" --max-depth 1 >/dev/null || rc=$?
    if [ "$rc" != 0 ] && { [ -z "${CELL_BACKUP_PREFIX:-}" ] || ! grep -qi "directory not found" "$at/why"; }; then
      storage_why "$at" || exit
      exit 1
    fi
    rc=0
    # What comes from an export, or has no key yet, is no lost cell.
    if [ "${CELL_MOVE_IN:-backups}" = backups ]; then
      if [ -n "${CELL_BACKUP_PREFIX:-}" ]; then
        if storage_opens "$at" "$root"; then folder=$CELL_BACKUP_PREFIX; else rc=$?; fi
      else
        folder=$(storage_find "$at" "$base") || rc=$?
      fi
      [ "$rc" != 2 ] || { storage_why "$at"; exit 4; }
      # Whoever wants the lost cell back gets no empty one because of a typing
      # mistake; a new cell takes a folder of its own beside the others (E-1784).
      if [ -z "$folder" ] && [ "${CELL_MOVE_IN:-}" = backups ]; then
        if [ -s "$at/seen" ] || { [ -n "${CELL_BACKUP_PREFIX:-}" ] && [ -n "$(storage_run "$at" lsf "target:$root/apps/cell-identity" --max-depth 1)" ]; }; then echo "There are backups, but this key does not open them. Copy the backup key again."
        else echo "There are no backups of a cell. Check the address and the user name, or look in another storage."; fi
        exit 1
      fi
    fi
    # Into the file, line by line, as the sheet's code has them.
    b64() { base64 -w0; }
    # A new cell makes its folder itself, as in S3 (bootstrap.sh).
    root=$base
    if [ -n "$folder" ]; then
      root=${base:+$base/}$folder
      # The lost cell's folder starts with its domain (own_backup_folder).
      theirs=$(domain_of "$(sed -E 's|.*/||; s/-[0-9a-f]{6}$//' <<<"$folder")")
      [ -n "${CELL_DOMAIN:-}" ] || CELL_DOMAIN=$theirs
    fi
    mkdir -p "$(dirname "$1")"
    {
      printf 'CELL_DOMAIN=%s\nCELL_BACKUP_PASSWORD=%s\n' "${CELL_DOMAIN:-}" "$CELL_BACKUP_PASSWORD"
      # Where the installer looks whether it is really lost.
      [ -z "$theirs" ] || printf 'CELL_LOST_DOMAIN=%s\n' "$theirs"
      printf 'CELL_TARGET_CONF=%s\n' "$(printf '%s' "$conf" | b64)"
      printf 'CELL_TARGET_ROOT=%s\n' "$(printf '%s' "$root" | b64)"
      printf 'CELL_TARGET_PREFIX=%s\n' "$(printf '%s' "$folder" | b64)"
      printf 'CELL_TARGET_HOST_KEYS=%s\n' "$(b64 <"$at/known_hosts")"
      printf 'CELL_TARGET_KEY=%s\n' "${CELL_BACKUP_SFTP_KEY:-}"
    } >"$1.new" && mv "$1.new" "$1" || { echo "This server's disk takes no file."; exit 1; }
    [ -n "$folder" ] || {
      [ ! -s "$at/seen" ] || echo "The storage holds backups of another cell. This one gets a folder of its own beside them."
      exit 3
    }
  )
}

# storage_look looks for a lost cell in the storage the settings name, before
# anything is installed. It leaves in $recovery what brings the cell back, with
# lost=1, or in $storage a new cell's own storage.
storage_look() {
  local kind found=0
  storage_named || return 0
  # An S3 bucket without a key is a new cell's.
  [ "$kind" != s3 ] || [ -n "${CELL_BACKUP_PASSWORD:-}" ] || [ "${CELL_MOVE_IN:-}" = backups ] || return 0
  if [ -n "$kept" ] || ! storage_unset; then
    # S3 goes on to bootstrap.sh, which has the operator change over to it.
    [ "$kind" = s3 ] || [ -f "$storage" ] || lines "This cell has its storage for backups already. Another one is set in the console, under Backups."
    return 0
  fi
  lines "Looking for backups in the storage."
  storage_open "$recovery" || found=$?
  case $found in
    0) lost=1 ;;
    3)
      [ -z "$storage_wrong" ] || lines "$storage_wrong"
      # An S3 bucket goes to bootstrap.sh as it was named.
      if [ "$kind" = s3 ]; then rm -f "$recovery"; else mv "$recovery" "$storage"; fi ;;
    *)
      [ -n "$storage_wrong" ] || exit 2
      # A new cell's bucket need not be there yet, nor answer now: the first
      # backup makes it.
      [ "$kind" != s3 ] || [ -n "${CELL_MOVE_IN:-}" ] || return 0
      [ "$found" != 4 ] || die "$storage_wrong"
      refuse "$storage_wrong" ;;
  esac
}

# storage_asks <file> asks whoever has no code where the backups are, and for the
# login and the key, until they open a cell there (storage_open). An answer that
# was wrong stands there again, to be corrected. It returns 1 when they go back.
storage_asks() {
  local file=$1 kind n="" v cols from=${rows:-0} answer domain
  rows=$from
  read -r _ cols <<<"$(ui_size)"
  # row <text> prints a line and counts what it takes on the screen.
  row() { ui '%s\n' "$1"; rows=$((rows + 1 + ($(ui_width "$1") - 1) / cols)); }
  # ask <label> <setting> [hidden] [optional] reads one answer into the setting.
  ask() {
    local as
    as="  $(ui_pad "$(told "$1")" 18)$ui_hue> $ui_off"
    while :; do
      if [ "${3:-}" = hidden ]; then
        read -rsp "$as" answer || exit 2
        # What was typed before stays when they only press Enter.
        [ -n "$answer" ] || answer=${!2:-}
        ui '%s\n' "$ui_dim$([ -z "$answer" ] || printf '••••••••')$ui_off"
        rows=$((rows + 1))
      else
        read -rep "$as" -i "${!2:-}" answer || exit 2
        rows=$((rows + 1 + (${#answer} + 22) / cols))
      fi
      answer=${answer#"${answer%%[![:space:]]*}"} answer=${answer%"${answer##*[![:space:]]}"}
      [ -z "$answer" ] && [ "${*: -1}" != optional ] || break
    done
    export "$2=$answer"
  }
  kinds() {
    row ""
    row "  $ui_bold$(told "Where are the backups?")$ui_off"
    row "  $ui_dim"1"$ui_off  $(told "Storage box or another SFTP server")"
    row "  $ui_dim"2"$ui_off  S3"
    row "  $ui_dim"3"$ui_off  $(told "Nextcloud or another WebDAV storage")"
    row "  $ui_dim"4"$ui_off  $(told "Network drive (SMB)")"
    row ""
  }
  kinds
  while :; do
    kind=""
    ask Number n optional
    # Enter goes back to the question about the domain.
    case $n in 1) kind=sftp ;; 2) kind=s3 ;; 3) kind=webdav ;; 4) kind=smb ;; "") break ;; *) n=""; continue ;; esac
    for v in "${!CELL_BACKUP_SFTP_@}" "${!CELL_BACKUP_S3_@}" "${!CELL_BACKUP_WEBDAV_@}" "${!CELL_BACKUP_SMB_@}"; do
      [[ $v == CELL_BACKUP_${kind^^}_* ]] || unset "$v"
    done
    case $kind in
      sftp)
        storage_at Server CELL_BACKUP_SFTP
        ask "User name" CELL_BACKUP_SFTP_USER
        ask Password CELL_BACKUP_SFTP_PASSWORD hidden optional
        # A key is a file: whoever has one knows where it lies.
        if [ -n "$CELL_BACKUP_SFTP_PASSWORD" ]; then unset CELL_BACKUP_SFTP_KEY_FILE CELL_BACKUP_SFTP_KEY
        else ask "SSH key (file)" CELL_BACKUP_SFTP_KEY_FILE; fi ;;
      s3)
        ask Address CELL_BACKUP_S3_ENDPOINT
        [[ $CELL_BACKUP_S3_ENDPOINT == *://* ]] || CELL_BACKUP_S3_ENDPOINT=https://$CELL_BACKUP_S3_ENDPOINT
        # Plain http works in the own network alone, which storage_ok sees to.
        [[ $CELL_BACKUP_S3_ENDPOINT != http://* ]] || export CELL_BACKUP_S3_PRIVATE_NETWORK=true
        ask Region CELL_BACKUP_S3_REGION optional
        ask Bucket CELL_BACKUP_S3_BUCKET
        ask "Access key" CELL_BACKUP_S3_ACCESS_KEY
        ask "Secret key" CELL_BACKUP_S3_SECRET_KEY hidden ;;
      webdav)
        ask Address CELL_BACKUP_WEBDAV_URL
        [[ $CELL_BACKUP_WEBDAV_URL == *://* ]] || CELL_BACKUP_WEBDAV_URL=https://$CELL_BACKUP_WEBDAV_URL
        ask "User name" CELL_BACKUP_WEBDAV_USER
        ask Password CELL_BACKUP_WEBDAV_PASSWORD hidden
        case $CELL_BACKUP_WEBDAV_URL in */remote.php/dav/*) export CELL_BACKUP_WEBDAV_VENDOR=nextcloud ;; esac ;;
      smb)
        storage_at Address CELL_BACKUP_SMB
        ask Share CELL_BACKUP_SMB_SHARE
        ask "User name" CELL_BACKUP_SMB_USER
        ask Password CELL_BACKUP_SMB_PASSWORD hidden ;;
    esac
    ask "Backup key" CELL_BACKUP_PASSWORD hidden
    row ""
    row "  $ui_dim$(told "Looking for backups in the storage.")$ui_off"
    # What the settings' check refuses is an answer to correct here.
    storage_wrong=$(refuse() { echo "$1"; exit 9; }; storage_ok "$kind") || :
    case $storage_wrong in
      CELL_BACKUP_SMB_HOST*) storage_wrong="A network drive has an address in your own network, such as 192.168.1.20." ;;
      CELL_*_HOST* | CELL_*_URL* | CELL_*_ENDPOINT*) storage_wrong="This is no address of a storage. Copy it again." ;;
      CELL_*_USER*) storage_wrong="This is no user name. Copy it again." ;;
      CELL_*_BUCKET* | CELL_*_SHARE*) storage_wrong="There is no such bucket or share. Copy its name again." ;;
      CELL_*) storage_wrong="The access key, the secret key or the region is not whole. Copy them again." ;;
    esac
    if [ -z "$storage_wrong" ] && CELL_MOVE_IN=backups storage_open "$file"; then
      # A folder of another name does not tell the domain.
      while grep -qx CELL_DOMAIN= "$file"; do
        ask Domain domain
        v=$(domain_of "$domain")
        [ -z "$v" ] || sed -i "s/^CELL_DOMAIN=\$/CELL_DOMAIN=$v/" "$file"
      done
      break
    fi
    # Enter keeps an answer, but not a password that was refused.
    case $storage_wrong in *"this login"*) unset CELL_BACKUP_SFTP_PASSWORD CELL_BACKUP_S3_SECRET_KEY CELL_BACKUP_WEBDAV_PASSWORD CELL_BACKUP_SMB_PASSWORD ;; *"this key does not open"*) unset CELL_BACKUP_PASSWORD ;; esac
    row ""
    while IFS= read -r v; do row "$v"; done <<<"  $(told "$storage_wrong" | ui_wrap)"
    row ""
  done
  if [ -n "$ui_tty" ] && [ "$rows" -lt "$(ui_size | cut -d' ' -f1)" ]; then
    ui '\033[%sA\r\033[J' "$((rows - from))"
    rows=$from
  fi
  [ -z "$kind" ] || return 0
  # Whoever goes back answers something else: a code brings a storage and a key
  # of its own.
  unset CELL_BACKUP_PASSWORD "${!CELL_BACKUP_SFTP_@}" "${!CELL_BACKUP_S3_@}" "${!CELL_BACKUP_WEBDAV_@}" "${!CELL_BACKUP_SMB_@}"
  return 1
}

# storage_at <label> <settings> asks for a server, with its port if it has one
# of its own, and leaves out what a browser or a program puts around it.
storage_at() {
  local host=$2_HOST port=$2_PORT at
  [ -z "${!port:-}" ] || export "$host=${!host}:${!port}"
  ask "$1" "$host"
  unset "$port"
  at=${!host#*://} at=${at#*@} at=${at%%/*}
  if [[ $at =~ ^([^:]+):([0-9]+)$ ]]; then at=${BASH_REMATCH[1]}; export "$port=${BASH_REMATCH[2]}"; fi
  export "$host=$at"
}
