"""A person of the cell for test/restore.sh: made once, then signing in as
in a browser, with the password and the code of the authenticator app.

  person.py <domain> <ca> <file> make <keycloak>   makes them (admin)
  person.py <domain> <ca> <file> arrive <keycloak> after a move: sets a new password and
                                                   a new second factor, as their invite has them do
  person.py <domain> <ca> <file> sign-in           signs in to the console
  person.py <domain> <ca> <file> open <address> <text>
                                                   opens an app through the cell's sign-in: its
                                                   page shows this text
  person.py <domain> <ca> <file> name              prints their name
  person.py <domain> <ca> <file> ask <method> <path> [json]
                                                   asks the API as them, prints the answer

<file> keeps what the person knows: name, password, the app's secret.
"""
import base64, hashlib, hmac, html, http.cookiejar, json, os, re, secrets, ssl, struct, sys, time
import urllib.error, urllib.parse, urllib.request

domain, ca, file, do = sys.argv[1:5]
context = ssl.create_default_context(cafile=ca)


def call(url, data=None, token=None, method=None):
    headers = {"Authorization": "Bearer " + token} if token else {}
    if isinstance(data, (dict, list)):
        data, headers["Content-Type"] = json.dumps(data).encode(), "application/json"
    elif token and data:
        headers["Content-Type"] = "application/octet-stream"
    with urllib.request.urlopen(urllib.request.Request(url, data, headers, method=method), context=context, timeout=30) as r:
        body = r.read()
        if "html" in r.headers.get("Content-Type", ""):
            return body.decode()
        return json.loads(body) if body.strip() else None


def form(**fields):
    return urllib.parse.urlencode(fields).encode()


def code(secret, at):
    """The authenticator app's code (RFC 6238); Keycloak keeps the secret as text."""
    mac = hmac.new(secret.encode(), struct.pack(">Q", int(at) // 30), hashlib.sha1).digest()
    at = mac[-1] & 15
    return "%06d" % ((struct.unpack(">I", mac[at : at + 4])[0] & 0x7FFFFFFF) % 1000000)


def admin_of(keycloak):
    token = call(keycloak + "/realms/cell/protocol/openid-connect/token",
                 form(grant_type="client_credentials", client_id="cell-platform", client_secret=os.environ["CELL_PLATFORM_SECRET"]))["access_token"]
    return keycloak + "/admin/realms/cell/", token


def keep(who):
    with open(os.open(file, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as f:
        json.dump(who, f)


def make(keycloak):
    who = {"name": "restore-" + secrets.token_hex(4), "password": secrets.token_urlsafe(24), "secret": secrets.token_hex(10)}
    admin, token = admin_of(keycloak)
    call(admin + "users", {"username": who["name"], "firstName": "Someone", "enabled": True, "credentials": [
        {"type": "password", "value": who["password"], "temporary": False},
        {"type": "otp", "userLabel": "phone", "secretData": json.dumps({"value": who["secret"]}),
         "credentialData": json.dumps({"subType": "totp", "digits": 6, "counter": 0, "period": 30, "algorithm": "HmacSHA1"})}]}, token)
    who["id"] = call(admin + "users?exact=true&username=" + who["name"], None, token)[0]["id"]
    kinds = sorted(c["type"] for c in call(admin + "users/" + who["id"] + "/credentials", None, token))
    if kinds != ["otp", "password"]:
        sys.exit("the person has %s" % kinds)
    group = call(admin + "groups?exact=true&search=cell-admins", None, token)[0]["id"]
    call(admin + "users/%s/groups/%s" % (who["id"], group), {}, token, "PUT")
    keep(who)


def arrive(keycloak):
    """The account came with the move, without its password and second factor."""
    with open(file) as f:
        who = json.load(f)
    admin, token = admin_of(keycloak)
    found = call(admin + "users?exact=true&username=" + who["name"], None, token)
    if [u["id"] for u in found] != [who["id"]]:
        sys.exit("the account did not come with its id %s: %s" % (who["id"], found))
    who["password"] = secrets.token_urlsafe(24)
    call(admin + "users/" + who["id"] + "/reset-password", {"type": "password", "value": who["password"], "temporary": False}, token, "PUT")
    who["secret"] = None
    token, refused = attempt(who, None)
    if not token:
        sys.exit("the account that came along was refused at the " + refused)
    keep(who)


class Stay(urllib.request.HTTPRedirectHandler):
    """Follows the identity's own redirects, not the one back to the console."""

    def redirect_request(self, req, fp, status, msg, headers, url):
        if urllib.parse.urlsplit(url).hostname != "auth." + domain:
            return None
        return super().redirect_request(req, fp, status, msg, headers, url)


class Browser:
    """Keeps cookies and knows where it is; with Stay it answers where a redirect out of the identity leads."""

    def __init__(self, *handlers):
        self.browser = urllib.request.build_opener(urllib.request.HTTPSHandler(context=context), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()), *handlers)
        self.browser.addheaders = [("Sec-Fetch-Mode", "navigate")]
        self.at = ""

    def ask(self, url, data=None):
        try:
            with self.browser.open(url, data, timeout=30) as r:
                self.at = r.url
                return r.read().decode(), None
        except urllib.error.HTTPError as e:
            self.at = e.url
            if e.code in (302, 303):
                return "", e.headers["Location"]
            return e.read().decode(), None

    def post(self, page, **fields):
        action = re.search(r'<form[^>]*\baction="([^"]+)"', page)
        if not action:
            sys.exit("no form on the page: %.300s" % page)
        return self.ask(html.unescape(action[1]), form(**fields))


def attempt(who, otp):
    """One sign-in to the console: the token, and at which step it was refused."""
    browser = Browser(Stay)
    verifier = secrets.token_urlsafe(48)
    challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).rstrip(b"=").decode()
    back = "https://console." + domain + "/"
    issuer = "https://auth." + domain + "/realms/cell/protocol/openid-connect/"

    page, _ = browser.ask(issuer + "auth?" + urllib.parse.urlencode({"client_id": "cell-console", "redirect_uri": back, "response_type": "code",
                                                            "scope": "openid profile email", "state": "x", "code_challenge": challenge, "code_challenge_method": "S256"}))
    page, to = browser.post(page, username=who["name"], password=who["password"], credentialId="")
    if to:
        sys.exit("the password alone was enough")
    new = re.search(r'<input[^>]*\bname="totpSecret"[^>]*>', page)
    if new and who["secret"] is None:
        # Nobody has a second factor yet: the page shows a secret for the app.
        who["secret"] = html.unescape(re.search(r'\bvalue="([^"]*)"', new[0])[1])
        page, to = browser.post(page, totp=code(who["secret"], time.time()), totpSecret=who["secret"], userLabel="phone")
        if not to:
            return None, "new code: %.300s" % page
    elif 'name="otp"' not in page:
        return None, "password" if 'name="password"' in page else "page: %.300s" % page
    else:
        page, to = browser.post(page, otp=otp)
    if not to:
        return None, "code" if 'name="otp"' in page else "page: %.300s" % page
    got = urllib.parse.parse_qs(urllib.parse.urlsplit(to).query)["code"][0]
    return call(issuer + "token", form(grant_type="authorization_code", client_id="cell-console", code=got, redirect_uri=back, code_verifier=verifier))["access_token"], None


def sign_in():
    with open(file) as f:
        who = json.load(f)
    # Keycloak takes each code once, and arrive has just used one.
    time.sleep(31 - time.time() % 30)
    right = code(who["secret"], time.time())
    for what, person, otp in (("code", who, "%06d" % ((int(right) + 1) % 1000000)), ("password", dict(who, password="not-" + who["password"]), right)):
        token, refused = attempt(person, otp)
        if refused != what:
            sys.exit("a wrong %s: %s" % (what, "let in" if token else "refused at the " + refused))
        time.sleep(2)  # two failures within a second lock the account for a minute
    token, refused = attempt(who, code(who["secret"], time.time()))
    if not token:
        sys.exit("the right password and code were refused at the " + refused)
    me = call("https://api." + domain + "/v0/whoami", None, token)
    payload = token.split(".")[1]
    sub = json.loads(base64.urlsafe_b64decode(payload + "=" * (-len(payload) % 4))).get("sub")
    if me.get("username") != who["name"] or me.get("role") != "admin" or sub != who["id"]:
        sys.exit("signed in as someone else: %s, id %s, was %s" % (me, sub, who["id"]))
    print("ok: %s signed in with password and second factor, as an admin, under the same id" % who["name"])


def open_app(address, shows):
    with open(file) as f:
        who = json.load(f)
    # Keycloak takes each code once: the next one starts within 30 seconds.
    time.sleep(31 - time.time() % 30)
    browser = Browser()
    page, _ = browser.ask("https://" + address)
    page, _ = browser.post(page, username=who["name"], password=who["password"], credentialId="")
    page, _ = browser.post(page, otp=code(who["secret"], time.time()))
    if urllib.parse.urlsplit(browser.at).hostname != address.split("/")[0] or shows not in page:
        sys.exit("%s did not open: at %s: %.600s" % (address, browser.at.split("?")[0], page))
    print("ok: %s opens %s" % (who["name"], address))


def ask(method, path, body=None):
    """The API's answer to the person; a body of @<file> is that file."""
    with open(file) as f:
        who = json.load(f)
    # Keycloak takes each code once: the next one starts within 30 seconds.
    time.sleep(31 - time.time() % 30)
    token, refused = attempt(who, code(who["secret"], time.time()))
    if not token:
        sys.exit("the right password and code were refused at the " + refused)
    try:
        if body and body.startswith("@"):
            with open(body[1:], "rb") as f:
                data = f.read()
        else:
            data = json.loads(body) if body else None
        answer = call("https://api." + domain + path, data, token, method)
    except urllib.error.HTTPError as e:
        sys.exit("%s %s: %d %.600s" % (method, path, e.code, e.read().decode()))
    print(answer if isinstance(answer, str) else json.dumps(answer))


if do == "make":
    make(sys.argv[5])
elif do == "arrive":
    arrive(sys.argv[5])
elif do == "sign-in":
    sign_in()
elif do == "open":
    open_app(*sys.argv[5:])
elif do == "ask":
    ask(*sys.argv[5:])
else:
    with open(file) as f:
        print(json.load(f)["name"])
