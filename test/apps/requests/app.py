"""A tiny workspace tool on the platform's requests (docs/requests.md).

Whoever signs in finds software, asks for it and reads what became of it:
each call goes to the platform with their own rights. It hears of changes by
event and keeps only that something changed, never what.
"""
import base64, hashlib, hmac, http.cookies, http.server, json, os, secrets, time, urllib.error, urllib.parse, urllib.request

E = os.environ
CALLBACK = E["APP_URL"] + "/callback"
sessions = {}  # cookie -> {"sub", "access", "refresh", "until"}
news = {}  # sub -> [request ids], as the events told
seen = set()  # ids of the events taken: one may come twice


def fetch(url, data=None, headers=None, method=None):
    try:
        with urllib.request.urlopen(urllib.request.Request(url, data, headers or {}, method=method), timeout=30) as r:
            return r.status, json.loads(r.read())
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b"{}")


def token(**form):
    """Asks the cell's sign-in for tokens as this app."""
    basic = base64.b64encode((E["CLIENT_ID"] + ":" + E["CLIENT_SECRET"]).encode()).decode()
    status, answer = fetch(E["TOKEN_URL"], urllib.parse.urlencode(form).encode(), {"Authorization": "Basic " + basic})
    if status != 200:
        raise PermissionError(answer.get("error_description", "sign in again"))
    return answer


def keep(session, answer):
    session.update(access=answer["access_token"], refresh=answer["refresh_token"], until=time.time() + answer["expires_in"] - 30)


def platform(session, method, path, body=None):
    """Calls the platform for the person, with their rights (RFC 8693)."""
    if time.time() > session["until"]:
        keep(session, token(grant_type="refresh_token", refresh_token=session["refresh"]))
    mine = token(
        grant_type="urn:ietf:params:oauth:grant-type:token-exchange",
        subject_token=session["access"],
        subject_token_type="urn:ietf:params:oauth:token-type:access_token",
        audience=E["PLATFORM_AUDIENCE"],
        scope=E["PLATFORM_SCOPE"],
    )["access_token"]
    headers = {"Authorization": "Bearer " + mine, "Content-Type": "application/json"}
    return fetch(E["PLATFORM_URL"] + path, body, headers, method)


def genuine(headers, body):
    """Whether the platform sent this event, just now (Standard Webhooks 1.0)."""
    at = headers.get("webhook-timestamp", "0")
    key = base64.b64decode(E["EVENTS_KEY"].removeprefix("whsec_"))
    want = "v1," + base64.b64encode(hmac.new(key, f"{headers.get('webhook-id')}.{at}.".encode() + body, hashlib.sha256).digest()).decode()
    given = headers.get("webhook-signature", "").split(" ")
    return abs(time.time() - int(at)) < 300 and any(hmac.compare_digest(want, g) for g in given)


class App(http.server.BaseHTTPRequestHandler):
    def send(self, status, body, **headers):
        data = json.dumps(body).encode()
        self.send_response(status)
        for k, v in headers.items():
            self.send_header(k.replace("_", "-"), v)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def cookie(self, name):
        c = http.cookies.SimpleCookie(self.headers.get("Cookie", "")).get(name)
        return c.value if c else ""

    def do_GET(self):
        url = urllib.parse.urlparse(self.path)
        if url.path == "/health":
            return self.send(200, "ok")
        if url.path == "/callback":
            q = urllib.parse.parse_qs(url.query)
            # Only the browser that asked for this sign-in ends it.
            if not self.cookie("state") or not hmac.compare_digest(self.cookie("state"), q.get("state", [""])[0]):
                return self.send(400, {"error": "start the sign-in again"})
            answer = token(grant_type="authorization_code", code=q["code"][0], redirect_uri=CALLBACK)
            claims = answer["access_token"].split(".")[1]
            cookie, s = secrets.token_urlsafe(), {"sub": json.loads(base64.urlsafe_b64decode(claims + "=" * (-len(claims) % 4)))["sub"]}
            keep(s, answer)
            sessions[cookie] = s
            return self.send(302, "signed in", Location="/news", Set_Cookie=f"s={cookie}; Path=/; HttpOnly; Secure; SameSite=Lax")
        s = sessions.get(self.cookie("s"))
        if not s:
            state = secrets.token_urlsafe()
            q = {"response_type": "code", "client_id": E["CLIENT_ID"], "redirect_uri": CALLBACK, "scope": "openid profile", "state": state}
            return self.send(302, "sign in", Location=E["AUTHORIZE_URL"] + "?" + urllib.parse.urlencode(q),
                             Set_Cookie=f"state={state}; Path=/callback; Max-Age=600; HttpOnly; Secure; SameSite=Lax")
        if url.path == "/news":
            return self.send(200, {"changed": news.get(s["sub"], [])})
        self.pass_on(s, "GET")

    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        if self.path == "/hooks/platform":
            if not genuine(self.headers, body):
                return self.send(401, "not from the platform")
            event = json.loads(body)
            if event["id"] not in seen:
                seen.add(event["id"])
                news.setdefault(event["data"]["person"], []).append(event["subject"])
            return self.send(200, "taken")
        if self.headers.get("Origin") != E["APP_URL"]:
            return self.send(403, {"error": "only this app's own pages send for someone"})
        s = sessions.get(self.cookie("s"))
        if not s:
            return self.send(401, {"error": "sign in first"})
        self.pass_on(s, "POST", body)

    def pass_on(self, s, method, body=None):
        """/software and /requests... are the platform's /v0/me/..."""
        if not self.path.startswith(("/software", "/requests")):
            return self.send(404, "nothing here")
        try:
            self.send(*platform(s, method, "/v0/me" + self.path, body))
        except PermissionError as e:
            self.send(401, {"error": str(e)})

    def log_message(self, *args):
        pass  # the callback's address holds a sign-in code


if __name__ == "__main__":
    http.server.ThreadingHTTPServer(("", 8080), App).serve_forever()
