// The week of changes in plain words (E-552): which area a change touches,
// who made it, the week as days and hours, and an agent's own mistakes
// said in its voice (the soul: it owns them). Pure, so every number is the
// platform's.
import type { components } from "./api/schema";
import { headline, obj, roomOnly, type Change } from "./change.ts";
import { plain } from "./prose.ts";
import { sentenceEnd } from "./text.ts";

type Task = components["schemas"]["Task"];
const DAY = 864e5;

/** Who made a change: a person, or the platform (an agent or the operator), as Start counts it. */
export const byAgent = (c: { requester: { kind: string } }) => c.requester.kind !== "Human";

/** The changes of the last seven days, as Start's tile counts them. */
export const thisWeek = (changes: Change[], now = Date.now()) => changes.filter((c) => now - Date.parse(c.createdAt) < 7 * DAY);

export type Area = "apps" | "access" | "backup" | "sec" | "store";
export const AREAS: [Area | "", string][] = [
  ["", "All areas"],
  ["apps", "Apps"],
  ["access", "Access"],
  ["backup", "Backups"],
  ["sec", "Security"],
  ["store", "Storage"],
];

/** The areas a change touches, read from its action and the parts of the manifest it writes. */
export function areas(c: Change): Area[] {
  switch (c.action) {
    case "restore":
      return ["backup"];
    case "password":
      return ["access"];
    case "isolate":
    case "reconnect":
      return ["sec"];
    case "update": {
      const p = obj(c.patch);
      const access = obj(p.access), needs = obj(p.needs);
      const out = new Set<Area>();
      if (typeof p.version === "string") out.add("apps").add("sec");
      if ("groups" in access || "reach" in access || "appTools" in access || "auth" in access) out.add("access");
      if ("ports" in access || "hosts" in access || "outbound" in needs || "internet" in needs) out.add("sec");
      if ("volumes" in needs || "database" in needs) out.add("store");
      if ("secondCopy" in p) out.add("backup");
      return out.size ? [...out] : ["apps"];
    }
    default:
      return ["apps"];
  }
}

/** The first sentence of a text, without the technical tail the platform adds after "Details:". */
export function sentence(text: string | undefined): string {
  const t = plain((text ?? "").split(/\s*Details:/)[0]!);
  return t.slice(0, sentenceEnd(t, ".!?", 2)).trim();
}

/** A sentence inside another one: only its first letter gets small, so a name in it stays as it is. */
export const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);

/** With a full stop at its end, never two: a time in German brings one ("vor 5 Min."). */
export const stop = (s: string) => (s.endsWith(".") ? s : `${s}.`);

/** An agent's mistake: what went wrong, what it did about it, and the change that followed, if any. */
export type Oops = { says: string; note: string; follow?: Change };

/**
 * A change an agent proposed that failed, rolled back, or that its task's
 * receipt says did not work (E-109), in the agent's own voice. Only what
 * the platform knows is said: the message, the receipt's note, the change
 * the same task proposed after it.
 */
export function oops(c: Change, changes: Change[], tasks: Task[], title: string): Oops | null {
  if (c.requester.kind !== "Agent") return null;
  const t = c.task ? tasks.find((x) => x.name === c.task) : undefined;
  const receipt = t?.answer?.receipt?.change === c.name ? t.answer.receipt.outcome : undefined;
  const bad = c.phase === "Failed" || c.phase === "RolledBack";
  if (!bad && receipt !== "didNotWork") return null;
  const h = headline(c, title);
  const follow = c.task ? changes.filter((x) => x.task === c.task && x.name !== c.name && x.createdAt > c.createdAt).sort((a, b) => a.createdAt.localeCompare(b.createdAt))[0] : undefined;
  const says = `My mistake: I tried to ${lower(h)}, and it ${c.phase === "Failed" ? "failed" : c.phase === "RolledBack" ? "did not work" : "did not help"}`;
  const what =
    sentence(c.message) ||
    (c.phase === "RolledBack"
      ? "The app was not healthy after it, so the platform put it back as it was."
      : c.phase === "Failed"
        ? "It did not run to its end."
        : sentence(t?.answer?.summary) || "It applied, but what it was for is still there.");
  const did = follow
    ? follow.phase === "Succeeded"
      ? `Then I tried to ${lower(headline(follow, title))} instead, and that worked.`
      : `Now I propose to ${lower(headline(follow, title))} instead${follow.phase === "WaitingForApproval" ? "; it waits for your OK" : ""}.`
    : receipt === "didNotWork" && c.phase === "Succeeded" && t?.answer?.summary && sentence(t.answer.summary) !== what
      ? sentence(t.answer.summary)
      : "";
  return { says, note: [what, did].filter(Boolean).join(" "), follow };
}

/** Whether an admin can take a change back (E-221): a finished update or restore, not one of the mailboxes, nor more room, which stays (E-383). */
export const undoable = (c: Change) => c.phase === "Succeeded" && ((c.action === "update" && !roomOnly(c)) || (c.action === "restore" && c.app !== "cell-mail" && !c.path));

/** What probably took an app down (E-906): the last change to it, when it can be taken back and ended within the day before the app stopped. */
export function culprit<T extends Change>(changes: T[], app: string, since?: string): T | undefined {
  if (!since) return undefined;
  const down = Date.parse(since);
  // Newer changes stand on older ones: only the last one is undone as it is.
  // More room in between is in nobody's way (E-942).
  const last = changes.filter((c) => c.app === app && c.finishedAt && c.phase === "Succeeded" && c.action !== "restart" && !roomOnly(c)).sort((x, y) => y.finishedAt!.localeCompare(x.finishedAt!))[0];
  if (!last || !undoable(last) || /^Undo of /.test(last.reason)) return undefined;
  const before = down - Date.parse(last.finishedAt!);
  return before > -10 * 60_000 && before < 24 * 36e5 ? last : undefined;
}

export type Mark = { hour: number; agent: boolean; hit: boolean; text: string };
export type Day = { key: string; label: string; title: string; today: boolean; marks: Mark[]; hits: number };

/** The days of the last week, oldest first, each change a mark at its hour; hit says whether the filter keeps it. */
export function week<T extends { createdAt: string; requester: { kind: string } }>(changes: T[], hit: (c: T) => boolean, text: (c: T) => string, now = Date.now()): Day[] {
  // The week counts the last 7 x 24 hours, as Start does: the same weekday a
  // week ago gets a column of its own when a change of it falls in them.
  const back = new Date(now);
  back.setDate(back.getDate() - 7);
  const n = changes.some((c) => new Date(c.createdAt).toDateString() === back.toDateString()) ? 8 : 7;
  return Array.from({ length: n }, (_, i) => {
    const d = new Date(now);
    d.setDate(d.getDate() - (n - 1 - i));
    const key = d.toDateString();
    const on = changes.filter((c) => new Date(c.createdAt).toDateString() === key);
    return {
      key,
      label: i === n - 1 ? "Today" : d.toLocaleDateString("en", { weekday: "short" }),
      title: i === n - 1 ? "Today" : d.toLocaleDateString("en", { weekday: "long" }),
      today: i === n - 1,
      marks: on.map((c) => {
        const t = new Date(c.createdAt);
        return { hour: t.getHours() + t.getMinutes() / 60, agent: byAgent(c), hit: hit(c), text: text(c) };
      }),
      hits: on.filter(hit).length,
    };
  });
}

/** Marks closer than this many hours sit side by side. */
const NEAR = 2.2;
/** Groups of marks close in time, each at its first mark's hour. */
export function clusters(marks: Mark[], near = NEAR): Mark[][] {
  const out: Mark[][] = [];
  for (const m of [...marks].sort((a, b) => a.hour - b.hour)) {
    const g = out[out.length - 1];
    if (g && m.hour - g[0]!.hour < near) g.push(m);
    else out.push([m]);
  }
  return out;
}

/** How many of the agents' changes ran before six in the morning. */
export function atNight(changes: Change[]): { night: number; all: number } {
  const ag = changes.filter(byAgent);
  return { night: ag.filter((c) => new Date(c.createdAt).getHours() < 6).length, all: ag.length };
}
