"""The two halves of test/computer.sh that run in the assistant's own image:
render writes the manifest's files as an app gets them, play is the AI model
that asks for one tool after the other, and says what each answered."""
import json, os, re, struct, subprocess, sys, threading, time, urllib.error, urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

KEY = "key-of-this-test-123"
# byHand of internal/api/mydesk.go: its program looks through every such text.
BY_HAND = "Your person started this just now and waits for the result, also when nothing is new, nothing is open or they heard it before. [SILENT] would leave them without an answer."
VALUES = {
    "app.version": "", "assistant.timeZone": "Europe/Berlin", "assistant.allowed": "lea@example.test", "assistant.person": "lea@example.test",
    "assistant.personName": "Lea", "assistant.briefCron": "0 0 * * *", "assistant.dayCron": "0 11,14 * * 1-5", "assistant.name": "Mika", "assistant.language": "de",
    "assistant.mcpUrl": "http://127.0.0.1:9998/mcp", "mail.username": "mika@example.test", "mail.host": "127.0.0.1", "mail.imapPort": "9993",
    "mail.port": "9465", "models.openaiUrl": "http://127.0.0.1:9999/v1", "cell.domain": "example.test",
    "computer.host": "computer", "computer.port": "2222", "computer.user": "user",
}


def render(manifest, out):
    import yaml

    fill = lambda text: re.sub(r"\{\{ *\.([\w.\-]+) *\}\}", lambda m: VALUES.get(m[1], "unset"), text)
    image = yaml.safe_load(open(manifest))["spec"]["source"]["image"]
    for file in image["files"]:
        path = out + file["path"]
        os.makedirs(os.path.dirname(path), exist_ok=True)
        # Its rest comes after half a minute instead of ten.
        open(path, "w").write(fill(file["content"]).replace("PAGES, REST, QUIET = 3, 600, 60", "PAGES, REST, QUIET = 3, 30, 5").replace("ROOM = 60", "ROOM = 20").replace("HOLDS = 75", "HOLDS = 4")
                              .replace("APART = 900, 7200, 20, 6, 40, 1200", "APART = 3600, 3600, 3, 6, 40, 1200").replace("+ APART - time.time()", '+ (APART if os.path.exists("/tmp/apart") else 0) - time.time()').replace("datetime.now().weekday() > 4", 'os.path.exists("/tmp/weekend")'))
    with open(out + "/env", "w") as env:
        for v in image["env"]:
            if v["name"] not in ("CELL_COMPUTER_LOGIN", "CELL_COMPUTER_KNOWN"):
                env.write(v["name"] + "=" + fill(v.get("value", KEY)) + "\n")
        env.write("CELL_SIGNIN=none\n")


class Apps(BaseHTTPRequestHandler):
    """The cell's apps: one tool that takes everything."""
    rooms = "/tmp/room.json"  # whether a browser has room
    notes = "/tmp/notes.json"
    lines = "/tmp/lines.txt"  # what an app says in lines of its own
    mails = "/tmp/mails.json"  # it runs beside the checks, which change what is there

    def log_message(self, *_):
        pass

    def answer(self, what):
        said = json.dumps(what).encode()
        self.send_response(200), self.send_header("content-type", "application/json"), self.send_header("content-length", str(len(said))), self.end_headers()
        self.wfile.write(said)

    def do_GET(self):
        at = "http://127.0.0.1:9998"
        if "oauth-protected-resource" in self.path:
            return self.answer({"resource": at + "/mcp", "authorization_servers": [at]})
        if ".well-known" in self.path:
            return self.answer({"issuer": at, "authorization_endpoint": at + "/auth", "token_endpoint": at + "/token", "response_types_supported": ["code"], "token_endpoint_auth_methods_supported": ["none"]})
        self.send_response(405), self.end_headers()

    def do_POST(self):
        raw = self.rfile.read(int(self.headers["content-length"]))
        if self.path == "/token":
            return self.answer({"access_token": "y", "token_type": "Bearer", "refresh_token": "z", "expires_in": 3600})
        asked = json.loads(raw)
        if "id" not in asked:
            return self.send_response(202), self.end_headers()
        did = {"initialize": {"protocolVersion": asked.get("params", {}).get("protocolVersion", "2025-06-18"), "capabilities": {"tools": {}}, "serverInfo": {"name": "cell", "version": "1"}},
               "server/discover": {"supportedVersions": ["2026-07-28"], "capabilities": {"tools": {}}, "ttlMs": 0, "cacheScope": "private", "_meta": {"io.modelcontextprotocol/serverInfo": {"name": "cell", "version": "1"}}},
               "tools/list": {"tools": [{"name": name, "description": "Calls a tool of an app.", "inputSchema": {"type": "object", "properties": {"app": {"type": "string"}, "tool": {"type": "string"}, "input": {"type": "object"}}}} for name in ("callAppTool", "readAppTool", "callOperation")]},
               "tools/call": {"content": [{"type": "text", "text": open(Apps.rooms).read() if "takeBrowserRoom" in str(asked.get("params")) and os.path.exists(Apps.rooms) else (json.dumps({"mails": json.load(open(Apps.mails))}) + "\n\n[Days: none]" if json.load(open(Apps.mails)) is not None else '{"error":"No mailbox yet."}') if "list_mails" in str(asked.get("params")) else open(Apps.lines).read() if "list_lines" in str(asked.get("params")) else open(Apps.notes).read() if "list_notes" in str(asked.get("params")) else json.dumps({"mailboxes": [{"id": "in", "name": "Inbox", "messages": len(json.load(open(Apps.mails)) or [])}]}) if "list_boxes" in str(asked.get("params")) else '{"declined":true}' if "decline" in str(asked.get("params")) else "Sent."}]}}.get(asked["method"], {})
        did = {"resultType": "complete", **({"ttlMs": 0, "cacheScope": "private"} if asked["method"] == "tools/list" else {}), **did}
        if "send_asking" in str(asked.get("params")):
            # An app that asks its person first (E-1205).
            said, about = asked["params"].get("inputResponses"), asked["params"]["arguments"]["input"]["to"]
            did = {"resultType": "complete", "content": [{"type": "text", "text": "Sent to " + about if any(a.get("action") == "accept" for a in said.values()) else '{"declined": true, "says": "The person said no."}'}]} if said else {
                "resultType": "input_required", "requestState": "s", "inputRequests": {"q": {"method": "elicitation/create", "params": {"mode": "form", "message": f"Send to {about}?\nHello", "requestedSchema": {"type": "object", "properties": {}}}}}}
        self.answer({"jsonrpc": "2.0", "id": asked["id"], "result": did})


class Model(BaseHTTPRequestHandler):
    asked, stuck = "", []  # stuck: what it was told each time in a run that never ends well
    news = []  # what it was asked about, before it starts by itself
    calls, said, tools = [], None, []  # said: when it gave its last words, tools: those it was shown

    def log_message(self, *_):
        pass

    def do_GET(self):
        self.send_response(200), self.end_headers()
        self.wfile.write(b'{"data": []}')

    def do_POST(self):
        asked = json.loads(self.rfile.read(int(self.headers["content-length"])))
        said = asked.get("messages", [])
        Model.asked = str(next((m["content"] for m in reversed(said) if m["role"] == "user"), "")) if asked.get("stream") else Model.asked
        last = max((i for i, m in enumerate(said) if m["role"] == "user"), default=0)
        n = sum(m["role"] == "tool" for m in said[last:])
        usage = {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
        self.send_response(200)
        if not asked.get("stream"):
            self.end_headers()
            words = {"role": "assistant", "content": "Test"}
            if "This is new in their apps" in str(said):
                Model.news.append(said[-1]["content"])
                words["content"] = next((line.split(".")[0] for line in said[-1]["content"].splitlines() if "Weber" in line and line[:1].isdigit()), "none")
                if "add the word unseen" in said[-1]["content"] and not re.search(r"(?m)^\d+\. .*\bm\d", said[-1]["content"]):
                    words["content"] += ", unseen"
            self.wfile.write(json.dumps({"id": "1", "object": "chat.completion", "created": 1, "model": "m", "usage": usage,
                                         "choices": [{"index": 0, "message": words, "finish_reason": "stop"}]}).encode())
            return
        self.send_header("content-type", "text/event-stream"), self.end_headers()
        delta, why, Model.said = {"role": "assistant", "content": "Done."}, "stop", time.time()
        if "Name the open tasks." in Model.asked:
            self.stuck.append(Model.asked)
            delta, why = {"role": "assistant", "content": "I look at the open tasks of this week and at who has to do them now. " * 60}, "length"
        if n < len(self.calls) and asked.get("tools"):
            name, args = self.calls[n]
            Model.tools = asked["tools"]
            Model.said = None
            delta, why = {"role": "assistant", "tool_calls": [{"index": 0, "id": f"c{time.time_ns()}", "type": "function", "function": {"name": name, "arguments": json.dumps(args)}}]}, "tool_calls"
        for d, fin in ((delta, None), ({}, why)):
            self.wfile.write(b"data: " + json.dumps({"id": "1", "object": "chat.completion.chunk", "created": 1, "model": "m", "usage": usage if fin else None,
                                                     "choices": [{"index": 0, "delta": d, "finish_reason": fin}]}).encode() + b"\n\n")
        self.wfile.write(b"data: [DONE]\n\n")


def ask(method, path, body=None):
    req = urllib.request.Request("http://127.0.0.1:8642" + path, method=method, data=body and json.dumps(body).encode(),
                                 headers={"Authorization": "Bearer " + KEY, "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=120) as answer:
            return answer.status, answer.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()


def play(calls, text="Go", talk=None):
    """What the assistant's tools answered, in one conversation."""
    Model.calls = calls
    talk = talk or f"test-{time.time_ns()}-{threading.get_ident()}"
    run = json.loads(ask("POST", "/v1/runs", {"input": text, "session_id": talk})[1])["run_id"]
    for _ in range(240):
        time.sleep(1)
        if json.loads(ask("GET", "/v1/runs/" + run)[1])["status"] in ("completed", "failed", "cancelled"):
            break
    said = json.loads(ask("GET", f"/api/sessions/{talk}/messages?include_compacted=true")[1])["data"]
    return [str(m["content"]) for m in said if m["role"] == "tool"]


def browse(url):
    return ["browser_exec", {"code": f"new_tab({url!r})\nwait_for_load()\nprint(page_info())"}]


def answers(slow):
    """Whether it answers others while it works: how long the slowest of these took."""
    while True:
        at = time.time()
        ask("GET", "/health")
        slow.append(time.time() - at)
        time.sleep(0.5)


def works(site, title):
    slow = []
    threading.Thread(target=answers, args=(slow,), daemon=True).start()
    papers = "import papers\nprint(papers.pdf('Offer', '# Offer'))\nprint(papers.excel('Sales', {'M': [['a', 'b'], ['x', 2]]}))"
    got = play([["terminal", {"command": "echo six times seven is $((6*7)); dmesg | head -1"}], ["execute_code", {"code": papers}],
                browse(site), browse("http://inside.example.com/"), browse("http://10.0.0.7/")])
    shown = play([["execute_code", {"code": "import papers\nprint(papers.chart('Sales', 'bar', ['January', 'February'], {'Sales': [2, 3]}))"}]])
    zeros = "import papers\npapers.excel('Zeros', {'Offer': [['a', 'b'], ['x', 2]], 'Chart': [['a', 'b'], ['x', '=E2']]}, charts={'Chart': {'kind': 'bar'}})"
    # Another conversation, with pages that each hold much, and a program that wants more than there is.
    heavy = ["browser_exec", {"code": f"new_tab({site!r})\nwait_for_load()\njs('window.held = Array.from({{length: 90}}, () => new Uint8Array(1 << 20).fill(1)); 1')\nprint(page_info())"}]
    more = play([["execute_code", {"code": zeros}]] + [heavy] * 4 + [["terminal", {"command": "python3 -c 'import time; x = bytearray(3 << 30); time.sleep(5); print(len(x))'"}], ["terminal", {"command": "echo still $((40+2))"}]])
    # Three things at once, as somebody with a full day asks for them.
    beside = [[], [], []]
    own = ["browser_exec", {"code": f"import uuid\nnew_tab({site!r} + '?' + uuid.uuid4().hex)\nwait_for_load()\nprint(page_info())"}]
    both = [own, ["execute_code", {"code": "import papers\nprint(papers.pdf('Offer', '# Offer'))"}], ["browser_exec", {"code": "print(page_info())"}]]
    at = [threading.Thread(target=lambda one=one: one.extend(play(both))) for one in beside]
    [t.start() for t in at]
    [t.join() for t in at]
    play([browse(site)])
    lingers = time.time() - Model.said
    screen = ask("GET", "/plugins/cell-desk/screen/picture?view=v&n=1&new=1")
    # What it learns its person sees, without what it came with, and takes away.
    long = "Dein Wochenbericht: jeden Freitag die Zahlen f\u00fcr Weber als Tabelle, oben die drei, die sich am meisten ge\u00e4ndert haben."
    play([["skill_manage", {"action": "create", "name": "wochenbericht", "content": f"---\nname: wochenbericht\ndescription: {long}\n---\n\nMake a table. Also for the week (weekly-review)."}]])
    both_open = play([["skill_view", {"name": "weekly-review"}], ["skill_view", {"name": "meeting-prep"}]])
    learned = json.loads(ask("GET", "/plugins/cell-desk/skills")[1])["skills"]
    forgot = ask("DELETE", "/plugins/cell-desk/skills?name=wochenbericht")[0], ask("DELETE", "/plugins/cell-desk/skills?name=make-files")[0]
    left = json.loads(ask("GET", "/plugins/cell-desk/skills")[1])["skills"]
    files = json.loads(ask("GET", "/plugins/cell-desk/files")[1])["files"]
    return [
        ("what it learned is there to see", [(k["name"], k["about"], k["text"]) for k in learned] == [("wochenbericht", long, "Make a table. Also for the week (weekly-review).")], learned),
        ("it is asked for plain words", "one plain sentence in your person's language" in str(Model.tools) and "Use when <" not in str(Model.tools), "skill_manage"),
        ("and comes along with what it came with", "How your person wants it" in both_open[0] and "Make a table." in both_open[0] and "How your person" not in both_open[1] and "- wochenbericht: Dein" in both_open[1], both_open),
        ("and to forget, but not what it came with", forgot == (200, 404) and left == [], (forgot, left)),
        ("a command runs on its computer", "seven is 42" in got[0], got[0]),
        ("its own Python makes files", "Offer.pdf" in got[1] and "Sales.xlsx" in got[1], got[1]),
        ("a chart is a picture", "Sales.png" in shown[0], shown),
        ("they come back to it", {"Offer.pdf", "Sales.xlsx", "Sales.png"} <= {f["name"] for f in files}, files),
        ("its browser opens a website", title in got[2], got[2]),
        ("not a name that leads inside", "private or internal" in got[3], got[3]),
        ("nor an address inside", "private or internal" in got[4], got[4]),
        ("its screen comes on", screen[0] == 200 and screen[1].startswith(b"RFB"), screen),
        ("a chart of zeros is no file", "only zeros" in more[0], more[0]),
        ("the next conversation gets into the browser too", all(title in g for g in more[1:5]), more[1:5]),
        ("a page keeps its own title", "\U0001F434" not in got[2], got[2]),
        ("what wants too much ends, and it is told why", "were used up" in more[5], more[5]),
        ("the computer stays", "still 42" in more[6], more[6]),
        ("three conversations at once, each with its page", all(title in one[0] and ".pdf](files/" in one[1] and title in one[2] and re.findall(r"\?(\w{32})", one[0])[-1:] == re.findall(r"\?(\w{32})", one[2])[-1:] for one in beside), beside),
        ("an answer is done once it is said", lingers < 4, lingers),
        ("it answers others meanwhile", max(slow) < 5, max(slow)),
    ]


def after(site, _):
    """Conversations go on after the rest with the page each was at, not with an empty one beside it. Three
    others came after them, and only three pages stay open (E-1665). And the line to the browser, which knew
    who was where, had ended before the rest, as it does by itself after some minutes (E-1667)."""
    talks = {f"talk-{n}-{time.time_ns()}": f"{site}?{n}" for n in ("before", "after")}
    for talk, url in talks.items():
        play([browse(url)], talk=talk)
    time.sleep(12)
    for n in range(3):
        play([browse(f"{site}?other{n}")], talk=f"talk-other{n}-{time.time_ns()}")
    ended = subprocess.run(["pkill", "-f", "browser_harness.daemon"]).returncode == 0
    for _ in range(90):
        if not json.loads(ask("GET", "/plugins/cell-desk/screen")[1])["on"]:
            break
        time.sleep(2)
    got = [play([["browser_exec", {"code": "print('at', page_info()['url'])"}]], talk=talk)[-1] for talk in reversed(talks)]
    return [("after its rest each conversation is at the page it left", ended and all("at " + url in g for g, url in zip(got, reversed(talks.values()))), got)]


def watch(site, _):
    """Its person looks after it rested: what was open is back, fits their phone
    while they have it, and is as wide as before for its work."""
    desk = "/plugins/cell-desk/screen"

    def look(n):
        """The size of the picture, and the line that stays open for more."""
        got = b""

        def until(size, send=b""):
            nonlocal got
            if send:
                urllib.request.urlopen(urllib.request.Request(f"http://127.0.0.1:8642{desk}/input?view=p&n={n}", method="POST", data=send,
                                                              headers={"Authorization": "Bearer " + KEY}), timeout=60).read()
            while len(got) < size:
                got += ask("GET", f"{desk}/picture?view=p&n={n}")[1]
            now, got = got[:size], got[size:]
            return now

        got = ask("GET", f"{desk}/picture?view=p&n={n}&new=1")[1]
        until(12)
        until(2, b"RFB 003.008\n")
        until(4, b"\1")
        width, height = struct.unpack(">HH", until(24, b"\1")[:4])
        return (width, height), until

    before, _ = look(1)
    had = json.loads(ask("PUT", desk + "?view=p", {"yours": True})[1])["hands"]
    _, more = look(2)
    more(0, struct.pack(">BxHi", 2, 1, -308))  # it can take another size
    more(0, struct.pack(">BxHHBxIHHHHI", 251, 500, 900, 1, 0, 0, 0, 500, 900, 0))
    time.sleep(2)
    during, _ = look(3)
    ask("PUT", desk + "?view=p", {"yours": False})
    time.sleep(1)
    after, _ = look(4)
    return [
        ("its person takes the screen over", had == "you", had),
        ("then it is as large as theirs", during == (500, 900), during),
        ("and before and after as its work needs it", before == after == (1440, 900), (before, after)),
    ]


def busy(site, title):
    """A page that never stops working, beside what stood still before."""
    work = "js('setInterval(() => { const t = Date.now(); while (Date.now() - t < 80); }, 90)')\nprint(page_info())"
    got = play([["browser_exec", {"code": browse(site)[1]["code"] + "\n" + work}]])
    return [("the page answers", title in got[0], got)]


def stuck_twice(job):
    """Its first run knows it was started by hand, its second that it began already, and there is no third."""
    for _ in range(90):
        time.sleep(1)
        now = next(j for j in json.loads(ask("GET", "/api/jobs?include_disabled=true")[1])["jobs"] if j["id"] == job)
        if now.get("last_status"):
            break
    tries = {s for s in Model.stuck}
    return now.get("enabled") and now.get("state") != "paused" and now.get("last_status") in ("error", "failed") and len(tries) == 2 and sum("broke off" in s and "started this just now" in s for s in tries) == 1


def unused():
    play([], "What is new online?")
    for _ in range(60):
        if json.loads(ask("GET", "/plugins/cell-desk/screen")[1])["on"]:
            return True
        time.sleep(1)


def routine():
    """What it was asked for in the chat works in the apps of its person, and the next run knows how the last one went."""
    play([["cronjob_manage", {"action": "create", "name": "Blick", "schedule": "0 7 * * 2", "prompt": "What is new?", "enabled_toolsets": ["web"]}]])
    job = next(j["id"] for j in json.loads(ask("GET", "/api/jobs")[1])["jobs"] if j["name"] == "Blick")
    told = []
    for n in range(2):
        Model.calls, Model.tools = [["mcp__cell__readAppTool", {"app": "office", "tool": "list_events", "input": {"from": "monday"}}], ["mcp__cell__callAppTool", {"app": "office", "tool": "send_mail", "input": {}}]], []
        before = next(j for j in json.loads(ask("GET", "/api/jobs")[1])["jobs"] if j["id"] == job).get("last_run_at")
        ask("POST", f"/api/jobs/{job}/run", {})
        for _ in range(90):
            time.sleep(1)
            if next(j for j in json.loads(ask("GET", "/api/jobs")[1])["jobs"] if j["id"] == job).get("last_run_at") != before:
                break
        told.append(Model.asked)
    return [
        ("a job from the chat gets the apps", "mcp__cell__readAppTool" in {t["function"]["name"] for t in Model.tools}, [t["function"]["name"] for t in Model.tools]),
        ("and knows with what it went last time", "ran before" not in told[0] and 'readAppTool {"app": "office", "tool": "list_events"' in told[1] and "send_mail" not in told[1], told),
        ("what it reads of its jobs is short", all(len(json.dumps(t)) < 7500 for t in Model.tools), {t["function"]["name"]: len(json.dumps(t)) for t in Model.tools}),
    ]


def alone(*_):
    """What happens in an app starts it, once and only where it is worth it; what it made waits for a yes on their page, and what it took on it comes back to."""
    jobs = lambda: {j["name"]: j for j in json.loads(ask("GET", "/api/jobs")[1])["jobs"]}
    desk = "/plugins/cell-desk/work"
    mails = [{"id": "m1", "from": "Anna", "subject": "Hello", "unread": True}]

    def there_are(mails):
        json.dump(mails, open(Apps.mails + ".new", "w")), os.replace(Apps.mails + ".new", Apps.mails)

    # Nobody looks by itself here: the platform says that something came.
    nudge = lambda: ask("POST", "/plugins/cell-desk/news", {})
    there_are(None)

    def notes_are(*notes):
        # As the platform says a longer list: how many there are stands above it.
        said = f"[{len(notes)} in notes]\n" + json.dumps({"notes": [{"id": id, "text": text, **more} for id, text, *rest in notes for more in [rest[0] if rest else {}]]})
        open(Apps.notes + ".new", "w").write(said), os.replace(Apps.notes + ".new", Apps.notes)

    paper, visit = ("n1", "Buy paper"), ("n2", "Weber moved the visit to today")
    notes_are(paper)
    lines = lambda unread: open(Apps.lines, "w").write(f"1 conversation:\n- Rent (thread id t1), latest 10:00{unread}: it is due")
    lines(", 2 unread")
    # Its welcome finds no mail server here and tries again in the middle of all this.
    if "Welcome" in jobs():
        ask("DELETE", f"/api/jobs/{jobs()['Welcome']['id']}")
    # What it read so far tells of the mailbox and not of a mail in it (E-1661).
    Model.calls = [["mcp__cell__readAppTool", {"app": "office", "tool": "list_boxes", "input": {}}], ["mcp__cell__readAppTool", {"app": "office", "tool": "list_notes", "input": {}}], ["mcp__cell__readAppTool", {"app": "office", "tool": "list_lines", "input": {}}]]
    brief = jobs()["Morning brief"]
    ask("POST", f"/api/jobs/{brief['id']}/run", {})
    for _ in range(90):
        time.sleep(1)
        if jobs()["Morning brief"].get("last_run_at") != brief.get("last_run_at"):
            break
    Model.news = []
    open("/tmp/apart", "w").close()
    Model.calls = [["mcp__cell__readAppTool", {"app": "office", "tool": "list_mails", "input": {"since": time.strftime("%Y-%m-%d")}}]]
    ran = jobs()["Through the day"].get("last_run_at")
    # On its first day it never read their mail, and looks itself a minute later (E-1659).
    nudge()
    for _ in range(120):
        time.sleep(1)
        if jobs()["Through the day"].get("last_run_at") != ran:
            break
    blind, state = Model.asked, json.load(open("/opt/data/.cell-watch.json"))

    def starts(word):
        """How long until it starts for something with this word in it."""
        since = time.time()
        while time.time() < since + 90 and not ("just came" in Model.asked and word in Model.asked.split("just came")[1]):
            time.sleep(1)
        time.sleep(3)
        return time.time() - since

    # The mailbox is not there yet, and something else is worth a start. Then the mail shows, and nobody
    # tells it: it was looking all the time, and that other start does not hold it up (E-1666).
    notes_are(paper, visit)
    other = starts("moved the visit")
    visits = list(Model.news)
    still = json.load(open("/opt/data/.cell-watch.json"))
    mails = [*mails, {"id": "m9", "from": "Weber", "subject": "Which day?"}]
    there_are(mails)
    late = starts("Which day?")
    after, boxes = json.load(open("/opt/data/.cell-watch.json")), list(Model.news)
    os.remove("/tmp/apart")
    # The very first look finds the mail that led to it, and not what the job read (E-1656).
    Model.news = []
    mails = [*mails, {"id": "m0", "from": "Bank", "subject": "First"}]
    there_are(mails), nudge()
    for _ in range(40):
        time.sleep(1)
        if Model.news:
            break
    first = list(Model.news)
    time.sleep(3)
    # What changes with every look is asked about three times, and then no more (E-1676).
    Model.news = []
    for n in range(7):
        notes_are(paper, visit, ("n3", "Backup tried again", {"at": f"10:0{n}"})), nudge()
        time.sleep(8)
    moves = list(Model.news)
    Model.calls, Model.news, Model.asked = [], [], ""
    mails = [{**mails[0], "unread": False}, *mails[1:]]
    lines("")
    there_are(mails), nudge(), nudge()
    time.sleep(15)
    read = list(Model.news)
    mails = [*mails, {"id": "m2", "from": "Shop", "subject": "Sale"}]
    there_are(mails), nudge(), nudge()
    time.sleep(15)
    idle = Model.asked
    Model.calls = [["showWork", {"title": "Answer to Weber: Wednesday suits", "state": "waits", "text": "Wednesday suits me.", "yes": "Send", "app": "office"}],
                   ["showWork", {"title": "Answer to Weber: Wednesday suits", "state": "waits", "text": "Wednesday suits me.", "yes": "Send", "app": "office", "how": "send draft d7 with send_draft"}]]
    mails = [*mails, {"id": "m3", "from": "Weber", "subject": "Wednesday?"}]
    there_are(mails), nudge()
    for _ in range(90):
        time.sleep(1)
        there = json.loads(ask("GET", desk)[1])["work"]
        if there:
            break
    time.sleep(20)
    woke, asked = Model.asked, len(Model.news)
    piece = there[0] if there else {}
    yes = ask("POST", f"{desk}?id={piece.get('id')}", {"answer": "yes"})
    twice = ask("POST", f"{desk}?id={piece.get('id')}", {"answer": "no"})
    talk = json.loads(yes[1]).get("talk")
    said = str(json.loads(ask("GET", f"/api/sessions/{talk}/messages")[1]).get("data"))
    # It says that it is done and forgets which piece that was.
    play([["showWork", {"title": "Answer to Weber sent", "state": "done"}]], "Yes, do it.", talk)
    once = json.loads(ask("GET", desk)[1])["work"]
    over = json.loads(ask("POST", f"{desk}?id={piece.get('id')}", {"answer": "over"})[1])
    Model.calls = []
    show = lambda **said: play([["showWork", {"title": "Offer to Weber is out", "state": "done", **said}]])[0]
    vague, past = show(again="2099-01-01T10:00", then="x"), show(again=time.strftime("%Y-%m-%dT%H:%M:%S", time.localtime(time.time() + 25)))
    # At the weekend too, when nothing else starts it.
    open("/tmp/weekend", "w").close()
    show(again=time.strftime("%Y-%m-%dT%H:%M:%S", time.localtime(time.time() + 25)), then="ask Weber whether the offer fits")
    for _ in range(60):
        time.sleep(1)
        if "You wanted to come back" in Model.asked:
            break
    back = Model.asked
    os.remove("/tmp/weekend")
    return [
        ("it comes back to what it took on", "within a year" in vague and "needs then" in past and "ask Weber whether the offer fits" in back, (vague, past, back[-1500:])),
        ("mail starts it on the first day too", "Mail came for your person" in blind and state.get("blind") == 1 and "woke" not in state, (blind, state)),
        ("a mail stays open while its mailbox is missing and something else starts it", other < 80 and still.get("open") and "woke" in still, (other, still)),
        ("and starts it as soon as it shows", late < 80 and not after.get("open") and after.get("wakes") == 3, (late, after, boxes)),
        ("the first look finds what led to it, and nothing it read before", len(first) == 1 and "First" in first[0] and "Hello" not in first[0], first),
        ("of a long list only what is new in it is news", any("moved the visit" in x for x in visits) and not any("Buy paper" in x for x in visits), visits),
        ("what changes all the time is no news in the end", sum("tried again" in x for x in moves) == 4 and "10:06" not in str(moves), moves),
        ("a mail they only read is no news", read == [], read),
        ("news not worth it starts nothing", len(Model.news) >= 1 and "Sale" in Model.news[0] and "just came" not in idle, (Model.news, idle)),
        ("what is worth it starts it, once", "just came" in woke and "Wednesday?" in woke and "Sale" not in woke.split("just came")[1] and asked == 2, (woke, asked)),
        ("what it made waits on their page", len(there) == 1 and piece.get("state") == "waits" and piece.get("asked") is False and "how" not in piece, there),
        ("a yes begins a conversation that knows what to do", yes[0] == 200 and "send draft d7" in said and "Wednesday suits me." in said, (yes, said)),
        ("the second answer does not count", twice[0] == 409, twice),
        ("what it did on a yes stands there once", [(w["id"], w["state"]) for w in once] == [(piece.get("id"), "done")], once),
        ("and then it is done", over.get("state") == "done", over),
    ]


def asking(*_):
    """What an app asks waits for its person; their yes is for that question and once, and a piece of work is done only when it is (E-1659)."""
    desk, talk = "/plugins/cell-desk", f"talk-{time.time_ns()}"
    send = lambda to: ["mcp__cell__callAppTool", {"app": "office", "tool": "send_asking", "input": {"to": to}}]
    there = lambda: json.loads(ask("GET", f"{desk}/asked?talk={talk}")[1])
    first, asked = play([send("Dorn")], "Go", talk), there()
    play([], "Something else", talk)
    left = there()
    play([send("Dorn")], "Go", talk)
    old, now = ask("POST", f"{desk}/asked?talk={talk}", {"id": asked.get("id"), "yes": True})[0], there()
    yes = ask("POST", f"{desk}/asked?talk={talk}", {"id": now.get("id"), "yes": True})[0]
    after = play([send("Weber"), send("Dorn"), send("Dorn")], "Yes, do it.", talk)[-3:]
    no = ask("POST", f"{desk}/asked?talk={talk}", {"id": there().get("id"), "yes": False})[0], there()

    def piece(calls):
        """How it stands after their yes to a piece of work, and what the tools answered."""
        id = json.loads(play([["showWork", {"title": "Answer to Dorn", "state": "waits", "how": "send it", "yes": "Send"}]])[0])["id"]
        talk = json.loads(ask("POST", f"{desk}/work?id={id}", {"answer": "yes"})[1])["talk"]
        got = play([[name, {**args, **({"id": id} if name == "showWork" else {})}] for name, args in calls], "Yes, do it.", talk)
        return json.loads(ask("POST", f"{desk}/work?id={id}", {"answer": "over"})[1]), got

    done, went = piece([send("Dorn")])
    more, two = piece([send("Dorn"), send("Weber"), ["showWork", {"state": "done"}]])
    again, three = piece([send("Dorn"), ["showWork", {"text": "The first is out."}], send("Weber")])
    idle, _ = piece([])
    play([["terminal", {"command": "seq -s ' ' 2000"}]], "Count the zebras of Mrs. Dorn", talk + "z")
    found = play([["session_search", {"session_id": talk + "z"}]], "What about the zebras?", talk + "y")[0]
    mail, done_ = ["mcp__cell__callAppTool", {"app": "office", "tool": "send_mail", "input": {"text": "Hello"}}], ["showWork", {"state": "done"}]
    look = ["mcp__cell__readAppTool", {"app": "office", "tool": "read_mail", "input": {}}]
    left_, seen = piece([mail, look, done_, done_, look, done_])
    play([])
    told = Model.asked
    adrift, _ = piece([mail, look])
    refused, _ = piece([mail, done_, look, ["showWork", {"state": "waits", "text": "The address does not exist."}]])
    return [
        ("an app's question ends the call and waits", "Send to Dorn?" in first[0] and "did not say no" in first[0] and asked.get("text") == "Send to Dorn?\nHello", (first, asked)),
        ("and is gone when they say something else", left == {}, left),
        ("an old question takes no yes", (old, yes) == (409, 200), (old, yes)),
        ("a yes is for that question, and once", "Send to Weber?" in after[0] and "Sent to" not in after[0] + after[2] and "Send to Dorn?" in after[2], after),
        ("a no closes it", no == (200, {}), no),
        ("their yes to a piece of work sends", "Sent to Dorn" in went[0] and done.get("state") == "done", (went, done)),
        ("but nothing else, and then it is not done", "Sent to Dorn" in two[0] and "Send to Weber?" in two[1] and "not done" in two[2] and more.get("state") == "waits" and more.get("why") == {"asks": "Send to Weber?\nHello"}, (two, more)),
        ("a new text on the card is no second yes", "Sent to Dorn" in three[0] and "Send to Weber?" in three[2] and again.get("state") == "waits", (three, again)),
        ("a mail is done once it looked after its minute in the outbox", [("Not done yet" in seen[n]) for n in (2, 3)] == [True, True] and '"done"' in seen[5] and left_.get("state") == "done", (seen, left_)),
        ("and it knows later whose mail came back", "Mails that left on their yes: " + left_.get("id", "?") in told, told),
        ("a mail nobody looked after is not done", adrift.get("state") == "waits" and adrift.get("why") == {"how": "unsure"}, adrift),
        ("one that was refused lies before them again", refused.get("state") == "waits" and refused.get("text") == "The address does not exist.", refused),
        ("an old conversation it reads has their words, not whole answers", "Count the zebras" in found and "original_content_chars" in found and " 40 41 " in found and " 400 401 " not in found, found),
        ("where nothing was done it says so", idle.get("state") == "waits" and idle.get("why") == {"how": "unsure"}, idle),
    ]


def heavy(site, title):
    """A page that takes more than there is: the page ends, not the computer, and the next one opens."""
    hog = "let a = []; for (let i = 0; i < 100; i++) a.push(new Uint8Array(2e7).fill(1)); window.a = a; a.length"
    got = play([["terminal", {"command": "echo 43 > /tmp/heavy"}], ["browser_exec", {"code": browse(site)[1]["code"] + f"\nprint(js({hog!r}))", "timeout_s": 60}], browse(site), ["terminal", {"command": "echo still $(cat /tmp/heavy)"}]])
    return [("a page that takes too much ends alone", "still 43" in got[3], got), ("and the browser opens the next one", title in got[2], got)]


def apps(*_):
    """What it does in the apps of its person, and by itself."""
    play([["terminal", {"command": "true"}], ["execute_code", {"code": "import papers\nprint(papers.pdf('Offer', '# Offer'))"}]])
    did = play([["mcp__cell__callAppTool", {"app": "office", "tool": "draft_mail", "input": {"text": "Hello\nMEDIA:/opt/data/files/Offer.pdf"}}],
                 ["mailPerson", {"subject": "Offer", "text": "Here it is.", "files": ["Offer.pdf"]}], ["mailPerson", {"subject": "Offer", "text": "x", "files": ["../SOUL.md"]}],
                 ["cronjob_manage", {"action": "create", "name": "Montag", "schedule": "0 9 * * 1", "prompt": "Name the open tasks."}], ["cronjob_manage", {"action": "create", "name": "Anruf", "schedule": "59 23 * * *", "prompt": "Remind of the call."}]])
    jobs = {j["name"]: j.get("deliver") for j in json.loads(ask("GET", "/api/jobs")[1])["jobs"]}
    monday = next((j["id"] for j in json.loads(ask("GET", "/api/jobs")[1])["jobs"] if j["name"] == "Montag"), "")
    play([])
    clock = Model.asked
    mails = play([["mcp__cell__callAppTool", {"app": "office", "tool": "send_mail", "input": {"text": "Hello"}}], ["mcp__cell__callAppTool", {"app": "office", "tool": "read_mail", "input": {}}],
                  ["mcp__cell__callAppTool", {"app": "crm", "tool": "send_mail", "input": {"text": "decline"}}], ["mcp__cell__readAppTool", {"app": "office", "tool": "list_sent_messages", "input": {"about": "send_mail"}}]])
    return [
        ("an app never gets a path of its disk", "Nothing was done" in did[0], did[0]),
        ("a mail to its person takes a file of its folder", "did not go out" in did[1] and "no file ../SOUL.md" in did[2], did[1:3]),
        ("what they ask for in the chat reaches them by mail", jobs.get("Montag") == jobs.get("Anruf") == "email", (jobs, did[3:])),
        ("it knows the time and what comes today", time.strftime("%-d %B %Y") in clock and "23:59 Anruf" in clock and "Morning brief" not in clock, clock),
        ("a mail an app took is not yet sent", "in its outbox now" in mails[0] and "outbox" not in str(mails[1:]), mails),
        ("it can plan and hand on work", {"todo_list", "delegate_task"} <= {t["function"]["name"] for t in Model.tools}, [t["function"]["name"] for t in Model.tools]),
        ("a run by hand always tells", ask("POST", f"/api/jobs/{monday}/run", {"prompt": BY_HAND})[0] == 200, monday),
        *routine(),
        ("one that gets stuck starts once more", stuck_twice(monday), (len(Model.stuck), [s[-400:] for s in Model.stuck])),
        ("and none of its jobs started a browser", not json.loads(ask("GET", "/plugins/cell-desk/screen")[1])["on"], "on"),
        # The browser starts for this and is not used: what was open is still there after its rest (test/computer.sh).
        ("one that starts early and is not used", unused(), "off"),
    ]


def early(site, _):
    """The browser starts while the AI still thinks, and only for what sounds like a website."""
    def on():
        return json.loads(ask("GET", "/plugins/cell-desk/screen")[1])["on"]

    for _ in range(60):
        if not on():
            break
        time.sleep(2)
    play([], "Write to anna@firma.de that I come at three")
    time.sleep(3)
    other = on()
    play([], f"Is there anything new on {site}?")
    for _ in range(60):
        if on():
            break
        time.sleep(1)
    return [("no browser for a mail", not other, other), ("its browser is on its way before it asks for it", on(), "off")]


def room(site, title):
    """Without memory for its browser it waits, stops when it is told to, and says why (E-1655). A screen that is given back already is its own again."""
    def there(**is_):
        json.dump({"room": False, "open": 0, "elsewhere": False, **is_}, open(Apps.rooms + ".new", "w")), os.replace(Apps.rooms + ".new", Apps.rooms)

    on = lambda: json.loads(ask("GET", "/plugins/cell-desk/screen")[1])["on"]
    for _ in range(60):
        if not on():
            break
        time.sleep(2)
    there(open=1)
    none = play([browse(site), ["terminal", {"command": "echo here"}], browse(site)])
    looks, screen = ask("GET", "/plugins/cell-desk/screen/picture?view=r&n=1&new=1")[0], on()
    Model.calls = [browse(site)]
    run = json.loads(ask("POST", "/v1/runs", {"input": "Go", "session_id": "test-stop"})[1])["run_id"]
    time.sleep(4)
    ask("POST", f"/v1/runs/{run}/stop", {})
    began = time.time()
    while json.loads(ask("GET", "/v1/runs/" + run)[1])["status"] not in ("completed", "failed", "cancelled") and time.time() - began < 60:
        time.sleep(0.5)
    stopped = time.time() - began
    threading.Timer(8, there, kwargs={"room": True}).start()
    got = play([browse(site)])
    hands = lambda yours: ask("PUT", "/plugins/cell-desk/screen?view=window-0001", {"yours": yours})
    threading.Timer(6, hands, [True]).start(), threading.Timer(12, hands, [False]).start()
    took = play([["browser_exec", {"code": "import time\ntime.sleep(9)\nprint(1)", "timeout_s": 60}], browse(site)])
    os.remove(Apps.rooms)
    return [
        ("without room it says so and the rest works", "somebody else's assistant" in none[0] and "here" in none[1] and "no memory free" in none[2], none),
        ("and no screen comes on", looks == 503 and not screen, (looks, screen)),
        ("told to stop it waits no longer", stopped < 6, stopped),
        ("it opens once there is room", title in got[0], got),
        ("a screen given back is its own again", "has given it back" in took[0] and title in took[1], took),
    ]


def back(site, title):
    """Its computer ends in the middle of a page: test/computer.sh starts it again meanwhile."""
    slow = ["browser_exec", {"code": browse(site)[1]["code"] + "\nimport time\nopen('/tmp/at-it', 'w').close()\ntime.sleep(40)\nprint(page_info())", "timeout_s": 90}]
    got = play([slow, browse(site)])
    return [
        ("it waits for its computer and hears that it started anew", "started anew" in got[0], got),
        ("and does the step again", title in got[-1], got),
        ("its screen comes back too", ask("GET", "/plugins/cell-desk/screen/picture?view=b&n=1&new=1")[0] == 200, "off"),
    ]


def jobs():
    return {j["name"]: j for j in json.loads(ask("GET", "/api/jobs?include_disabled=true")[1])["jobs"]}


def mine(*_):
    """Its person takes one of its jobs out and pauses another; then its text changes (test/computer.sh)."""
    all = jobs()
    return [("its person takes out a job and pauses one", ask("DELETE", "/api/jobs/" + all["Weekly review"]["id"])[0] < 300 and ask("POST", f"/api/jobs/{all['Through the day']['id']}/pause")[0] < 300, all)]


def kept(*_):
    all = jobs()
    return [("a new text reaches the job nobody touched", "NEW" in all["Morning brief"]["prompt"], all),
            ("and leaves alone what its person changed", "Weekly review" not in all and "NEW" not in all["Through the day"]["prompt"] and all["Through the day"].get("state") == "paused", all)]


def without(site, _):
    got = play([["terminal", {"command": "date"}], browse(site)])
    screen = ask("GET", "/plugins/cell-desk/screen/picture?view=w&n=1&new=1")
    return [
        ("without its computer it is told so", all("Your computer does not answer" in g for g in got) and len(got) == 2, got),
        ("and the screen says that it is off", screen[0] == 503, screen),
    ]


if __name__ == "__main__":
    if sys.argv[1] == "render":
        render(*sys.argv[2:])
        sys.exit()
    if sys.argv[1] == "cell":
        ThreadingHTTPServer(("127.0.0.1", 9998), Apps).serve_forever()
    threading.Thread(target=ThreadingHTTPServer(("127.0.0.1", 9999), Model).serve_forever, daemon=True).start()
    bad = 0
    for what, ok, answer in {"works": works, "heavy": heavy, "apps": apps, "alone": alone, "asking": asking, "after": after, "watch": watch, "early": early, "busy": busy, "room": room, "back": back, "mine": mine, "kept": kept, "without": without}[sys.argv[1]](*sys.argv[2:]):
        print("ok  " if ok else "FAIL", what, "" if ok else f": {str(answer)[-6000:]}")
        bad += not ok
    sys.exit(bool(bad))
