// Start in plain words (E-552): from what the API answers, the tiles of the
// overview, each a title, one statement, one picture and the detail behind
// it. Pure, so every number is the platform's and the logic is tested.
import { sheetGap } from "../lib/backup.ts";
import { Whom, personName } from "../lib/who.ts";
import type { components } from "../lib/api/schema";
import type { AppState } from "../ds/AppIcon.svelte";
import type { IconName } from "@cell/ui/icons";
import { calls } from "../lib/apps.ts";
import { ended, named, type Change } from "../lib/change.ts";
import { initials } from "../lib/team.ts";
import { what, type Finding } from "../lib/finding.ts";
import { appBadge, isUp, lastBackup } from "../lib/home.ts";
import { nights, type NightState } from "../lib/nights.ts";
import { misfits } from "../lib/adapted.ts";
import { gaps, mendingSaid, names, type Layer } from "../lib/layers.ts";
import { heldFrom, heldLately, heldName, MALWARE, scans, turning, are } from "../lib/malware.ts";
import type { Mark } from "../lib/logos.ts";
import { lasts as roomLasts, sizeOf } from "../lib/room.ts";
import { machineName, plural } from "../lib/text.ts";
import { ago, clock24, onDay } from "../lib/time.ts";
import { roomOn } from "./storage/disks.ts";
import { cleaning } from "./storage/storage.ts";
import { CURRENCY } from "../lib/spend.ts";
import { word, Word } from "../lib/soul.ts";
import { nextStep, WORDS } from "../lib/setup.ts";
import { holesSaid } from "../lib/vulns.ts";
import { providerOf } from "../lib/switchover.ts";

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
  capacity?: S["Capacity"];
  nodes?: S["Node"][];
  /** What removed apps left on the disks (E-564). */
  storage?: S["Storage"];
  spend?: S["ModelsSpend"];
  budget?: S["ModelsBudgetView"];
  security?: S["Security"];
  /** How people sign in: whether a second factor is required. */
  policy?: S["LoginPolicyNow"];
  tasks?: S["Task"][];
  todos?: S["Todo"][];
  quarantine?: S["Quarantine"];
  /** What broke lately, from the record (E-1038); admins only. */
  broke?: { actions: S["Action"][] };
  /** What a new cell still needs from a person, once (E-652). */
  setup?: S["Setup"];
  /** The company's move from Microsoft 365 or Google Workspace (E-960); admins only. */
  switchover?: S["Switchover"];
  /** The known holes of each app, from its last scan. */
  vulns?: S["Vulnerabilities"];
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
  | { kind: "apps"; /** Apps that did not fit. */ more: number; apps: { title: string; /** Its own name, which its sign without a logo is made of: the same sign on every page. */ face: string; mark?: Mark; state: AppState; href: string }[] }
  | { kind: "nights"; nights: { state: NightState; label: string; day: string }[] }
  | { kind: "arcs"; layers: Layer[] }
  | { kind: "bar"; pct: number; bad: boolean; label: string; /** The disks as one, and what each app takes of them. */ disk?: { size: number; used: number; apps: { key: string; value: number }[] } }
  | { kind: "spark"; sofar: number[]; days: number; budget?: number; label: string };
export type TileModel = {
  key: string;
  title: string;
  icon: IconName;
  hero: string;
  unit?: string;
  sentence?: boolean;
  caption: string;
  tone?: "bad" | "agent";
  state?: "warn" | "wait" | "bad";
  flag?: string;
  kind?: "" | "apps";
  /** The page the tile's detail leads to. */
  page?: string;
  visual: Visual;
  /** The detail one click deeper: a wide sheet or not, and what people often ask about it. */
  peek?: { wide?: boolean; suggest: string[] };
};


const DAY = 864e5;
const known = (f: Finding) => !f.since.startsWith("0001-");
// Names of days and months are in the console's language; numbers and times in the reader's.
const localDay = (t: number) => new Date(t).toDateString();
const time = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });

/** An app's logo; passed in, since the logos load through the bundler. */
export type MarkOf = (a: S["App"]) => Mark | undefined;

function apps(d: Data, markOf: MarkOf): TileModel {
  const st = d.apps.map((a) => appBadge(a, d.tasks));
  const n = (s: AppState) => st.filter((x) => x === s).length;
  const say = calls(d.apps);
  const running = d.apps.filter((a, i) => isUp(a) && !st[i]).length;
  const parts = [`${running} running`, n("sleep") && `${n("sleep")} paused`, n("upd") && `${n("upd")} updating`, n("new") && `${n("new")} being set up`, n("work") && `${n("work")} being repaired`, n("need") && `${n("need")} ${n("need") === 1 ? "needs" : "need"} a look`].filter(Boolean);
  const working = n("work") || n("new");
  // What wants a look comes first; the rest keeps its order, and a last tile counts what did not fit.
  const lie = d.apps.map((a, i) => ({ a, s: st[i]! })).sort((x, y) => Number(y.s === "need" || y.s === "work") - Number(x.s === "need" || x.s === "work"));
  const fit = lie.length > 21 ? 20 : 21;
  return {
    key: "apps", title: "Apps", icon: "apps", kind: "apps", page: "/apps",
    hero: String(d.apps.length), unit: d.apps.length === 1 ? "app" : "apps",
    caption: d.apps.length ? parts.join(", ") : "None yet",
    state: n("need") ? "bad" : working ? "warn" : undefined,
    flag: n("need") ? "Action required" : n("work") ? "Agent repairing" : n("new") ? "Agent setting up" : undefined,
    visual: { kind: "apps", more: Math.max(0, lie.length - fit), apps: lie.slice(0, fit).map(({ a, s }) => ({ title: say.short(a.name), face: a.title || a.name, mark: markOf(a), state: s, href: `/apps/${encodeURIComponent(a.name)}` })) },
    peek: {
      wide: true,
      suggest: [
        ...d.apps.filter((a, i) => st[i] === "need" || st[i] === "work").slice(0, 1).map((a) => `What is wrong with ${say.full(a.name)}?`),
        ...d.apps.filter((a, i) => st[i] === "sleep").slice(0, 1).map((a) => `Why is ${say.said(a.name)} paused?`),
        "Which apps does hardly anyone use?",
        "We need a tool for invoices",
      ].slice(0, 2),
    },
  };
}

function backup(d: Data): TileModel | null {
  if (!d.backups) return null;
  const last = lastBackup(d.backups), now = Date.now();
  const when = last ? (localDay(Date.parse(last.at)) === localDay(now) ? "Today" : localDay(Date.parse(last.at)) === localDay(now - DAY) ? "Yesterday" : new Date(last.at).toLocaleDateString("en", { weekday: "long" })) : "Never";
  // The API knows which apps have something to back up (E-189, E-318); one without data never waits for a backup.
  const none = (d.gaps ?? []).filter((g) => g.state === "none");
  const days = nights(d.backups, now, 14, d.apps), without = days.at(-1)?.out;
  // A new cell has nowhere to put them until somebody names a place (E-652).
  const nowhere = d.setup?.steps.some((s) => s.id === "backups" && s.state !== "done");
  return {
    key: "backup", title: "Backups", icon: "backup", page: "/backups",
    hero: nowhere ? "No place yet" : last ? when : "Tonight", sentence: nowhere || !last, unit: last && !nowhere ? time(last.at) : undefined,
    caption: nowhere ? "choose where the copies go" : !last ? "the first backup" : last.ok ? (none.length ? `last backup; ${plural(none.length, "app")} not yet` : without ? `last backup, without ${without}` : "last backup, complete") : "the last backup failed",
    state: last && !last.ok && !nowhere ? "wait" : undefined,
    visual: { kind: "nights", nights: nowhere ? [] : days },
    peek: { suggest: ["Restore a file from yesterday", "Where are the copies kept?"] },
  };
}

function security(d: Data): TileModel | null {
  if (!d.security || !d.layers?.length) return null;
  // The same layers and the same answer as the Security page: a gap is only what a person can close (E-1323).
  const layers = d.layers, open = gaps(layers), bad = open.find((l) => l.tone === "bad");
  const labels = open.map((l) => l.label);
  return {
    key: "sec", title: "Security", icon: "sec", page: "/security",
    hero: bad ? "Action required" : open.length > 1 ? String(open.length) : "Protected", unit: !bad && open.length > 1 ? "gaps to close" : undefined,
    tone: bad ? "bad" : undefined, state: bad ? "bad" : undefined,
    caption: bad ? bad.gap : open.length > 1 ? labels.join(", ") : open.length ? open[0]!.gap : mendingSaid(layers) || "every layer holds",
    visual: { kind: "arcs", layers },
    peek: { suggest: ["What was blocked today?"] },
  };
}

function storage(d: Data): TileModel | null {
  const c = d.capacity;
  if (!c) return null;
  // The same reading as on the pages behind it (E-1333).
  const room = roomOn(c, [], d.nodes ?? []), disk = room?.fill, days = room?.days ?? Infinity;
  const pct = disk ? disk.pct : Math.round((c.memory.reserved / c.memory.size) * 100);
  const lasts = !Number.isFinite(days) ? "lasts a long time" : days < 14 ? `full in about ${plural(Math.max(1, Math.round(days)), "day")}` : days < 60 ? `lasts about ${Math.round(days / 7)} weeks` : days < 730 ? `lasts about ${Math.round(days / 30)} months` : "lasts years";
  const full = !!room?.short, problems = d.findings?.problems ?? [];
  // Red only for what somebody has to do (E-1330): the machines' page says how busy they are.
  const tight = full || problems.length > 0;
  const why = full ? (room!.machine ? "used; one machine runs short" : days < 14 ? lasts : "used, nearly full") : problems.length ? `used; ${plural(problems.length, "problem")} under the apps` : room?.shut ? "used, no room for a new app" : Number.isNaN(room?.fill.growth) ? "used" : `used, ${lasts}`;
  return {
    key: "store", title: "Storage", icon: "server", page: "/storage",
    hero: String(pct), unit: "%",
    caption: disk ? why : problems.length ? `of the memory in use; ${plural(problems.length, "problem")} under the apps` : c.enough ? "of the memory in use" : "too little room for what should run",
    state: tight ? "wait" : undefined, flag: tight ? "Action required" : undefined,
    visual: { kind: "bar", pct, bad: pct >= 90, label: `${pct} percent used`, disk: disk && { size: disk.size, used: disk.used, apps: (d.storage?.apps ?? []).map((a) => ({ key: a.app, value: a.files + a.database })).filter((a) => a.value > 0) } },
    peek: { suggest: [...(problems.length ? ["What did the checks find?"] : []), "What takes the most room?", "What would more storage cost?"].slice(0, 2) },
  };
}

function ai(d: Data): TileModel | null {
  const s = d.spend;
  if (!s) return null;
  const money = (v: number) => new Intl.NumberFormat("en", { style: "currency", currency: s.currency || CURRENCY, maximumFractionDigits: v < 10 ? 2 : 0 }).format(v);
  const now = new Date(), days = new Date(now.getFullYear(), now.getMonth() + 1, 0).getDate();
  const budget = d.budget?.monthly || s.monthly || undefined;
  let sum = 0;
  const sofar = [0, ...s.thisMonth.map((x) => (sum += x.all))];
  const month = now.toLocaleDateString("en", { month: "long" });
  const agents = s.thisMonth.reduce((q, x) => q + x.agents, 0);
  // A provider that refuses its key, its account or its model waits for a person (E-1055).
  const refuses = d.findings?.all.find((f) => f.id.startsWith("models/"));
  const spent = !!d.budget?.spent.reached && !!budget, bad = !!refuses || spent;
  return {
    key: "ai", title: "AI", icon: "ai", page: "/ai",
    hero: money(sum), caption: refuses ? what(refuses) : spent ? `of ${money(budget!)}: the budget is used up` : budget ? `of ${money(budget)} in ${month}` : `in ${month}, no budget set`,
    state: bad ? "wait" : undefined, flag: bad ? "Action required" : undefined,
    visual: { kind: "spark", sofar, days, budget, label: `Spend in ${month}: ${money(sum)} so far${budget ? `, budget ${money(budget)}` : ""}` },
    peek: { wide: true, suggest: ["What does most of it go to?", "Can I change the budget?"] },
  };
}

const byAgent = (c: Change) => c.requester.kind !== "Human";

/** The overview before it is read: each tile's name, and the reads it waits for. */
export const OUTLINE: { key: string; title: string; icon: IconName; kind?: "apps"; admin?: boolean; needs: string[] }[] = [
  { key: "apps", title: "Apps", icon: "apps", kind: "apps", needs: [] },
  { key: "backup", title: "Backups", icon: "backup", needs: ["backups"] },
  { key: "sec", title: "Security", icon: "sec", needs: ["security", "protection", "alerts", "malware", "vulns", "policy", "catalog"] },
  { key: "store", title: "Storage", icon: "server", needs: ["capacity", "nodes"] },
  { key: "ai", title: "AI", icon: "ai", admin: true, needs: ["spend"] },
];

/** The tiles, in the order of the overview; one whose data the person may not read is left out. Each answers a question people
 * bring here (E-1320); what they only look at now and then has its page and no tile. */
export function tiles(d: Data, markOf: MarkOf): TileModel[] {
  return [apps(d, markOf), backup(d), security(d), storage(d), ai(d)].filter((t): t is TileModel => !!t);
}

/** Something that waits for a person and is answered on its own page. */
export type Wait = { key: string; /** The apps it is about, where an alert may tell of the same. */ apps?: string[]; lead: Lead; head: string; question: string; sub: string; href: string; go: string; /** It stops the company soon, or lets something in. */ soon?: boolean };

/** What waits for you and is no item of the inbox: an app cut off (told names those whose alert says so already), own
 * changes that do not fit, an AI provider that refuses, the malware scanner, the next step of the setup. Each is answered on its page. */
export function waits(d: Data, admin: boolean, told: string[] = []): Wait[] {
  const t = calls(d.apps).full;
  // Several are one thing to do: they are answered on the same page.
  const cut = admin ? d.apps.filter((a) => a.cutOff) : [], bad = cut.filter((a) => a.badPackage), off = bad.map((a) => t(a.name));
  // Cut off for something else, such as what the sensor saw it do: its alert says what, so without one only that it is.
  const shut = cut.filter((a) => !a.badPackage && !told.includes(a.name)), shutNames = shut.map((a) => t(a.name));
  const cutOff: Wait[] = off.length ? [{
    key: `cut/${off.join("+")}`, apps: bad.map((a) => a.name), lead: { icon: "shield" }, head: "Disconnected from the network",
    question: off.length === 1 ? `${off[0]} brought a malicious package.` : off.length > 3 ? `${off.length} apps brought malicious packages.` : `${names(off)} brought malicious packages.`,
    sub: off.length === 1 ? "It runs, but reaches nothing until the package is gone." : "They run, but reach nothing until the packages are gone.", href: "/malware", go: "See what to do",
  }] : [];
  if (shut.length) cutOff.push({
    key: `cut/net/${shutNames.join("+")}`, lead: { icon: "shield" }, head: "Disconnected from the network",
    question: shut.length === 1 ? `${shutNames[0]} is disconnected from the network.` : shut.length > 3 ? `${shut.length} apps are disconnected from the network.` : `${names(shutNames)} are disconnected from the network.`,
    sub: shut.length === 1 ? "It runs, but reaches nothing until you decide how it comes back." : "They run, but reach nothing until you decide how they come back.",
    href: shut.length === 1 ? `/apps/${encodeURIComponent(shut[0]!.name)}` : "/malware", go: "See what to do",
  });
  // An AI provider that refuses (E-1055): the agents' work waits for it, and none of them can end that.
  const refuses = admin ? (d.findings?.all ?? []).filter((f) => f.id.startsWith("models/")).map((f): Wait => ({
    key: f.id, lead: { icon: "ai" }, head: "The model of your agents", question: what(f), sub: (f.detail ?? "").split(/ (?:What to do|Das hilft):/)[0]!, href: "/ai", go: "See what to do", soon: true,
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
        href: !noRoom && !q.scanner.old && held.length === 1 ? `${MALWARE}/${encodeURIComponent(held[0]!.id)}` : MALWARE, go: "See what to do", soon: noRoom || q.scanner.old,
      }]
    : [];
  // Serious holes whose fix waits for a yes (E-1323): the gap somebody can close with one press.
  const holes = admin ? (d.vulns?.apps ?? []).filter((a) => holesSaid(a.check, a.takesUpdates, a.title).act === "update") : [];
  const first = holes[0], hole = (a: { app: string; title: string }) => (t(a.app) === a.app ? a.title : t(a.app));
  const fix: Wait[] = first
    ? [{
        key: `holes/${holes.map((a) => a.app).join("+")}`, lead: { icon: "bug" }, head: "Protection",
        question: holes.length === 1 ? `Shall I update ${hole(first)}?` : `Shall I update ${names(holes.map(hole))}?`,
        sub: `${holes.length === 1 ? "It has" : "They have"} serious vulnerabilities that attackers know, and the new version may close them. I make a backup first and go back if it does not work.`,
        href: "/updates", go: "Look and update",
      }]
    : [];
  // The disks fill up: the Storage tile says so, and so does the page's one answer.
  const room = roomOn(d.capacity, [], d.nodes ?? []), days = room?.days ?? Infinity;
  // What costs nothing and helps is said right here; the page behind it does it with one press (E-1330).
  const spare = cleaning(room?.fill ?? null, d.storage);
  const full: Wait[] = admin && room?.short
    ? [{ key: "storage", lead: { icon: "server" }, head: "Machines and storage", question: `${room.machine ? `The disk of ${machineName(room.machine.name)}` : "The storage"} is ${days < 14 ? `full in about ${plural(Math.max(1, Math.round(days)), "day")}` : `${room.pct} % full`}`, sub: spare ? `${names(spare.apps.map(sentence))} left ${sizeOf(spare.bytes)} behind when removed. Once you delete that, the room lasts ${roomLasts(spare.days) || "for years"}.` : "Then apps can save nothing new. I know what helps.", href: "/storage", go: spare ? "Free the room" : "See what helps", soon: true }]
    : [];
  // The move from the old provider (E-960), where it goes on only with a person: the API says it in their words.
  const m = d.switchover?.move;
  const move: Wait[] = admin && m?.next && m.stage !== "done" ? [{ key: `move/${m.stage}`, lead: { icon: "home" }, head: `Your move from ${m.title}`, question: m.says, sub: m.what, href: "/move", go: "Continue" }] : [];
  // The setup (E-652): only its next step, so what is left never fills the page.
  const next = admin && d.setup ? nextStep(d.setup.steps) : undefined;
  const set: Wait[] = next
    ? [{ key: `setup/${next}`, lead: { icon: WORDS[next].icon }, head: "Your cell's setup", question: WORDS[next].question, sub: WORDS[next].without, href: `/setup#${next}`, go: "Answer it" }]
    : [];
  // The emergency sheet (E-905): only a person can keep it outside the cell. After the setup, so one thing is asked at a time.
  const gap = !next && sheetGap(d.target?.sheet);
  const sheet: Wait[] = admin && gap ? [{ key: `sheet/${d.target!.sheet!.at ?? ""}`, lead: { icon: "backup" }, head: "For an emergency", question: gap.say, sub: gap.why, href: "/backups", go: gap.yes }] : [];
  return [...cutOff, ...refuses, ...full, ...scanner, ...fix, ...misfit, ...move, ...set, ...sheet];
}

type Item = components["schemas"]["InboxItem"];
/** A card of the start page: something of the inbox, or something that waits beside it. */
export type Card = { key: string; i: Item } | { key: string; w: Wait };
/** The cards in the order a person should meet them, for only the first ones show at once: what is cut off, what the platform's
 * inbox holds, what stops the company soon, what an app would like to know, and what can wait, such as the setup's next step. */
export function inOrder(ws: Wait[], items: Item[]): Card[] {
  const cut = (w: Wait) => w.key.startsWith("cut/"), asks = (i: Item) => i.kind === "app" && i.priority !== 1;
  const wait = (w: Wait): Card => ({ key: w.key, w }), item = (i: Item): Card => ({ key: i.id, i });
  return [...ws.filter(cut).map(wait), ...items.filter((i) => !asks(i)).map(item), ...ws.filter((w) => w.soon).map(wait), ...items.filter(asks).map(item), ...ws.filter((w) => !w.soon && !cut(w)).map(wait)];
}

/** What belongs together is one row of the list: what an app brought and each alarm about that app, whichever came first.
 * alone: what was just answered keeps a row of its own, which says what became of it. */
export function together(cards: Card[], alone: (k: Card) => boolean = () => false): { card: Card; also: Card[] }[] {
  const appsOf = (k: Card) => (alone(k) ? [] : "w" in k ? (k.w.apps ?? []) : k.i.kind === "alert" && k.i.app ? [k.i.app] : []);
  const rows: { card: Card; also: Card[] }[] = [];
  for (const card of cards) {
    const apps = appsOf(card), same = rows.filter((r) => appsOf(r.card).some((a) => apps.includes(a)));
    const first = same[0];
    if (!first) rows.push({ card, also: [] });
    else if ("i" in card) first.also.push(card);
    else {
      // What the app brought leads: its alarms go under it, at the place of the first.
      const under = same.flatMap((r) => [r.card, ...r.also]);
      rows.splice(rows.indexOf(first), 1, { card, also: under });
      for (const r of same.slice(1)) rows.splice(rows.indexOf(r), 1);
    }
  }
  return rows;
}

/** The answer a row of the list gives with one press: the one we recommend, and only where its headline says all of it.
 * What a yes takes for good, sends, opens or carries out in several steps is read first, so the row opens instead.
 * So is whatever an app asks: only the app knows whether its answer goes out to somebody. */
export function atOnce(i: Item, answers: Item["actions"], update: boolean): Item["actions"][number] | undefined {
  if (i.means || i.text || i.with?.length || i.does?.length) return;
  const yes = { change: update ? "yes" : "", proposal: "yes", alert: "malicious" }[i.kind as string];
  return yes ? answers.find((a) => a.answer === yes) : undefined;
}

/** How pressing a card is, for the list of all that waits (E-1823): what is broken, at risk or soon over; what somebody asked for and waits on; what has time. */
export function pressing(k: Card, now = Date.now()): "now" | "asked" | "time" {
  if ("w" in k) return k.w.soon || k.w.key.startsWith("cut/") ? "now" : "time";
  const i = k.i;
  if (["alert", "attack", "breach", "budget", "pause"].includes(i.kind) || i.priority === 1 || (i.due && Date.parse(i.due) - now < 2 * DAY)) return "now";
  return ["request", "question", "right", "app"].includes(i.kind) || i.by.kind === "person" ? "asked" : "time";
}

/** What happened since the person was last here (E-552, the soul): the
 * changes that ended since, who made them, whether one needed a person,
 * and the agents' own mistakes (a change of theirs that failed, rolled
 * back or that a person undid) first, in the sorry mood. What the person did
 * themselves is said as theirs (E-1328). Null when nothing ended. */
export function since(changes: Change[], last: string, title: (app: string) => string, now = Date.now(), me = ""): { did: string; note: string; wrong: boolean; says: string; rows: Row[] } | null {
  const t = Date.parse(last);
  const done = changes
    .filter((c) => c.finishedAt && Date.parse(c.finishedAt) > t && (c.phase === "Succeeded" || c.phase === "RolledBack" || c.phase === "Failed"))
    .sort((x, y) => y.finishedAt!.localeCompare(x.finishedAt!));
  if (!Number.isFinite(t) || !done.length) return null;
  // An undo is a person's change that names the one it takes back (E-557).
  const undoneBy = new Map(changes.filter((c) => !byAgent(c)).flatMap((c) => (c.undoes ? [[c.undoes, personName(c.requester.name)] as const] : [])));
  const oops = (c: Change) => byAgent(c) && (c.phase !== "Succeeded" || undoneBy.has(c.name));
  const mine = done.filter(byAgent).length, people = done.length - mine, wrong = done.filter(oops).length;
  const own = done.length - mine === done.filter((c) => !byAgent(c) && c.requester.name === me).length;
  // A person's own change needs no telling that a person agreed to it.
  const needed = done.filter((c) => byAgent(c) && c.approval.required && c.approval.by && !c.approval.by.startsWith("policy:")).length;
  const did = !people
    ? `I did ${word(mine)} ${mine === 1 ? "thing" : "things"}`
    : !mine
      ? own ? `You changed ${word(people)} ${people === 1 ? "thing" : "things"}` : `People made ${word(people)} ${people === 1 ? "change" : "changes"}`
      : own ? `I did ${word(mine)} ${mine === 1 ? "thing" : "things"}, and you changed ${word(people)}` : `I did ${word(mine)} ${mine === 1 ? "thing" : "things"}, and people made ${word(people)} ${people === 1 ? "change" : "changes"}`;
  const names = done.slice(0, 2).map((c) => named(c, title(c.app))).join(", ");
  const note = !mine ? (done.length > 2 ? `${names} and ${done.length - 2} more` : names) : [needed ? `${Word(needed)} needed a person's approval.` : "None of it needed you.", wrong ? (wrong === 1 ? "One was my mistake." : `${Word(wrong)} were my mistakes.`) : ""].filter(Boolean).join(" ");
  const says = wrong ? `${wrong === 1 ? "One thing" : `${Word(wrong)} things`} you should know first: ${wrong === 1 ? "it was" : "they were"} my mistake.` : "Quiet days.";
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
    did,
    note,
    wrong: wrong > 0,
    says,
    rows: [...done.filter(oops).map((c) => row(c, "My mistakes")), ...done.filter((c) => !byAgent(c)).map((c) => row(c, "What people changed")), ...done.filter((c) => byAgent(c) && !oops(c)).map((c) => row(c, "What I did"))],
  };
}

/** What nobody could use for a while and can again, or not yet: an app, a machine, a part of the platform, or all of it while the entrance was away. */
export type Down = { key: string; app?: string; name: string; from: number; to?: number; /** The task of the agent that looked into it. */ task?: string; /** Where one reads on about it. */ href: string };
/** The parts of the platform people know. */
const PARTS: Record<string, string> = { entrance: "Everything", keycloak: "the sign-in", mail: "the mail server" };
/** What was down lately, the newest first, from the record (E-1321). */
export function downs(d: Data): Down[] {
  const say = calls(d.apps).said;
  return (d.broke?.actions ?? [])
    // Until E-1258 a pause of the cell's checks was one too, with no app or part named: nobody noticed those.
    .filter((a) => a.action === "noticeOutage" && a.targets[0] !== "cell")
    .map((a): Down => {
      const [kind, id = ""] = (a.targets[0] ?? "").split("/"), app = kind === "app" ? d.apps.find((x) => x.name === id) : undefined;
      return { key: a.id, app: app?.name, name: kind === "app" ? say(id) : kind === "node" ? `the machine ${machineName(id)}` : PARTS[id] ?? "a part of the platform", from: Date.parse(a.startedAt), to: a.endedAt ? Date.parse(a.endedAt) : undefined, task: a.task, href: a.task ? `/agents/${encodeURIComponent(a.task)}` : app ? `/apps/${encodeURIComponent(app.name)}` : kind === "node" ? "/storage" : "/audit" };
    })
    .sort((x, y) => y.from - x.from);
}
/** "40 minutes", "3 hours". */
export function lasted(ms: number): string {
  const m = Math.max(1, Math.round(ms / 6e4));
  return m < 100 ? plural(m, "minute") : m < 2880 ? plural(Math.round(m / 60), "hour") : plural(Math.round(m / 1440), "day");
}
/** "today from 04:12 to 04:52", "yesterday from 23:50 to 00:20". */
export const spanned = (x: Down, now = Date.now()) => `${onDay(iso(x.from), now)} from ${clock24(iso(x.from))} to ${clock24(iso(x.to ?? now))}`;
const iso = (t: number) => new Date(t).toISOString();

/** Since when Start tells what happened: the last visit, but at least a day and at most a week. */
export function sinceWhen(last: string, now = Date.now()): { from: number; visit: boolean } {
  const t = Date.parse(last), visit = Number.isFinite(t) && now - t > DAY;
  return { from: visit ? Math.max(t, now - 7 * DAY) : now - DAY, visit };
}

/** The line under a calm headline (E-1320): what was down and runs again comes first, then what is missing though nothing presses, so
 * that Start never says less than the pages behind it. href leads to where it is done. */
export function calmly(d: Data, admin: boolean, now = Date.now(), /** An app did not say what waits in it. */ unheard = false): { title?: string; line: string; /** The line when something else waits for them. */ beside?: string; href?: string; go?: string } {
  const over = downs(d).filter((x) => x.to && now - x.to < DAY), last = over[0];
  if (last)
    return {
      title: "Everything is running again.",
      line: over.length === 1 ? `${sentence(last.name)} was down ${spanned(last, now)}. You need not do anything.` : `${Word(over.length)} times something was down for a while. You need not do anything.`,
      beside: over.length === 1 ? `${sentence(last.name)} was down ${spanned(last, now)} and runs again.` : `${Word(over.length)} times something was down for a while. It all runs again.`,
    };
  if (admin && d.apps.length && d.setup?.steps.some((s) => s.id === "backups" && s.state !== "done")) return { line: "Your data has no copy yet.", href: "/setup#backups", go: "Choose a place" };
  const open = d.layers ? gaps(d.layers) : [];
  if (admin && open.length) return { line: open.length === 1 ? "Nothing waits for you. One thing would protect you better." : `Nothing waits for you. ${Word(open.length)} things would protect you better.`, href: "/security", go: "Show me" };
  // Both are one short line, so that nothing below moves when an app is away for a moment (E-1338).
  return { line: unheard ? "As far as I can see, nothing waits." : "Nothing waits for you." };
}
export const sentence = (s: string) => s.slice(0, 1).toUpperCase() + s.slice(1);

/** What people come to Start for when nothing is wrong (E-1320): each leads right to where it is done. */
export type Wish = { key: string; icon: IconName; label: string; href: string };
export function wishes(admin: boolean, empty = false, d?: Pick<Data, "switchover" | "setup">, now = Date.now()): Wish[] {
  if (!admin) return [];
  // A company comes over in its first months, or once its mail turns out to be at one of them (E-1334): after that the button would only stand in the way.
  const s = d?.switchover, begun = Date.parse(d?.setup?.startedAt ?? ""), young = !(now - begun > 90 * DAY);
  const over: Wish[] = s && !s.move && (s.found || young) ? [{ key: "move", icon: "cloud", label: s.found ? `Move here from ${providerOf(s.found).title}` : "Move here from Microsoft or Google", href: "/move" }] : [];
  const add: Wish = { key: "app", icon: "apps", label: "Add an app", href: "/catalog" }, invite: Wish = { key: "invite", icon: "team", label: "Invite someone", href: "/team#invite" };
  return empty ? [add, invite, ...over] : [invite, add, ...over, { key: "back", icon: "undo", label: "Restore something", href: "/backups#back" }, { key: "proof", icon: "shield", label: "Proof for an auditor", href: "/evidence" }];
}
