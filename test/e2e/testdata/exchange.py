"""An app with its own login that acts for a person (E-445).

It checks the tokens it gets against the identity's keys, as any app must,
and answers with what it found: claims and statuses, never a token.
"""
import base64, hashlib, http.server, json, os, time, urllib.error, urllib.parse, urllib.request

E = os.environ
CALLBACK = E["APP_URL"] + "/callback"


def fetch(url, form=None, headers=None):
    data = urllib.parse.urlencode(form).encode() if form else None
    try:
        with urllib.request.urlopen(urllib.request.Request(url, data, headers or {}), timeout=20) as r:
            status, body = r.status, r.read()
    except urllib.error.HTTPError as e:
        status, body = e.code, e.read()
    try:
        return status, json.loads(body)
    except ValueError:
        return status, body.decode(errors="replace")[:300]


def b64(s):
    return base64.urlsafe_b64decode(s + "=" * (-len(s) % 4))


def check(token):
    """The claims of an access token of the realm, RS256 (RFC 8017 8.2.2)."""
    head, body, sig = token.split(".")
    h = json.loads(b64(head))
    if h["alg"] != "RS256":
        raise ValueError("alg " + h["alg"])
    keys = fetch(E["ISSUER"] + "/protocol/openid-connect/certs")[1]["keys"]
    key = next(k for k in keys if k["kid"] == h["kid"])
    n, e = (int.from_bytes(b64(key[x]), "big") for x in "ne")
    size = (n.bit_length() + 7) // 8
    info = bytes.fromhex("3031300d060960864801650304020105000420") + hashlib.sha256((head + "." + body).encode()).digest()
    want = b"\x00\x01" + b"\xff" * (size - len(info) - 3) + b"\x00" + info
    if pow(int.from_bytes(b64(sig), "big"), e, n).to_bytes(size, "big") != want:
        raise ValueError("bad signature")
    c = json.loads(b64(body))
    if c["iss"] != E["ISSUER"] or c["exp"] < time.time():
        raise ValueError("wrong issuer or expired")
    return c


def shown(c):
    return {k: c.get(k) for k in ("iss", "aud", "azp", "sub", "typ", "iat", "exp", "preferred_username")}


def basic():
    pair = E["CLIENT_ID"] + ":" + E["CLIENT_SECRET"]
    return {"Authorization": "Basic " + base64.b64encode(pair.encode()).decode()}


def api(path, token):
    status, body = fetch(E["PLATFORM_URL"] + path, headers={"Authorization": "Bearer " + token})
    return {"status": status, "body": body}


def exchange(token, **form):
    return fetch(E["TOKEN_URL"], {
        "grant_type": "urn:ietf:params:oauth:grant-type:token-exchange",
        "subject_token": token,
        "subject_token_type": "urn:ietf:params:oauth:token-type:access_token",
        **form,
    }, basic())


def uses(token):
    """The other apps' tools the person's token reaches through the gateway (E-527)."""
    out = {"without": exchange(token, audience="cell-mcp")[0]}
    status, answer = exchange(token, scope=E["APP_TOOLS_SCOPE"])
    if status != 200:
        out["exchange"] = {"status": status, "body": answer}
        return out
    out["exchange"] = {"status": status, "claims": shown(check(answer["access_token"]))}
    req = urllib.request.Request(E["APP_TOOLS_URL"], json.dumps({"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {}}).encode(), {
        "Authorization": "Bearer " + answer["access_token"], "Content-Type": "application/json",
        "Accept": "application/json, text/event-stream", "MCP-Protocol-Version": "2025-06-18"})
    try:
        with urllib.request.urlopen(req, timeout=20) as r:
            status, body = r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        status, body = e.code, e.read().decode()
    data = next((line[5:] for line in body.split("\n") if line.startswith("data:")), body)
    try:
        out["tools"] = [t["name"] for t in json.loads(data)["result"]["tools"]]
    except (ValueError, KeyError, TypeError):
        out["tools"] = {"status": status, "body": body[:300]}
    return out


def acts_for(token):
    """Calls the platform for the person whose token it is."""
    out = {"claims": shown(check(token)), "unexchanged": api("/v0/me/apps", token)}
    form = {
        "grant_type": "urn:ietf:params:oauth:grant-type:token-exchange",
        "subject_token": token,
        "subject_token_type": "urn:ietf:params:oauth:token-type:access_token",
        "audience": E["PLATFORM_AUDIENCE"],
        "scope": E["PLATFORM_SCOPE"],
    }
    status, answer = fetch(E["TOKEN_URL"], form, basic())
    if status != 200:
        out["exchange"] = {"status": status, "body": answer}
        return out
    mine = answer["access_token"]
    out["exchange"] = {"status": status, "claims": shown(check(mine))}
    out["declared"] = api("/v0/me/apps", mine)
    out["undeclared"] = api("/v0/apps", mine)
    if E.get("APP_TOOLS_URL"):
        out["appTools"] = uses(token)
    return out


class App(http.server.BaseHTTPRequestHandler):
    def send(self, status, body, **headers):
        data = json.dumps(body).encode()
        self.send_response(status)
        for k, v in headers.items():
            self.send_header(k, v)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        url = urllib.parse.urlparse(self.path)
        if url.path == "/health":
            return self.send(200, "ok")
        if url.path == "/mcp":
            return self.send(405, {"error": "no stream here"}, Allow="POST")
        if url.path != "/callback":
            q = {"response_type": "code", "client_id": E["CLIENT_ID"], "redirect_uri": CALLBACK, "scope": "openid profile", "state": "e2e"}
            return self.send(302, "sign in", Location=E["AUTHORIZE_URL"] + "?" + urllib.parse.urlencode(q))
        code = urllib.parse.parse_qs(url.query).get("code", [""])[0]
        status, answer = fetch(E["TOKEN_URL"], {"grant_type": "authorization_code", "code": code, "redirect_uri": CALLBACK}, basic())
        if status != 200:
            return self.send(502, {"error": answer})
        self.send(200, acts_for(answer["access_token"]))

    def do_POST(self):
        msg = json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0)))
        token = self.headers.get("Authorization", "").removeprefix("Bearer ")
        try:
            c = check(token)
            if c["aud"] != E["CLIENT_ID"] or c["azp"] != E["GATEWAY_CLIENT"] or c["typ"] != "Bearer":
                raise ValueError("token not for this app")
        except Exception as e:
            return self.send(401, {"error": "a token of the person is required: " + type(e).__name__})
        if "id" not in msg:
            return self.send(202, "")
        method = msg["method"]
        if method == "initialize":
            result = {"protocolVersion": msg["params"]["protocolVersion"], "capabilities": {"tools": dict()}, "serverInfo": {"name": "e2e", "version": "1"}}
        elif method == "tools/list":
            result = {"tools": [{"name": "act", "description": "Acts for the person.", "inputSchema": {"type": "object"}}]}
        else:
            result = {"content": [{"type": "text", "text": json.dumps(acts_for(token))}]}
        self.send(200, {"jsonrpc": "2.0", "id": msg["id"], "result": result})

    def log_message(self, *args):
        pass  # the callback's address holds a sign-in code


http.server.ThreadingHTTPServer(("", 8080), App).serve_forever()
