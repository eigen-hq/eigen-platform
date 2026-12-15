// Start in plain words (E-552): from what the API answers, the tiles of the
// overview, each a title, one statement, one picture and the detail behind
// it. Pure, so every number is the platform's and the logic is tested.
import type { components } from "../lib/api/schema";
import type { AppState } from "../ds/AppIcon.svelte";
import type { IconName } from "../ds/icons";
import { ended, headline, type Change } from "../lib/change.ts";
import { what, type Finding } from "../lib/finding.ts";
import { isDown, isUp, lastBackup, looked } from "../lib/home.ts";
import { misfits } from "../lib/adapted.ts";
import { heldFrom, heldLately, heldName, MALWARE, scans, turning } from "../lib/malware.ts";
import { headline as sensed } from "../lib/sensor.ts";
import { asksAgent, task } from "../lib/task.ts";
import type { Mark } from "../lib/logos.ts";
import { plural } from "../lib/text.ts";
import { ago } from "../lib/time.ts";
import { word, Word } from "../lib/soul.ts";

type S = components["schemas"];
export type Data = {
  apps: S["App"][];
  changes: Change[];
  backups?: S["Backup"][];
  users?: S["User"][];
  agents?: S["Agent"][];
  databases?: S["Database"][];
  capacity?: S["Capacity"];
  spend?: S["ModelsSpend"];
  budget?: S["ModelsBudget"];
  security?: S["Security"];
  mail?: S["Mail"];
  graph?: S["ContextGraph"];
  tasks?: S["Task"][];
  todos?: S["Todo"][];
  requests?: S["Request"][];
  alerts?: S["Alert"][];
  quarantine?: S["Quarantine"];
  /** What the cell's checks found: failures, and the warnings no agent took yet. */
  findings?: { problems: Finding[]; warnings: Finding[]; all: Finding[] };
  /** Planned work on machines, in words. */
  planned?: { machine: string; line: string; apps: string[] }[];
};

export type Lead = { app: { title: string; mark?: Mark; state: AppState } } | { face: string } | { icon: IconName } | { agent: true; sorry?: boolean };
export type Row = { lead: Lead; name: string; note: string; trail?: string; tone?: "ok" | "warn" | "bad" | "mute"; href?: string; /** A heading above the row where a new part of the list starts. */ section?: string };
export type Visual =
  | { kind: "apps"; apps: { title: string; mark?: Mark; state: AppState; href: string }[] }
  | { kind: "nights"; nights: { state: "ok" | "late" | "miss"; label: string }[] }
  | { kind: "arcs"; layers: Layer[] }
  | { kind: "faces"; people: { initials: string; name: string }[]; agents: string[] }
  | { kind: "bar"; pct: number; bad: boolean; label: string }
  | { kind: "spark"; sofar: number[]; days: number; budget?: number; label: string }
  | { kind: "addr"; first: string; more: number }
  | { kind: "cyl"; items: { name: string; size: number; note: string }[]; label: string }
  | { kind: "week"; days: { label: string; title: string; agents: number; people: number }[]; label: string }
  | { kind: "map"; apps: string[]; services: IconName[]; links: [number, number][] }
  | { kind: "graph"; nodes: { x: number; y: number; big: boolean }[]; edges: [number, number][] };
export type TileModel = {
  key: string;
  title: string;
  icon: IconName;
  hero: string;
  unit?: string;
  sentence?: boolean;
  caption: string;
  tone?: "bad" | "agent";
  state?: "warn" | "bad";
  flag?: string;
  kind?: "" | "apps" | "door";
  /** The page the tile's detail leads to; a door goes there directly. */
  page?: string;
  visual: Visual;
  /** The detail one click deeper: a wide sheet or not, and what people often ask about it. */
  peek?: { wide?: boolean; suggest: string[] };
};

/** A layer of protection, in a word and a value. */
export type Layer = { label: string; done: boolean; note: string; value: string; icon: IconName };

const title = (d: Data) => (name: string) => d.apps.find((a) => a.name === name)?.title || name;
const initials = (name: string) => name.split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?";
const gb = (b: number) => (b >= 1e9 ? `${(b / 1e9).toFixed(b >= 1e10 ? 0 : 1)} GB` : `${Math.max(1, Math.round(b / 1e6))} MB`);
const DAY = 864e5;
const known = (f: Finding) => !f.since.startsWith("0001-");
// Names of days and months are in the console's language; numbers and times in the reader's.
const localDay = (t: number) => new Date(t).toDateString();
const time = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });

/** How an app shows: a badge for what goes on, none when all is well. */
export function appBadge(a: S["App"], tasks: S["Task"][] = []): AppState {
  if (a.phase === "Installing") return "new";
  if (a.phase === "Paused") return "sleep";
  if (a.cutOff || isDown(a)) return tasks.some((t) => t.app === a.name && (t.phase === "Running" || t.phase === "Pending")) ? "work" : "need";
  if (a.phase === "Updating" || a.phase === "RollingBack" || a.phase === "Restoring") return "upd";
  return "";
}
/** An app's logo; passed in, since the logos load through the bundler. */
export type MarkOf = (a: S["App"]) => Mark | undefined;

function apps(d: Data, markOf: MarkOf): TileModel {
  const st = d.apps.map((a) => appBadge(a, d.tasks));
  const n = (s: AppState) => st.filter((x) => x === s).length;
  const running = d.apps.filter((a) => isUp(a)).length;
  const parts = [`${running} running`, n("sleep") && `${n("sleep")} paused`, n("upd") && `${n("upd")} updating`, n("new") && `${n("new")} being set up`, n("work") && `${n("work")} being repaired`, n("need") && `${n("need")} ${n("need") === 1 ? "needs" : "need"} you`].filter(Boolean);
  const working = n("work") || n("new");
  return {
    key: "apps", title: "Apps", icon: "apps", kind: "apps", page: "/apps",
    hero: String(d.apps.length), unit: d.apps.length === 1 ? "app" : "apps",
    caption: d.apps.length ? parts.join(", ") : "None yet: tell me what you need",
    state: n("need") ? "bad" : working ? "warn" : undefined,
    flag: n("need") ? "Needs you" : n("work") ? "Agent repairing" : n("new") ? "Agent setting up" : undefined,
    visual: { kind: "apps", apps: d.apps.slice(0, 12).map((a, i) => ({ title: a.usedFor || a.title || a.name, mark: markOf(a), state: st[i]!, href: `/apps/${encodeURIComponent(a.name)}` })) },
    peek: {
      wide: true,
      suggest: [
        ...d.apps.filter((a, i) => st[i] === "need" || st[i] === "work").slice(0, 1).map((a) => `What is wrong with ${a.title || a.name}?`),
        ...d.apps.filter((a, i) => st[i] === "sleep").slice(0, 1).map((a) => `Why is ${a.title || a.name} paused?`),
        "Which apps does hardly anyone use?",
        "We need a tool for invoices",
      ].slice(0, 2),
    },
  };
}

/** The last nights, oldest first, from the first night anything was backed up. */
export function nights(backups: S["Backup"][], now = Date.now(), n = 14): { state: "ok" | "late" | "miss"; label: string }[] {
  // Tonight's backup has not run yet while the last one is under a day old:
  // the strip ends with last night instead of a night that is not over.
  const end = (b: S["Backup"]) => b.completedAt ?? b.createdAt;
  const early = backups.some((b) => b.phase === "Completed" && now - Date.parse(end(b)) < DAY) && !backups.some((b) => localDay(Date.parse(end(b))) === localDay(now));
  if (early) now -= DAY;
  const first = Math.min(...backups.map((b) => Date.parse(b.createdAt)));
  const out: { state: "ok" | "late" | "miss"; label: string }[] = [];
  for (let i = n - 1; i >= 0; i--) {
    const day = now - i * DAY;
    if (!Number.isFinite(first) || (day < first && localDay(day) !== localDay(first))) continue;
    const that = backups.filter((b) => localDay(Date.parse(b.completedAt ?? b.createdAt)) === localDay(day));
    const ok = that.some((b) => b.phase === "Completed"), failed = that.some((b) => b.phase === "Failed");
    const k = early ? i + 1 : i;
    const when = k === 0 ? "Today" : k === 1 ? "Yesterday" : `${k} days ago`;
    out.push({ state: ok ? (failed ? "late" : "ok") : "miss", label: `${when}: ${ok ? (failed ? "failed first, then backed up" : "backed up") : "no backup"}` });
  }
  return out;
}

function backup(d: Data, markOf: MarkOf): TileModel | null {
  if (!d.backups) return null;
  const last = lastBackup(d.backups), now = Date.now();
  const when = last ? (localDay(Date.parse(last.at)) === localDay(now) ? "Today" : localDay(Date.parse(last.at)) === localDay(now - DAY) ? "Yesterday" : new Date(last.at).toLocaleDateString("en", { weekday: "long" })) : "Never";
  // A person's own app and a copy from a backup are not backed up (E-189, E-318).
  const none = d.apps.filter((a) => !a.owner && !a.copyOf && !a.lastBackup);
  return {
    key: "backup", title: "Backups", icon: "backup", page: "/backups",
    hero: when, unit: last ? time(last.at) : undefined,
    caption: !last ? "nothing backed up yet" : last.ok ? (none.length ? `last backup; ${plural(none.length, "app")} not yet` : "last backup, complete") : "the last backup failed",
    tone: last && !last.ok ? "bad" : undefined,
    state: last && !last.ok ? "bad" : undefined,
    visual: { kind: "nights", nights: nights(d.backups, now) },
    peek: { suggest: ["Bring back a file from yesterday", "Where are the copies kept?"] },
  };
}

function security(d: Data): TileModel | null {
  if (!d.security) return null;
  const s = d.security, addressed = d.apps.filter((a) => a.url);
  const waitingUpdates = d.changes.filter((c) => c.phase === "WaitingForApproval" && c.action === "update").length;
  const pending = addressed.filter((a) => a.certificate?.ready === false).length;
  const people = (d.users ?? []).filter((u) => !u.machine && u.active).length;
  const layers: Layer[] = [
    { label: "Encryption", icon: "lock", done: !pending, value: pending ? `${pending} waiting` : "everywhere", note: pending ? "a certificate is missing" : "every address has its certificate" },
    { label: "Updates", icon: "log", done: !waitingUpdates, value: waitingUpdates ? `${waitingUpdates} waiting` : "current", note: waitingUpdates ? `${plural(waitingUpdates, "update")} waiting for your OK` : "no update waits for your OK" },
    { label: "Second factor", icon: "team", done: !s.noSecondFactor.length, value: s.noSecondFactor.length ? (people ? `${Math.max(0, people - s.noSecondFactor.length)} of ${people}` : `${s.noSecondFactor.length} without`) : "everyone", note: s.noSecondFactor.length ? `${s.noSecondFactor.join(", ")} without one` : "everyone has one" },
    { label: "Old accounts", icon: "user", done: !s.dormant.length, value: s.dormant.length ? `${s.dormant.length} away` : "none", note: s.dormant.length ? `${s.dormant.join(", ")} away for over ${s.dormantAfterDays} days` : "everyone signed in lately" },
  ];
  const done = layers.filter((l) => l.done).length;
  return {
    key: "sec", title: "Security", icon: "sec", page: "/security",
    hero: done === layers.length ? "Protected" : done >= layers.length - 1 ? "Nearly there" : "Gaps open", sentence: false,
    caption: `${done} of ${layers.length} layers complete`,
    visual: { kind: "arcs", layers },
    peek: { suggest: [...(s.noSecondFactor.length ? [`Remind ${and(s.noSecondFactor.slice(0, 2).map((n) => (d.users?.find((u) => u.username === n)?.name || n).split(" ")[0]!))} about the second factor`] : []), "What was blocked today?"] },
  };
}

function team(d: Data): TileModel | null {
  if (!d.users) return null;
  const people = d.users.filter((u) => !u.machine), agents = (d.agents ?? []).filter((a) => !a.paused);
  const no2 = new Set(d.security?.noSecondFactor ?? []), away = new Set(d.security?.dormant ?? []);
  return {
    key: "team", title: "Team", icon: "team", page: "/team",
    hero: String(people.length + agents.length), unit: "with access",
    caption: `${plural(people.length, "person", "people")}${agents.length ? `, ${plural(agents.length, "agent")}` : ""}`,
    visual: { kind: "faces", people: people.slice(0, 8).map((u) => ({ initials: initials(u.name || u.username), name: u.name || u.username })), agents: agents.map((a) => a.name) },
    peek: { suggest: [...(no2.size ? [`Remind everyone without a second factor`] : []), ...(away.size ? ["Who has not signed in for a while?"] : []), "Someone new starts on Monday"].slice(0, 2) },
  };
}

function storage(d: Data): TileModel | null {
  const c = d.capacity;
  if (!c) return null;
  const disk = c.disk;
  const pct = disk ? Math.round((disk.used / disk.size) * 100) : Math.round((c.memory.reserved / c.memory.size) * 100);
  const days = disk && disk.growth > 0 ? (disk.size - disk.used) / disk.growth : Infinity;
  const lasts = !Number.isFinite(days) ? "lasts a long time" : days < 14 ? `full in about ${Math.max(1, Math.round(days))} days` : days < 60 ? `lasts about ${Math.round(days / 7)} weeks` : days < 730 ? `lasts about ${Math.round(days / 30)} months` : "lasts years";
  const full = days < 14, problems = d.findings?.problems ?? [], warnings = d.findings?.warnings ?? [];
  const tight = full || !c.enough || problems.length > 0;
  const why = full ? lasts : problems.length ? `used; ${plural(problems.length, "problem")} under the apps` : !c.enough ? "used; memory or processors run short" : `used, ${lasts}`;
  return {
    key: "store", title: "Storage", icon: "server", page: "/storage",
    hero: String(pct), unit: "%",
    caption: disk ? why : c.enough ? "of the memory in use" : "too little room for what should run",
    tone: tight ? "bad" : undefined, state: tight ? "bad" : warnings.length ? "warn" : undefined, flag: tight ? "Needs you" : undefined,
    visual: { kind: "bar", pct, bad: full, label: `${pct} percent used` },
    peek: { suggest: [...(problems.length ? ["What did the checks find?"] : []), "What takes the most room?", "What would more storage cost?"].slice(0, 2) },
  };
}

function ai(d: Data): TileModel | null {
  const s = d.spend;
  if (!s) return null;
  const money = (v: number) => new Intl.NumberFormat([], { style: "currency", currency: s.currency || "EUR", maximumFractionDigits: v < 10 ? 2 : 0 }).format(v);
  let sum = 0;
  const sofar = [0, ...s.thisMonth.map((x) => (sum += x.all))];
  const now = new Date(), days = new Date(now.getFullYear(), now.getMonth() + 1, 0).getDate();
  const budget = d.budget?.monthly ?? (s.monthly || undefined);
  const month = now.toLocaleDateString("en", { month: "long" });
  const agents = s.thisMonth.reduce((q, x) => q + x.agents, 0);
  return {
    key: "ai", title: "AI", icon: "ai", page: "/ai",
    hero: money(sum), caption: budget ? `of ${money(budget)} in ${month}` : `in ${month}, no budget set`,
    tone: budget && sum > budget ? "bad" : undefined,
    visual: { kind: "spark", sofar, days, budget, label: `Spend in ${month}: ${money(sum)} so far${budget ? `, budget ${money(budget)}` : ""}` },
    peek: { wide: true, suggest: ["What does most of it go to?", "Can I change the budget?"] },
  };
}

function addresses(d: Data): TileModel | null {
  if (!d.mail) return null;
  const hosts = d.apps.filter((a) => a.url).map((a) => ({ a, host: a.url!.replace(/^https?:\/\//, "").replace(/\/.*$/, "") }));
  const open = hosts.filter((h) => h.a.certificate && !h.a.certificate.ready);
  const mail = d.mail.configured ? (d.mail.ownServer ? (d.mail.ownServer.proven ? "mail arrives" : "mail not proven yet") : "mail goes out") : "no mail yet";
  return {
    key: "addr", title: "Addresses and mail", icon: "mail", page: "/addresses",
    hero: open.length ? `${open.length} waiting` : "Encrypted", sentence: false,
    caption: `${plural(hosts.length, "address", "addresses")}, ${mail}`,
    visual: { kind: "addr", first: hosts[0]?.host ?? "no address yet", more: Math.max(0, hosts.length - 1) },
    peek: { wide: true, suggest: ["Set up a new address", ...(d.apps.some((a) => a.url && a.reach === "network") ? ["Why is one only reachable in the office?"] : ["Does our mail arrive?"])] },
  };
}

function databases(d: Data): TileModel | null {
  if (!d.databases?.length) return null;
  const known = d.databases.filter((x) => x.size !== null);
  const total = known.reduce((q, x) => q + (x.size ?? 0), 0);
  const sorted = [...d.databases].sort((x, y) => (y.size ?? 0) - (x.size ?? 0));
  const [big, unit] = gb(total).split(" ");
  return {
    key: "db", title: "Databases", icon: "db", page: "/databases",
    hero: big!, unit, caption: `in ${plural(d.databases.length, "database")}`,
    visual: { kind: "cyl", items: sorted.slice(0, 10).map((x) => ({ name: x.title || x.app, size: x.size ?? 0, note: x.size === null ? "size unknown" : gb(x.size) })), label: `${plural(d.databases.length, "database")} by size` },
    peek: { wide: true, suggest: [`Bring ${sorted[0]?.title || sorted[0]?.app || "a database"} back to yesterday 5 pm`, "What grows fastest?"] },
  };
}

const byAgent = (c: Change) => c.requester.kind !== "Human";

/** What a change does, in words for the first level: a command or a direct
 * reach into data is named, its exact text stays one click deeper. */
export function named(c: Change, title: string): string {
  if (c.action === "command") return c.command?.help?.length ? `Read a command's help in ${title}` : `Run a command in ${title}${c.command?.user ? ` as ${c.command.user}` : ""}`;
  if (c.action === "direct") return `Reach ${title}'s data directly`;
  if (c.action === "restore" && c.path) return `Bring back one file of ${title}`;
  return headline(c, title);
}
function changes(d: Data, now = Date.now()): TileModel {
  const week = d.changes.filter((c) => now - Date.parse(c.createdAt) < 7 * DAY);
  const days = Array.from({ length: 7 }, (_, i) => {
    const day = now - (6 - i) * DAY, on = week.filter((c) => localDay(Date.parse(c.createdAt)) === localDay(day));
    const date = new Date(day);
    return { label: date.toLocaleDateString("en", { weekday: "narrow" }), title: date.toLocaleDateString("en", { weekday: "long" }), agents: on.filter(byAgent).length, people: on.filter((c) => !byAgent(c)).length };
  });
  const t = title(d);
  return {
    key: "log", title: "Changes", icon: "log", page: "/changes",
    hero: String(week.length), unit: "this week", caption: `${week.filter(byAgent).length} of them by agents`,
    visual: { kind: "week", days, label: `${plural(week.length, "change")} this week, ${week.filter(byAgent).length} by agents` },
    peek: { suggest: ["What did you do last night?", "Take back the last change"] },
  };
}

const SERVICES: IconName[] = ["login", "db", "files", "mail"];
function map(d: Data, markOf: MarkOf): TileModel {
  const dbs = new Set((d.databases ?? []).map((x) => x.app));
  const apps = d.apps.slice(0, 12);
  const links: [number, number][] = [];
  apps.forEach((a, i) => {
    links.push([i, 0]);
    if (dbs.has(a.name)) links.push([i, 1]);
    if (a.data) links.push([i, 2]);
    if (a.mail) links.push([i, 3]);
  });
  return {
    key: "map", title: "Map", icon: "map", kind: "door", page: "/map", sentence: true,
    hero: "How it all fits together", caption: `${plural(d.apps.length, "app")}, ${SERVICES.length} services`,
    visual: { kind: "map", apps: apps.map((a) => { const m = markOf(a); return m && "hex" in m ? `#${m.hex}` : ""; }), services: SERVICES, links },
  };
}

function knowledge(d: Data): TileModel | null {
  const g = d.graph;
  if (!g) return null;
  const shown = g.entries.slice(0, 40);
  const at = new Map(shown.map((e, i) => [e.id, i]));
  // A sunflower spiral: even spacing for any count, no layout pass.
  const ga = (137.508 * Math.PI) / 180;
  const nodes = shown.map((e, i) => ({ x: 500 + Math.sqrt(i + 1.5) * 52 * Math.cos((i + 1.5) * ga), y: 310 + Math.sqrt(i + 1.5) * 38 * Math.sin((i + 1.5) * ga), big: !e.app }));
  const edges = g.links.flatMap((l) => (at.has(l.from) && at.has(l.to) ? [[at.get(l.from)!, at.get(l.to)!] as [number, number]] : []));
  return {
    key: "know", title: "Knowledge", icon: "know", kind: "door", page: "/knowledge", sentence: true,
    hero: "What your apps know", caption: `${plural(g.entries.length, "entry", "entries")}${g.more ? "+" : ""}, ${plural(g.links.length, "link")}`,
    visual: { kind: "graph", nodes, edges },
  };
}

/** The tiles, in the order of the overview; a tile whose data the person may not read is left out. */
export function tiles(d: Data, admin: boolean, markOf: MarkOf): TileModel[] {
  return [apps(d, markOf), backup(d, markOf), security(d), team(d), storage(d), ai(d), addresses(d), databases(d), changes(d), admin ? map(d, markOf) : null, knowledge(d)].filter((t): t is TileModel => !!t);
}

const and = (xs: string[]) => (xs.length > 1 ? `${xs.slice(0, -1).join(", ")} and ${xs.at(-1)}` : (xs[0] ?? ""));

/** Something that waits for a person and is answered on its own page. */
export type Wait = { key: string; at: string; lead: Lead; head: string; question: string; sub: string; href: string; go: string };

/** What waits for you besides changes and to-dos, newest first: an agent's
 * question, a right an agent asks for, a person's request, an app cut off. */
export function waits(d: Data, admin: boolean): Wait[] {
  const t = title(d), tasks = d.tasks ?? [];
  const asking = tasks.filter((x) => x.phase === "WaitingForInput" && !asksAgent(x, tasks)).map((x): Wait => ({
    key: `ask/${x.name}`, at: x.finishedAt ?? x.createdAt, lead: { agent: true }, head: "A question for you",
    question: task(x, t(x.app)), sub: x.result || "The agent waits for your answer.", href: `/agents/${encodeURIComponent(x.name)}`, go: "Answer",
  }));
  const rights = tasks.filter((x) => !x.replyClosed).flatMap((x) => x.rights.filter((r) => r.state === "open")).map((r): Wait => ({
    key: `right/${r.task}/${r.id}`, at: r.askedAt, lead: { agent: true }, head: "An agent asks for a right",
    question: r.what, sub: r.why, href: `/agents/${encodeURIComponent(r.task)}`, go: "Decide",
  }));
  const requests = (d.requests ?? []).filter((r) => r.waits).map((r): Wait => ({
    key: `request/${r.id}`, at: r.people[0]?.at ?? "", lead: { face: initials(r.people[0]?.username ?? "?") }, head: "A request",
    question: r.title, sub: `Asked by ${and(r.people.map((p) => d.users?.find((u) => u.username === p.username)?.name || p.username))}`, href: `/changes/requests/${encodeURIComponent(r.id)}`, go: "Look",
  }));
  const cut = admin ? d.apps.filter((a) => a.cutOff).map((a): Wait => ({
    key: `cut/${a.name}`, at: "", lead: { icon: "shield" }, head: "Cut off from the network",
    question: `${t(a.name)} brought a malicious package.`, sub: "It runs, but reaches nothing until the package is gone.", href: "/malware", go: "See what to do",
  })) : [];
  // What Ops could not judge (E-517): an admin decides whether it runs.
  const unsure = (d.alerts ?? []).filter((a) => a.state === "unsure").map((a): Wait => ({
    key: `alert/${a.name}`, at: "", lead: { icon: "shield" }, head: "Ops could not judge it",
    question: sensed(a), sub: "It still runs: cut it off, or say it is harmless.", href: `${MALWARE}/${encodeURIComponent(a.name)}`, go: "Decide",
  }));
  // Own changes that do not fit a new version (E-497).
  const misfit = d.apps.filter((a) => a.adapted && misfits(a.adapted.state)).map((a): Wait => ({
    key: `misfit/${a.name}`, at: "", lead: { icon: "wrench" }, head: "Your changes need a look",
    question: `Your changes to ${t(a.name)} need a look`, sub: `${a.adapted!.line}${a.adapted!.keeper ? ` ${a.adapted!.keeper} looks after them.` : ""}`,
    href: `/apps/${encodeURIComponent(a.name)}#changes`, go: a.adapted!.state === "unrelated" ? "Name the version" : "See the task",
  }));
  // The malware scanner (E-471): files or mail unchecked, old signatures, or what it held this week.
  const q = d.quarantine, held = heldLately(q?.finds);
  const noRoom = !!q && q.scanner.phase === "noRoom" && !turning(q.scanner);
  const scanner: Wait[] = admin && q && (noRoom || q.scanner.old || held.length)
    ? [{
        key: "malware", at: "", lead: { icon: "shield" }, head: "Malware protection",
        question: noRoom ? `${scans(q.scanner)} ${scans(q.scanner) === "Mail" ? "is" : "are"} not checked for malware` : q.scanner.old ? "The malware scanner does not know the newest malware" : held.length === 1 ? `${heldName(held[0]!)} is in quarantine` : `${held.length} files with malware are in quarantine`,
        sub: noRoom ? "No machine has the room for the scanner. Add one, start it anyway, or go without it." : q.scanner.old ? "Its signatures do not renew. See why, and have Ops repair it." : `${heldFrom(held[0]!)}. Nobody got it.`,
        href: !noRoom && !q.scanner.old && held.length === 1 ? `${MALWARE}/${encodeURIComponent(held[0]!.id)}` : MALWARE, go: "See what to do",
      }]
    : [];
  return [...cut, ...unsure, ...scanner, ...misfit, ...[...asking, ...rights, ...requests].sort((x, y) => y.at.localeCompare(x.at))];
}

/** What happened since the person was last here (E-552, the soul): the
 * changes that ended since, who made them, whether one needed a person,
 * and the agents' own mistakes (a change of theirs that failed, rolled
 * back or that a person undid) first, in the sorry mood. Null when nothing ended. */
export function since(changes: Change[], last: string, title: (app: string) => string, now = Date.now()): { line: string; says: string; rows: Row[] } | null {
  const t = Date.parse(last);
  const done = changes
    .filter((c) => c.finishedAt && Date.parse(c.finishedAt) > t && (c.phase === "Succeeded" || c.phase === "RolledBack" || c.phase === "Failed"))
    .sort((x, y) => y.finishedAt!.localeCompare(x.finishedAt!));
  if (!Number.isFinite(t) || !done.length) return null;
  // An undo is a person's change named "Undo of <change>" (E-557).
  const undoneBy = new Map(changes.filter((c) => !byAgent(c)).flatMap((c) => { const m = /^Undo of (\S+)$/.exec(c.reason); return m ? [[m[1]!, c.requester.name] as const] : []; }));
  const oops = (c: Change) => byAgent(c) && (c.phase !== "Succeeded" || undoneBy.has(c.name));
  const mine = done.filter(byAgent).length, people = done.length - mine, wrong = done.filter(oops).length;
  const needed = done.filter((c) => c.approval.required && c.approval.by && !c.approval.by.startsWith("policy:")).length;
  const did = [mine && `I did ${word(mine)} ${mine === 1 ? "thing" : "things"}`, people && `people made ${word(people)} ${people === 1 ? "change" : "changes"}`].filter(Boolean).join(", and ");
  const line = [
    `Since you were last here, ${ago(last, now)}, ${did}.`,
    needed ? `${Word(needed)} needed a person's yes.` : "None of it needed you.",
    wrong ? (wrong === 1 ? "One was my mistake." : `${Word(wrong)} were my mistakes.`) : "",
  ].filter(Boolean).join(" ");
  const says = wrong ? `${wrong === 1 ? "One thing" : `${Word(wrong)} things`} you should know first: ${wrong === 1 ? "it was" : "they were"} my mistake.` : people ? "Quiet days. Here is what I did, and what people changed." : "Quiet days. Here is what I did.";
  const who = (c: Change) => (c.requester.kind === "Human" ? c.requester.name : c.requester.kind === "Operator" ? "The platform" : `Agent ${c.requester.name}`);
  const row = (c: Change, section: string): Row => {
    const e = ended(c), sorry = oops(c);
    return {
      section,
      lead: byAgent(c) ? { agent: true, sorry } : { face: initials(c.requester.name) },
      name: named(c, title(c.app)),
      note: sorry ? (undoneBy.has(c.name) ? `My mistake: ${undoneBy.get(c.name)} undid it.` : `My mistake: it did not work${c.phase === "RolledBack" ? ", so I put it back as it was" : ""}.`) : `${who(c)}, ${ago(c.finishedAt, now)}`,
      trail: e.label,
      tone: e.tone === "ok" ? "ok" : e.tone === "bad" ? "bad" : "mute",
      href: `/changes/${encodeURIComponent(c.name)}`,
    };
  };
  return {
    line,
    says,
    rows: [...done.filter(oops).map((c) => row(c, "My mistakes")), ...done.filter((c) => !byAgent(c)).map((c) => row(c, "What people changed")), ...done.filter((c) => byAgent(c) && !oops(c)).map((c) => row(c, "What I did"))],
  };
}
