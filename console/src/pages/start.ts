// Start in plain words (E-552): from what the API answers, the tiles of the
// overview, each a title, one statement, one picture and the detail behind
// it. Pure, so every number is the platform's and the logic is tested.
import { sheetGap } from "../lib/backup.ts";
import { Whom, personName } from "../lib/who.ts";
import type { components } from "../lib/api/schema";
import type { AppState } from "../ds/AppIcon.svelte";
import type { IconName } from "@cell/ui/icons";
import { ended, headline, type Change } from "../lib/change.ts";
import { initials, staffOf } from "../lib/team.ts";
import { what, type Finding } from "../lib/finding.ts";
import { isDown, isUp, lastBackup } from "../lib/home.ts";
import { misfits } from "../lib/adapted.ts";
import type { Layer } from "../lib/layers.ts";
import { heldFrom, heldLately, heldName, MALWARE, scans, turning, are } from "../lib/malware.ts";
import type { Mark } from "../lib/logos.ts";
import { sizeOf } from "../lib/room.ts";
import { plural } from "../lib/text.ts";
import { ago } from "../lib/time.ts";
import { word, Word } from "../lib/soul.ts";
import { nextStep, WORDS } from "../lib/setup.ts";

type S = components["schemas"];
export type Data = {
  apps: S["App"][];
  changes: Change[];
  backups?: S["Backup"][];
  /** Where they go, with the emergency sheet (E-905); admins only. */
  target?: S["BackupTarget"];
  /** The apps whose backups are not as they should be. */
  gaps?: S["BackupGap"][];
  users?: S["User"][];
  agents?: S["Agent"][];
  databases?: S["Database"][];
  capacity?: S["Capacity"];
  spend?: S["ModelsSpend"];
  budget?: S["ModelsBudget"];
  security?: S["Security"];
  /** How people sign in: whether a second factor is required. */
  policy?: S["LoginPolicy"];
  mail?: S["Mail"];
  graph?: S["ContextGraph"];
  tasks?: S["Task"][];
  todos?: S["Todo"][];
  quarantine?: S["Quarantine"];
  /** What a new cell still needs from a person, once (E-652). */
  setup?: S["Setup"];
  /** The company's move from Microsoft 365 or Google Workspace (E-960); admins only. */
  switchover?: S["Switchover"];
  /** The layers of protection, as the Security page counts them. */
  layers?: Layer[];
  /** What the cell's checks found: failures, and the warnings no agent took yet. */
  findings?: { problems: Finding[]; warnings: Finding[]; all: Finding[] };
  /** Planned work on machines, in words. */
  planned?: { machine: string; line: string; apps: string[] }[];
};

type Lead = { app: { title: string; mark?: Mark; state: AppState } } | { face: string } | { icon: IconName } | { agent: true; sorry?: boolean };
export type Row = { lead: Lead; name: string; note: string; trail?: string; tone?: "ok" | "warn" | "bad" | "mute"; href?: string; /** A heading above the row where a new part of the list starts. */ section?: string };
type Visual =
  | { kind: "apps"; /** Apps that did not fit. */ more: number; apps: { title: string; mark?: Mark; state: AppState; href: string }[] }
  | { kind: "nights"; nights: { state: NightState; label: string }[] }
  | { kind: "arcs"; layers: Layer[] }
  | { kind: "faces"; people: { initials: string; name: string }[]; agents: string[] }
  | { kind: "bar"; pct: number; bad: boolean; label: string }
  | { kind: "spark"; sofar: number[]; days: number; budget?: number; label: string }
  | { kind: "addr"; first: string; more: number }
  | { kind: "cyl"; items: { name: string; size: number; note: string }[]; label: string }
  | { kind: "week"; days: { label: string; title: string; agents: number; people: number }[]; label: string }
  | { kind: "map"; apps: { title: string; mark?: Mark; down: boolean }[]; services: IconName[]; links: [number, number][] }
  | { kind: "graph"; graph: S["ContextGraph"] };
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


const title = (d: Data) => (name: string) => d.apps.find((a) => a.name === name)?.title || name;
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
  const running = d.apps.filter((a, i) => isUp(a) && !st[i]).length;
  const parts = [`${running} running`, n("sleep") && `${n("sleep")} paused`, n("upd") && `${n("upd")} updating`, n("new") && `${n("new")} being set up`, n("work") && `${n("work")} being repaired`, n("need") && `${n("need")} ${n("need") === 1 ? "needs" : "need"} you`].filter(Boolean);
  const working = n("work") || n("new");
  // What wants a look comes first; the rest keeps its order, and a last tile counts what did not fit.
  const lie = d.apps.map((a, i) => ({ a, s: st[i]! })).sort((x, y) => Number(y.s === "need" || y.s === "work") - Number(x.s === "need" || x.s === "work"));
  const fit = lie.length > 21 ? 20 : 21;
  return {
    key: "apps", title: "Apps", icon: "apps", kind: "apps", page: "/apps",
    hero: String(d.apps.length), unit: d.apps.length === 1 ? "app" : "apps",
    caption: d.apps.length ? parts.join(", ") : "None yet",
    state: n("need") ? "bad" : working ? "warn" : undefined,
    flag: n("need") ? "Needs you" : n("work") ? "Agent repairing" : n("new") ? "Agent setting up" : undefined,
    visual: { kind: "apps", more: Math.max(0, lie.length - fit), apps: lie.slice(0, fit).map(({ a, s }) => ({ title: a.usedFor || a.title || a.name, mark: markOf(a), state: s, href: `/apps/${encodeURIComponent(a.name)}` })) },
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

/** A night: ok, late (all of it, some only after a second try), part (an app is not in it), miss (none). */
export type NightState = "ok" | "late" | "part" | "miss";

const endOf = (b: S["Backup"]) => b.completedAt ?? b.createdAt;

/** How a day's backup of one app went, from all of its backups: out when the
 * app is not in it. Undefined when none was due, as far as its past tells. */
export function went(own: S["Backup"][], day: number, now = Date.now()): "ok" | "late" | "out" | undefined {
  const today = localDay(day) === localDay(now);
  const that = own.filter((b) => localDay(Date.parse(endOf(b))) === localDay(day)).sort((x, y) => endOf(x).localeCompare(endOf(y)));
  const ok = that.findLastIndex((b) => b.phase === "Completed"), failed = that.findIndex((b) => b.phase === "Failed");
  // One that failed after the day's good one leaves the app without a current copy today; a past night keeps its good one.
  if (ok >= 0) return today && that.slice(ok).some((b) => b.phase === "Failed") ? "out" : failed >= 0 && failed < ok ? "late" : "ok";
  if (failed >= 0) return "out";
  if (today || that.length) return undefined;
  // Nothing ran: missing only where the two before came a night apart, not for one backed up weekly or by hand.
  const [a, b] = own.filter((x) => x.phase === "Completed" && Date.parse(endOf(x)) < day).map((x) => Date.parse(endOf(x))).sort((x, y) => y - x);
  return a && b && a - b < 1.5 * DAY ? "out" : undefined;
}

/** The last nights, oldest first, from the first night anything was backed up.
 * With the apps, one that is gone counts no more, and a paused one is not missing. */
export function nights(backups: S["Backup"][], now = Date.now(), n = 14, apps?: S["App"][]): { state: NightState; label: string }[] {
  // Tonight's backup has not run yet while the last one is under a day old:
  // the strip ends with last night instead of a night that is not over.
  const real = now;
  const early = backups.some((b) => b.phase === "Completed" && now - Date.parse(endOf(b)) < DAY) && !backups.some((b) => localDay(Date.parse(endOf(b))) === localDay(now));
  if (early) now -= DAY;
  const first = Math.min(...backups.map((b) => Date.parse(b.createdAt)));
  const by = new Map<string, S["Backup"][]>();
  for (const b of backups) by.set(b.app, [...(by.get(b.app) ?? []), b]);
  const known = apps && new Map(apps.map((a) => [a.name, a]));
  const out: { state: NightState; label: string }[] = [];
  for (let i = n - 1; i >= 0; i--) {
    const day = now - i * DAY;
    if (!Number.isFinite(first) || (day < first && localDay(day) !== localDay(first))) continue;
    const that = backups.filter((b) => localDay(Date.parse(endOf(b))) === localDay(day));
    const how = [...by].filter(([a]) => !known || known.has(a)).map(([a, own]) => ({ a, is: known?.get(a)?.phase === "Paused" && !that.some((b) => b.app === a) ? undefined : went(own, day, real) }));
    const missing = how.filter((x) => x.is === "out").map((x) => known?.get(x.a)?.title || x.a);
    const state: NightState = !that.some((b) => b.phase === "Completed") ? "miss" : missing.length ? "part" : how.some((x) => x.is === "late") ? "late" : "ok";
    const k = early ? i + 1 : i;
    const when = k === 0 ? "Today" : k === 1 ? "Yesterday" : `${k} days ago`;
    const say = { ok: "backed up", late: "backed up, after a second try", part: `backed up, except ${missing.length > 2 ? `${missing.length} apps` : missing.join(" and ")}`, miss: "no backup" }[state];
    out.push({ state, label: `${when}: ${say}` });
  }
  return out;
}

function backup(d: Data, markOf: MarkOf): TileModel | null {
  if (!d.backups) return null;
  const last = lastBackup(d.backups), now = Date.now();
  const when = last ? (localDay(Date.parse(last.at)) === localDay(now) ? "Today" : localDay(Date.parse(last.at)) === localDay(now - DAY) ? "Yesterday" : new Date(last.at).toLocaleDateString("en", { weekday: "long" })) : "Never";
  // The API knows which apps have something to back up (E-189, E-318); one without data never waits for a backup.
  const none = (d.gaps ?? []).filter((g) => g.state === "none");
  // A new cell has nowhere to put them until somebody names a place (E-652).
  const nowhere = d.setup?.steps.some((s) => s.id === "backups" && s.state !== "done");
  return {
    key: "backup", title: "Backups", icon: "backup", page: "/backups",
    hero: nowhere ? "No place yet" : last ? when : "Tonight", sentence: nowhere || !last, unit: last && !nowhere ? time(last.at) : undefined,
    caption: nowhere ? "choose where the copies go" : !last ? "the first backup" : last.ok ? (none.length ? `last backup; ${plural(none.length, "app")} not yet` : "last backup, complete") : "the last backup failed",
    tone: last && !last.ok && !nowhere ? "bad" : undefined,
    state: nowhere ? "warn" : last && !last.ok ? "bad" : undefined,
    visual: { kind: "nights", nights: nowhere ? [] : nights(d.backups, now, 14, d.apps) },
    peek: { suggest: ["Bring back a file from yesterday", "Where are the copies kept?"] },
  };
}

function security(d: Data): TileModel | null {
  if (!d.security || !d.layers?.length) return null;
  const s = d.security, layers = d.layers;
  // The same layers as the Security page counts.
  const done = layers.filter((l) => l.done).length, open = layers.filter((l) => !l.done && !l.coming).length, bad = layers.some((l) => l.tone === "bad");
  return {
    key: "sec", title: "Security", icon: "sec", page: "/security",
    hero: bad ? "Needs you" : open <= 1 ? "Protected" : "Gaps open", sentence: false,
    tone: bad ? "bad" : undefined, state: bad ? "bad" : undefined,
    caption: `${done} of ${layers.length} layers complete${done + open < layers.length ? `, ${layers.length - done - open} on the way` : ""}`,
    visual: { kind: "arcs", layers },
    peek: { suggest: ["What was blocked today?"] },
  };
}

function team(d: Data): TileModel | null {
  if (!d.users) return null;
  const people = staffOf(d.users), agents = (d.agents ?? []).filter((a) => !a.paused);
  const away = new Set(d.security?.dormant ?? []);
  return {
    key: "team", title: "Team", icon: "team", page: "/team",
    hero: String(people.length + agents.length), unit: "with access",
    caption: `${plural(people.length, "person", "people")}${agents.length ? `, ${plural(agents.length, "agent")}` : ""}`,
    visual: { kind: "faces", people: people.slice(0, 8).map((u) => ({ initials: initials(u.name || u.username), name: u.name || u.username })), agents: agents.map((a) => a.name) },
    peek: { suggest: [...(away.size ? ["Who has not signed in for a while?"] : []), "Someone new starts on Monday"] },
  };
}

function storage(d: Data): TileModel | null {
  const c = d.capacity;
  if (!c) return null;
  const disk = c.disk;
  const pct = disk ? Math.round((disk.used / disk.size) * 100) : Math.round((c.memory.reserved / c.memory.size) * 100);
  const days = disk && disk.growth > 0 ? (disk.size - disk.used + disk.images) / disk.growth : Infinity;
  const lasts = !Number.isFinite(days) ? "lasts a long time" : days < 14 ? `full in about ${plural(Math.max(1, Math.round(days)), "day")}` : days < 60 ? `lasts about ${Math.round(days / 7)} weeks` : days < 730 ? `lasts about ${Math.round(days / 30)} months` : "lasts years";
  const full = days < 14, problems = d.findings?.problems ?? [], warnings = d.findings?.warnings ?? [];
  const tight = full || !c.enough || problems.length > 0;
  const why = full ? lasts : problems.length ? `used; ${plural(problems.length, "problem")} under the apps` : !c.enough ? "used; memory or processors run short" : `used, ${lasts}`;
  return {
    key: "store", title: "Storage", icon: "server", page: "/storage",
    hero: String(pct), unit: "%",
    caption: disk ? why : problems.length ? `of the memory in use; ${plural(problems.length, "problem")} under the apps` : c.enough ? "of the memory in use" : "too little room for what should run",
    tone: tight ? "bad" : undefined, state: tight ? "bad" : warnings.length ? "warn" : undefined, flag: tight ? "Needs you" : undefined,
    visual: { kind: "bar", pct, bad: full, label: `${pct} percent used` },
    peek: { suggest: [...(problems.length ? ["What did the checks find?"] : []), "What takes the most room?", "What would more storage cost?"].slice(0, 2) },
  };
}

function ai(d: Data): TileModel | null {
  const s = d.spend;
  if (!s) return null;
  const money = (v: number) => new Intl.NumberFormat([], { style: "currency", currency: s.currency || "EUR", maximumFractionDigits: v < 10 ? 2 : 0 }).format(v);
  const now = new Date(), days = new Date(now.getFullYear(), now.getMonth() + 1, 0).getDate();
  // The budget bounds the agents alone (E-169), so beside it stands what they spent.
  const budget = d.budget?.monthly || s.monthly || undefined;
  let sum = 0;
  const sofar = [0, ...s.thisMonth.map((x) => (sum += budget ? x.agents : x.all))];
  const month = now.toLocaleDateString("en", { month: "long" });
  const agents = s.thisMonth.reduce((q, x) => q + x.agents, 0);
  // A provider that refuses its key, its account or its model waits for a person (E-1055).
  const refuses = d.findings?.all.find((f) => f.id.startsWith("models/"));
  return {
    key: "ai", title: "AI", icon: "ai", page: "/ai",
    hero: money(sum), caption: refuses ? what(refuses) : budget ? `of ${money(budget)} for the agents` : `in ${month}, no budget set`,
    tone: budget && sum > budget ? "bad" : undefined, state: refuses ? "bad" : undefined, flag: refuses ? "Needs you" : undefined,
    visual: { kind: "spark", sofar, days, budget, label: `Spend in ${month}: ${money(sum)} so far${budget ? `, budget ${money(budget)}` : ""}` },
    peek: { wide: true, suggest: ["What does most of it go to?", "Can I change the budget?"] },
  };
}

function addresses(d: Data): TileModel | null {
  if (!d.mail) return null;
  const hosts = d.apps.filter((a) => a.url).map((a) => ({ a, host: a.url!.replace(/^https?:\/\//, "").replace(/\/.*$/, "") }));
  const open = hosts.filter((h) => h.a.certificate && !h.a.certificate.ready);
  const mail = d.mail.configured ? (d.mail.ownServer && !d.mail.ownServer.asleep ? (d.mail.ownServer.pausedSince ? "mail waits at its senders" : d.mail.ownServer.proven ? "mail arrives" : "mail not proven yet") : "mail goes out") : "no mail yet";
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
  const [big, unit] = sizeOf(total).split(" ");
  return {
    key: "db", title: "Databases", icon: "db", page: "/databases",
    hero: big!, unit, caption: `in ${plural(d.databases.length, "database")}`,
    visual: { kind: "cyl", items: sorted.slice(0, 10).map((x) => ({ name: x.title || x.app, size: x.size ?? 0, note: x.size === null ? "size unknown" : sizeOf(x.size) })), label: `${plural(d.databases.length, "database")} by size` },
    peek: { wide: true, suggest: [`Bring ${sorted[0]?.title || sorted[0]?.app || "a database"} back to yesterday 5 pm`, "What grows fastest?"] },
  };
}

const byAgent = (c: Change) => c.requester.kind !== "Human";

/** What a change does, in words for the first level: a command or a direct
 * reach into data is named, its exact text stays one click deeper. */
export function named(c: Change, title: string): string {
  if (c.action === "command") return c.command?.help?.length ? `Read a command's help in ${title}` : `Run a command in ${title}${c.command?.user ? ` as ${c.command.user}` : ""}`;
  if (c.action === "direct") return `Reach ${title}'s data directly`;
  if (c.action === "call") return c.call?.tool ? `Use a tool of ${title} by a rule` : `Call ${title}'s API by a rule`;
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
    hero: String(week.length), unit: "this week", caption: !week.length ? "nothing changed" : week.some(byAgent) ? `${week.filter(byAgent).length} of them by agents` : "all by people",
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
    visual: { kind: "map", apps: apps.map((a) => ({ title: a.title || a.name, mark: markOf(a), down: !!a.cutOff || isDown(a) })), services: SERVICES, links },
  };
}

function knowledge(d: Data): TileModel | null {
  const g = d.graph;
  if (!g) return null;
  return {
    key: "know", title: "Knowledge", icon: "know", kind: "door", page: "/knowledge", sentence: true,
    hero: "What your apps know", caption: `${plural(g.entries.length, "entry", "entries")}${g.more ? "+" : ""}, ${plural(g.links.length, "link")}`,
    visual: { kind: "graph", graph: g },
  };
}

/** The overview before it is read: each tile's name, and the reads it waits for. */
export const OUTLINE: { key: string; title: string; icon: IconName; kind?: "apps" | "door"; admin?: boolean; needs: string[] }[] = [
  { key: "apps", title: "Apps", icon: "apps", kind: "apps", needs: [] },
  { key: "backup", title: "Backups", icon: "backup", needs: ["backups"] },
  { key: "sec", title: "Security", icon: "sec", needs: ["security", "protection", "alerts", "malware", "vulns", "policy", "catalog"] },
  { key: "team", title: "Team", icon: "team", needs: ["users"] },
  { key: "store", title: "Storage", icon: "server", needs: ["capacity"] },
  { key: "ai", title: "AI", icon: "ai", admin: true, needs: ["spend"] },
  { key: "addr", title: "Addresses and mail", icon: "mail", admin: true, needs: ["mail"] },
  { key: "db", title: "Databases", icon: "db", admin: true, needs: ["databases"] },
  { key: "log", title: "Changes", icon: "log", needs: [] },
  { key: "map", title: "Map", icon: "map", kind: "door", admin: true, needs: [] },
  { key: "know", title: "Knowledge", icon: "know", kind: "door", needs: ["graph"] },
];

/** The tiles, in the order of the overview; a tile whose data the person may not read is left out. */
export function tiles(d: Data, admin: boolean, markOf: MarkOf): TileModel[] {
  return [apps(d, markOf), backup(d, markOf), security(d), team(d), storage(d), ai(d), addresses(d), databases(d), changes(d), admin ? map(d, markOf) : null, knowledge(d)].filter((t): t is TileModel => !!t);
}

/** Something that waits for a person and is answered on its own page. */
export type Wait = { key: string; lead: Lead; head: string; question: string; sub: string; href: string; go: string; /** Something of the cell stops before long without it. */ soon?: boolean };
/** What waits: an item of the inbox, or a step that is taken on its page. */
export type Card = { key: string; i: S["InboxItem"] } | { key: string; w: Wait };

/**
 * All that waits, in the order it is told: an app cut off; what asks for a
 * yes or an answer about the cell, and an app's urgent matter; what stops
 * something before long; the everyday matters of the apps; what has time.
 * A full disk never stands behind a form somebody has to fill in.
 */
export function inOrder(items: S["InboxItem"][], waits: Wait[]): Card[] {
  const cut = (w: Wait) => w.key.startsWith("cut/"), everyday = (i: S["InboxItem"]) => i.kind === "app" && i.priority !== 1;
  const card = { i: (i: S["InboxItem"]): Card => ({ key: i.id, i }), w: (w: Wait): Card => ({ key: w.key, w }) };
  return [
    ...waits.filter(cut).map(card.w),
    ...items.filter((i) => !everyday(i)).map(card.i),
    ...waits.filter((w) => w.soon).map(card.w),
    ...items.filter(everyday).map(card.i),
    ...waits.filter((w) => !w.soon && !cut(w)).map(card.w),
  ];
}

/** What waits for you and is no item of the inbox: an app cut off, own
 * changes that do not fit, an AI provider that refuses, the malware scanner, the next step of the setup. Each is answered on its page. */
export function waits(d: Data, admin: boolean): Wait[] {
  const t = title(d);
  const cut = admin ? d.apps.filter((a) => a.cutOff).map((a): Wait => ({
    key: `cut/${a.name}`, lead: { icon: "shield" }, head: "Cut off from the network",
    question: `${t(a.name)} brought a malicious package.`, sub: "It runs, but reaches nothing until the package is gone.", href: "/malware", go: "See what to do",
  })) : [];
  // An AI provider that refuses (E-1055): the agents' work waits for it, and none of them can end that.
  const refuses = admin ? (d.findings?.all ?? []).filter((f) => f.id.startsWith("models/")).map((f): Wait => ({
    key: f.id, lead: { icon: "ai" }, head: "The brain of your agents", question: what(f), sub: (f.detail ?? "").split(" What to do:")[0]!, href: "/ai", go: "See what to do", soon: true,
  })) : [];
  // Own changes that do not fit a new version (E-497).
  const misfit = d.apps.filter((a) => a.adapted && misfits(a.adapted.state)).map((a): Wait => ({
    key: `misfit/${a.name}`, lead: { icon: "wrench" }, head: "Your changes need a look",
    question: `Your changes to ${t(a.name)} need a look`, sub: `${a.adapted!.line}${a.adapted!.keeper ? ` ${a.adapted!.keeper} looks after them.` : ""}`,
    href: `/apps/${encodeURIComponent(a.name)}#changes`, go: a.adapted!.state === "unrelated" ? "Name the version" : "See the task",
  }));
  // The malware scanner (E-471): files or mail unchecked, old signatures, or what it held this week.
  const q = d.quarantine, held = heldLately(q?.finds);
  const noRoom = !!q && q.scanner.phase === "noRoom" && !turning(q.scanner);
  const scanner: Wait[] = admin && q && (noRoom || q.scanner.old || held.length)
    ? [{
        key: "malware", lead: { icon: "shield" }, head: "Malware protection",
        question: noRoom ? `${scans(q.scanner)} ${are(q.scanner)} not checked for malware` : q.scanner.old ? "The malware scanner does not know the newest malware" : held.length === 1 ? `${heldName(held[0]!)} is in quarantine` : `${held.length} files with malware are in quarantine`,
        sub: noRoom ? "No machine has the room for the scanner. Add one, start it anyway, or go without it." : q.scanner.old ? "Its signatures do not renew. See why, and have Ops repair it." : `${heldFrom(held[0]!)}. Nobody got it.`,
        href: !noRoom && !q.scanner.old && held.length === 1 ? `${MALWARE}/${encodeURIComponent(held[0]!.id)}` : MALWARE, go: "See what to do", soon: true,
      }]
    : [];
  // The disks fill up: the Storage tile says so, and so does the page's one answer.
  const disk = d.capacity?.disk, days = disk && disk.growth > 0 ? (disk.size - disk.used + disk.images) / disk.growth : Infinity;
  const full: Wait[] = admin && days < 14
    ? [{ key: "storage", lead: { icon: "server" }, head: "Machines and storage", question: `The storage is full in about ${plural(Math.max(1, Math.round(days)), "day")}`, sub: "Then apps can save nothing new. I know what helps.", href: "/storage", go: "See what helps", soon: true }]
    : [];
  // The move from the old provider (E-960), where it goes on only with a person: the API says it in their words.
  const m = d.switchover?.move;
  const move: Wait[] = admin && m?.next && m.stage !== "done" ? [{ key: `move/${m.stage}`, lead: { icon: "home" }, head: `Your move from ${m.title}`, question: m.says, sub: m.what, href: "/move", go: "Go on" }] : [];
  // The setup (E-652): only its next step, so what is left never fills the page.
  const next = admin && d.setup ? nextStep(d.setup.steps) : undefined;
  const set: Wait[] = next
    ? [{ key: `setup/${next}`, lead: { icon: WORDS[next].icon }, head: "Your cell's setup", question: WORDS[next].question, sub: WORDS[next].without, href: `/setup#${next}`, go: "Answer it" }]
    : [];
  // The emergency sheet (E-905): only a person can keep it outside the cell. After the setup, so one thing is asked at a time.
  const gap = !next && sheetGap(d.target?.sheet);
  const sheet: Wait[] = admin && gap ? [{ key: `sheet/${d.target!.sheet!.at ?? ""}`, lead: { icon: "backup" }, head: "For an emergency", question: gap.say, sub: gap.why, href: "/backups", go: gap.yes }] : [];
  return [...cut, ...refuses, ...full, ...scanner, ...misfit, ...move, ...set, ...sheet];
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
  const undoneBy = new Map(changes.filter((c) => !byAgent(c)).flatMap((c) => { const m = /^Undo of (\S+)$/.exec(c.reason); return m ? [[m[1]!, personName(c.requester.name)] as const] : []; }));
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
  const who = (c: Change) => Whom(c.requester.name, c.requester.kind);
  const row = (c: Change, section: string): Row => {
    const e = ended(c), sorry = oops(c);
    return {
      section,
      lead: byAgent(c) ? { agent: true, sorry } : { face: initials(personName(c.requester.name)) },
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
