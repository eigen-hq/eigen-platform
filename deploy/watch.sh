#!/usr/bin/env bash
# Watches the installation that runs on this machine, for whoever closed the
# window it began in (E-1870): the installation command starts it when it finds
# one under way. It changes nothing; Ctrl-C ends the watching only.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/.." && pwd)
# What the run says about itself lies in its own folder (ui.sh).
run=$(cat /run/cell-install.view 2>/dev/null) || run=""
unset CELL_STEP_FILE CELL_STEP_DIR CELL_UI_LOG
source "$here/lib.sh"
own=$CELL_STEP_DIR
ui_drawn=$own/drawn
: >"$ui_drawn"
trap '[ -z "$ui_tty" ] || ui "\\033[?25h"; rm -rf "$own"' EXIT
trap 'ui_say ""; exit 130' INT
running() { ! flock -n /run/cell-install.lock true; }
ui_head "$(told "Watching the installation")" "$(cat "$repo/VERSION" 2>/dev/null || true)"
if [ -n "$run" ] && [ -s "$run.plan" ]; then CELL_STEP_FILE=$run
else
  # One that nobody sat at, such as an update at night, has nothing to show.
  step "The platform is at work"
fi
[ -z "$ui_tty" ] || ui '\033[?25l'
i=0 said=0
while :; do
  [ $((i % 8)) != 0 ] || { read -r ui_rows ui_cols <<<"$(ui_size)"; running || break; }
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
    ui_say "  $ui_err$ui_no$ui_off  $ui_bold$(told "$(said error.step)")$ui_off"
    ui '\n  %s\n' "$(told "$(said error.message)" | ui_wrap)"
    ui_help
    ui '\n'
    exit 1 ;;
  *) ui '\n  %s\n\n' "$(told "Stopped. Run the same command again to go on from here." | ui_wrap)"; exit 1 ;;
esac
CELL_DOMAIN=$(said domain)
export CELL_DOMAIN KUBECONFIG=/etc/rancher/k3s/k3s.yaml
ui '\n  %s%s  %s%s\n\n' "$ui_ok$ui_yes$ui_off" "$ui_bold" "$(told "Your cell is ready")" "$ui_off"
first_link /etc/cell/login-shown keep || ui '  %s\n\n' "$(ui_row Console "$(ui_link "https://console.$CELL_DOMAIN")")"
