#!/usr/bin/env python3
"""The hands of who answers in the place of the AI model (make problems).

  denk                 waits for the next question to the model and shows it
  denk sag ID          answers with the text on standard input
  denk ruf ID          calls tools: standard input is [{"Tool": "name", "Input": {...}}, ...]

What was shown of a conversation before is not shown again."""
import hashlib, json, os, sys, time, urllib.error, urllib.request

CONTROL, HERE = os.environ["WORLD_CONTROL"], os.path.dirname(os.path.abspath(__file__))
SHOWN, ACTIVE = os.path.join(HERE, "shown.json"), os.path.join(HERE, "active")
WAIT = int(os.environ.get("STANDIN_WAIT", 540))
web = urllib.request.build_opener(urllib.request.ProxyHandler({}))


def ask(path, data=None):
    with web.open(CONTROL + path, None if data is None else json.dumps(data).encode(), timeout=30) as r:
        return json.loads(r.read() or b"null")


def words(content):
    if isinstance(content, list):
        return "\n".join(p.get("text", f"[{p.get('type')}]") for p in content)
    return content or ""


def once(shown, name, text):
    """The text, or that it stood there already."""
    key = hashlib.sha256(text.encode()).hexdigest()[:16]
    if key in shown:
        return f"[{name}: unchanged, shown before]"
    shown.append(key)
    return text


def show(q):
    shown = json.load(open(SHOWN)) if os.path.exists(SHOWN) else []
    asked, out = q["asked"], [f"QUESTION {q['id']}"]
    tools = "\n".join(f"- {t['function']['name']}: {t['function'].get('description', '')}\n  {json.dumps(t['function'].get('parameters', {}), ensure_ascii=False)}" for t in asked.get("tools", []))
    if tools:
        out += ["## Tools", once(shown, "tools", tools)]
    if asked.get("response_format"):
        out += ["## The answer has to have this form", json.dumps(asked["response_format"], ensure_ascii=False)]
    before = ""
    for m in asked["messages"]:
        calls = "".join(f"\n-> {c['function']['name']} {c['function']['arguments']}" for c in m.get("tool_calls") or [])
        # The same words at the same place of a conversation are shown once.
        before = hashlib.sha256((before + words(m.get("content")) + calls).encode()).hexdigest()
        if before in shown:
            continue
        shown.append(before)
        out += [f"## {m['role']}", words(m.get("content")) + calls]
    json.dump(shown, open(SHOWN, "w"))
    # A provider lets its model call nothing but the tools it was given.
    json.dump([t["function"]["name"] for t in asked.get("tools", [])], open(os.path.join(HERE, f"tools-{q['id']}.json"), "w"))
    print("\n".join(out))


def main():
    if len(sys.argv) > 2:
        given = sys.stdin.read()
        turn = {"Calls": json.loads(given)} if sys.argv[1] == "ruf" else {"Text": given.strip()}
        there = json.load(open(os.path.join(HERE, f"tools-{int(sys.argv[2])}.json")))
        if unknown := [c.get("Tool") for c in turn.get("Calls", []) if c.get("Tool") not in there]:
            sys.exit(f"No such tool: {unknown}. Answer {sys.argv[2]} again with one of: {', '.join(there)}")
        try:
            web.open(CONTROL + "/model/answer", json.dumps({"id": int(sys.argv[2]), "turn": turn}).encode(), timeout=30).read()
            print("ok")
        except urllib.error.HTTPError as e:
            sys.exit(e.read().decode())
        return
    until, busy = time.time() + WAIT, time.time()
    while time.time() < until:
        if os.listdir(ACTIVE):
            busy = time.time()
        elif time.time() - busy > 5:
            # The next one to answer saw nothing of this.
            if os.path.exists(SHOWN):
                os.remove(SHOWN)
            print("END: all runs are over, nobody asks any more.")
            return
        if waiting := ask("/model/open"):
            show(waiting[0])
            return
        time.sleep(0.5)
    # Runs that ask nothing for so long are mostly broken off, and their mark in ACTIVE stays. Waiting on
    # costs the whole conversation of who waits, each time (E-1326).
    if os.path.exists(SHOWN):
        os.remove(SHOWN)
    print(f"END: nobody asked for {WAIT // 60} minutes. Still marked as running: {', '.join(sorted(os.listdir(ACTIVE)))}.")


main()
