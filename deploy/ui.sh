# Terminal output of the installer, sourced by lib.sh and node.sh (the join
# script carries a copy). ui_start sends all command output to a log and
# keeps the terminal for progress lines; without it (make cell-up), output
# goes to stdout as is.
#
#   phase "Sign-in"   a part of the way a person follows (E-1640): until the next
#                     one, a terminal shows its name on one line and the steps
#                     in it only as what goes on right now
#   step "Identity"   ends the step before (done, its time) and starts this one
#   progress "text"   what the current step does right now, after its time
#   note "text"       a line under the current step
#   above "text"      a line above the current step's, at once
#   step_end          ends the last step
#   die "text"        marks the step failed, prints the error and the log's end
#   refuse "text"     die, when the same run fails again until a person changes
#                     a setting or the machine: ends with 2 instead of 1
#
# A terminal set to German reads it all in German (words.sh); the log and the
# result stay as they are written here.
#   report <state>    writes the run for a program to CELL_RESULT_FILE (E-474)

# Errors go to stderr without the log: a die inside $(...) must not vanish.
if [ -n "${CELL_UI_LOG:-}" ]; then ui_fd=3 ui_efd=3; else ui_fd=1 ui_efd=2; fi
# ui_foreground: this script is the terminal's foreground job. Piped into
# sudo, it may run in the background of sudo's terminal, where the first
# touch of the terminal (stty in the ticker) stops it for good.
ui_foreground() {
  local pg tpg
  read -r pg tpg <<<"$(ps -o pgid=,tpgid= -p $$ 2>/dev/null)" || return 1
  [ -n "$tpg" ] && [ "$pg" = "$tpg" ]
}
if [ -t "$ui_fd" ] && [ -z "${NO_COLOR:-}" ] && [ "${TERM:-dumb}" != dumb ] && ui_foreground; then
  ui_tty=1 ui_dim=$'\033[2m' ui_bold=$'\033[1m' ui_ok=$'\033[32m' ui_err=$'\033[31m' ui_off=$'\033[0m' ui_cl=$'\r\033[K'
else
  ui_tty="" ui_dim="" ui_bold="" ui_ok="" ui_err="" ui_off="" ui_cl=""
fi
# speaks prints the language of whoever sits at the terminal, "de" or "en":
# ssh brings the one of their own computer along.
speaks() { case ${LC_ALL:-${LC_MESSAGES:-${LANG:-}}} in de | de[_.@-]*) echo de ;; *) echo en ;; esac; }
[ -n "${CELL_SPEAKS:-}" ] || if [ -n "$ui_tty" ]; then CELL_SPEAKS=$(speaks); else CELL_SPEAKS=en; fi
export CELL_SPEAKS
# The language is known: a new server rarely has the one ssh brought along, and
# every perl and bash would complain about that in the middle of the text.
[ -z "$ui_tty" ] || [ "$(uname)" != Linux ] || export LC_ALL=C.UTF-8
# told prints a text in that language, or as it is when nobody put it there.
# The words come from who has them beside it: a join script runs from /tmp,
# where a file of that name is anybody's.
told() {
  local said=""
  if [ "$CELL_SPEAKS" = de ] && declare -F german >/dev/null; then said=$(german "$1" 2>/dev/null) || said=""; fi
  printf '%s' "${said:-$1}"
}
# A failing command names itself in the log (errexit alone says nothing).
# Scripts run under ui_start catch PIPE too (a trap does not pass to a new
# shell; HUP, ignored, does).
if [ -n "${CELL_UI_LOG:-}" ]; then
  set -E
  trap 'ui_failed $?' ERR
  trap : PIPE
fi
# The current step, shared by install.sh and the scripts it runs:
# "<start> <label>", or "!" once die reported a failure.
# Its siblings (.notes, .cmd, .progress, .lock, .steps, .error) live with it
# in a private directory.
if [ -z "${CELL_STEP_FILE:-}" ]; then
  CELL_STEP_DIR=$(mktemp -d)
  CELL_STEP_FILE=$CELL_STEP_DIR/step
  : >"$CELL_STEP_FILE"
  : >"$CELL_STEP_FILE.phase"
  export CELL_STEP_DIR CELL_STEP_FILE
fi

# A terminal that went away (SSH dropped) fails no step: the run goes on
# into the log.
ui() { printf "$@" >&"$ui_fd" 2>/dev/null || true; }

ui_failed() {
  printf 'failed (exit %s): %s\n' "$1" "$BASH_COMMAND"
  # The first failure is the cause; the scripts around it fail after it.
  [ -s "$CELL_STEP_FILE.cmd" ] || printf '%s' "$BASH_COMMAND" >"$CELL_STEP_FILE.cmd"
}

# duration prints seconds as 9s or 4m 07s.
duration() {
  if [ "$1" -lt 60 ]; then printf '%ss' "$1"; else printf '%sm %02ds' $(($1 / 60)) $(($1 % 60)); fi
}

# On a terminal a ticker redraws the current step's line every second
# (spinner, time, progress); whoever writes that line holds this lock.
ui_locked() {
  if [ -n "${CELL_UI_TICK:-}" ]; then { flock 9; "$@"; } 9>>"$CELL_STEP_FILE.lock"; else "$@"; fi
}

# mark <sign> <label> <start> prints the line of a part that is over.
ui_mark() { ui '%s  %s %s %s%s%s\n' "$ui_cl" "$1" "$(ui_pad "$(told "$2")")" "$ui_dim" "$(duration $(($(date +%s) - $3)))" "$ui_off"; }
# ui_pad <text> [width] fills a label up to the column of what follows, the
# times when nothing else is said: printf counts bytes where the terminal's
# language is not set, and an umlaut has two.
ui_pad() { local n to=${2:-40}; n=$(ui_width "$1"); printf '%s%*s' "$1" "$((n < to ? to - n : 0))" ''; }
ui_width() { printf '%s' "$1" | LC_ALL=C tr -d '\200-\277' | LC_ALL=C wc -c | tr -d ' '; }

phase() {
  phase_end
  printf '%s %s\n' "$(date +%s)" "$*" >"$CELL_STEP_FILE.phase"
  # Before its first step it is there already.
  [ -z "$ui_tty" ] || ui_locked ui '%s  %s·%s %s' "$ui_cl" "$ui_dim" "$ui_off" "$(told "$*")"
}

phase_end() {
  step_end
  ui_locked ui_phase_end
}

ui_phase_end() {
  local start label
  read -r start label <"$CELL_STEP_FILE.phase" 2>/dev/null || return 0
  [ -n "$label" ] || return 0
  [ -z "$ui_tty" ] || ui_mark "$ui_ok✓$ui_off" "$label" "$start"
  ui_notes
  : >"$CELL_STEP_FILE.phase"
}

step_end() { ui_locked ui_step_end; }

ui_step_end() {
  local start label
  read -r start label 2>/dev/null <"$CELL_STEP_FILE" || return 0
  [ -n "$label" ] || return 0
  # Without a terminal the step's start line stands for it.
  [ -z "$ui_tty" ] || [ -s "$CELL_STEP_FILE.phase" ] || ui_mark "$ui_ok✓$ui_off" "$label" "$start"
  printf '%s %s\n' $(($(date +%s) - start)) "$label" >>"$CELL_STEP_FILE.steps"
  [ -n "$ui_tty" ] && [ -s "$CELL_STEP_FILE.phase" ] || ui_notes
  : >"$CELL_STEP_FILE"
  : >"$CELL_STEP_FILE.progress"
}

step() {
  step_end
  ui_locked ui_step "$@"
  report installing
}

ui_step() {
  printf '%s %s\n' "$(date +%s)" "$*" >"$CELL_STEP_FILE"
  [ -z "${CELL_UI_LOG:-}" ] || printf '\n==> %s\n' "$*"
  if [ -z "$ui_tty" ]; then ui '  - %s\n' "$*"
  elif [ ! -s "$CELL_STEP_FILE.phase" ]; then ui '%s  %s·%s %s' "$ui_cl" "$ui_dim" "$ui_off" "$(told "$*")"; fi
}

progress() {
  # Said over and over while something waits, it stands in the log once.
  [ -z "${CELL_UI_LOG:-}" ] || [ "$*" = "${ui_said:-}" ] || printf -- '--> %s\n' "$*"
  ui_said=$*
  [ -z "$ui_tty" ] || printf '%s' "$*" >"$CELL_STEP_FILE.progress"
}

# On a terminal a note waits below the step's line until the step ends.
note() {
  [ -z "${CELL_UI_LOG:-}" ] || printf '%s\n' "$*"
  if [ -n "$ui_tty" ]; then printf '%s\n' "$(told "$*" | fold -s -w "$(($(ui_text_width) - 2))")" >>"$CELL_STEP_FILE.notes"; else ui '    %s\n' "$*"; fi
}

above() {
  [ -z "${CELL_UI_LOG:-}" ] || printf '%s\n' "$*"
  ui_locked ui '%s  %s\n' "$ui_cl" "$(told "$*" | ui_wrap)"
}

ui_notes() {
  [ -s "$CELL_STEP_FILE.notes" ] || return 0
  sed "s/^/    $ui_dim/; s/\$/$ui_off/" "$CELL_STEP_FILE.notes" >&"$ui_fd" 2>/dev/null || true
  : >"$CELL_STEP_FILE.notes"
}

sum_of() { (sha256sum "$1" 2>/dev/null || shasum -a 256 "$1") | awk '{print $1}'; }

# web asks the internet, with curl's own options. A server that takes the call
# and then stays silent holds nothing up for good (E-1244): it is over without a
# connection after 20 seconds, or after a minute with less than 1 KB a second.
# A slow line has all the time it needs.
web() { curl -fsSL --connect-timeout 20 --speed-limit 1024 --speed-time 60 "$@"; }

# apt_update reads the lists of packages anew. On a new server the machine's own
# first updates may be reading them: apt-get waits for dpkg when told
# (DPkg::Lock::Timeout), but never for the lists, so this does, for 10 minutes.
apt_update() {
  local out waits='' end=$((SECONDS + 600))
  until out=$(LC_ALL=C apt-get update -q 2>&1); do
    if [[ $out != *"Unable to lock"* ]] || [ "$SECONDS" -ge "$end" ]; then
      printf '%s\n' "$out"
      return 1
    fi
    [ -n "$waits" ] || note "this machine is installing its own updates: waiting for them, 10 minutes at most"
    waits=1
    sleep 5
  done
  printf '%s\n' "$out"
}

# ahead <pattern> starts the downloads a later step fetches, while this one
# waits for something else (E-1120): those of downloads.sh with such an
# address, unless they are on the disk. A script this one runs finds them too.
ahead() {
  local name url _ f
  [ -n "${CELL_STEP_DIR:-}" ] || return 0
  while read -r name url _; do
    f=$CELL_STEP_DIR/ahead.$name
    [[ $name =~ ^[0-9a-f]{64}$ && $url =~ $1 ]] && [ ! -e "$f.pid" ] && [ ! -e "${CELL_DOWNLOADS:-/var/lib/cell/downloads}/$name" ] || continue
    (trap - ERR && web --retry 3 -o "$f" "$url") </dev/null >/dev/null 2>&1 &
    echo $! >"$f.pid"
  done < <("${CELL_DOWNLOADS_LIST:-$(dirname "${BASH_SOURCE[0]}")/downloads.sh}")
}

# fetch <url> <sha256> prints the file at url once it matches its pin in
# versions.env (E-65). Otherwise it prints nothing and fails: a pipe after
# it gets no part of a file that was changed or cut short. During an update
# the file is here already: get.sh had it before the release took its place,
# so that no outage in the middle stops it, or its way back (E-1052). One that
# came ahead and is not whole is downloaded again, now with its error.
fetch() {
  local f sum kept=${CELL_DOWNLOADS:-/var/lib/cell/downloads}/$2 came=${CELL_STEP_DIR:-}/ahead.$2
  if [ -e "$came.pid" ]; then
    while kill -0 "$(cat "$came.pid")" 2>/dev/null; do sleep 0.2; done
    rm -f "$came.pid"
  fi
  f=$(mktemp)
  if ! { mv "$came" "$f" 2>/dev/null && [ "$(sum_of "$f")" = "$2" ]; } &&
    ! { cp "$kept" "$f" 2>/dev/null && [ "$(sum_of "$f")" = "$2" ]; } && ! web --retry 3 -o "$f" "$1"; then
    rm -f "$f"
    die "could not download $1"
  fi
  sum=$(sum_of "$f")
  if [ "$sum" != "$2" ]; then
    rm -f "$f"
    die "$1 is not the pinned file (sha256 $sum, pinned $2): refusing it"
  fi
  if ! cat "$f"; then
    rm -f "$f"
    die "could not pass on $1 (disk full?)"
  fi
  rm -f "$f"
}

die() { ui_end 1 "$@"; }
refuse() { ui_end 2 "$@"; }

# ui_end <exit code> <text> reports the first failure, which is the cause.
ui_end() {
  local rc=$1
  shift
  ui_locked ui_die "$rc" "$@"
  [ -z "${CELL_UI_LOG:-}" ] || printf 'error: %s\n' "$*"
  exit "$rc"
}

ui_die() {
  local start label shown rc=$1 ui_fd=$ui_efd
  shift
  read -r start label 2>/dev/null <"$CELL_STEP_FILE" || label=""
  [ "$start" != "!" ] || return 0
  ui_failed_line "$label"
  shown=$(told "$*")
  # What a person has to do comes in their words; the text that went into the
  # log is there for whoever looks deeper.
  if [ -n "$ui_tty" ]; then ui '\n  %s\n' "$(printf '%s' "$shown" | ui_wrap)"; else ui '\n  error: %s\n' "$shown"; fi
  # A setting or the machine is wrong: no line of the log says more.
  [ "$rc" = 2 ] || ui_log_tail
  ui '\n'
  echo "!" >"$CELL_STEP_FILE"
  ui_error "$rc" "$label" "$*"
}

# ui_failed_line <step> marks where it stopped: the part of the way, and the
# step in it.
ui_failed_line() {
  local start part=""
  read -r start part <"$CELL_STEP_FILE.phase" 2>/dev/null || part=""
  [ -z "$part$1" ] || ui '%s  %s✗%s %s%s\n' "$ui_cl" "$ui_err" "$ui_off" "$(told "${part:-$1}")" "${part:+${1:+$ui_dim  $(told "$1")$ui_off}}"
  ui_notes
}

# ui_wrap breaks the lines of a text between words, as far as a person reads
# easily, and sets each off like the rest. An address or a command stays whole.
ui_wrap() { fold -s -w "$(ui_text_width)" | sed 's/ *$//; 2,$s/^/  /'; }
ui_text_width() {
  local cols
  cols=$({ stty size </dev/tty | awk '{print $2}'; } 2>/dev/null || true)
  [ "${cols:-0}" -gt 24 ] || cols=80
  echo $((cols - 4 < 76 ? cols - 4 : 76))
}

# ui_error <exit code> <step> <text> keeps the failure for report, and
# reports it.
ui_error() {
  printf '%s\n' "$@" >"$CELL_STEP_FILE.error"
  report failed
}

# json prints a text as a JSON string.
json() {
  TEXT=$1 perl -e '$_ = $ENV{TEXT}; s/[\x00-\x08\x0b-\x1f\x7f]//g; s/(["\\])/\\$1/g; s/\n/\\n/g; s/\t/\\t/g; print "\"$_\""'
}

# report <installing|ready|failed> writes the run as JSON to CELL_RESULT_FILE
# (root only, replaced as a whole) and sends it to CELL_RESULT_URL, so that a
# program follows an installation nobody watches (E-474). It holds no secret.
# A receiver that does not answer fails no step: the next report says it all
# again, and the last one is tried for a minute.
report() {
  [ -n "${CELL_RESULT_FILE:-}" ] || return 0
  local start="" seconds label text="" steps="" rc="" step="" now again=()
  now=$(date -u +%FT%TZ)
  while read -r seconds label; do
    steps+="${steps:+, }{\"name\": $(json "$label"), \"state\": \"done\", \"seconds\": $seconds}"
  done < <([ ! -f "$CELL_STEP_FILE.steps" ] || cat "$CELL_STEP_FILE.steps")
  read -r start label 2>/dev/null <"$CELL_STEP_FILE" || label=""
  if [ "$1" = failed ]; then
    { read -r rc; read -r step; text=$(cat); } <"$CELL_STEP_FILE.error"
    label=$step
  fi
  [ -z "$label" ] || steps+="${steps:+, }{\"name\": $(json "$label"), \"state\": \"$([ "$1" = failed ] && echo failed || echo running)\"}"
  (umask 077 && {
    printf '{\n  "state": "%s",\n  "release": %s,\n  "startedAt": "%s",\n  "updatedAt": "%s",\n' "$1" "$(json "${CELL_RELEASE:-}")" "${CELL_STARTED_AT:-$now}" "$now"
    [ -z "${CELL_DOMAIN:-}" ] || printf '  "domain": %s,\n  "console": %s,\n' "$(json "$CELL_DOMAIN")" "$(json "https://console.$CELL_DOMAIN")"
    [ "$1" != failed ] || printf '  "error": {"step": %s, "message": %s, "retry": %s},\n' "$(json "$step")" "$(json "$text")" "$([ "$rc" = 2 ] && echo false || echo true)"
    [ -z "${CELL_INVITED:-}" ] || printf '  "invite": %s,\n' "$CELL_INVITED"
    [ -z "${CELL_MOVED:-}" ] || printf '  "moveIn": %s,\n' "$CELL_MOVED"
    printf '  "steps": [%s]\n}\n' "$steps"
  } >"$CELL_RESULT_FILE.new") && mv "$CELL_RESULT_FILE.new" "$CELL_RESULT_FILE" || echo "could not write $CELL_RESULT_FILE"
  [ -n "${CELL_RESULT_URL:-}" ] || return 0
  [ "$1" = installing ] || again=(--retry 6 --retry-all-errors --retry-max-time 60)
  # The token goes through a pipe, never through the command line.
  curl -fsS -o /dev/null --max-time 10 ${again[@]+"${again[@]}"} -X POST -H 'Content-Type: application/json' \
    -H @<([ -z "${CELL_RESULT_TOKEN:-}" ] || printf 'Authorization: Bearer %s\n' "$CELL_RESULT_TOKEN") --data-binary @"$CELL_RESULT_FILE" "$CELL_RESULT_URL" ||
    echo "CELL_RESULT_URL did not take the report ($1)"
}

ui_log_tail() {
  [ -n "${CELL_UI_LOG:-}" ] && [ -s "$CELL_UI_LOG" ] || return 0
  ui '\n  %s%s%s\n' "$ui_dim" "$(told "Last lines of $CELL_UI_LOG:")" "$ui_off"
  tail -n 15 "$CELL_UI_LOG" | sed "s/^/    $ui_dim/; s/\$/$ui_off/" >&"$ui_fd" 2>/dev/null || true
}

# ui_start <log>: from here on, command output goes to the log (appended,
# root only) and the terminal shows only the lines above. A command that
# fails without die still ends in a failed step with the log's end.
ui_start() {
  [ -z "${CELL_UI_LOG:-}" ] || return 0
  mkdir -p "$(dirname "$1")"
  # Root's log, never someone's link, readable by root only.
  [ ! -L "$1" ] || die "$1 is a symbolic link: remove it and run again"
  (umask 077 && touch "$1")
  chmod 600 "$1"
  export CELL_UI_LOG=$1
  # A closed SSH session or output pipe does not stop the run halfway; the
  # log shows it. HUP is ignored (the commands running then get it too),
  # PIPE only caught, so a write of this shell fails instead of killing it
  # and the commands it runs keep the default.
  trap '' HUP
  trap : PIPE
  exec 3>&1 >>"$CELL_UI_LOG" 2>&1
  ui_fd=3 ui_efd=3
  printf '\n===== %s %s\n' "$(date -u +%FT%TZ)" "$0"
  set -E
  trap 'ui_failed $?' ERR
  trap ui_exit EXIT
  trap 'exit 130' INT
  if [ -n "$ui_tty" ] && command -v flock >/dev/null; then
    export CELL_UI_TICK=1
    (
      trap - ERR EXIT
      set +eE
      ui_tick "$$"
    ) </dev/null &
    ui_ticker=$!
  fi
}

# ui_tick <pid> redraws the current step's line ten times a second while <pid>
# runs, or the one of the part it belongs to.
ui_tick() {
  local frames=(⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏) i=0 cols=80 start label at part detail said="" was="" name="" now
  while kill -0 "$1" 2>/dev/null; do
    {
      flock 9
      if read -r start label 2>/dev/null <"$CELL_STEP_FILE" && [ -n "$label" ] && [ "$start" != "!" ]; then
        read -r at part 2>/dev/null <"$CELL_STEP_FILE.phase" || part=""
        read -r detail 2>/dev/null <"$CELL_STEP_FILE.progress" || detail=${detail:-}
        [ -s "$CELL_STEP_FILE.progress" ] || detail=""
        if [ -n "$part" ]; then detail=${detail:-$label} label=$part start=$at; fi
        # Said anew only when it is another one.
        if [ "$label|$detail" != "$was" ]; then
          was="$label|$detail" name=$(told "$label") said=${detail:+$(told "$detail")}
        fi
        printf -v now '%(%s)T' -1
        if [ $((i % 20)) = 0 ]; then
          cols=$({ stty size </dev/tty | awk '{print $2}'; } 2>/dev/null || true)
          [ "${cols:-0}" -gt 0 ] || cols=80
        fi
        ui_tick_line "$cols" "${frames[i % 10]}" "$name" "$(duration $((now - start)))" "$said"
      fi
    } 9>>"$CELL_STEP_FILE.lock"
    i=$((i + 1))
    sleep 0.15
  done
}

# ui_tick_line <cols> <frame> <label> <time> <detail> prints
# "  <frame> <label, padded to 40> <time>  <detail>" in at most cols - 1
# characters: a wrapped line could not be redrawn. The detail goes first,
# then the label's end.
ui_tick_line() {
  { local LC_ALL=C.UTF-8; } 2>/dev/null # letters, not bytes
  local cols=$1 frame=$2 label=$3 time=$4 detail=$5 width room
  width=$((${#label} > 40 ? ${#label} : 40))
  room=$((cols - 1 - 4 - width - 1 - ${#time} - 2))
  if [ "$room" -lt 8 ]; then
    detail=""
  elif [ "${#detail}" -gt "$room" ]; then
    detail="${detail:0:room-1}…"
  fi
  room=$((cols - 1 - 4 - 1 - ${#time}))
  [ "$room" -ge 1 ] || room=1
  [ "${#label}" -le "$room" ] || label=${label:0:room}
  width=$((room < 40 ? room : 40))
  ui '%s  %s%s%s %s%*s %s%s%s%s' "$ui_cl" "$ui_dim" "$frame" "$ui_off" "$label" "$((${#label} < width ? width - ${#label} : 0))" '' "$ui_dim" "$time" "${detail:+  $detail}" "$ui_off"
}

ui_exit() {
  local rc=$? start label
  if [ -n "${ui_ticker:-}" ]; then
    kill "$ui_ticker" 2>/dev/null || true
    wait "$ui_ticker" 2>/dev/null || true
  fi
  if [ "$rc" -ne 0 ]; then
    read -r start label 2>/dev/null <"$CELL_STEP_FILE" || label=""
    if [ "$start" != "!" ]; then
      # Only refuse says that another run cannot help.
      [ "$rc" -ne 2 ] || rc=1
      ui_failed_line "$label"
      # Ctrl-C or a stop, not what the system killed, such as for its memory.
      if [ "$rc" != 130 ] && [ "$rc" != 143 ]; then
        ui '\n  %s\n    %s\n' "$([ -n "$ui_tty" ] || printf 'error: ')$(told "This command failed (exit $rc):")" "$(cut -c1-160 "$CELL_STEP_FILE.cmd" 2>/dev/null)"
        ui_log_tail
        ui '\n  %s\n\n' "$(told "Run the same command again: it goes on where it stopped." | ui_wrap)"
      else
        ui '\n  %s\n\n' "$(told "Stopped. Run the same command again to go on from here." | ui_wrap)"
      fi
      ui_error "$rc" "$label" "this command failed: $(cut -c1-160 "$CELL_STEP_FILE.cmd" 2>/dev/null)
$(grep -v '^failed (exit' "$CELL_UI_LOG" 2>/dev/null | tail -n 3)"
    fi
  fi
  if [ -n "${CELL_STEP_DIR:-}" ]; then rm -rf "$CELL_STEP_DIR"; else rm -f "$CELL_STEP_FILE" "$CELL_STEP_FILE".*; fi
  exit "$rc"
}
