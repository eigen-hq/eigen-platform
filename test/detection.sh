#!/usr/bin/env bash
# Replays requests against the cell's detection (E-588), in the engine and
# with the rules the cell runs: whom it catches, and that opening the console
# is nobody to catch; then against its web firewall (E-940): attacks are
# refused, long requests are not. Needs Docker and the internet (the rules come from
# CrowdSec's hub, as on a cell). WITHOUT=1 leaves our exemption out.
set -euo pipefail
cd "$(dirname "$0")/.."
. deploy/versions.env
. test/images.sh
dir=$(mktemp -d) name=cell-detection-$$
trap 'docker rm -f "$name" >/dev/null 2>&1 || true; rm -rf "$dir"' EXIT

for f in signed-in.yaml appsec.yaml appsec-config.yaml; do
  awk -v key="  $f: |" '$0==key{on=1; next} on && /^  [^ ]/{exit} on{sub(/^    /,""); print}' deploy/base/crowdsec.yaml | sed 's/\${CELL_DOMAIN}/example.com/g' >"$dir/$f"
  [ -s "$dir/$f" ] || { echo "error: no $f in deploy/base/crowdsec.yaml" >&2; exit 1; }
done
mkdir "$dir/logs"
log="$dir/logs/traefik-0_kube-system_traefik-0.log"
: >"$log"
cat >"$dir/acquis.yaml" <<'YAML'
filenames: [/logs/traefik-*_kube-system_traefik-*.log]
poll_without_inotify: true
labels: {type: containerd, program: traefik}
---
YAML
cat "$dir/appsec.yaml" >>"$dir/acquis.yaml"
# Both folders start empty, as on the cell.
mounts=(--tmpfs /etc/crowdsec --tmpfs /var/lib/crowdsec/data -v "$dir/logs:/logs:ro" -v "$dir/acquis.yaml:/etc/crowdsec/acquis.yaml:ro"
  -v "$dir/appsec-config.yaml:/etc/crowdsec/appsec-configs/cell-appsec.yaml:ro")
[ -n "${WITHOUT:-}" ] || mounts+=(-v "$dir/signed-in.yaml:/etc/crowdsec/parsers/s02-enrich/cell-signed-in.yaml:ro")
docker run -d --name "$name" -p 127.0.0.1::7422 -e BOUNCER_KEY_traefik=test \
  -e COLLECTIONS="crowdsecurity/traefik crowdsecurity/appsec-virtual-patching crowdsecurity/appsec-generic-rules" -e PARSERS=crowdsecurity/cri-logs \
  -e DISABLE_PARSERS=crowdsecurity/geoip-enrich -e DISABLE_ONLINE_API=true -e NO_HUB_UPGRADE=true "${mounts[@]}" "$(loaded "crowdsecurity/crowdsec:$CROWDSEC_VERSION")" >/dev/null

# requests ADDRESS STATUS ROUTER COUNT PATH: COUNT requests, # in PATH counts up.
requests() {
  for i in $(seq 1 "$4"); do
    printf '%s stdout F {"ClientHost":"%s","DownstreamContentSize":100,"DownstreamStatus":%s,"Duration":1000000,"RequestHost":"console.example.com","RequestMethod":"GET","RequestPath":"%s","RequestProtocol":"HTTP/2.0","RouterName":"%s@kubernetes","level":"info","msg":"","request_User-Agent":"Mozilla/5.0 (Macintosh) Safari/605.1","time":"%s"}\n' \
      "$(date -u +%Y-%m-%dT%H:%M:%S.000000000Z)" "$1" "$2" "${5//#/$i}" "$3" "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  done >>"$log"
}
caught() { docker exec "$name" cscli alerts list -l 0 -o json | grep -F "\"$1\"" || true; }

for _ in $(seq 1 180); do
  docker logs "$name" 2>&1 | grep -q "Starting processing data" && break
  [ "$(docker inspect -f '{{.State.Running}}' "$name")" = true ] || { docker logs "$name" 2>&1 | tail -20 >&2; exit 1; }
  sleep 1
done

console=cell-system-cell-console-console-example-com
requests 198.51.100.11 200 "$console" 70 '/v0/read-#?range=7d'         # someone signed in opens the console
requests 198.51.100.12 401 "$console" 70 '/v0/read-#'                  # a crawler without a sign-in on the API
requests 198.51.100.13 200 "$console" 70 '/page-#'                     # a crawler on the console's pages
requests 198.51.100.14 200 app-shop-shop-shop-example-com 70 '/v0/p-#' # a crawler on an app with such paths
requests 198.51.100.15 200 "$console" 30 "/v0/login?id=#%27%20union%20select%20password%20from%20users" # an attack on a path open to anyone
requests 198.51.100.16 200 "$console" 30 "/v0/%6cogin?id=#%27%20union%20select%20password%20from%20users" # the same path, spelled so the log does not show it
requests 198.51.100.99 401 "$console" 70 '/v0/last-#'                  # read last: the others were read before it

for _ in $(seq 1 60); do [ -n "$(caught 198.51.100.99)" ] && break; sleep 1; done
[ -n "$(caught 198.51.100.99)" ] || { echo "error: the detection caught nothing" >&2; docker logs "$name" 2>&1 | tail -20 >&2; exit 1; }
sleep 2
bad=0
expect() { # ADDRESS caught|free WHAT
  got=free; [ -z "$(caught "$1")" ] || got=caught
  printf '%-7s %s\n' "$got" "$3"; [ "$got" = "$2" ] || { echo "error: expected $2" >&2; bad=1; }
}
expect 198.51.100.11 free "someone signed in opens the console"
expect 198.51.100.12 caught "a crawler without a sign-in on the API"
expect 198.51.100.13 caught "a crawler on the console's pages"
expect 198.51.100.14 caught "a crawler on an app"
expect 198.51.100.15 caught "an attack on a path open to anyone"
expect 198.51.100.16 caught "the same attack with the path spelled another way"

# asked HOST PATH [BODY]: what the web firewall says to one request, as the
# ingress hands it over: 200 pass, 403 refuse.
firewall=http://$(docker port "$name" 7422/tcp | head -n 1)/
asked() {
  local body=()
  [ $# -lt 3 ] || { printf '%s' "$3" >"$dir/body"; body=(-H 'Content-Type: application/json' --data-binary "@$dir/body"); }
  curl -s -o /dev/null -w '%{http_code}' -H 'X-Crowdsec-Appsec-Api-Key: test' -H 'X-Crowdsec-Appsec-Ip: 198.51.100.20' -H "X-Crowdsec-Appsec-Host: $1" \
    -H "X-Crowdsec-Appsec-Uri: $2" -H "X-Crowdsec-Appsec-Verb: $([ $# -lt 3 ] && echo GET || echo POST)" -H 'X-Crowdsec-Appsec-User-Agent: test' "${body[@]}" "$firewall"
}
says() { # STATUS WHAT HOST PATH [BODY]
  local want=$1 what=$2 got
  shift 2
  got=$(asked "$@")
  printf '%-7s %s\n' "$got" "$what"; [ "$got" = "$want" ] || { echo "error: expected $want" >&2; bad=1; }
}
# values COUNT: that many values, as a long document holds them.
values() { seq -s , 1 "$1"; }
attack='<#assign x=\"freemarker.template.utility.Execute\"?new()>'
talk=$(for i in $(seq 1 6000); do printf '{"role":"user","content":"Line %s"},' "$i"; done)
says 200 "a talk of 6,000 messages with a model" models.example.com /v1/chat/completions "{\"messages\":[${talk%,}]}"
says 200 "a talk about an attack" models.example.com /v1/chat/completions "{\"messages\":[{\"role\":\"user\",\"content\":\"$attack\"}]}"
says 200 "a long call of a tool" mcp.example.com /mcp "{\"params\":[$(values 20000)]}"
says 200 "a long message to an agent" api.example.com /v0/agents/ops/a2a "{\"params\":[$(values 20000)]}"
says 200 "a long document an app saves" docs.example.com /api/doc "{\"rows\":[$(values 5000)]}"
says 403 "an attack behind a long document" docs.example.com /api/doc "{\"rows\":[$(values 5000)],\"q\":\"$attack\"}"
says 403 "more than the firewall reads" docs.example.com /api/doc "{\"rows\":[$(values 20000)]}"
says 403 "an app that takes the path of an agent" docs.example.com /v0/agents/ops/a2a "{\"q\":\"$attack\"}"
says 403 "an attack in the address, at the models" models.example.com /.env
exit $bad
