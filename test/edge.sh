#!/usr/bin/env bash
# Asks the cell's real ingress as a stranger (E-1074), without a cell: the
# Traefik the cell runs, with the arguments k3s's chart makes of
# deploy/base/ingress-address.yaml, on a bare API server that holds the
# platform's own routes and those the operator makes for four apps
# (TestEdgeRoutes). Fails when a stranger gets where they should not, or
# does not get where everyone may.
#
#   test/edge.sh         all of it (make edge)
#   test/edge.sh up      start it and leave it running, to work on it
#   test/edge.sh ask     ask it
#   test/edge.sh routes  after a change to the operator's code; then ask
#   test/edge.sh ingress after a change to ingress-address.yaml; then ask
#   test/edge.sh down    stop it
#
# Docker, curl, openssl, etcd and an API server (KUBEBUILDER_ASSETS, which make
# edge sets). It writes under bin/edge alone and takes ports of 127.0.0.1 for
# the API server, 18000 and 18443 of the machine for the ingress.
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd)
W=$here/bin/edge
HELM=v4.0.4
. "$here/deploy/versions.env"
. "$here/test/images.sh"
kube() { "$KUBEBUILDER_ASSETS/kubectl" --kubeconfig "$W/kubeconfig.host" "$@"; }
address() { docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "cell-edge-$1"; }

serve() { # name server: an nginx that answers so
  mkdir -p "$W/serve/$1" && echo "server { $2 }" >"$W/serve/$1/default.conf"
  docker run -d --name "cell-edge-$1" -v "$W/serve/$1:/etc/nginx/conf.d:ro" "$(loaded "nginx:$RELAY_NGINX_VERSION")" >/dev/null
}

service() { # namespace name port address: a Service and what stands behind it
  kube apply -f - >/dev/null <<Y
apiVersion: v1
kind: Service
metadata: {name: $2, namespace: $1}
spec: {ports: [{name: http, port: $3}]}
---
apiVersion: discovery.k8s.io/v1
kind: EndpointSlice
metadata: {name: $2-a, namespace: $1, labels: {kubernetes.io/service-name: $2}}
addressType: IPv4
ports: [{name: http, port: $3}]
endpoints: [{addresses: ["$4"], conditions: {ready: true}}]
Y
}

chart() { # what k3s's chart makes of the cell's values
  local k3s version
  mkdir -p "$W/dl" && cd "$W/dl"
  [ -s "k3s-$K3S_VERSION.yaml" ] || curl -fsS --retry 8 --retry-connrefused -o "k3s-$K3S_VERSION.yaml" "https://raw.githubusercontent.com/k3s-io/k3s/${K3S_VERSION/+/%2B}/manifests/traefik.yaml"
  k3s=k3s-$K3S_VERSION.yaml
  version=$(sed -n 's#.*/charts/traefik-\([0-9].*\)\.tgz#\1#p' "$k3s")
  [ -s "chart-$version.tgz" ] || curl -fsSL --retry 8 --retry-connrefused -o "chart-$version.tgz" "https://raw.githubusercontent.com/k3s-io/k3s-charts/main/assets/traefik/traefik-${version/+/%2B}.tgz"
  [ -s "crd-$version.tgz" ] || curl -fsSL --retry 8 --retry-connrefused -o "crd-$version.tgz" "https://raw.githubusercontent.com/k3s-io/k3s-charts/main/assets/traefik-crd/traefik-crd-${version/+/%2B}.tgz"
  [ -x linux-amd64/helm ] || curl -fsSL --retry 8 --retry-connrefused "https://get.helm.sh/helm-$HELM-linux-amd64.tar.gz" | tar -xz linux-amd64/helm
  # helm's values in both files stand below "valuesContent: |-".
  values() { awk 'on && /^[^ ]/ {exit} on {sub(/^    /, ""); print} /valuesContent: \|-/ {on = 1}' "$1"; }
  values "$k3s" >k3s-values.yaml
  values "$here/deploy/base/ingress-address.yaml" | sed "s/\${CELL_INGRESS_IPS}/203.0.113.7/; s/\${TRAEFIK_VERSION}/$TRAEFIK_VERSION/; s/\${TRAEFIK_DIGEST}/$TRAEFIK_DIGEST/; s/\${[A-Z_]*}/x/" >cell-values.yaml
  linux-amd64/helm template traefik "chart-$version.tgz" -n kube-system -f k3s-values.yaml -f cell-values.yaml >"$W/rendered.yaml"
  linux-amd64/helm template traefik-crd "crd-$version.tgz" >"$W/crds.yaml" 2>/dev/null
  cd "$here"
}

up() {
  chart
  openssl genrsa -out "$W/sa.key" 2048 2>/dev/null
  echo 'edge-admin,admin,admin,"system:masters"' >"$W/tokens"
  setsid "$KUBEBUILDER_ASSETS/etcd" --data-dir "$W/etcd" --listen-client-urls http://127.0.0.1:22379 --advertise-client-urls http://127.0.0.1:22379 --listen-peer-urls http://127.0.0.1:22380 >"$W/etcd.log" 2>&1 &
  echo $! >"$W/etcd.pid"
  setsid "$KUBEBUILDER_ASSETS/kube-apiserver" --etcd-servers=http://127.0.0.1:22379 --secure-port=26443 --bind-address=127.0.0.1 --cert-dir="$W/certs" --token-auth-file="$W/tokens" --authorization-mode=RBAC \
    --service-account-key-file="$W/sa.key" --service-account-signing-key-file="$W/sa.key" --service-account-issuer=https://k --service-cluster-ip-range=10.43.0.0/16 --disable-admission-plugins=ServiceAccount >"$W/api.log" 2>&1 &
  echo $! >"$W/api.pid"
  for _ in $(seq 120); do curl --noproxy '*' -ksf https://127.0.0.1:26443/readyz >/dev/null && break; sleep 0.5; done
  kill -0 "$(cat "$W/api.pid")" || { grep -m1 "command failed" "$W/api.log" >&2; exit 1; }
  cat >"$W/kubeconfig" <<K
apiVersion: v1
kind: Config
clusters: [{name: c, cluster: {server: "https://127.0.0.1:26443", certificate-authority: /edge/certs/apiserver.crt}}]
users: [{name: u, user: {token: edge-admin}}]
contexts: [{name: c, context: {cluster: c, user: u}}]
current-context: c
K
  sed "s#/edge/#$W/#" "$W/kubeconfig" >"$W/kubeconfig.host"
  kube apply --server-side -f "$W/crds.yaml" >/dev/null
  for n in app-wiki app-shop app-crm app-board cell-system; do kube create ns "$n" >/dev/null; done
  # An app as many are: it does not care about large letters, and decodes a
  # path before it looks at it. Then a login that knows nobody, and one that
  # let Anna in.
  serve page 'listen 80; default_type text/plain; location ~* ^/(admin|secret|api/keys) { return 200 "CLOSED PAGE\n"; } location / { return 200 "open page\n"; }'
  serve nobody 'listen 4180; location / { return 401; }'
  serve anna 'listen 4180; location / { add_header X-Auth-Request-User anna always; add_header X-Auth-Request-Preferred-Username anna always; return 202; }'
  # One that says which headers it got.
  docker run -d --name cell-edge-echo "$(loaded traefik/whoami:v1.11.0)" >/dev/null
  service app-wiki wiki 80 "$(address page)"
  service app-crm crm 80 "$(address page)"
  service app-crm login-proxy 4180 "$(address nobody)"
  service app-board board 80 "$(address echo)"
  service app-board login-proxy 4180 "$(address anna)"
  service app-shop shop 80 "$(address echo)"
  service cell-system cell-api 80 "$(address page)"
  openssl req -x509 -newkey rsa:2048 -nodes -keyout "$W/turn.key" -out "$W/turn.crt" -subj /CN=turn.cell.example -days 5 2>/dev/null
  kube -n cell-system create secret tls turn-tls --cert "$W/turn.crt" --key "$W/turn.key" >/dev/null
  routes
  ingress
}

routes() { # the operator's routes and the platform's own, as they are now
  (cd "$here" && EDGE_ROUTES=$W/apps.yaml go test -count=1 -run 'TestEdgeRoutes$' ./internal/controller >/dev/null)
  kube apply -f - >/dev/null <<'Y'
apiVersion: networking.k8s.io/v1
kind: IngressClass
metadata: {name: traefik, annotations: {ingressclass.kubernetes.io/is-default-class: "true"}}
spec: {controller: traefik.io/ingress-controller}
---
# Stands in for the bouncer: nobody is banned until ask bans everyone.
apiVersion: traefik.io/v1alpha1
kind: Middleware
metadata: {name: cell-crowdsec, namespace: kube-system}
spec: {ipAllowList: {sourceRange: [0.0.0.0/0]}}
---
apiVersion: v1
kind: Service
metadata: {name: traefik, namespace: kube-system}
spec: {ports: [{name: web, port: 80}, {name: websecure, port: 443}]}
---
# What cert-manager makes while Let's Encrypt checks a name (issuer-acme.yaml).
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: cm-acme-http-solver
  namespace: app-shop
  annotations: {traefik.ingress.kubernetes.io/router.entrypoints: web}
spec:
  ingressClassName: traefik
  rules:
    - host: shop.cell.example
      http: {paths: [{path: /.well-known/acme-challenge/token, pathType: Exact, backend: {service: {name: shop, port: {number: 80}}}}]}
---
# The way calls are passed on (turn.yaml).
apiVersion: traefik.io/v1alpha1
kind: IngressRouteTCP
metadata: {name: cell-turn, namespace: cell-system}
spec:
  entryPoints: [websecure]
  routes: [{match: "HostSNI(`turn.cell.example`)", services: [{name: cell-api, port: 80}]}]
  tls: {secretName: turn-tls}
Y
  kube apply -f "$W/apps.yaml" >/dev/null
  awk 'BEGIN {RS = "\n---\n"} (/\nkind: Ingress\n/ || /\nkind: Middleware\n/) && !/plugin:/ {print $0 "\n---"}' "$here/deploy/base/api.yaml" "$here/deploy/base/ingress-guards.yaml" |
    sed 's/${CELL_SERVICE_ISSUER}/x: "y"/; s/${CELL_SERVICE_TLS:-\([a-z-]*\)}/\1/; s/${CELL_DOMAIN}/cell.example/g' | kube apply -f - >/dev/null
}

ingress() { # Traefik with the chart's arguments; its ports differ, and that a request has 15 seconds and not 6 hours (E-1242), so that ask sees the limit
  local args image
  chart
  image=$(sed -n 's/^ *image: \(.*traefik.*\)/\1/p' "$W/rendered.yaml" | tr -d '"' | head -1)
  mapfile -t args < <(grep -oP '^\s+- \K--.*' "$W/rendered.yaml" | grep -v localPlugins | sed 's/:9100/:19100/; s/:8080\/tcp/:18080\/tcp/; s/:8000/:18000/; s/:8443/:18443/; s/\(readTimeout=\)6h/\115s/i')
  [[ "${args[*]}" == *eadTimeout=15s* ]] || { echo "error: the limit of a request is not where this test looks for it" >&2; exit 1; }
  docker rm -f cell-edge-ingress >/dev/null 2>&1 || true
  docker run -d --name cell-edge-ingress --network host --add-host "login-proxy.app-crm.svc.cluster.local:$(address nobody)" --add-host "login-proxy.app-board.svc.cluster.local:$(address anna)" \
    -e KUBECONFIG=/edge/kubeconfig -v "$W:/edge:ro" "$(loaded "$image")" "${args[@]}" >/dev/null
  for _ in $(seq 60); do case $(get https shop.cell.example /) in 200*) return ;; esac; sleep 0.5; done
  docker logs cell-edge-ingress 2>&1 | tail -5 >&2
  echo "error: the ingress does not answer" >&2
  exit 1
}

# A rule's refusal lets 127.0.0.1 pass (it is an allow list of that address),
# so the stranger asks from the machine's own.
from=$(hostname -I | awk '{print $1}')
get() { # scheme host path [curl options]: status and target; the page is in $W/page
  local port=18443 scheme=$1 host=$2 path=$3
  [ "$scheme" = https ] || port=18000
  shift 3
  curl --noproxy '*' --path-as-is -ks --max-time 8 -o "$W/page" -w '%{http_code} %{redirect_url}' --resolve "$host:$port:$from" "$@" "$scheme://$host:$port$path" || true
}

failed=0
want() { # what the stranger should get: status (and target), scheme, host, path [curl options]
  local want=$1 got
  shift
  got=$(get "$@")
  if [ "${got% }" != "$want" ] || { [ "$want" = 200 ] && grep -q "CLOSED PAGE" "$W/page"; }; then
    printf 'FAIL %-34s %s: %s, not %s; %s\n' "$2$3" "$1" "${got% }" "$want" "$(head -c 60 "$W/page" | head -1)"
    failed=1
  fi
}
closed() { # host path...: no spelling leads to the closed page
  local host=$1 path got
  shift
  for path; do
    got=$(get https "$host" "$path")
    if grep -q "CLOSED PAGE" "$W/page"; then printf 'FAIL %-34s a stranger reads the closed page (%s)\n' "$host$path" "$got"; failed=1; fi
  done
}
without() { # pattern, then as want: the app never hears it
  local not=$1
  shift
  get "$@" >/dev/null
  if ! grep -q '^Host:' "$W/page"; then printf 'FAIL %-34s no answer of the app\n' "$2$3"; failed=1; fi
  if grep -i "$not" "$W/page"; then printf 'FAIL %-34s the app hears the line above\n' "$2$3"; failed=1; fi
}

ask() {
  local stall away='x%2f..%2f x/..%2F x/..%2f ..%2f .%2f %2f / %5c \ x/..\ x/..;/ x/;/../ %2e%2e%2f x/%2e%2e/ ;/'
  local slip
  # On the way for calls: starts TLS, then says nothing. The limit of a request holds for it too.
  python3 - "$from" >"$W/stall" 2>&1 <<'P' &
import socket, ssl, sys, time
# The first message of a handshake for the name, and nothing after it.
out, inn = ssl.MemoryBIO(), ssl.MemoryBIO()
c = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT); c.check_hostname = False; c.verify_mode = ssl.CERT_NONE
o = c.wrap_bio(inn, out, server_hostname="turn.cell.example")
try: o.do_handshake()
except ssl.SSLWantReadError: pass
s = socket.create_connection((sys.argv[1], 18443), 10); s.sendall(out.read()); s.settimeout(45); t = time.time()
try:
    while s.recv(65536): pass
except (TimeoutError, socket.timeout): sys.exit("open after 45 s")
except OSError: pass
print("closed after %d s" % (time.time() - t))
P
  stall=$!

  # Plain HTTP serves nothing: it leads to HTTPS, where the guards stand.
  for h in wiki crm shop console api start; do want "301 https://$h.cell.example/x" http "$h.cell.example" /x; done
  want 200 http shop.cell.example /.well-known/acme-challenge/token # but Let's Encrypt's check

  # The rules of an app by address and sign-in, in any spelling of a path.
  want 403 https wiki.cell.example /
  want 200 https wiki.cell.example /public
  want 200 https wiki.cell.example /public/a%2Fb
  want 200 https crm.cell.example /
  want 200 https crm.cell.example /api/v4/projects/group%2Fproject
  want 401 https crm.cell.example /admin
  want 401 https crm.cell.example /Admin/users
  want 403 https crm.cell.example /api/keys
  for slip in $away; do
    closed wiki.cell.example "/public/${slip}secret" "/public${slip}secret" "/${slip}secret"
    closed crm.cell.example "/${slip}admin" "/${slip}Admin" "/${slip}api/keys" "/api${slip}keys"
  done
  closed wiki.cell.example /public/%252e%252e%252fsecret /PUBLIC/../secret
  closed crm.cell.example /%61dmin /ADMIN //admin '/admin;x=1' '/api;x=1/keys' /API/KEYS /api//keys /api%2Fkeys /api%5ckeys

  # Nobody passes as somebody else, by the login's headers or the ingress's own.
  without eve https board.cell.example / -H 'X-Auth-Request-User: eve' -H 'X_Auth_Request_User: eve' -H 'X-Auth.Request_Preferred-Username: eve'
  without eve https board.cell.example /me -H 'X-Auth-Request-User: eve' -H 'X_Auth_Request_User: eve' -H 'X_AUTH_REQUEST_GROUPS: eve'
  grep -q '^X-Auth-Request-User: anna' "$W/page" || { echo "FAIL board/me does not hear who signed in"; failed=1; }
  without '6\.6\.6\.6' https shop.cell.example / -H 'X-Forwarded-For: 6.6.6.6' -H 'X_Forwarded_For: 6.6.6.6' -H 'X-Real-Ip: 6.6.6.6' -H 'X_Real_Ip: 6.6.6.6' -H 'X-Real_Ip: 6.6.6.6'
  get https shop.cell.example / -H 'api_access_token: key' >/dev/null
  grep -qi '^api_access_token: key' "$W/page" || { echo "FAIL shop does not get the API key its people send in api_access_token"; failed=1; }

  # Nor does a banned address get anything.
  kube -n kube-system patch middleware.traefik.io cell-crowdsec --type merge -p '{"spec":{"ipAllowList":{"sourceRange":["192.0.2.1/32"]}}}' >/dev/null
  for _ in $(seq 20); do case $(get https shop.cell.example /) in 403*) break ;; esac; sleep 0.5; done
  want 403 https shop.cell.example /
  want 403 https crm.cell.example /
  want 403 https console.cell.example /
  kube -n kube-system patch middleware.traefik.io cell-crowdsec --type merge -p '{"spec":{"ipAllowList":{"sourceRange":["0.0.0.0/0"]}}}' >/dev/null

  # A route the ingress refuses is a path that is closed, or open, by mistake.
  if docker logs cell-edge-ingress 2>&1 | grep "invalid reference" | tail -3 | cut -c1-400; [ "${PIPESTATUS[1]}" = 0 ]; then failed=1; fi
  wait $stall || true
  grep -q closed "$W/stall" || { echo "FAIL a connection that says nothing after its first message stays open: $(tail -1 "$W/stall")"; failed=1; }
  [ "$failed" = 0 ] && echo "the ingress: ok"
}

down() {
  docker rm -f cell-edge-ingress cell-edge-page cell-edge-echo cell-edge-nobody cell-edge-anna >/dev/null 2>&1 || true
  local p pid
  # The API server first: it hangs on without its etcd.
  for p in api etcd; do
    [ -s "$W/$p.pid" ] || continue
    pid=$(cat "$W/$p.pid")
    # The number a run that was cut off left behind may be another program's by now.
    ps -o args= -p "$pid" | grep -qF -- "$W/" || continue
    kill "$pid" 2>/dev/null || true
    for _ in $(seq 40); do kill -0 "$pid" 2>/dev/null || break; sleep 0.25; done
    kill -9 "$pid" 2>/dev/null || true
  done
  rm -rf "$W/etcd" "$W/certs" "$W/api.pid" "$W/etcd.pid"
}

case ${1:-all} in
all)
  trap down EXIT
  up
  ask
  ;;
up | ask | down | routes | ingress) "$1" ;;
*) sed -n '2,20p' "$0" ;;
esac
exit "$failed"
