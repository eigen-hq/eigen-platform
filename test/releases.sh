# Publishes releases of the platform on this machine, for the tests that begin
# as a customer does, with get.sh (update.sh, first.sh): signed with a key made
# here, so only their addresses and the key differ from real ones. Sourced
# after machine.sh; whoever sources it ends $server.
# shellcheck shell=bash
repo=eigen-hq/eigen-platform
from=http://$ip:8099
pub=$work/pub
mkdir -p "$pub"
ssh-keygen -q -t ed25519 -N '' -C '' -f "$work/key"
signers="cell-release namespaces=\"cell-release\" $(cut -d' ' -f1,2 "$work/key.pub")"

# make_release <version> <folder of its files> <image> publishes it here.
make_release() {
  local v=$1 src=$2 to=$pub/$repo/releases/download/$1
  sed -i "s|https://github.com/\$repo/|$from/\$repo/|g; s|^signers='.*'\$|signers='$signers'|" "$src/get.sh"
  echo "$signers" >"$src/deploy/release-signers"
  sed -i "s|^PLATFORM_RELEASES=.*|PLATFORM_RELEASES=$from/%s/releases|" "$src/deploy/versions.env"
  grep -q "$from" "$src/get.sh" && grep -q "$from" "$src/deploy/versions.env" || fail "$v would ask GitHub for its releases"
  mkdir -p "$to"
  tar czf "$to/cell-$v.tar.gz" -C "$src" --transform "s|^\.|cell-$v|" .
  echo "$3" >"$to/cell-$v.image"
  (cd "$to" && sha256sum "cell-$v.tar.gz" "cell-$v.image" >SHA256SUMS && ssh-keygen -Y sign -q -f "$work/key" -n cell-release SHA256SUMS)
  echo "$v" >>"$pub/versions"
}
# this <folder> puts the files of this commit there.
this() { mkdir -p "$1" && git -c safe.directory="$root" -C "$root" archive HEAD | tar x -C "$1"; }

# What GitHub answers: /latest, the feed of all releases and their files.
cat >"$work/server.py" <<'PY'
import http.server, os, sys
root, repo = sys.argv[1], sys.argv[2]
class H(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *a): super().__init__(*a, directory=root)
    def answer(self):
        base = "/" + repo + "/releases"
        versions = open(root + "/versions").read().split()
        if self.path == base + "/latest":
            self.send_response(302); self.send_header("Location", base + "/tag/" + versions[-1]); self.send_header("Content-Length", "0"); self.end_headers(); return True
        body = None
        if self.path.startswith(base + "/tag/"): body = b"ok"
        if self.path == base + ".atom":
            links = "".join('<entry><link rel="alternate" href="http://x/%s/tag/%s"/></entry>' % (base, v) for v in reversed(versions))
            body = ('<feed xmlns="http://www.w3.org/2005/Atom">' + links + "</feed>").encode()
        if body is None: return False
        self.send_response(200); self.send_header("Content-Length", str(len(body))); self.end_headers()
        if self.command == "GET": self.wfile.write(body)
        return True
    def do_GET(self): self.answer() or super().do_GET()
    def do_HEAD(self): self.answer() or super().do_HEAD()
http.server.ThreadingHTTPServer(("0.0.0.0", 8099), H).serve_forever()
PY
python3 "$work/server.py" "$pub" "$repo" >"$work/server.log" 2>&1 &
server=$!
