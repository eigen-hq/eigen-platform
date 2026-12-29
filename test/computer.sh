#!/usr/bin/env bash
# Whether the assistant gets to its computer and works there (E-1621): the real
# image and the real manifest, both in the sandbox of a cell (gVisor), where
# disks, sockets and names behave in another way than in a plain container. The
# AI model is played. Docker has to know the runtime runsc: INSTALL=1 puts it
# there, on a machine that is thrown away. SITE and TITLE are a website to open,
# SITE_IP its address where this computer has no internet, NET a network of
# Docker.
set -euo pipefail
cd "$(dirname "$0")/.."
. deploy/versions.env
SITE=${SITE:-https://example.com/} TITLE=${TITLE:-Example Domain} NET=${NET:-bridge}

if [ "${INSTALL:-}" = 1 ] && ! docker info -f '{{json .Runtimes}}' | grep -q runsc; then
  g=$(mktemp -d)
  curl -fsSL --retry 3 -o "$g/g.tar.bz2" "https://storage.googleapis.com/gvisor/releases/release/$GVISOR_VERSION/$(uname -m)/gvisor.tar.bz2"
  sum=GVISOR_SHA256_AMD64; [ "$(uname -m)" = x86_64 ] || sum=GVISOR_SHA256_ARM64
  echo "${!sum} $g/g.tar.bz2" | sha256sum -c -
  sudo tar -xjf "$g/g.tar.bz2" -C /usr/local/bin
  sudo /usr/local/bin/runsc install
  sudo systemctl restart docker
fi
docker info -f '{{json .Runtimes}}' | grep -q runsc || { echo "Docker has no runtime runsc here (INSTALL=1 on a machine that is thrown away)"; exit 1; }

version=$(sed -n 's/^  version: *"\{0,1\}\([0-9.]*\)"\{0,1\}$/\1/p' catalog/hermes/manifest.yaml | head -1)
image=nousresearch/hermes-agent:v$version-desktop
W=$(mktemp -d) N=computer-test-$$
done_() {
  code=$?
  [ $code = 0 ] || docker logs "$N-assistant" 2>&1 | tail -n 40 || true
  docker container rm -f "$N-assistant" "$N-computer" >/dev/null 2>&1 || true
  docker volume rm "$N-a" "$N-c" >/dev/null 2>&1 || true
  exit $code
}
trap done_ EXIT

CGO_ENABLED=0 go build -o "$W/computer" ./cmd/computer
mkdir "$W/keys" "$W/app"
chmod 755 "$W"; chmod 777 "$W/app"
login=$(docker run --rm --network none -v "$W/keys:/k" --entrypoint sh "$image" -c 'cd /k; for k in client host; do ssh-keygen -q -t ed25519 -N "" -C "" -f $k; done; cat client; rm client; chmod 755 .; chmod 644 *')
docker run --rm --network none -v "$PWD:/repo:ro" -v "$W/app:/out" --entrypoint /opt/hermes/.venv/bin/python3 "$image" /repo/test/computer.py render /repo/catalog/hermes/manifest.yaml /out
docker run --rm --network none -v "$N-c:/v" --entrypoint chown "$image" 10000:10000 /v

# As much as the manifest gives it: processors, and memory in bytes.
read -r cpus limit < <(sed -n '/^    computer:/,/^    [a-z]*:$/s/.*limits: {cpu: "\([0-9]*\)", memory: \([0-9]*\)Mi}.*/\1 \2/p' catalog/hermes/manifest.yaml)
limit=$((limit * 1048576))
host=${SITE#*://}; host=${host%%/*}
docker run -d --runtime runsc --name "$N-computer" --network "$NET" --add-host inside.example.com:10.0.0.7 ${SITE_IP:+--add-host "$host:$SITE_IP"} \
  --cpus "$cpus" --memory "$limit" -e COMPUTER_MEMORY="$limit" --shm-size 1g --user 10000:10000 --cap-drop ALL --security-opt no-new-privileges \
  -e HOME=/opt/data -e PATH=/opt/data/.cell/bin:/opt/hermes/.venv/bin:/usr/local/bin:/usr/bin:/bin -e PLAYWRIGHT_BROWSERS_PATH=/opt/data/.cell/browsers \
  -v "$N-c:/opt/data" -v "$W/computer:/run/cell/computer:ro" -v "$W/keys:/etc/computer:ro" --entrypoint /run/cell/computer "$image" >/dev/null
at=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$N-computer")
# As in a cell, it knows no name of the internet: only its computer does.
docker run -d --runtime runsc --name "$N-assistant" --network "$NET" --dns 127.0.0.1 --add-host "computer:$at" --cpus "$cpus" --memory 2g \
  --env-file "$W/app/env" -e CELL_COMPUTER_LOGIN="$login" -e CELL_COMPUTER_KNOWN="$(cat "$W/keys/host.pub")" \
  -v "$W/app/etc/cell:/etc/cell:ro" -v "$PWD/test/computer.py:/computer.py:ro" -v "$N-a:/opt/data" --entrypoint /bin/sh "$image" /etc/cell/start.sh >/dev/null
py() { docker exec "$N-assistant" /opt/hermes/.venv/bin/python3 "$@"; }
docker exec -d "$N-assistant" /opt/hermes/.venv/bin/python3 /computer.py cell  # its apps
ready() {
  for _ in $(seq 90); do
    sleep 2
    py -c 'import urllib.request as u; u.urlopen("http://127.0.0.1:8642/health", timeout=2)' 2>/dev/null && return
  done
  echo "FAIL the assistant does not start"; exit 1
}
ready

py /computer.py works "$SITE" "$TITLE"
# What it holds at work, and that it lets go of it afterwards: on the cell it
# once kept 1.6 GB for good and took the memory of its neighbors (E-1626).
held() { echo $(($(docker exec "$N-computer" cat /sys/fs/cgroup/memory/memory.usage_in_bytes) / 1048576)); }
pages=$(docker exec "$N-computer" sh -c 'curl -s "http://127.0.0.1:$(head -n1 ~/.hermes/bot-desktop/browser-profile/DevToolsActivePort)/json/list"' | grep -c '"type": "page"' || true)
work=$(held)
# Four conversations were in the browser within two minutes, and none loses its page (E-1658).
[ "$pages" -ge 1 ] && [ "$pages" -le 4 ] || { echo "FAIL $pages pages are open, not four at most"; exit 1; }
for _ in $(seq 24); do rest=$(held); [ "$rest" -lt 200 ] && break; sleep 5; done
[ "$rest" -lt 200 ] || { echo "FAIL it holds $rest MB with nothing to do, $work MB at work"; docker exec "$N-computer" ps -eo rss,args | cut -c1-120; exit 1; }
# Its screen gone first, the browser once hung there and kept a processor busy (E-1637).
left=$(docker exec "$N-computer" pgrep -c -f user-data-dir || true)
[ "$left" = 0 ] || { echo "FAIL $left programs of its browser are left at rest"; exit 1; }
echo "ok   its memory: $work MB at work with $pages pages, $rest MB at rest"
py /computer.py after "$SITE" "$TITLE"
py /computer.py apps
py /computer.py alone
py /computer.py asking

# Whoever looks now sees the page at once, no dark screen with the browser still
# on its way (E-1634).
py -c 'import sys; sys.path.insert(0, "/"); import computer; computer.ask("GET", "/plugins/cell-desk/screen/picture?view=q&n=1&new=1")'
seen=$(docker exec "$N-computer" sh -c '. /tmp/hermes-bot-desktop/default/env; DISPLAY=$DISPLAY XAUTHORITY=$XAUTHORITY /opt/hermes/.venv/bin/python3 -c "
import os
from PIL import ImageGrab
print(len(ImageGrab.grab(xdisplay=os.environ[\"DISPLAY\"]).getcolors(1 << 21) or range(99)))"')
[ "$seen" -ge 20 ] || { echo "FAIL the screen comes on dark: $seen colours"; exit 1; }
echo "ok   the screen comes on with its browser in it"

py /computer.py watch "$SITE" "$TITLE"
front=$(docker exec "$N-computer" sh -c 'curl -s "http://127.0.0.1:$(head -n1 ~/.hermes/bot-desktop/browser-profile/DevToolsActivePort)/json/list"' | grep -m1 '"url"')
[[ "$front" == *"$SITE"* ]] || { echo "FAIL after its rest the browser shows: $front"; exit 1; }
echo "ok   the page it had open is back in front"

# What a page does goes on when nobody looks: it stands still then, and goes on
# with the next look (E-1643).
py /computer.py busy "$SITE" "$TITLE"
still() { docker exec "$N-computer" sh -c 'ps -eo stat=,args= | grep "[t]ype=renderer" | grep -c "^T"' || true; }
for _ in $(seq 60); do s=$(still); [ "$s" -gt 0 ] && break; sleep 1.5; done
[ "$s" -gt 0 ] || { echo "FAIL its pages go on working"; docker exec "$N-computer" ps -eo stat,pcpu,args | cut -c1-120; exit 1; }
py /computer.py busy "$SITE" "$TITLE"
[ "$(still)" = 0 ] || { echo "FAIL its pages do not go on"; exit 1; }
echo "ok   its pages stand still while nobody looks"

py /computer.py early "$SITE" "$TITLE"
py /computer.py heavy "$SITE" "$TITLE"
py /computer.py room "$SITE" "$TITLE"

# Its computer ends under a page, as on a machine short of memory (E-1644).
(for _ in $(seq 120); do docker exec "$N-assistant" test -f /tmp/at-it >/dev/null 2>&1 && break; sleep 1; done
 sleep 2; docker kill "$N-computer"; sleep 20; docker start "$N-computer") >/dev/null 2>&1 &
py /computer.py back "$SITE" "$TITLE"

docker stop -t 1 "$N-computer" >/dev/null
py /computer.py without "$SITE" "$TITLE"

# What its person did with its jobs outlives a new text of ours (E-1647).
py /computer.py mine
docker run --rm --network none -v "$W/app:/out" --entrypoint sed "$image" -i 's/(skill morning-brief)/(skill morning-brief) NEW/; s/(skill through-the-day)/(skill through-the-day) NEW/; s/(skill weekly-review)/(skill weekly-review) NEW/' /out/etc/cell/start.sh
docker restart -t 5 "$N-assistant" >/dev/null
ready
py /computer.py kept
