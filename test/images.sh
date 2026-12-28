# Sourced by the tests that start containers (test/db.sh, live.sh, signin.sh, edge.sh, detection.sh).
# loaded <image>: its name, once it is here. A registry that is busy for a moment ("toomanyrequests")
# turns docker away at once, and all of main was red for it: it is asked again. The third try is
# docker run's own, which says what is wrong.
loaded() {
  local pause
  for pause in 5 20; do
    if docker image inspect "$1" >/dev/null 2>&1 || docker pull -q "$1" >/dev/null 2>&1; then break; fi
    sleep "$pause"
  done
  echo "$1"
}
