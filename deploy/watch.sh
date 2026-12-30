#!/usr/bin/env bash
# Watches the installation that runs on this machine, for whoever closed the
# window it began in (E-1872): the installation command starts it when it finds
# one under way. It changes nothing; Ctrl-C ends the watching only.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/.." && pwd)
unset CELL_STEP_FILE CELL_STEP_DIR CELL_UI_LOG
source "$here/lib.sh"
own=$CELL_STEP_DIR
ui_drawn=$own/drawn
: >"$ui_drawn"
trap '[ -z "$ui_tty" ] || ui "\\033[?25h"; rm -rf "$own"' EXIT
trap 'ui_say ""; exit 130' INT
# seek finds what the run says about itself (ui.sh): the way it goes, or that it
# waits for a person. Only from a folder of root's own.
seek() {
  local run=""
  run=$(cat /run/cell-install.view 2>/dev/null) || return 0
  [[ $run =~ ^/run/cell-step\.[A-Za-z0-9]+/step$ ]] && [ -O "${run%/*}" ] && [ ! -L "${run%/*}" ] || return 0
  # get.sh takes its place: here nobody could answer.
  if [ -n "$ui_tty" ] && [ -z "${CELL_JSON:-}" ] && [ -s "$run.asks" ]; then exit 75; fi
  if [ -s "$run.plan" ] && [ "$CELL_STEP_FILE" != "$run" ]; then CELL_STEP_FILE=$run said=0; fi
}
running() { ! flock -n /run/cell-install.lock true; }
said=0 told_last=""
# retell says to a program what the run wrote since; its end comes below.
retell() {
  local now
  [ -n "${CELL_JSON:-}" ] || return 0
  now=$(cat /var/lib/cell/install.json 2>/dev/null) || return 0
  [ "$now" != "$told_last" ] && grep -q '"state": *"installing"' <<<"$now" || return 0
  told_last=$now
  ui_json <(printf '%s\n' "$now")
}
seek
ui_head "$(told "Watching the installation")" "$(cat "$repo/VERSION" 2>/dev/null || true)"
# One that nobody sat at, such as an update at night, has nothing to show.
[ "$CELL_STEP_FILE" != "$own/step" ] || ! running || step "The platform is at work"
[ -z "$ui_tty" ] || ui '\033[?25l'
i=0
while :; do
  [ $((i % 8)) != 0 ] || { read -r ui_rows ui_cols <<<"$(ui_size)"; running || break; seek; retell; }
  mapfile -t over < <(cat "$CELL_STEP_FILE.over" 2>/dev/null)
  for line in "${over[@]:said}"; do
    IFS='|' read -r _ name took <<<"$line"
    ui_say "  $ui_ok$ui_yes$ui_off  $(ui_pad "$name") $ui_dim$took$ui_off"
    said=$((said + 1))
  done
  if [ -n "$ui_tty" ]; then ui_redraw "$i"; else sleep 1; fi
  i=$((i + 1))
  sleep 0.12
done
[ -z "$ui_tty" ] || ui '%s' "$(ui_away)"
CELL_STEP_FILE=$own/step

state=$(cat /var/lib/cell/install.json 2>/dev/null) || state=""
said() { python3 -c 'import json, sys
v = json.loads(sys.argv[1])
for k in sys.argv[2].split("."): v = v.get(k, {})
print(v or "")' "$state" "$1" 2>/dev/null || true; }
case $(said state) in
  ready) ;;
  failed)
    ui_say "  $ui_err$ui_no$ui_off  $ui_bold$(told "$(said step)")$ui_off"
    ui '\n  %s\n' "$(told "$(said error)" | ui_wrap)"
    ui_help
    ui '\n'
    ui_json /var/lib/cell/install.json
    # As the run itself ended: 2 where trying again cannot help.
    ! grep -q '"retry": *false' <<<"$state" || exit 2
    exit 1 ;;
  *)
    ui '\n  %s\n\n' "$(told "Stopped. Run the same command again to go on from here." | ui_wrap)"
    ui_json <(printf '{"state": "failed", "error": %s, "retry": true}' "$(json "$(told "Stopped. Run the same command again to go on from here.")")")
    exit 1 ;;
esac
CELL_DOMAIN=$(said domain)
export CELL_DOMAIN KUBECONFIG=/etc/rancher/k3s/k3s.yaml
ui '\n  %s%s  %s%s\n\n' "$ui_ok$ui_yes$ui_off" "$ui_bold" "$(told "Your cell is ready")" "$ui_off"
first_link /etc/cell/login-shown keep || ui '  %s\n\n' "$(ui_row Console "$(ui_link "https://console.$CELL_DOMAIN")")"
ui_json /var/lib/cell/install.json
