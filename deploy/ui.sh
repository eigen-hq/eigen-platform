# Terminal output of the installer, sourced by lib.sh and node.sh (the join
# script carries a copy). ui_start sends all command output to a log and
# keeps the terminal for progress lines; without it (make cell-up), output
# goes to stdout as is.
#
#   plan "Sign-in" 70 "why" ...   what is ahead (E-1872): the parts of the way,
#                     about how many seconds each takes, and what it is for; a
#                     terminal then shows all of them with a bar and the time left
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
  ui_tty=1 ui_dim=$'\033[2m' ui_bold=$'\033[1m' ui_ok=$'\033[32m' ui_err=$'\033[31m' ui_off=$'\033[0m'
  # The console's blue, readable on a dark and a light terminal.
  case $TERM in *256color* | *-direct | xterm-kitty | xterm-ghostty | alacritty | foot*) ui_hue=$'\033[38;5;69m' ;; *) ui_hue=$'\033[34m' ;; esac
else
  ui_tty="" ui_dim="" ui_bold="" ui_ok="" ui_err="" ui_off="" ui_hue=""
fi
# The screen a hoster shows in the browser is often Linux' own console: its font
# has neither check marks nor braille.
ui_yes=✓ ui_no=✗ ui_frames=(⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏) ui_full=━ ui_rest=━ ui_thin=╌
[ -z "$ui_tty" ] || [ "$TERM" != linux ] || ui_yes=+ ui_no=x ui_frames=('|' / - '\') ui_full='#' ui_rest=- ui_thin=-
# A terminal that goes away in the middle takes the lines with it, not what
# watch.sh shows whoever comes back: the scripts still write that down.
[ -z "$ui_tty" ] || export CELL_UI_WATCHED=1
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
# Its siblings (.notes, .cmd, .plan, .drawn, .lock, .steps, .error and more) live with it
# in a private directory.
if [ -z "${CELL_STEP_FILE:-}" ]; then
  # Root's in /run, where nobody else can make a folder of the same name later:
  # another window reads it as root (watch.sh).
  if [ "$(id -u)" = 0 ] && [ -w /run ]; then CELL_STEP_DIR=$(mktemp -d /run/cell-step.XXXXXX); else CELL_STEP_DIR=$(mktemp -d); fi
  CELL_STEP_FILE=$CELL_STEP_DIR/step
  : >"$CELL_STEP_FILE"
  : >"$CELL_STEP_FILE.phase"
  export CELL_STEP_DIR CELL_STEP_FILE
fi

# What this terminal shows now; whoever only watches has one of their own.
ui_drawn=${ui_drawn:-$CELL_STEP_FILE.drawn}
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

# ui_took says how long something took, and nothing for what was there at once.
ui_took() { [ "$1" -lt 1 ] || duration "$1"; }

# On a terminal a ticker redraws the current step's line every second
# (spinner, time, progress); whoever writes that line holds this lock.
ui_locked() {
  if [ -n "${CELL_UI_TICK:-}" ]; then { flock 9; "$@"; } 9>>"$CELL_STEP_FILE.lock"; else "$@"; fi
}

# What moves stands at the bottom, over one or more lines (ui_draw); what is
# said for good goes above it. ui_said <text> prints such lines: it takes the
# moving ones away, and puts them back below, in one go, so that nothing flickers.
ui_say() {
  if [ -z "$ui_tty" ]; then ui '%s\n' "$1"; return 0; fi
  local all breaks=${1//[!$'\n']/}
  ui_spoken=$((${ui_spoken:-0} + ${#breaks} + 1))
  all=$(ui_away; printf '%s\n.' "$1")
  : >"$ui_drawn"
  all=${all%.}$(ui_draw)
  ui '\033[?2026h%s\033[?2026l' "$all"
}
# ui_unsay <lines> <columns> takes back the last lines ui_say printed, when the
# window still is as wide as it was then.
ui_unsay() {
  local rows cols
  read -r rows cols <<<"$(ui_size)"
  [ -n "$ui_tty" ] && [ "$cols" = "$2" ] && [ $(($1 + 12)) -lt "$rows" ] || return 0
  ui '%s\033[%sA\033[J' "$(ui_home)" "$1"
  : >"$ui_drawn"
}
# ui_home prints what leads back to where the moving lines begin, ui_away what
# takes them off the screen. In a window made narrower since, each may stand on
# more lines than one.
ui_home() {
  local cols=80 n=0 w
  [ -s "$ui_drawn" ] || { printf '\r'; return 0; }
  if [ -n "${ui_cols:-}" ]; then cols=$ui_cols; else read -r _ cols <<<"$(ui_size)"; fi
  while read -r w; do n=$((n + (w > cols ? (w + cols - 1) / cols : 1))); done <"$ui_drawn"
  [ "$n" -le 1 ] || printf '\033[%sA' $((n - 1))
  printf '\r'
}
ui_away() { ui_home; printf '\033[J'; }
# ui_size prints the terminal's rows and columns.
ui_size() {
  local rows cols
  read -r rows cols <<<"$({ stty size </dev/tty; } 2>/dev/null || true)"
  [ "${rows:-0}" -gt 0 ] || rows=24
  [ "${cols:-0}" -gt 0 ] || cols=80
  echo "$rows $cols"
}

# ui_mark <sign> <label> <start> prints the line of a part that is over.
ui_mark() { ui_say "  $1  $(ui_pad "$(told "$2")") $ui_dim$(ui_took $(($(date +%s) - $3)))$ui_off"; }
# ui_fact <name> <text> prints what is settled already, in the same columns.
ui_fact() {
  local cols room
  read -r _ cols <<<"$(ui_size)"
  room=$((cols - 7 - $(ui_width "$2")))
  ui_say "  $ui_ok$ui_yes$ui_off  $(ui_pad "$(told "$1")" $((room < 30 ? room : 30))) $2"
}
# ui_pad <text> [width] fills a label up to the column of what follows, the
# times when nothing else is said: printf counts bytes where the terminal's
# language is not set, and an umlaut has two.
ui_pad() { local n to=${2:-30}; n=$(ui_width "$1"); printf '%s%*s' "$1" "$((n < to ? to - n : 0))" ''; }
ui_width() { printf '%s' "$1" | LC_ALL=C tr -d '\200-\277' | LC_ALL=C wc -c | tr -d ' '; }

# plan <part> <seconds> <what for> ... The seconds are those of a new cell on a
# rented server (first-test writes them down); how fast this one is shows on the
# way. 0 for all: nobody knows, so no time is named. The words are put into the
# reader's language once.
plan() {
  [ -n "$ui_tty" ] || return 0
  : >"$CELL_STEP_FILE.plan"
  while [ "$#" -ge 3 ]; do
    printf '%s\t%s\t%s\t%s\n' "$2" "$1" "$(told "$1")" "$(told "$3")" >>"$CELL_STEP_FILE.plan"
    shift 3
  done
  printf '%s\n' "$(date +%s)" "$(told "about {} min left")" "$(told "almost done")" \
    "$(told "You can close this window, it goes on. The same command brings you back.")" >"$CELL_STEP_FILE.began"
}

phase() {
  phase_end
  [ -z "${CELL_UI_WATCHED:-}" ] || printf '%s\n' "$(told "$*")" >"$CELL_STEP_FILE.part"
  printf '%s %s\n' "$(date +%s)" "$*" >"$CELL_STEP_FILE.phase"
}

phase_end() {
  step_end
  ui_locked ui_phase_end
}

ui_phase_end() {
  local start label
  read -r start label <"$CELL_STEP_FILE.phase" 2>/dev/null || return 0
  [ -n "$label" ] || return 0
  # Over before its line is written: what moves below is what comes next.
  : >"$CELL_STEP_FILE.phase"
  [ -z "${CELL_UI_WATCHED:-}" ] || printf '%s|%s|%s\n' "$label" "$(told "$label")" "$(ui_took $(($(date +%s) - start)))" >>"$CELL_STEP_FILE.over"
  [ -z "$ui_tty" ] || ui_mark "$ui_ok$ui_yes$ui_off" "$label" "$start"
  ui_notes
}

step_end() { ui_locked ui_step_end; }

ui_step_end() {
  local start label
  read -r start label 2>/dev/null <"$CELL_STEP_FILE" || return 0
  [ -n "$label" ] || return 0
  # Without a terminal the step's start line stands for it.
  printf '%s %s\n' $(($(date +%s) - start)) "$label" >>"$CELL_STEP_FILE.steps"
  : >"$CELL_STEP_FILE"
  : >"$CELL_STEP_FILE.now"
  [ -z "$ui_tty" ] || [ -s "$CELL_STEP_FILE.phase" ] || ui_mark "$ui_ok$ui_yes$ui_off" "$label" "$start"
  [ -n "$ui_tty" ] && [ -s "$CELL_STEP_FILE.phase" ] || ui_notes
}

step() {
  step_end
  ui_locked ui_step "$@"
  report installing
}

ui_step() {
  [ -z "${CELL_UI_WATCHED:-}" ] || printf '%s\n' "$(told "$*")" >"$CELL_STEP_FILE.name"
  ui_said=""
  printf '%s %s\n' "$(date +%s)" "$*" >"$CELL_STEP_FILE"
  [ -z "${CELL_UI_LOG:-}" ] || printf '\n==> %s\n' "$*"
  [ -n "$ui_tty" ] || ui '  - %s\n' "$*"
}

progress() {
  # Said over and over while something waits, it stands in the log once.
  [ -z "${CELL_UI_LOG:-}" ] || [ "$*" = "${ui_said:-}" ] || printf -- '--> %s\n' "$*"
  [ -z "${CELL_UI_WATCHED:-}" ] || [ "$*" = "${ui_said:-}" ] || printf '%s\n' "$(told "$*")" >"$CELL_STEP_FILE.now"
  ui_said=$*
}

# On a terminal a note waits below the step's line until the step ends.
note() {
  [ -z "${CELL_UI_LOG:-}" ] || printf '%s\n' "$*"
  if [ -n "$ui_tty" ]; then printf '%s\n' "$(told "$*" | fold -s -w "$(($(ui_text_width) - 2))")" >>"$CELL_STEP_FILE.notes"; else ui '    %s\n' "$*"; fi
}

above() {
  [ -z "${CELL_UI_LOG:-}" ] || printf '%s\n' "$*"
  ui_locked ui_say "  $(told "$*" | ui_wrap)"
}

ui_notes() {
  [ -s "$CELL_STEP_FILE.notes" ] || return 0
  ui_say "$(sed "s/^/     $ui_dim/; s/\$/$ui_off/" "$CELL_STEP_FILE.notes")"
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
  # A setting or the machine is wrong: no line of the log says more. A person
  # has the reason already, and where the rest stands.
  if [ -n "$ui_tty" ]; then [ -z "${CELL_UI_LOG:-}" ] || ui '\n  %s' "$(ui_row Details "$CELL_UI_LOG")"
  elif [ "$rc" != 2 ]; then ui_log_tail; fi
  ui_help
  ui '\n'
  echo "!" >"$CELL_STEP_FILE"
  ui_error "$rc" "$label" "$*"
}

# ui_failed_line <step> marks where it stopped: the part of the way, and the
# step in it.
ui_failed_line() {
  local start part=""
  read -r start part <"$CELL_STEP_FILE.phase" 2>/dev/null || part=""
  # Nothing moves any more, and what was ahead does not come.
  rm -f "$CELL_STEP_FILE.plan"
  : >"$CELL_STEP_FILE"
  : >"$CELL_STEP_FILE.phase"
  if [ -n "$part$1" ]; then ui_say "  $ui_err$ui_no$ui_off  $ui_bold$(told "${part:-$1}")$ui_off${part:+${1:+$ui_dim  $(told "$1")$ui_off}}"
  elif [ -n "$ui_tty" ]; then ui '%s' "$(ui_away)"; fi
  ui_notes
}

# ui_help names where the messages are explained, in the reader's language.
ui_help() {
  [ -n "$ui_tty" ] || return 0
  ui '\n  %s\n' "$(ui_row Help "$(ui_link "https://get.eigen-platform.com/docs$([ "$CELL_SPEAKS" != de ] || echo /de)/setup/trouble/")")"
}
# ui_row <name> <text> is a line of facts, ui_link an address one can click even
# where it breaks over two lines.
ui_row() { printf '%s%s%s%s' "$ui_dim" "$(ui_pad "$(told "$1")" 12)" "$ui_off" "$2"; }
ui_link() {
  if [ -z "$ui_tty" ] || [ "${TERM:-}" = linux ]; then printf '%s' "$1"
  else printf '\033]8;;%s\033\%s%s%s\033]8;;\033\' "$1" "$ui_hue" "$1" "$ui_off"; fi
}

# ui_head <what this run does> <version> opens it: the mark of the console, the
# name and what happens.
ui_head() {
  local mark=("█████   " "▄▄▄▄▄ ██" "▀▀▀▀▀ ██" "  ██████") text=("" "${ui_bold}Eigen$ui_off $ui_dim$2$ui_off" "$1" "") i
  if [ -z "$ui_tty" ]; then ui '\n  %s  %s\n\n' "$1" "$2"; return; fi
  # Over SSH the line that says so stands above it (get.sh).
  [ "$({ stty size </dev/tty | cut -d' ' -f1; } 2>/dev/null || echo 24)" -ge 16 ] || { ui '\n  %s%s  %s%s\n\n' "$ui_bold$1$ui_off" "$ui_dim" "$2" "$ui_off"; return; }
  ui '\n'
  for i in 0 1 2 3; do ui '  %s%s%s   %s\n' "$ui_hue" "${mark[i]}" "$ui_off" "${text[i]}"; done
  ui '\n'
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
    [ "$1" != failed ] || printf '  "error": %s,\n  "step": %s,\n  "retry": %s,\n' "$(json "$text")" "$(json "$step")" "$([ "$rc" = 2 ] && echo false || echo true)"
    [ -z "${CELL_INVITED:-}" ] || printf '  "invite": %s,\n' "$CELL_INVITED"
    [ -z "${CELL_MOVED:-}" ] || printf '  "moveIn": %s,\n' "$CELL_MOVED"
    printf '  "steps": [%s]\n}\n' "$steps"
  } >"$CELL_RESULT_FILE.new") && mv "$CELL_RESULT_FILE.new" "$CELL_RESULT_FILE" || echo "could not write $CELL_RESULT_FILE"
  ui_json "$CELL_RESULT_FILE"
  [ -n "${CELL_RESULT_URL:-}" ] || return 0
  [ "$1" = installing ] || again=(--retry 6 --retry-all-errors --retry-max-time 60)
  # The token goes through a pipe, never through the command line.
  curl -fsS -o /dev/null --max-time 10 ${again[@]+"${again[@]}"} -X POST -H 'Content-Type: application/json' \
    -H @<([ -z "${CELL_RESULT_TOKEN:-}" ] || printf 'Authorization: Bearer %s\n' "$CELL_RESULT_TOKEN") --data-binary @"$CELL_RESULT_FILE" "$CELL_RESULT_URL" ||
    echo "CELL_RESULT_URL did not take the report ($1)"
}

# ui_json <file> says the run in it to a program that asked with --json (get.sh):
# one line, at the end with the link to the first account, which stands nowhere
# else that is kept (first_link).
ui_json_link=""
ui_json() {
  [ -n "${CELL_JSON:-}" ] || return 0
  { printf '{%s' "${ui_json_link:+"\"link\": $(json "$ui_json_link"), "}"; tr -d '\n' <"$1" | sed 's/^{ *//'; echo; } >&"$CELL_JSON" 2>/dev/null || true
}

ui_log_tail() {
  [ -n "${CELL_UI_LOG:-}" ] && [ -s "$CELL_UI_LOG" ] || return 0
  ui '\n  %s%s%s\n' "$ui_dim" "$([ -n "$ui_tty" ] && printf 'Details     %s' "$CELL_UI_LOG" || printf 'Last lines of %s:' "$CELL_UI_LOG")" "$ui_off"
  tail -n "$([ -n "$ui_tty" ] && echo 6 || echo 15)" "$CELL_UI_LOG" | cut -c1-"$(ui_text_width)" | sed "s/^/    $ui_dim/; s/\$/$ui_off/" >&"$ui_fd" 2>/dev/null || true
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
  ui_open
  exec >>"$CELL_UI_LOG" 2>&1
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
    ui '\033[?25l'
    [ "$TERM" = linux ] || ui '\033[22;2t'
  fi
}

# ui_open makes fd 3 the terminal, or what stands for it. A line that broke takes
# nothing any more, and nobody says so for a quarter of an hour (SSH), or ever
# (sudo-rs, whose own terminal lies between): a write that waits for it would
# hold up the whole installation. So the terminal is opened once more, and what
# it does not take is lost. watch.sh shows it to whoever comes back.
ui_open() {
  if [ -n "$ui_tty" ] && { exec 3>/proc/self/fd/1; } 2>/dev/null &&
    perl -MFcntl -e 'fcntl(STDOUT, F_SETFL, O_WRONLY | O_NONBLOCK) or exit 1' >&3; then return 0; fi
  exec 3>&1
}
# ui_calm waits, 10 seconds at most, until the terminal took what it has: before
# lines that must not get lost.
ui_calm() { [ -z "$ui_tty" ] || perl -e 'my $w = ""; vec($w, 1, 1) = 1; select(undef, $w, undef, 10)' >&"$ui_fd" || true; }

# ui_tick <pid> redraws what moves while <pid> runs.
ui_tick() {
  local i=0 shown="" pct
  while kill -0 "$1" 2>/dev/null; do
    {
      flock 9
      [ $((i % 8)) != 0 ] || read -r ui_rows ui_cols <<<"$(ui_size)"
      ui_redraw "$i"
    } 9>>"$CELL_STEP_FILE.lock"
    # How far it is stands on the tab too, for whoever looks elsewhere meanwhile.
    pct=""
    read -r pct 2>/dev/null <"$ui_drawn.pct" || true
    if [ "$pct" != "$shown" ] && [ "$TERM" != linux ]; then ui '\033]2;Eigen %s %%\007' "$pct"; fi
    shown=$pct
    i=$((i + 1))
    sleep 0.12
  done
}

# ui_link_wait <name> <server> draws the way from a name to the server while it
# does not lead there yet, ui_link_there closes it for a moment.
ui_link_wait() { [ -z "$ui_tty" ] || printf '%s\n' "$1" "$2" "$([ -n "${3:-}" ] || told "? for help")" >"$CELL_STEP_FILE.link"; }
ui_link_there() {
  [ -n "$ui_tty" ] || return 0
  echo there >>"$CELL_STEP_FILE.link"
  [ -z "${CELL_UI_TICK:-}" ] || sleep 0.9
  rm -f "$CELL_STEP_FILE.link"
}
# ui_link_line <frame> <columns> prints it: a light runs along until it is there.
ui_link_line() {
  local from to help there="" k line="" n=16 at=$(($1 % 22))
  { read -r from; read -r to; read -r help; read -r there; } <"$CELL_STEP_FILE.link" || true
  [ $((${#from} + ${#to} + n + 8)) -lt "$2" ] || n=$(($2 - ${#from} - ${#to} - 8))
  [ "$n" -ge 4 ] || return 0
  if [ -n "$there" ]; then
    for ((k = 0; k < n; k++)); do line+=$ui_full; done
    printf '  %s%s  %s  %s%s' "$ui_ok" "$from" "$line" "$to" "$ui_off"
    return
  fi
  for ((k = 0; k < n; k++)); do
    if [ "$k" -le "$at" ] && [ "$k" -gt $((at - 4)) ]; then line+=$ui_hue$ui_full$ui_off; else line+=$ui_dim$ui_thin$ui_off; fi
  done
  printf '  %s  %s  %s\n%s\n%s\n' "$from" "$line" "$to" "" "$help"
}

# ui_redraw <frame> puts what moves where it stood before.
ui_redraw() {
  local all had=""
  [ ! -s "$ui_drawn" ] || had=1
  all=$(ui_home; ui_draw "$1")
  [ -z "$had" ] && [ ! -s "$ui_drawn" ] || ui '\033[?2026h%s\033[J\033[?2026l' "$all"
}

# ui_draw [frame] prints what moves, and notes how wide each line is (ui_home):
# the part that runs with the step in it, what it is for, the parts ahead, how
# far it all is. A low or narrow window shows only the first. It runs many
# times a second, so it reads files and starts no program.
ui_draw() {
  local at="" part="" start="" step="" name="" now="" over="" line w en said why="" i=${1:-0} rows=${ui_rows:-} cols=${ui_cols:-} \
    clock t=0 sum=0 did=0 mine=0 count=0 gone=0 began="" speed=100 want pct left about="" almost="" stay="" text n lines=() ahead=() link=()
  : >"$ui_drawn"
  [ -n "$cols" ] || read -r rows cols <<<"$(ui_size)"
  { read -r at part <"$CELL_STEP_FILE.phase"; } 2>/dev/null || true
  { read -r start step <"$CELL_STEP_FILE"; } 2>/dev/null || true
  { read -r name <"$CELL_STEP_FILE.name"; } 2>/dev/null || true
  { read -r now <"$CELL_STEP_FILE.now"; } 2>/dev/null || true
  [ "$start" != "!" ] || return 0
  printf -v clock '%(%s)T' -1
  if [ -n "$part" ]; then
    [ -n "$step" ] || name=""
    now=${now:-$name}
    { read -r name <"$CELL_STEP_FILE.part"; } 2>/dev/null || name=$part
  else at=$start; fi
  if [ -s "$CELL_STEP_FILE.plan" ]; then
    [ ! -s "$CELL_STEP_FILE.over" ] || while read -r line; do over+="|$line|"; done <"$CELL_STEP_FILE.over"
    { read -r began; read -r about; read -r almost; read -r stay; } <"$CELL_STEP_FILE.began" || true
    while IFS=$'\t' read -r w en said line; do
      [[ $w =~ ^[0-9]+$ ]] || continue
      count=$((count + 1)) sum=$((sum + w))
      if [[ $over == *"|$en|"* ]]; then did=$((did + w)) gone=$((gone + 1))
      elif [ "$en" = "$part" ]; then mine=$w why=$line
      else ahead+=("$said"); fi
    done <"$CELL_STEP_FILE.plan"
    [ -n "$part" ] || [ "${#ahead[@]}" -gt 0 ] || return 0
  elif [ -z "$part$step" ]; then return 0; fi
  [ ! -s "$CELL_STEP_FILE.link" ] || mapfile -t link < <(ui_link_line "$i" "$cols")
  [ "${#link[@]}" = 0 ] || lines+=("${link[0]}" "")
  if [ -n "$part$step" ]; then
    t=$((clock - at))
    lines+=("$(ui_tick_line "$cols" "${ui_frames[i % ${#ui_frames[@]}]}" "$name" "$(duration "$t")" "$now")")
  fi
  [ -z "${link[2]:-}" ] || lines+=("" "  $ui_dim${link[2]}$ui_off")
  if [ "$count" -gt 0 ] && [ "$rows" -ge $((${#ahead[@]} + 9)) ] && [ "$cols" -ge 50 ]; then
    [ -z "$why" ] || [ "$(ui_plain "$why")" -gt $((cols - 6)) ] || lines+=("     $ui_dim$why$ui_off")
    for said in "${ahead[@]}"; do lines+=("  $ui_dim·  $said$ui_off"); done
    # How far: by the seconds each part takes, at the pace of this server.
    if [ "$sum" -gt 0 ]; then
      [ "$did" -lt 10 ] || speed=$(((clock - began - t) * 100 / did))
      speed=$((speed < 50 ? 50 : speed > 500 ? 500 : speed))
      want=$((mine * speed / 100 + 1))
      n=$((t * 100 / want < 95 ? t * 100 / want : 95))
      pct=$(((did * 100 + mine * n) / sum))
      left=$(((sum - did) * speed / 100 - want * n / 100))
      if [ "$t" -gt $((want * 2 + 30)) ]; then text="" # slower than anyone could tell
      elif [ "$left" -ge 60 ]; then text=${about/\{\}/$(((left + 30) / 60))}
      else text=$almost; fi
    else pct=$((gone * 100 / count)) text=""; fi
    printf '%s\n' "$pct" >"$ui_drawn.pct"
    n=$((cols - 34 < 40 ? cols - 34 : 40)) line="" w=0
    for ((at = 0; at < n; at++)); do
      if [ $((at * 100)) -lt $((n * pct)) ]; then line+=$ui_full
      else
        [ "$w" = 1 ] || line+=$ui_off$ui_dim
        w=1 line+=$ui_rest
      fi
    done
    lines+=("" "  $ui_hue$line$ui_off  $pct %${text:+  $ui_dim$text$ui_off}")
    [ -z "$stay" ] || [ "$(ui_plain "$stay")" -gt $((cols - 3)) ] || lines+=("" "  $ui_dim$stay$ui_off")
  fi
  for ((n = 0; n < ${#lines[@]}; n++)); do
    [ "$n" = 0 ] || printf '\n'
    printf '%s\033[K' "${lines[n]}"
    ui_plain "${lines[n]}" >>"$ui_drawn"
  done
  printf '\033[J'
}
# ui_plain prints how many letters a line has, without its colors.
ui_plain() {
  { local LC_ALL=C.UTF-8; } 2>/dev/null
  local s=$1 esc=$'\033['
  while [[ $s == *"$esc"*m* ]]; do s=${s%%"$esc"*}$(s=${s#*"$esc"}; printf '%s' "${s#*m}"); done
  echo "${#s}"
}

# ui_tick_line <cols> <frame> <label> <time> <detail> prints
# "  <frame>  <label, padded to 30> <time>  <detail>" in at most cols - 1
# characters: a wrapped line could not be redrawn. The detail goes first,
# then the label's end.
ui_tick_line() {
  { local LC_ALL=C.UTF-8; } 2>/dev/null # letters, not bytes
  local cols=$1 frame=$2 label=$3 time=$4 detail=$5 width room
  width=$((${#label} > 30 ? ${#label} : 30))
  room=$((cols - 1 - 5 - width - 1 - ${#time} - 2))
  if [ "$room" -lt 8 ]; then
    detail=""
  elif [ "${#detail}" -gt "$room" ]; then
    detail="${detail:0:room-1}…"
  fi
  room=$((cols - 1 - 5 - 1 - ${#time}))
  [ "$room" -ge 1 ] || room=1
  [ "${#label}" -le "$room" ] || label=${label:0:room}
  width=$((room < 30 ? room : 30))
  printf '  %s%s%s  %s%*s %s%s%s%s' "$ui_hue" "$frame" "$ui_off" "$label" "$((${#label} < width ? width - ${#label} : 0))" '' "$ui_dim" "$time" "${detail:+  $detail}" "$ui_off"
}

# ui_gone takes away what this run said about itself.
ui_gone() {
  [ "$(cat /run/cell-install.view 2>/dev/null)" != "$CELL_STEP_FILE" ] || rm -f /run/cell-install.view
  if [ -n "${CELL_STEP_DIR:-}" ]; then rm -rf "$CELL_STEP_DIR"; else rm -f "$CELL_STEP_FILE" "$CELL_STEP_FILE".*; fi
}

ui_exit() {
  local rc=$? start label
  if [ -n "${ui_ticker:-}" ]; then
    # Not in the middle of a line: it holds the lock while it draws.
    ui_locked kill "$ui_ticker" 2>/dev/null || true
    wait "$ui_ticker" 2>/dev/null || true
    # The cursor and the tab's name are theirs again; a bell for who looks elsewhere.
    ui '\033[?25h'
    [ "$TERM" = linux ] || ui '\033[23;2t'
    [ "$rc" = 130 ] || [ "$SECONDS" -lt 30 ] || ui '\a'
  fi
  if [ "$rc" -ne 0 ]; then
    read -r start label 2>/dev/null <"$CELL_STEP_FILE" || label=""
    if [ "$start" != "!" ]; then
      # Only refuse says that another run cannot help.
      [ "$rc" -ne 2 ] || rc=1
      ui_failed_line "$label"
      # Ctrl-C or a stop, not what the system killed, such as for its memory.
      if [ "$rc" != 130 ] && [ "$rc" != 143 ]; then
        # The command that failed is the log's to say; a person needs what to do.
        [ -n "$ui_tty" ] || ui '\n  error: %s\n    %s\n' "This command failed (exit $rc):" "$(cut -c1-160 "$CELL_STEP_FILE.cmd" 2>/dev/null)"
        ui_log_tail
        ui '\n  %s\n' "$ui_bold$(told "Run the same command again: it goes on where it stopped." | ui_wrap)$ui_off"
        ui_help
        ui '\n'
      else
        ui '\n  %s\n\n' "$(told "Stopped. Run the same command again to go on from here." | ui_wrap)"
      fi
      ui_error "$rc" "$label" "this command failed: $(cut -c1-160 "$CELL_STEP_FILE.cmd" 2>/dev/null)
$(grep -v '^failed (exit' "$CELL_UI_LOG" 2>/dev/null | tail -n 3)"
    fi
  fi
  # The end of this run, for whoever lost the connection to it (get.sh).
  case $rc in 130 | 143) ;; *) [ -z "${CELL_RUN:-}" ] || [ "$(id -u)" != 0 ] || (umask 077 && printf '%s\n' "$CELL_RUN" >/run/cell-install.ended) || true ;; esac
  ui_gone
  exit "$rc"
}

# asking <domain so far> notes that this run waits for a person, and asked that
# it does no more. Whoever comes back then takes its place (get.sh): the window
# that asks may be gone without anyone here knowing.
asking() { printf '%s\n%s\n' "$$" "${1:-}" >"$CELL_STEP_FILE.asks"; }
asked() { rm -f "$CELL_STEP_FILE.asks"; }

# os_untested prints the name of an OS (os-release on stdin) that is not
# tested; mem_short and disk_short print what a machine has (meminfo, or
# df -Pk, on stdin) when it is under the given MiB or GB.
os_untested() {
  local ID='' VERSION_ID='' PRETTY_NAME=''
  # shellcheck source=/dev/null
  . /dev/stdin
  case "$ID $VERSION_ID" in "ubuntu 24.04" | "ubuntu 26.04") ;; *) printf '%s' "${PRETTY_NAME:-unknown}" ;; esac
}
mem_short() { awk -v min="$1" '$1 == "MemTotal:" && $2 / 1024 < min {printf "%.1f GB", $2 / 1048576}'; }
disk_short() { awk -v min="$1" 'END {if ($4 / 1048576 < min) printf "%.0f GB", $4 / 1048576}'; }
# What a cell needs: MiB of memory, how a person says it, GB of disk.
cell_needs=(7400 "8 GB" 30)
# machine_fits <MiB of memory> <how a person says it> <GB of disk> refuses a
# machine the cell does not fit on.
machine_fits() {
  local tool untested found
  for tool in apt-get dpkg systemctl; do
    command -v "$tool" >/dev/null && continue
    refuse "this machine has no $tool: the cell runs on Ubuntu 24.04 LTS (also tested: 26.04) or Debian. Create the machine again with Ubuntu 24.04"
  done
  [ -d /run/systemd/system ] || refuse "this machine does not run systemd: create it again with Ubuntu 24.04 LTS"
  untested=$(os_untested </etc/os-release)
  [ -z "$untested" ] || note "$untested is not tested: Ubuntu 24.04 LTS and 26.04 are. It should work on Ubuntu 22.04 and Debian 12 or 13; if the install fails, create the machine with Ubuntu 24.04"
  found=$(mem_short "$1" </proc/meminfo)
  [ -z "$found" ] || refuse "this machine has $found of memory, the cell needs at least $2. Choose a bigger one at your hoster, or add memory"
  found=$(df -Pk /var/lib | disk_short "$3")
  [ -z "$found" ] || refuse "this machine has $found free on its disk, the cell needs at least $3 GB. Choose one with a bigger disk at your hoster, or free space"
}
# machine_is prints what a machine is, for whoever just rented it.
machine_is() {
  (
    # shellcheck source=/dev/null
    . /etc/os-release
    awk -v os="${NAME:-Linux} ${VERSION_ID:-}" -v disk="$(df -Pk /var/lib | awk 'END {printf "%.0f", $4 / 1048576}')" \
      '$1 == "MemTotal:" {printf "%s, %.0f GB RAM, %s GB free", os, $2 / 1048576, disk}' /proc/meminfo
  )
}
