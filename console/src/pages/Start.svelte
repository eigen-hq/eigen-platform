<script lang="ts">
  // Start (E-552, E-1320): who comes here asks one of four things, and the
  // page answers in that order. Do I have to do something? The headline, then
  // cards answered right there. I need something: the row of wishes. What
  // happened? The news. Is all well? A tile per area with the detail a click
  // deeper.
  import { slide } from "svelte/transition";
  import { type Caller, api, isForbidden, must, signedIn } from "../lib/api/client";
  import { initials } from "../lib/team";
  import type { components } from "../lib/api/schema";
  import { calls, lastWeek } from "../lib/apps";
  import { goes, isUpdate, named, safety, type Change } from "../lib/change";
  import { healthOf, heldBy, isDefaultWarning, plannedLine, type Health } from "../lib/health";
  import { hero, isDown } from "../lib/home";
  import { logoKeys, mark } from "../lib/logos";
  import { upToDate } from "../lib/visit.svelte";
  import { layers, type Parts } from "../lib/layers";
  import { behind } from "../lib/updates";
  import { machineName } from "../lib/text";
  import { plain } from "../lib/prose";
  import { ago, localTimes } from "../lib/time";
  import Failure from "../lib/ui/Failure.svelte";
  import Prose from "../lib/ui/Prose.svelte";
  import type { Role } from "../shell/nav";
  import { ask } from "../shell/ask.svelte";
  import { give, inbox, tap, tomorrow, whole, type Answer, type Item } from "../shell/inbox.svelte";
  import { moment } from "../shell/moment.svelte";
  import AppIcon from "../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { abreast } from "../ds/abreast";
  import { more } from "../ds/more";
  import { oneRow } from "../ds/onerow";
  import { phone } from "../ds/phone.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../ds/Sheet.svelte";
  import Talk from "../ds/talk/Talk.svelte";
  import Tap from "../ds/page/Tap.svelte";
  import Tile from "../ds/Tile.svelte";
  import TileWait from "../ds/TileWait.svelte";
  import { holds, roomOf } from "@cell/ui/holds";
  import { moves } from "../ds/alive";
  import Waiting from "../ds/page/Waiting.svelte";
  import Arcs from "../ds/viz/Arcs.svelte";
  import Tank from "../ds/viz/Tank.svelte";
  import { arrived } from "@cell/ui/keyboard";
  import Nights from "../ds/viz/Nights.svelte";
  import Spark from "../ds/viz/Spark.svelte";
  import { word, Word } from "../lib/soul";
  import With from "../ds/talk/With.svelte";
  import Asked from "../ds/talk/Asked.svelte";
  import { stepSays } from "../ds/talk/proposal";
  import { lastRead, unread, type Rounds } from "../lib/rounds";
  import { atOnce, calmly, inOrder, pressing, OUTLINE, sentence, since, tiles, together, waits, wishes, type Card, type Data, type Row, type TileModel } from "./start";
  import MiniDrive from "./start/MiniDrive.svelte";
  import News from "./start/News.svelte";
  import Peek from "./start/Peek.svelte";
  import PeekApps from "./start/peek/Apps.svelte";
  import PeekAi from "./start/peek/Ai.svelte";
  import PeekBackup from "./start/peek/Backup.svelte";
  import PeekSec from "./start/peek/Sec.svelte";
  import PeekStore from "./start/peek/Store.svelte";
  import { FIRST_APPS } from "../lib/firstapps";

  let { admin, role, me, onnavigate }: { admin: boolean; cell: string; role: Role; me: Caller; onnavigate: (href: string) => void } = $props();
  const oversees = $derived(admin || role === "auditor");

  let d = $state<Data | null>(null);
  let health = $state<Health | null>(null);
  let failed = $state<unknown>(null);
  /** Everything has been read once: what waits for the person can be put in its order. */
  let settled = $state(false);
  // Parts that could not be read for another reason than the person's rights.
  let missed = $state<string[]>([]);
  // The tile whose detail is open, and where its top was in the window.
  let open = $state<{ t: TileModel; at: number } | null>(null);
  let tileTop = 200;
  let all = $state(false);

  // Who is here, and when they were here last (E-552, the soul): the last
  // visit is pinned for the session, since Start remounts and reloads, and
  // every load marks this one for the next session.
  const user = signedIn()?.username ?? "";
  const SEEN = `cell.start.seen.${user}`;
  const before = sessionStorage.getItem(SEEN) ?? localStorage.getItem(SEEN) ?? "";
  sessionStorage.setItem(SEEN, before);
  // All that was changed since then, opened from the news.
  let happened = $state<ReturnType<typeof since>>(null);

  // The letter of the agent's last round (E-891): one line until it is read.
  const letter = $derived(unread((d as { rounds?: Rounds } | null)?.rounds, lastRead(user)));

  // What was read, part by part: the page shows each as it comes, and asks for all at once (E-584).
  type Part = [string, boolean, () => Promise<{ data?: unknown; error?: unknown; response: Response }>];
  const raw: Record<string, unknown> = {};
  let due = $state<string[]>([]);
  const left = new Set<string>();
  /** All that is asked for: whose tiles have a place before anything answered. */
  let asks = $state<string[]>([]);
  let drawn: ReturnType<typeof setTimeout> | undefined;
  function draw() {
    clearTimeout(drawn);
    drawn = undefined;
    due = [...left]; // together with what came, not once per answer: each time the whole page is counted again
    if (!raw.apps || !raw.changes) return;
    const h = health, tasks = (raw.tasks as Data["tasks"]) ?? [], nodes = (raw.nodes as components["schemas"]["Node"][] | undefined) ?? [];
    const next = {
      ...raw,
      findings: {
        problems: h?.findings.filter((f) => f.confirmed) ?? [],
        // One an agent has shows in its task instead (E-460).
        warnings: h?.findings.filter((f) => !f.confirmed && isDefaultWarning(f) && !tasks.some((t) => t.name === f.task)) ?? [],
        all: h?.findings ?? [],
      },
      // Planned work an admin set, or any that holds a failure (E-421).
      planned: nodes.filter((n) => n.planned && (n.planned.kind === "window" || heldBy(h, n.name).length)).map((n) => ({ machine: machineName(n.name), line: plannedLine(n.planned!), apps: n.apps })),
    } as Parts & Data & { alerts?: components["schemas"]["Sensor"] };
    // The disks are read from both (E-1333): with one of them alone the tile would say something else a moment later.
    if (due.includes("nodes") && !raw.nodes) delete next.capacity;
    // The layers of protection by the same rule as the Security page, once all of them are known.
    if (!due.some((k) => LAYERS.includes(k))) layered = next.security && layers({ ...next, sensor: next.alerts, behind: behind(next.apps, next.changes), admin });
    next.layers = layered;
    d = next;
  }
  const LAYERS = ["security", "protection", "alerts", "malware", "vulns", "policy"];
  let layered: Data["layers"];
  async function load(from = api) {
    try {
      const first = (key: string, p: Promise<unknown>) => p.then((v) => void (raw[key] = v));
      // Each part only for who may read it (the API's routes in internal/api/routes.go).
      const parts: Part[] = [
        ["backups", true, () => from.GET("/v0/backups")],
        ["target", admin, () => from.GET("/v0/backup-target")],
        ["gaps", true, () => from.GET("/v0/backup-gaps")],
        ["users", oversees, () => from.GET("/v0/users")],
        ["capacity", true, () => from.GET("/v0/capacity")],
        ["storage", admin, () => from.GET("/v0/storage")],
        ["spend", admin, () => from.GET("/v0/models/spend")],
        ["budget", admin, () => from.GET("/v0/models/budget")],
        ["security", oversees, () => from.GET("/v0/security")],
        ["tasks", admin, () => from.GET("/v0/tasks")],
        ["setup", admin, () => from.GET("/v0/setup")],
        ["switchover", admin, () => from.GET("/v0/switchover")],
        ["todos", admin, () => from.GET("/v0/todos")],
        ["broke", admin, () => from.GET("/v0/actions", { params: { query: { broke: true, since: lastWeek() } } })],
        ["rounds", admin, () => from.GET("/v0/rounds")],
        ["nodes", true, () => from.GET("/v0/nodes")],
        ["quarantine", oversees, () => from.GET("/v0/quarantine")],
        ["protection", oversees, () => from.GET("/v0/protection")],
        ["alerts", oversees, () => from.GET("/v0/alerts")],
        ["malware", oversees, () => from.GET("/v0/malware")],
        ["vulns", oversees, () => from.GET("/v0/vulnerabilities")],
        ["policy", oversees, () => from.GET("/v0/login-policy")],
      ];
      const on = parts.filter(([, may]) => may), lost: string[] = [];
      due = asks = on.map(([k]) => k);
      for (const k of due) left.add(k);
      const rest = on.map(([key, , p]) =>
        p()
          .then(must)
          .then(
            (v) => void (raw[key] = v),
            // A part the person may not read is left out; any other failure is said.
            (e: unknown) => void (isForbidden(e) ? delete raw[key] : lost.push(key)),
          )
          .then(() => {
            left.delete(key);
            drawn ??= setTimeout(draw, 30);
          }),
      );
      const waiting = inbox.load();
      waiting.catch(() => {}); // said below, with the rest
      await Promise.all([first("apps", from.GET("/v0/apps").then(must)), first("changes", from.GET("/v0/changes").then(must)), healthOf().then((h) => void (health = h))]);
      draw();
      await Promise.all([waiting, ...rest]);
      draw();
      settled = true;
      localStorage.setItem(SEEN, new Date().toISOString());
      missed = lost;
      failed = null;
    } catch (e) {
      failed = e;
      settled = !!d; // what could be read still counts
    }
  }
  $effect(() => () => clearTimeout(drawn));

  upToDate(load, {
    every: 30000,
    tasks: true,
    // A task that only reports a step it is already known in changes nothing here.
    on: (e) => !(e.kind === "Task" && e.type !== "DELETED" && d?.tasks?.some((x) => x.name === e.name && x.phase === e.phase)),
  });

  const called = $derived(calls(d?.apps ?? []));
  /** An app in the name of a change; what belongs to none is the cell's. */
  const title = (app: string) => (app ? called.full(app) : "the cell");
  const markOf = (a: components["schemas"]["App"]) => mark(logoKeys(a));
  const model = $derived(d ? tiles({ ...d, tasks: d.tasks && ask.atWork(d.tasks) }, markOf) : []);
  // The overview as it will be: a tile still read shows its name and a light at work.
  /** As many apps as two rows hold on a phone, beside the place that counts the rest. */
  const FEW = 7;
  const grid = $derived.by(() => {
    const at = new Map(model.map((t) => [t.key, t]));
    const all = OUTLINE.filter((o) => at.has(o.key) || (d ? due : asks).some((k) => o.needs.includes(k)) || (!d && !o.needs.length));
    return all.map((o) => ({ o, t: at.get(o.key) }));
  });
  // Fewer tiles, as for someone who sees less, fill three columns where four would leave holes.
  const units = $derived(grid.reduce((sum, { o }) => sum + (o.kind === "apps" ? 4 : 1), 0));
  const three = $derived(units % 4 !== 0 && units % 3 === 0);
  const peekOf = (key: string) => {
    const t = model.find((x) => x.key === key);
    if (t?.peek) open = { t, at: tileTop };
  };

  // The one answer and what the agent does right now.
  const others = $derived.by(() => (d ? waits(d, admin, alarmed()) : []));
  const planned = $derived(d?.planned ?? []);
  const told = $derived(
    d && inbox.read ? hero(d.apps, d.changes, (n) => sentence(called.said(n)), d.findings?.problems.length ?? 0, planned[0] && { machine: planned[0].machine, apps: planned[0].apps, line: planned[0].line }, inbox.items.filter((i) => i.kind !== "change").length + others.filter((w) => !w.key.startsWith("cut/")).length, ask.brain) : null,
  );
  const answer = $derived(told?.lines ?? null);
  // By the clock of the person's device; the name as the team list has it, else from the username.
  const first = $derived.by(() => {
    const full = d?.users?.find((u) => u.username === user)?.name.trim();
    if (full) return full.split(/\s+/)[0]!;
    const part = user.split(/[._-]/)[0] ?? "";
    return part.length > 1 ? part[0]!.toUpperCase() + part.slice(1) : user;
  });
  const hey = $derived.by(() => {
    const h = new Date().getHours(), late = h < 5 || h >= 23;
    return `${late ? "Still up" : h < 11 ? "Good morning" : h < 17 ? "Hello" : "Good evening"}${first ? `, ${first}` : ""}${late ? "?" : "."}`;
  });
  // Where the answer leads: the cut-off app, the app that is down, or what the checks found.
  const forward = $derived.by(() => {
    if (!d) return undefined;
    if (admin && d.apps.some((a) => a.cutOff)) return { href: "/malware", label: "Show me" };
    if (admin && told?.empty) return { href: "/catalog", label: "Find an app" };
    const down = d.apps.find((a) => a.cutOff) ?? d.apps.find(isDown);
    if (down) return { href: `/apps/${encodeURIComponent(down.name)}`, label: `Open ${called.said(down.name)}` };
    if (d.findings?.problems.length) return { tile: "store", label: "Show me" };
    return undefined;
  });
  const working = $derived((d?.tasks ?? []).filter((t) => t.phase === "Running"));
  const bad = $derived(!!d && (d.apps.some(isDown) || !!d.findings?.problems.length));

  // What waits for you (E-532, E-577), each answered right in its card.
  // What was answered stays in its card with the answer and a way back,
  // until the person goes on to the next.
  type Said = { word: "yes" | "no" | "later"; mood?: "happy" | "neutral"; undo?: boolean; note?: string };
  let said = $state<Record<string, Said>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let busy = $state("");
  // The card whose ask-back is open: the agent answers right in it.
  let asking = $state("");
  // What is on screen stays where it is: something that comes in later goes behind it.
  let stood: string[] = [];
  const place = (key: string) => (stood.includes(key) ? stood.indexOf(key) : stood.length);
  // A card that comes or goes while somebody looks moves what is under it slowly, not at once.
  let lived = false;
  $effect(() => {
    if (settled) setTimeout(() => (lived = true), 100);
  });
  const grow = (node: HTMLElement) => slide(node, { duration: lived && moves() ? 320 : 0 });
  // What was answered is no longer in the inbox: it stays at its place here.
  let held = $state<{ card: Card; at: number }[]>([]);
  // The apps an alert tells of, one just answered or put off as well.
  const alarmed = () => [...inbox.items, ...inbox.later, ...held.flatMap((h) => ("i" in h.card ? [h.card.i] : []))].flatMap((i) => (i.kind === "alert" && i.app ? [i.app] : []));
  const cards = $derived.by<Card[]>(() => {
    // All at once: one that comes in late would take the place of the one somebody is about to press.
    if (!settled) return [];
    const list = inOrder(others, inbox.items);
    const open = list.filter((k) => !held.some((h) => h.card.key === k.key)).sort((x, y) => place(x.key) - place(y.key));
    for (const h of [...held].sort((x, y) => x.at - y.at)) open.splice(h.at, 0, h.card);
    return open;
  });
  /** Two beside each other; on a phone a row of them, one at a time under the thumb (E-1613). */
  const SHOWN = $derived(phone.current ? 5 : 2);
  $effect(() => {
    stood = cards.slice(0, SHOWN).map((k) => k.key);
  });
  const waiting = $derived(cards.filter((k) => !said[k.key]).length);
  const putOff = $derived(inbox.later.length);
  // An agent repairs an app that is down: it says so, and the person need not do anything.
  const fixing = $derived(d ? working.find((t) => d!.apps.some((a) => a.name === t.app && isDown(a))) : undefined);
  // What is worth saying though nothing waits. Not before everything is read: a headline that changes its mind is worse than a late one.
  /** The wishes and what happened, on a day without a card. */
  const FIRST_ROOM = 440;
  const known = roomOf("start/first", 0) > 0;
  const calm = $derived(d && settled && told?.well ? calmly(d, admin, Date.now(), !!inbox.quiet.length) : null);
  // The answer: what needs the person, in their words, when nothing is broken.
  const lines = $derived.by((): [string, string] | null => {
    if (!answer) return null;
    if (told?.empty && !admin) return [answer[0], "An admin adds the first app."];
    if (!told?.well) return answer;
    if (!settled) return null;
    if (!cards.length) return calm ? [calm.title ?? answer[0], calm.line] : answer;
    if (!waiting) return ["All done.", "Thanks."];
    // Something was down and runs again: that is said beside what waits, too.
    return [`${Word(waiting)} ${waiting === 1 ? "thing needs" : "things need"} you.`, calm?.beside ?? (d!.apps.length ? "Everything else runs." : "Everything else is ready.")];
  });
  const wants = $derived(d && settled ? wishes(admin, !d.apps.length, d) : []);
  const changeOf = (i: Item) => (i.kind === "change" ? d?.changes.find((c) => `change:${c.name}` === i.id) : undefined);
  const todoOf = (i: Item) => (i.kind === "todo" ? d?.todos?.find((t) => `todo:${t.task}:${t.id}` === i.id) : undefined);
  const nameOf = (username: string) => d?.users?.find((u) => u.username === username)?.name || username;
  // A title an agent wrote has its marks. One the platform built may hold a command: that stays to the letter.
  const marked = (i: Item) => i.kind === "question" || i.kind === "todo" || i.kind === "right";
  const flat = (i: Item, q: string) => (marked(i) ? plain(q) : q);
  // An item in the person's words: the question, why, and who asks.
  function say(i: Item): { q: string; means?: string; why: string; lead: Row["lead"] } {
    const c = changeOf(i);
    // What happens inside an app wears its sign, whoever asks (E-1216).
    const inApp = i.kind === "app" || i.inApp;
    const a = inApp ? d?.apps.find((x) => x.name === i.app) : undefined;
    const lead: Row["lead"] = inApp ? { app: { title: i.appTitle ?? a?.title ?? i.app ?? "", mark: a && markOf(a), state: "" } } : i.by.kind === "person" ? { face: initials(nameOf(i.by.name)) } : i.kind === "alert" || i.kind === "attack" || i.kind === "breach" ? { icon: "shield" } : i.id === "move-arrives" ? { icon: "server" } : i.kind === "hold" || i.kind === "pause" ? { icon: "mail" } : { agent: true };
    if (c) return { q: named(c, title(c.app)), means: goes(c), why: c.reason || (c.removal ? "" : safety(c)), lead };
    const t = todoOf(i);
    if (t) return { q: t.title, why: `${t.why}${t.who ? ` For ${t.who}.` : ""}`, lead };
    if (i.kind === "request") return { q: i.title, means: i.why, why: `Asked by ${nameOf(i.by.name)}`, lead };
    return { q: i.does ? `Shall I do these ${word(i.does.length)} things?` : stepSays({ says: i.title, means: i.means }), means: i.means && localTimes(i.means), why: i.why ?? "", lead };
  }
  // A plan of a few steps shows each on its card. A longer one is read as a whole before the yes: no button here says it blind (E-1035).
  const STEPS = 4;
  const long = (i: Item) => (i.does?.length ?? 0) > STEPS;
  const here = (i: Item) => i.actions.filter((a) => tap(a) && !(a.answer === "yes" && long(i)));
  // All that waits is a list of headlines, the most pressing first (E-1835). A row opens where it stands with all that belongs to it.
  // Of what somebody asks at length, the row has the question.
  const asked = (q: string) => (q.endsWith("?") ? q.split(/(?<=[.!?]) /).at(-1)! : q);
  const titleOf = (k: Card) => ("w" in k ? k.w.question : flat(k.i, say(k.i).q));
  // While the list is open a row stays where it was, whatever an answer sets off, and the keys stay on it: the next Enter answers nothing.
  let ranks = $state.raw<string[]>([]);
  const rank = (keys: string[]) => Math.min(...keys.map((k) => ranks.indexOf(k)).map((n) => (n < 0 ? ranks.length : n)));
  const listed = $derived(
    together(cards, (k) => !!said[k.key]).map(({ card, also }) => {
      const i = "i" in card ? card.i : undefined, c = i && changeOf(i);
      return { key: card.key, card, all: [card, ...also], lead: "w" in card ? card.w.lead : say(card.i).lead, name: asked(i?.does ? i.title : titleOf(card)), at: i && !also.length && !(c && c.risk === "high") ? atOnce(i, here(i), !!c && isUpdate(c)) : undefined };
    }).sort((x, y) => rank(x.all.map((k) => k.key)) - rank(y.all.map((k) => k.key))),
  );
  const groups = $derived(([["now", "Urgent"], ["asked", "Somebody is waiting"], ["time", "Whenever you like"]] as const).map(([key, name]) => ({ key, name, rows: listed.filter((r) => pressing(r.card) === key) })).filter((g) => g.rows.length));
  let row = $state("");
  // The first group is open, of the others one sees how much they hold.
  let unfolded = $state<string[]>([]);
  const inList = (key: string) => `list/${key}`;
  function look(r: (typeof listed)[number]) {
    row = row === r.key ? "" : r.key;
    const k = r.card;
    // A question is answered in words: its conversation is what one came for.
    asking = row && "i" in k && k.i.kind === "question" ? inList(k.key) : "";
  }
  // What opens low in the list comes into sight, a conversation too, which grows as it is read.
  function inSight(node: HTMLElement) {
    const grown = new ResizeObserver(() => node.parentElement?.scrollIntoView({ block: "nearest" }));
    grown.observe(node);
    const end = setTimeout(() => grown.disconnect(), 1500);
    return () => (clearTimeout(end), grown.disconnect());
  }
  function list() {
    row = asking = "";
    unfolded = [];
    ranks = [];
    ranks = listed.flatMap((r) => r.all.map((k) => k.key));
    all = true;
  }
  // What was answered in the list is not shown again behind it.
  function done() {
    all = false;
    asking = "";
    for (const k of Object.keys(said)) forget(k);
  }

  async function act(card: Card, run: () => Promise<Said>) {
    const key = card.key, at = cards.findIndex((k) => k.key === key);
    busy = key;
    delete tried[key];
    try {
      const s = await run();
      if (!held.some((h) => h.card.key === key)) held.push({ card, at });
      said[key] = s;
      if (asking === key || asking === inList(key)) asking = "";
      if (s.word !== "later") moment.show(s.mood ?? "happy");
      load();
    } catch (e) {
      tried[key] = { error: e, again: () => act(card, run) };
    } finally {
      busy = "";
    }
  }
  // What the agent says to each answer.
  const REPLY: Record<Answer["answer"], Said> = {
    yes: { word: "yes", note: "On it. I tell you when it is done." },
    no: { word: "no", mood: "neutral", note: "All right. Nothing changes." },
    reply: { word: "yes" },
    task: { word: "yes", note: "Thanks. I go on now." },
    always: { word: "yes", note: "Thanks. I will not ask for this again." },
    done: { word: "yes", note: "Thanks. I will check that it took and tell you." },
    declined: { word: "no", mood: "neutral", note: "All right. I will look for another way." },
    harmless: { word: "yes", note: "Good to know. I leave it alone." },
    malicious: { word: "yes", mood: "neutral", note: "I disconnected it: nothing gets in or out. Nothing is lost." },
    delete: { word: "yes", mood: "neutral", note: "Its data goes now. Its backups stay." },
    do: { word: "yes" },
    release: { word: "yes", note: "It may send again. What waited goes out now." },
    lock: { word: "yes", mood: "neutral", note: "The mailbox is locked. Mail to it still arrives." },
    off: { word: "yes", note: "The check is off. Visitors get in as before." },
    close: { word: "yes", mood: "neutral", note: "The case is closed. What was found out stays on file." },
    day: { word: "yes", note: "It stays on for a day. I watch it." },
  };
  const reply = (card: Card & { i: Item }, a: Answer) =>
    act(card, async () => {
      const c = changeOf(card.i);
      await give(a);
      // Updates and restores keep a backup from before, so they go back; one file brought back does not (E-221).
      if (c) return { word: a.answer === "yes" ? "yes" : "no", mood: a.answer === "yes" ? "happy" : "neutral", undo: a.answer === "yes" && (c.action === "update" || (c.action === "restore" && !c.path)) };
      if (card.i.kind === "budget") return { word: "yes", note: "Done. The agents go on where they were." };
      return a.answer === "do" ? { word: "yes", note: `${card.i.appTitle} takes it from here.` } : REPLY[a.answer];
    });
  // The answer to a question about something the person asked for themselves.
  let words = $state("");
  const answerOf = (i: Item) => (i.kind === "question" ? i.actions.find((a) => a.operation === "answerMyRequest") : undefined);
  const send = (card: Card, a: Answer) =>
    act(card, async () => {
      await give(a, { text: words.trim() });
      words = "";
      return { word: "yes", note: "Thanks, I passed it on. You hear when it goes on." };
    });
  const undo = (card: Card, c: Change) =>
    act(card, async () => {
      must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: c.name } } }));
      return { word: "no", mood: "neutral", note: "Undone. I am putting it the way it was." };
    });
  const later = (card: Card & { i: Item }) =>
    act(card, async () => {
      await inbox.putOff(card.i.id, tomorrow());
      return { word: "later" };
    });
  function forget(key: string) {
    delete said[key];
    delete tried[key];
    held = held.filter((h) => h.card.key !== key);
  }
  let backFailed = $state<unknown>(null);
  // Brings back what was put off: from its card, or from the list.
  async function bring(id: string) {
    busy = id;
    backFailed = null;
    try {
      await inbox.putOff(id);
      forget(id);
    } catch (e) {
      backFailed = e;
    } finally {
      busy = "";
    }
  }
  const when = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "long", hour: "2-digit", minute: "2-digit" });
  // By when an app wants it done, or since when it is late.
  const byWhen = (iso: string) => {
    const left = Date.parse(iso) - Date.now();
    return left < 0 ? `due ${ago(iso)}` : `by ${left < 6 * 86_400_000 ? when(iso) : new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short" })}`;
  };
  // A person's change names who asks; what an agent proposes is a recommendation (E-589).
  const kind = (i: Item) => (i.actions.some((a) => a.answer === "delete") ? "I would delete its data" : parted(i) ? "I disconnected it" : i.kind === "change" && i.by.kind === "person" ? `${nameOf(i.by.name).split(" ")[0]} asks` : i.kind === "app" ? i.appTitle : KIND[i.kind]);
  const KIND: Record<Item["kind"], string> = { change: "I recommend", request: "A request", question: "A question for you", proposal: "I recommend", right: "May I?", todo: "To-Do", alert: "I would disconnect it", hold: "Held mail", pause: "Mail waits", attack: "Protection", breach: "Data may have got out", app: "In an app", budget: "The agents wait", ai: "The agents wait" };
  // Of an app's answers the first is what it recommends.
  const labelOf = (a: Answer, i: Item) => (a.answer === "done" ? "It's done" : i.kind === "proposal" || i.kind === "change" ? (a.answer === "yes" ? "Yes, do it" : "No") : a.label);
  /** An app that is disconnected already: what is left to say is how it comes back. */
  const parted = (i: Item) => i.kind === "alert" && !i.actions.some((a) => a.answer === "malicious" || a.answer === "delete");
  const primary = (a: Answer, i: Item) => (i.kind === "app" ? a === i.actions[0] : ["yes", "task", "done", "malicious", "delete", "release", "off", "close"].includes(a.answer));

  function go(href: string) {
    open = null;
    all = false;
    onnavigate(href);
  }
</script>

{#snippet lead(r: Row)}
  {#if "app" in r.lead}<AppIcon title={r.lead.app.title} mark={r.lead.app.mark} state={r.lead.app.state} size={32} />
  {:else if "face" in r.lead}<span class="fa" data-i={r.lead.face}></span>
  {:else if "icon" in r.lead}<span class="mt"><Icon name={r.lead.icon} size={17} /></span>
  {:else}<Mascot mood={r.lead.sorry ? "sorry" : "neutral"} size={28} />{/if}
{/snippet}

{#snippet picture(t: TileModel)}
  {@const v = t.visual}
  {#if v.kind === "apps" && !v.apps.length}
    <div class="cnone" aria-hidden="true">{#each FIRST_APPS as f, i}<span style:--j={i}><AppIcon title={f.title} mark={mark([f.logo])} size={56} /></span>{/each}</div>
  {:else if v.kind === "apps"}
    <div class="capps" class:roomy={v.apps.length <= 12}>
      {#each v.apps as a, i (i)}
        <a class="ca" class:far={i >= FEW && v.apps.length + v.more > FEW + 1} href={a.href} style:--j={i} onclick={(e) => e.stopPropagation()} title={a.title}><AppIcon title={a.face} mark={a.mark} state={a.state} /><span>{a.title}</span></a>
      {/each}
      {#if v.apps.length + v.more > FEW + 1}{@const more = v.apps.length + v.more - FEW}<a class="ca few" href="/apps" onclick={(e) => e.stopPropagation()} aria-label="{more} more apps"><span class="cmo">+{more}</span><span>more</span></a>{/if}
      {#if v.more}<a class="ca far" href="/apps" onclick={(e) => e.stopPropagation()} aria-label="{v.more} more apps"><span class="cmo">+{v.more}</span><span>more</span></a>{/if}
    </div>
  {:else if v.kind === "nights"}<Nights nights={v.nights} />
  {:else if v.kind === "arcs"}<Arcs layers={v.layers} />
  {:else if v.kind === "bar" && v.disk}<MiniDrive {...v.disk} pct={v.pct} bad={v.bad} label={v.label} face={(key) => { const a = d?.apps.find((x) => x.name === key); return { title: a?.title || key, mark: a && markOf(a), gone: !a }; }} onpick={() => peekOf(t.key)} />
  {:else if v.kind === "bar"}<Tank pct={v.pct} bad={v.bad} label={v.label} />
  {:else if v.kind === "spark"}<Spark sofar={v.sofar} days={v.days} budget={v.budget} label={v.label} />{/if}
{/snippet}

<div class="head" {@attach holds("start/head", !!lines || !!failed)}>
  {#if failed}
    <Failure error={failed} onretry={() => load()} />
  {:else if !lines}
    <p class="hey">{hey}</p>
    <h1 class="h1 agentv" aria-busy="true">Looking at your cell</h1>
    <div class="sub"></div>
  {:else}
    <p class="hey">{hey}</p>
    <h1 class="h1">{fixing && answer ? answer[0] : lines[0]}</h1>
    {#if fixing}
      <div class="sub">
        <Mascot mood="think" size={28} ring />
        <span class="hst"><span class="agentv">I am repairing it right now. You need not do anything.</span> <a class="lk" href="/agents/{encodeURIComponent(fixing.name)}">What are you doing? ›</a></span>
      </div>
    {:else}
      <div class="sub">
        {#if cards.length && !waiting}<Mascot mood="wink" size={28} />{:else}<span class="sdot" class:bad class:wait={!bad && waiting > 0}></span>{/if}
        <span class="hst">{lines[1]}
          {#if waiting > SHOWN}<button class="lk" onclick={list}>See all {waiting} ›</button>
          {:else if calm?.href && !cards.length}<a class="lk" href={calm.href}>{calm.go} ›</a>
          {:else if putOff && !forward}<button class="lk" onclick={list}>{Word(putOff)} {putOff === 1 ? "waits" : "wait"} for later ›</button>
          {:else if forward?.href}<a class="lk" href={forward.href}>{forward.label} ›</a>
          {:else if forward?.tile}<button class="lk" onclick={() => peekOf(forward.tile!)}>{forward.label} ›</button>{/if}
        </span>
      </div>
    {/if}
  {/if}
</div>

{#snippet failure(key: string)}
  {#if tried[key]}<div class="tfail"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}
{/snippet}

<!-- What a card says under its headline: all of it, before the yes. -->
{#snippet matter(i: Item)}
  {@const x = say(i)}
  {#if x.means}<p class="mn">{x.means}</p>{/if}
  {#if x.why}<small>{#if i.kind === "app"}{x.why}{:else}<Prose inline text={x.why} />{/if}</small>{/if}
  <!-- What goes out can be seen before the yes. -->
  {#if i.kind === "app" && i.url && here(i).length}<p class="see"><a class="lk" href={whole(i)} target="_blank" rel="noreferrer">View in {i.appTitle} ›</a></p>{/if}
  {#if i.text}<Asked text={i.text} short />{/if}
  <With values={i.with} />
  {#if i.does}
    <ol class="does">
      {#each i.does.slice(0, STEPS) as st, n (n)}<li>{stepSays(st)}{#if st.means}<span>{localTimes(st.means)}</span>{/if}{#if st.text}<Asked text={st.text} short />{/if}<With values={st.with} /></li>{/each}
    </ol>
    {#if long(i)}<a class="lk" href={whole(i)}>And {word(i.does.length - STEPS)} more ›</a>{/if}
  {/if}
{/snippet}

<!-- Its answers. at: where it stands, on Start or in the list; each has its own line to ask back. -->
{#snippet answers(card: Card, at: string)}
  <div class="btns">
    {#if "i" in card}
      {@const i = card.i}
      {@const taps = here(i)}
      {@const href = whole(i)}
      {@const t = todoOf(i)}
      {#if i.kind === "question"}
        {#if asking !== at}<button class="b p" onclick={() => (asking = at)}>Answer</button>{/if}
      {:else if i.kind === "ai"}
        <button class="b p" onclick={() => ask.connect(() => void inbox.load())}>Connect an AI</button>
      {:else}
        {#if i.kind === "app" && !taps.length}<a class="b p" {href} target="_blank" rel="noreferrer">Open {i.appTitle} <Icon name="out" size={13} /></a>{/if}
        {#if i.actions.some((a) => primary(a, i) && !taps.includes(a))}<a class="b p" {href}>{i.kind === "request" ? "View" : "Look and decide"}</a>{/if}
        {#if parted(i)}<a class="b p" {href}>Decide how it comes back</a>{/if}
        {#each taps as a}
          <button class="b" class:p={primary(a, i)} disabled={busy === card.key} onclick={() => reply(card, a)}>{labelOf(a, i)}</button>
        {/each}
        {#if t?.page}<button class="b" onclick={() => go(t.page!)}>Show me how</button>{/if}
      {/if}
      <button class="b q" disabled={busy === card.key} onclick={() => later(card)}>Later</button>
      <!-- Without money no agent answers. -->
      {#if i.kind !== "budget" && i.kind !== "ai" && (i.kind !== "question" || asking === at)}{@render askBtn(at)}{/if}
    {:else}
      <button class="b p" onclick={() => go(card.w.href)}>{card.w.go}</button>
      {@render askBtn(at)}
    {/if}
  </div>
{/snippet}

<!-- What became of it, in a line. -->
{#snippet outcome(card: Card, s: Said)}
  {@const c = "i" in card ? changeOf(card.i) : undefined}
  {#if s.word === "later"}All right, it waits. I bring it up again tomorrow at eight.
  {:else if s.note}{s.note}
  {:else if c}{s.word === "no" ? "Declined. Nothing changes." : c.phase === "Succeeded" ? `${named(c, title(c.app))}: done.` : c.phase === "Failed" || c.phase === "RolledBack" ? `${named(c, title(c.app))} did not work, so it stays as it was.` : `${named(c, title(c.app))}: on its way.`}
  {:else}Done.{/if}
{/snippet}

{#snippet undoBtn(card: Card, s: Said)}
  {@const c = "i" in card ? changeOf(card.i) : undefined}
  {#if s.word === "later"}<button class="b q" disabled={busy === card.key} onclick={() => bring(card.key)}><Icon name="undo" size={14} />Undo</button>
  {:else if c && s.undo && !s.note && admin && c.phase === "Succeeded"}<button class="b q" disabled={busy === card.key} onclick={() => undo(card, c)}><Icon name="undo" size={14} />Undo</button>{/if}
{/snippet}

{#snippet back(card: Card, about: string, at: string)}
  {#if asking === at}
    {@const mine = "i" in card ? answerOf(card.i) : undefined}
    {#if mine}
      <form class="tka mine" onsubmit={(e) => (e.preventDefault(), void send(card, mine))}>
        <textarea bind:value={words} required maxlength="2000" rows="2" disabled={busy === card.key} aria-label="Your answer" placeholder="Your answer …"></textarea>
        <button class="b p" disabled={busy === card.key || !words.trim()}>Send</button>
      </form>
    {:else if "i" in card && card.i.kind === "question" && card.i.open?.params?.name}
      <div class="tka"><Talk at="band" face placeholder="Your answer …" task={card.i.open.params.name} /></div>
    {:else}
      <div class="tka"><Talk at="band" face placeholder="What do you want to know?" about={`the to-do "${about}" on Start`} /></div>
    {/if}
  {/if}
{/snippet}

{#snippet askBtn(key: string)}
  {#if ask.can}<button class="b ab" aria-expanded={asking === key} onclick={() => (asking = asking === key ? "" : key)}><Icon name={asking === key ? "x" : "chat"} size={14} /><span>{asking === key ? "Close" : "Ask"}</span></button>{/if}
{/snippet}

{#snippet face(l: Row["lead"], who?: string)}
  {#if "app" in l}<AppIcon title={l.app.title} mark={l.app.mark} size={28} />{:else if "face" in l}<span class="fa" title={who} data-i={l.face}></span>{:else if "icon" in l}<span class="mt sm"><Icon name={l.icon} size={15} /></span>{:else}<Mascot mood="ask" size={28} ring />{/if}
{/snippet}

<!-- What waits, what one may want and what happened come at once, into the place they had last time. -->
<div class="first" {@attach holds("start/first", settled || !!failed, FIRST_ROOM)}>
{#if !settled && !failed}<Waiting height={Math.min(440, roomOf("start/first", FIRST_ROOM))} />{/if}
{#if cards.length}
  <div class="ctodos" {...phone.current && cards.length > 1 ? { role: "region", "aria-label": "Waits for you", tabindex: 0 } : {}} class:one={!!asking} transition:grow {@attach abreast}>
    {#each cards.slice(0, SHOWN) as card (card.key)}
      {@const s = said[card.key]}
      {#if s}
        <div class="todo done" use:arrived>
          <div class="th"><span class="ct"><Icon name={s.word === "later" ? "log" : "check"} /><h2>{s.word === "later" ? "Put off" : s.word === "no" ? "Declined" : "Done"}</h2></span><span class="tm">just now</span></div>
          <div class="tq">
            <Mascot mood={s.word === "later" ? "neutral" : (s.mood ?? "happy")} size={28} />
            <div>
              <b>{@render outcome(card, s)}</b>
            </div>
          </div>
          {@render failure(card.key)}
          <div class="btns">
            {@render undoBtn(card, s)}
            <button class="b q" onclick={() => forget(card.key)}>{waiting > 1 ? "Next" : "Close"}</button>
          </div>
        </div>
      {:else if "i" in card}
        {@const i = card.i}
        {@const x = say(i)}
        {@const href = whole(i)}
        <div class="todo" class:open={asking === card.key} role="group" aria-label={flat(i, x.q)}>
          <div class="th"><span class="ct"><Icon name="todo" /><span>{kind(i)}</span></span><span class="tm">{i.due ? byWhen(i.due) : ago(i.at)}</span></div>
          <!-- With the conversation open, the question stands there. -->
          {#if !(i.kind === "question" && asking === card.key && i.open?.params?.name)}
          <div class="tq">
            {@render face(x.lead, i.by.name)}
            <div>
              <a class="qa" {href} target={i.kind === "app" ? "_blank" : undefined} rel="noreferrer"><b role="heading" aria-level="2">{#if marked(i)}<Prose inline text={x.q} />{:else}{x.q}{/if}</b></a>
              {@render matter(i)}
            </div>
          </div>
          {/if}
          {@render back(card, flat(i, x.q), card.key)}
          {@render failure(card.key)}
          {@render answers(card, card.key)}
        </div>
      {:else}
        {@const w = card.w}
        <div class="todo" class:open={asking === card.key} role="group" aria-label={w.question}>
          <div class="th"><span class="ct"><Icon name="todo" /><span>{w.head}</span></span></div>
          <div class="tq">
            {@render face(w.lead)}
            <div><b role="heading" aria-level="2">{w.question}</b>{#if w.sub}<small>{w.sub}</small>{/if}</div>
          </div>
          {@render back(card, w.question, card.key)}
          {@render answers(card, card.key)}
        </div>
      {/if}
    {/each}
  </div>
{/if}

{#if wants.length}
  <nav class="wish" class:rounds={phone.current} aria-label="What would you like to do?" use:more use:oneRow={!phone.current}>
    {#each phone.current ? wants.slice(0, 4) : wants as w (w.key)}<a class="b" href={w.href}><Icon name={w.icon} size={15} />{w.label}</a>{/each}
    {#if ask.can && !phone.current}<button class="b" onclick={() => ask.open()}><Icon name="chat" size={15} />Something else</button>{/if}
  </nav>
{/if}

{#if d && settled && d.apps.length}<News {d} me={me.username} last={before} {letter} {working} {title} {markOf} onall={(h) => (happened = h)} />{/if}
</div>

<!-- The first time nobody knows yet how much stands above: then the tiles come with it. -->
{#if phone.current}
  {#if settled || (failed ? d : known)}
    <div class="taplist how">
      {#each grid as { o, t } (o.key)}
        <Tap icon={o.icon} name={o.title} is={t ? (t.sentence ? t.hero : `${t.hero}${t.unit ? ` ${t.unit}` : ""}, ${t.caption}`) : "…"} tone={t?.state} onpress={t ? () => (t.peek ? (open = { t, at: 0 }) : t.page && go(t.page)) : undefined} />
      {/each}
    </div>
  {/if}
{:else if settled || (failed ? d : known)}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="cgrid" class:three onclickcapture={(e) => (tileTop = (e.target as Element).closest(".cw")?.getBoundingClientRect().top ?? tileTop)} onkeydowncapture={(e) => (tileTop = (e.target as Element).closest(".cw")?.getBoundingClientRect().top ?? tileTop)}>
    {#each grid as { o, t }, i (o.key)}
      {#if t}
      <Tile
        title={t.title}
        icon={t.icon}
        hero={t.hero}
        unit={t.unit}
        sentence={t.sentence}
        caption={t.caption}
        tone={t.tone}
        state={t.state}
        flag={t.flag}
        kind={t.kind}
        wide={!three && units % 4 === 3 && i === grid.length - 1}
        index={i}
        hold="start/{t.key}"
        onopen={() => (t.peek ? (open = { t, at: tileTop }) : t.page && go(t.page))}
        corner={t.key === "apps" && admin ? add : undefined}
      >
        {#snippet visual()}{@render picture(t)}{/snippet}
      </Tile>
      {:else}
        <TileWait title={o.title} icon={o.icon} kind={o.kind} index={i} hold="start/{o.key}" />
      {/if}
    {/each}
  </div>
{/if}

<!-- What could not be read comes and goes within seconds. It has its room at the end: above the buttons it pushed one away from under a finger (E-1338). -->
<div class="tail" role="status">
  {#if settled && lines && !failed}
    {#if inbox.quiet.length}<p class="missed"><Icon name="clock" size={16} />{inbox.quiet.join(", ")} {inbox.quiet.length === 1 ? "does" : "do"} not answer right now, so what waits there is missing here.</p>{/if}
    {#if missed.length}<p class="missed"><Icon name="clock" size={16} />I could not read everything just now. What is missing comes back by itself. <button class="lk" onclick={() => load()}>Try again</button></p>{/if}
  {/if}
</div>

{#snippet add()}<a class="cadd" href="/catalog" aria-label="Add an app" title="Add an app" onclick={(e) => e.stopPropagation()}><Icon name="plus" size={14} /></a>{/snippet}

{#snippet prow(r: Row, close: () => void)}
  {#if r.href}
    <a class="prow lnk" href={r.href} onclick={close}>
      {@render lead(r)}<span class="nm">{r.name}<small>{r.note}</small></span>{#if r.trail}<span class="tr {r.tone ?? ''}">{r.trail}</span>{/if}
    </a>
  {:else}
    <div class="prow">
      {@render lead(r)}<span class="nm">{r.name}<small>{r.note}</small></span>{#if r.trail}<span class="tr {r.tone ?? ''}">{r.trail}</span>{/if}
    </div>
  {/if}
{/snippet}

{#if open && d}
  {@const t = open.t}
  {@const data = d}
  <Peek title={t.title} icon={t.icon} page={t.page} wide={t.peek?.wide} at={open.at} suggest={t.peek?.suggest} onclose={() => (open = null)}>
    {#snippet children(say)}
      {#if t.key === "apps"}<PeekApps d={data} {admin} {markOf} />
      {:else if t.key === "backup"}<PeekBackup d={data} {t} />
      {:else if t.key === "sec" && t.visual.kind === "arcs"}<PeekSec {t} layers={t.visual.layers} />
      {:else if t.key === "store"}<PeekStore d={data} {title} />
      {:else if t.key === "ai"}<PeekAi d={data} title={called.short} />{/if}
    {/snippet}
  </Peek>
{/if}

{#if happened}
  {@const h = happened}
  <Sheet title="What was changed" icon="log" page="/changes" onclose={() => (happened = null)}>
    <p class="says">{h.says}</p>
    {#each h.rows as r, i (i)}
      {#if r.section && r.section !== h.rows[i - 1]?.section}<h3 class="shd">{r.section}</h3>{/if}
      {@render prow(r, () => (happened = null))}
    {/each}
  </Sheet>
{/if}

{#if all}
  <Sheet title="What waits for you" icon="todo" wide onclose={done}>
    {#if !listed.length}<p class="says">Nothing waits for you now.</p>{/if}
    {#each groups as g, n (g.key)}
      {@const shown = !n || unfolded.includes(g.key)}
      {#if n}<h3 class="fold"><button type="button" aria-expanded={shown} onclick={() => (unfolded = shown ? unfolded.filter((k) => k !== g.key) : [...unfolded, g.key])}><span>{g.name}</span><span class="n">{g.rows.length}</span><Icon name="caret" size={14} /></button></h3>
      {:else}<h3 class="shd">{g.name}</h3>{/if}
      {#if shown}
        <ul class="rows">
          {#each g.rows as r (r.key)}
            {@const over = r.all.every((k) => said[k.key])}
            {@const on = row === r.key && !over}
            {@const s = said[r.key]}
            <li class:on>
              <div class="line">
                {#if over && s}
                  <span class="mk"><Icon name={s.word === "later" ? "log" : "check"} size={16} /></span><span class="now" role="status" tabindex="-1" {@attach (n) => n.focus({ preventScroll: true })}>{#if s.note || s.word === "later" || !("i" in r.card && changeOf(r.card.i))}<b>{r.name}</b>{/if}<span>{@render outcome(r.card, s)}</span></span>{@render undoBtn(r.card, s)}
                {:else}
                  <button type="button" class="open" aria-expanded={on} onclick={() => look(r)}>{@render lead({ lead: r.lead, name: r.name, note: "" })}<b>{on && "i" in r.card && asking === inList(r.key) && r.card.i.kind === "question" ? kind(r.card.i) : r.name}</b></button>
                  {#if on}{:else if "w" in r.card}<button type="button" class="b sm" onclick={() => "w" in r.card && go(r.card.w.href)}>{r.card.w.go}</button>
                  {:else if r.at}<button type="button" class="b sm" disabled={busy === r.key} onclick={() => "i" in r.card && r.at && reply(r.card, r.at)}>{labelOf(r.at, r.card.i)}</button>{/if}
                  <button type="button" class="ca2" tabindex="-1" aria-hidden="true" onclick={() => look(r)}><Icon name="caret" size={14} /></button>
                {/if}
              </div>
              {#if on}
                <div class="in" transition:slide={{ duration: moves() ? 220 : 0 }} {@attach inSight}>
                  {#each r.all as k (k.key)}
                    {@const full = titleOf(k)}
                    {@const s = said[k.key]}
                    <div role="group" aria-label={full}>
                      {#if s}<p class="now">{@render outcome(k, s)}</p><div class="btns">{@render undoBtn(k, s)}</div>
                      {:else}
                        {#if (r.all.length > 1 && k !== r.card) || (full !== r.name && asking !== inList(k.key))}<p class="full">{#if "i" in k && marked(k.i)}<Prose inline text={say(k.i).q} />{:else}{full}{/if}</p>{/if}
                        {#if "w" in k}<small>{k.w.sub}</small>{:else if asking !== inList(k.key) || k.i.kind !== "question"}{@render matter(k.i)}{/if}
                        {@render back(k, full, inList(k.key))}
                        {@render answers(k, inList(k.key))}
                      {/if}
                    </div>
                  {/each}
                </div>
              {/if}
              {#each r.all as k (k.key)}{@render failure(k.key)}{/each}
            </li>
          {/each}
        </ul>
      {/if}
    {/each}
    {#if inbox.later.length}
      {@const shown = !groups.length || unfolded.includes("later")}
      <h3 class="fold"><button type="button" aria-expanded={shown} onclick={() => (unfolded = shown ? unfolded.filter((k) => k !== "later") : [...unfolded, "later"])}><span>Put off</span><span class="n">{inbox.later.length}</span><Icon name="caret" size={14} /></button></h3>
      {#if shown}
        {#each inbox.later as i (i.id)}
          {@const x = say(i)}
          <div class="prow">
            {@render lead({ lead: x.lead, name: x.q, note: "" })}<span class="nm">{flat(i, x.q)}<small>Comes back {i.later ? when(i.later) : "soon"}</small></span><button class="b sm" disabled={busy === i.id} onclick={() => bring(i.id)}>Restore</button>
          </div>
        {/each}
      {/if}
      {#if backFailed}<Failure error={backFailed} />{/if}
    {/if}
  </Sheet>
{/if}

<style>
  /* All that waits: a headline each, on one grid with what opens under it. */
  .rows {
    margin: 0 -12px;
    padding: 0;
    list-style: none;
  }
  .rows li {
    border-radius: var(--r-md);
    transition: background var(--d1) var(--ease);
  }
  .rows li:hover {
    background: var(--tint-ink);
  }
  .rows li.on {
    margin: var(--s2) 0;
    background: var(--raised);
  }
  .line {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 52px;
    padding-right: 12px;
  }
  .open {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    flex: 1;
    min-width: 0;
    min-height: 52px;
    padding: 8px 0 8px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    cursor: pointer;
  }
  .open b {
    font-weight: 600;
    line-height: 1.35;
    overflow-wrap: anywhere;
    text-wrap: pretty;
  }
  .on .open b {
    font-size: var(--t-body);
  }
  .ca2 {
    display: grid;
    place-items: center;
    width: 20px;
    height: 32px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--mute);
    cursor: pointer;
  }
  .ca2 :global(svg) {
    transition: rotate var(--d2) var(--ease);
  }
  .on .ca2 :global(svg) {
    rotate: 180deg;
  }
  .mk {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    margin-left: 12px;
    flex: none;
    border-radius: 50%;
    background: var(--bg-page);
  }
  .now {
    flex: 1;
    margin: 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .see {
    margin: 0;
    font-size: var(--t-sm);
  }
  .now:focus {
    outline: none;
  }
  .now b {
    display: block;
    font-weight: 500;
  }
  .in {
    display: grid;
    gap: var(--s5);
    padding: 0 16px 16px 56px;
    font-size: var(--t-sm);
  }
  .in > div + div {
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .in small {
    display: block;
    font-size: var(--t-sm);
    color: var(--mute);
    text-wrap: pretty;
  }
  .in .full {
    margin: 0 0 4px;
    font-size: var(--t-sm);
    font-weight: 600;
    text-wrap: pretty;
  }
  .in .btns,
  .in .tka {
    padding-left: 0;
  }
  .in .btns {
    margin-top: var(--s4);
  }
  .fold {
    margin: 0;
    font: inherit;
    border-top: 1px solid var(--hl);
  }
  .rows + .fold {
    margin-top: var(--s2);
  }
  .fold button {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 52px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 600;
    text-align: left;
    cursor: pointer;
  }
  .fold .n {
    margin-left: auto;
    font-weight: 400;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .fold :global(svg) {
    width: 20px;
    color: var(--mute);
    transition: rotate var(--d2) var(--ease);
  }
  .fold [aria-expanded="true"] :global(svg) {
    rotate: 180deg;
  }
  .head {
    padding: calc(var(--s8) + var(--s4)) var(--pad) 0;
    position: relative;
  }
  .h1 {
    font-size: var(--t-hero);
    font-weight: 700;
    letter-spacing: var(--tr-d);
    line-height: 1.05;
    text-wrap: balance;
    margin: 0;
  }
  .h1.agentv {
    display: inline-block;
    font-weight: 700;
    padding-bottom: 0.12em;
  }
  .hey {
    margin: 0 0 8px;
    font-size: var(--t-lead);
    font-weight: 500;
    color: var(--mute);
    letter-spacing: var(--tr-s);
    line-height: 1.2;
  }
  .sub {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    margin-top: var(--s3);
    font-size: var(--t-lead);
    color: var(--mute);
    min-height: 28px;
    line-height: var(--lh);
  }
  .hst {
    flex: 1 1 0;
    min-width: 0;
    padding-top: calc((28px - 1.45em) / 2);
    text-wrap: pretty;
  }
  .sdot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ok);
    flex: none;
    position: relative;
    margin: 12px 2px 0;
  }
  .sdot::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: 50%;
    background: inherit;
  }
  :global(:root[data-lv]) .sdot::after {
    animation: ping 2.8s var(--ease, ease) infinite;
  }
  .sdot.wait {
    background: var(--ink);
  }
  .sdot.bad {
    background: var(--bad);
  }

  .ctodos,
  .cgrid {
    display: grid;
    gap: var(--s3);
    padding: 0 var(--pad);
  }
  .ctodos {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    margin-top: var(--s8);
  }
  .cgrid {
    grid-template-columns: repeat(4, minmax(0, 1fr));
    grid-auto-rows: minmax(calc(var(--s1) * 49), auto);
    grid-auto-flow: row dense;
    margin-top: var(--s3);
  }
  .tail {
    min-height: calc(var(--s8) + 72px);
    padding: 0 var(--pad) var(--s4);
  }
  /* One alone takes the row. */
  .ctodos > :global(:only-child) {
    grid-column: 1 / -1;
  }
  .cgrid.three {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .first {
    display: flow-root;
  }
  /* What people come for, one press away. */
  .wish {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s2);
    padding: 0 var(--pad);
    margin: var(--s5) 0 var(--s5);
  }
  .wish .b {
    height: 36px;
    padding: 0 14px;
    gap: 8px;
    font-size: var(--t-sm);
    font-weight: 500;
    animation: rise 0.3s var(--ease) both;
  }
  .missed {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: var(--s3) 0 0;
    padding: var(--s4) var(--s5);
    border-radius: var(--r-lg);
    background: var(--shade);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .hst .lk {
    margin-left: 6px;
    white-space: nowrap;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .tfail {
    padding-left: calc(28px + var(--s3));
  }
  .mt.sm {
    width: 28px;
    height: 28px;
  }
  .mt :global(svg) {
    fill: currentColor;
  }
  .shd {
    margin: var(--s4) 0 var(--s1);
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--mute);
    text-transform: none;
  }

  /* A to-do: the question, then the answers right in the card. */
  .todo {
    background: var(--surface);
    border-radius: var(--r-lg);
    padding: var(--s5);
    display: flex;
    flex-direction: column;
    gap: var(--s4);
    animation: rise 0.3s var(--ease) both;
  }
  :global(:root[data-lv]) .todo {
    background: var(--shade);
  }
  .th {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .ct {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--t2);
  }
  .tm {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tq {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: var(--s3);
    align-items: start;
  }
  .tq b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.35;
    text-wrap: balance;
  }
  /* A question with bold of its own: that stands out, the rest steps back. */
  .tq b:has(:global(strong)) {
    font-weight: 400;
  }
  .done .tq b {
    font-weight: 500;
    font-size: var(--t-body);
    letter-spacing: 0;
    line-height: var(--lh);
  }
  .tq small {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    color: var(--mute);
    font-size: var(--t-sm);
    margin-top: 4px;
  }
  /* What nothing takes back is read whole: it never ends in dots. */
  .mn {
    margin: 4px 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .does {
    margin: var(--s3) 0 0;
    padding-left: 18px;
    display: grid;
    gap: 6px;
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  .does li::marker {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .does span {
    display: block;
    color: var(--mute);
  }
  .does + .lk {
    display: inline-block;
    margin: 6px 0 0 18px;
    font-size: var(--t-sm);
  }
  .btns {
    display: flex;
    flex-wrap: wrap;
    margin: auto 0 0;
    padding-left: calc(28px + var(--s3));
    gap: 6px;
    align-items: center;
  }
  .btns .b {
    height: 32px;
    padding: 0 16px;
    font-size: var(--t-sm);
    font-weight: 500;
    gap: 6px;
  }
  .btns .b.q {
    background: transparent;
    box-shadow: none;
    color: var(--link);
    padding: 0 4px;
  }
  /* Ask back: the same pill, at the card's end; the agent answers in the card. */
  .btns .b.ab {
    margin-left: auto;
    background: var(--surface);
  }
  .ctodos.one {
    align-items: start;
  }
  .tka {
    padding-left: calc(28px + var(--s3));
  }
  .mine {
    display: flex;
    align-items: flex-end;
    gap: var(--s2);
  }
  .mine textarea {
    flex: 1;
    min-width: 0;
    padding: 8px 14px;
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    resize: vertical;
  }
  .qa {
    color: inherit;
    text-decoration: none;
  }
  .qa:hover b {
    text-decoration: underline;
    text-decoration-thickness: 1px;
    text-underline-offset: 3px;
  }
  .done .btns .b.q {
    margin-left: -4px;
  }
  .done .btns .b.q + .b.q {
    margin-left: var(--s3);
  }

  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
    flex: none;
  }
  .tq .fa {
    width: 28px;
    height: 28px;
  }
  .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    display: grid;
    place-items: center;
    color: var(--ink);
  }

  /* The apps tile: icons as on a phone. */
  :global(.cv:has(> .capps)) {
    flex: 1;
    align-items: stretch;
  }
  .capps {
    width: 100%;
    display: grid;
    align-content: space-evenly;
    grid-template-columns: repeat(auto-fill, minmax(4rem, 1fr));
    gap: var(--s4) var(--s2);
    padding-top: var(--s5);
  }
  /* On a wide screen the signs grow instead of standing in two far rows. */
  @media (min-width: 1900px) {
    .capps {
      grid-template-columns: repeat(auto-fill, minmax(5.3rem, 1fr));
    }
  }
  /* Few enough for two rows: a name gets the room it needs. */
  .capps.roomy {
    grid-template-columns: repeat(auto-fill, minmax(4.9rem, 1fr));
  }
  .ca.few {
    display: none;
  }
  /* No app yet: the places wait, with what others start with. */
  .cnone {
    flex: 1;
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: var(--s4);
    min-height: 140px;
  }
  :global(.cv:has(> .cnone)) {
    flex: 1;
    align-items: center;
  }
  .cnone span {
    padding: var(--s3);
    border: 1.5px dashed var(--line);
    border-radius: 20px;
    line-height: 0;
    animation: rise 0.3s var(--ease) both;
    animation-delay: calc(var(--j) * 60ms);
  }
  .cnone span > :global(*) {
    opacity: 0.45;
    filter: grayscale(1);
  }
  .ca {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    min-width: 0;
    color: inherit;
    text-decoration: none;
    animation: rise 0.3s var(--ease) both;
    animation-delay: calc(var(--j) * 24ms);
  }
  /* A name may reach into the gap beside it; a longer one breaks between syllables. */
  .ca span {
    font-size: var(--t-cap);
    color: var(--t2);
    max-width: calc(100% + var(--s2) - 2px);
    text-align: center;
    hyphens: auto;
    hyphenate-limit-chars: 9 4 3;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .ca .cmo {
    display: grid;
    place-items: center;
    width: 56px;
    height: 56px;
    border-radius: 13px;
    background: var(--bg-page);
    color: var(--ink);
    font-weight: 600;
    font-size: var(--t-body);
  }
  .cadd {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--ink);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .cadd:hover {
    background: var(--ink);
    color: var(--bg-page);
  }

  /* In the sheet. */
  .says {
    text-wrap: pretty;
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .prow {
    color: inherit;
    text-decoration: none;
  }
  .prow + .prow {
    border-top: 1px solid var(--hl);
  }
  .prow.lnk:hover .nm {
    color: var(--link);
  }
  .nm {
    font-weight: 600;
    min-width: 0;
    overflow-wrap: anywhere;
    font-size: var(--t-sm);
  }
  .nm small {
    display: block;
    font-weight: 400;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .tr {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .tr.ok {
    color: var(--ok);
  }
  .tr.warn {
    color: var(--warn-ink);
  }
  .tr.bad {
    color: var(--bad);
  }

  @container sheet (max-width: 1001px) and (min-width: 752px) {
    .cgrid {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 751px) and (min-width: 612px) {
    .cgrid,
    .cgrid.three {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 611px) {
    .ctodos,
    .cgrid,
    .cgrid.three {
      grid-template-columns: minmax(0, 1fr);
    }
    .cgrid {
      grid-auto-rows: auto;
    }
    .capps.roomy {
      grid-template-columns: repeat(auto-fill, minmax(4rem, 1fr));
    }
    .ca.far {
      display: none;
    }
    .ca.few {
      display: flex;
    }
    .btns {
      padding-left: 0;
    }
    .head {
      padding-top: var(--s6);
    }
    .btns,
    .tka {
      padding-left: 0;
    }
  }
  /* A phone: the page's edges as the design draws them there. */
  /* Narrow: a link after the text gets a line of its own, level with it. */
  @container sheet (max-width: 520px) {
    .hst .lk {
      display: block;
      margin: 4px 0 0;
    }
  }
  @media (max-width: 720px) {
    .head,
    .ctodos,
    .wish,
    .tail,
    .cgrid {
      padding-left: var(--s4);
      padding-right: var(--s4);
    }
  }
  .how {
    margin: var(--s3) var(--s4) 0;
  }
  /* On a phone what waits lies side by side (E-1613): one question at a time, the edge of the next says there is more. */
  @media (max-width: 720px) {
    .head {
      padding-top: var(--s3);
    }
    .h1 {
      font-size: 36px;
    }
    .sub {
      font-size: var(--t-body);
      min-height: 0;
      gap: 8px;
    }
    .sdot {
      margin-top: 10px;
    }
    .ctodos {
      display: flex;
      margin-top: var(--s5);
      align-items: flex-start;
      overflow: auto hidden;
      transition: height var(--d2) var(--ease);
      scroll-snap-type: x mandatory;
      scroll-padding: 0 var(--s4);
      scrollbar-width: none;
    }
    /* One alone has nothing to scroll to. */
    .ctodos:has(> :global(:only-child)) {
      overflow: visible;
    }
    .todo {
      flex: none;
      width: calc(100% - 28px);
      padding: var(--s4);
      gap: var(--s3);
      scroll-snap-align: start;
    }
    .todo:only-child {
      width: 100%;
    }
    .tq small {
      -webkit-line-clamp: 6;
      line-clamp: 6;
    }
    .btns .b {
      height: 44px;
    }
    .btns .b.p {
      flex: 1 1 auto;
      justify-content: center;
    }
    .btns .b.q {
      padding: 0 10px;
    }
    /* It keeps the corner however the answers before it wrap. */
    .btns:has(> .ab) {
      position: relative;
      padding-right: 50px;
    }
    .btns .b.ab {
      position: absolute;
      right: 0;
      bottom: 0;
      width: 44px;
      padding: 0;
      justify-content: center;
      background: var(--bg-page);
    }
    .ab span {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
    .tail {
      min-height: 0;
    }
  }
</style>
