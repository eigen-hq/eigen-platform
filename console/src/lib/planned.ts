// What the platform has planned for the next days (E-567), shown on the week
// of Changes beside what already happened. Nothing is invented: updates wait
// for the update window, backups follow each app's schedule from its last
// copy, restore tests follow the weekly rule (E-275), a planned work window
// on a machine is the admin's own (E-421). The locks and unlocks of people
// come from the action record (E-118).
import { byWhom, Whom } from "./who.ts";
import type { components } from "./api/schema";
import { obj } from "./change.ts";
import { machineName } from "./text.ts";
import { behind } from "./updates.ts";
import { nextOpen } from "./zone.ts";
import type { Area, Mark } from "./weeklog.ts";
import type { Change } from "./change.ts";

type S = components["schemas"];
const HOUR = 3600e3;
const DAY = 24 * HOUR;
/** Backup schedules in hours, as the operator counts them (BackupInterval); "none" and hourly ones are not drawn: an hourly backup is no event. */
const EVERY: Record<string, number> = { daily: DAY, weekly: 7 * DAY };
/** A restore test comes a week after one that passed, a day after one that failed or could not run (restoreTestDue). */
const WEEK = 7 * DAY;

export type Plan = {
  key: string;
  /** When, an RFC 3339 time; the moment of reading for what is under way. */
  at: string;
  kind: "update" | "backup" | "test" | "machine";
  title: string;
  note: string;
  /** Where the page leads to act on it. */
  href: string;
  agent: boolean;
  areas: Area[];
  /** The one app it is about, when it is about one. */
  app?: string;
};

export type Input = { apps: S["App"][]; changes: Change[]; window?: S["UpdateSettings"]; updates?: S["PendingUpdate"][]; nodes: S["Node"][]; now?: number };

/** Groups the plans of one kind that fall on one day into one, titled by how many. */
function perDay(list: { at: number; app: string }[], kind: Plan["kind"], one: (a: string) => string, many: (n: number) => string, note: string, href: string): Plan[] {
  const days = new Map<string, { at: number; app: string }[]>();
  for (const x of list) days.set(new Date(x.at).toDateString(), [...(days.get(new Date(x.at).toDateString()) ?? []), x]);
  return [...days.entries()].map(([day, xs]) => {
    const first = xs.reduce((a, b) => (b.at < a.at ? b : a));
    return { key: `${kind}/${day}`, at: new Date(first.at).toISOString(), kind, title: xs.length === 1 ? one(first.app) : many(xs.length), note, href, agent: true, areas: ["backup"], ...(xs.length === 1 ? { app: first.app } : {}) };
  });
}

/** The plans of the next seven days, soonest first. */
export function planned({ apps, changes, window, nodes, updates = [], now = Date.now() }: Input): Plan[] {
  const end = now + WEEK;
  const out: Plan[] = [];
  if (window) {
    const next = nextOpen(window.start, window.hours, window.timeZone, new Date(now));
    for (const b of behind(apps, changes).filter((x) => x.auto && !x.tried && !updates.some((u) => u.app === x.app && u.state === "noBackup")))
      out.push({
        key: `update/${b.app}`,
        at: next.at.toISOString(),
        kind: "update",
        title: `Update ${b.title} to ${b.to}`,
        note: next.open ? "Comes in the update window, which is open now." : "Waits for the update window, with a backup right before.",
        href: "/updates",
        agent: true,
        areas: ["apps", "sec"],
        app: b.app,
      });
  }
  const mine = apps.filter((a) => !a.owner && !a.copyOf && a.lastBackup);
  const title = (a: S["App"]) => a.title || a.name;
  const copies = mine.flatMap((a) => {
    const every = EVERY[String(obj(obj(a.spec).backup).schedule ?? "daily")];
    return every ? [{ at: Math.max(now, Date.parse(a.lastBackup!.at) + every), app: a.name }] : [];
  });
  out.push(...perDay(copies.filter((x) => x.at < end), "backup", (n) => `Backup of ${title(apps.find((a) => a.name === n)!)}`, (n) => `Backups of ${n} apps`, "Each copy is locked with the cell's key and kept outside the cell.", "/backups"));
  const tests = mine.flatMap((a) => {
    const t = a.restoreTest, h = a.restoreTestHeld;
    if (!t && !h) return [];
    const due = Math.max(t ? Date.parse(t.at) + (t.passed ? WEEK : DAY) : 0, h ? Date.parse(h.at) + DAY : 0);
    return [{ at: Math.max(now, due), app: a.name }];
  });
  out.push(...perDay(tests.filter((x) => x.at < end), "test", (n) => `Restore test of ${title(apps.find((a) => a.name === n)!)}`, (n) => `Restore tests of ${n} apps`, "A copy of the newest backup comes up, is checked and goes again.", "/backups"));
  for (const n of nodes) {
    const w = n.planned;
    if (w?.kind === "window" && w.until && Date.parse(w.until) > now)
      out.push({ key: `machine/${n.name}`, at: w.until, kind: "machine", title: `Planned work on ${machineName(n.name)}`, note: `${w.by ? `Set by ${byWhom(w.by)}. ` : ""}The machine is left alone until then.`, href: "/machines", agent: false, areas: ["store"] });
  }
  return out.sort((a, b) => a.at.localeCompare(b.at));
}

/** A plan as a mark in the picture's column of what is planned. */
export const marks = (plans: Plan[], hit: (p: Plan) => boolean, text: (p: Plan) => string): Mark[] =>
  plans.map((p) => {
    const t = new Date(p.at);
    return { hour: t.getHours() + t.getMinutes() / 60, agent: p.agent, hit: hit(p), text: text(p) };
  });

/** A person locked out or let back in, as a line in the week (E-567): not a change, it is on record in the action record. */
export type Note = { type: "note"; name: string; createdAt: string; requester: { kind: string; name: string }; title: string; note: string; areas: Area[] };
export const isNote = (x: object): x is Note => "type" in x && (x as Note).type === "note";

const KIND: Record<string, string> = { person: "Human", agent: "Agent", operator: "Operator", machine: "Operator" };

export function notesOf(actions: S["Action"][]): Note[] {
  return actions.flatMap((a) => {
    const lock = a.action === "lockUser", user = a.targets.find((t) => t.startsWith("user/"))?.slice(5);
    if ((!lock && a.action !== "unlockUser") || !user || a.outcome !== "succeeded") return [];
    const who = Whom(a.actor, a.actorKind);
    return [
      {
        type: "note" as const,
        name: `action/${a.id}`,
        createdAt: a.startedAt,
        requester: { kind: KIND[a.actorKind] ?? "Human", name: a.actor },
        title: lock ? `${who} locked ${user} out` : `${who} let ${user} back in`,
        note: lock ? `${user} cannot sign in. Their data stays.` : `${user} can sign in again.`,
        areas: ["access", "sec"] as Area[],
      },
    ];
  });
}
