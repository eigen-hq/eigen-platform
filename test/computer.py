"""The two halves of test/computer.sh that run in the assistant's own image:
render writes the manifest's files as an app gets them, play is the AI model
that asks for one tool after the other, and says what each answered."""
import json, os, re, struct, sys, threading, time, urllib.error, urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

KEY = "key-of-this-test-123"
VALUES = {
    "app.version": "", "assistant.timeZone": "Europe/Berlin", "assistant.allowed": "lea@example.test", "assistant.person": "lea@example.test",
    "assistant.personName": "Lea", "assistant.briefCron": "0 7 * * 1-5", "assistant.dayCron": "0 11,14 * * 1-5", "assistant.name": "Mika", "assistant.language": "de",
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
        open(path, "w").write(fill(file["content"]).replace("PAGES, REST, QUIET = 3, 600, 60", "PAGES, REST, QUIET = 3, 30, 5"))
    with open(out + "/env", "w") as env:
        for v in image["env"]:
            if v["name"] not in ("CELL_COMPUTER_LOGIN", "CELL_COMPUTER_KNOWN"):
                env.write(v["name"] + "=" + fill(v.get("value", KEY)) + "\n")
        env.write("CELL_SIGNIN=none\n")


class Model(BaseHTTPRequestHandler):
    calls, said, tools = [], None, []  # said: when it gave its last words, tools: those it was shown

    def log_message(self, *_):
        pass

    def do_GET(self):
        self.send_response(200), self.end_headers()
        self.wfile.write(b'{"data": []}')

    def do_POST(self):
        asked = json.loads(self.rfile.read(int(self.headers["content-length"])))
        said = asked.get("messages", [])
        last = max((i for i, m in enumerate(said) if m["role"] == "user"), default=0)
        n = sum(m["role"] == "tool" for m in said[last:])
        usage = {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
        self.send_response(200)
        if not asked.get("stream"):
            self.end_headers()
            words = {"role": "assistant", "content": "Test"}
            self.wfile.write(json.dumps({"id": "1", "object": "chat.completion", "created": 1, "model": "m", "usage": usage,
                                         "choices": [{"index": 0, "message": words, "finish_reason": "stop"}]}).encode())
            return
        self.send_header("content-type", "text/event-stream"), self.end_headers()
        delta, why, Model.said = {"role": "assistant", "content": "Done."}, "stop", time.time()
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


def play(calls, text="Go"):
    """What the assistant's tools answered, in one conversation."""
    Model.calls = calls
    talk = f"test-{time.time_ns()}-{threading.get_ident()}"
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
    more = play([["execute_code", {"code": zeros}]] + [heavy] * 4 + [["terminal", {"command": "python3 -c 'print(len(bytearray(3 << 30)))'"}], ["terminal", {"command": "echo still $((40+2))"}]])
    # Three things at once, as somebody with a full day asks for them.
    beside = [[], [], []]
    both = [browse(site), ["execute_code", {"code": "import papers\nprint(papers.pdf('Offer', '# Offer'))"}], ["browser_exec", {"code": "print(page_list())"}]]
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
        ("three conversations at once, each with its page", all(title in one[0] and ".pdf](files/" in one[1] and title in one[2] for one in beside), beside),
        ("an answer is done once it is said", lingers < 4, lingers),
        ("it answers others meanwhile", max(slow) < 5, max(slow)),
    ]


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
    threading.Thread(target=ThreadingHTTPServer(("127.0.0.1", 9999), Model).serve_forever, daemon=True).start()
    bad = 0
    for what, ok, answer in {"works": works, "watch": watch, "early": early, "busy": busy, "without": without}[sys.argv[1]](*sys.argv[2:]):
        print("ok  " if ok else "FAIL", what, "" if ok else f": {str(answer)[:1500]}")
        bad += not ok
    sys.exit(bool(bad))
