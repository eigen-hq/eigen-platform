// A question to the audit log (E-577), read by rule into its filters: who,
// which app, which kind, when. The log stays in the browser; agents cannot
// read it, so nothing of it is asked of a model.
import type { Filter } from "./audit.ts";

export type Span = { from: number; to: number; label: string };
export type Asked = { kind?: Filter; actor?: string; target?: string; span?: Span; /** Words an action has to carry: "restart", "backup". */ word?: string };

const HOUR = 3_600_000, DAY = 24 * HOUR;
const midnight = (t: number, shift = 0) => {
  const d = new Date(t);
  d.setHours(0, 0, 0, 0);
  d.setDate(d.getDate() + shift);
  return d.getTime();
};
const WEEKDAYS = ["sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"];

/** The time a question names, if any. */
function spanOf(q: string, now = Date.now()): Span | undefined {
  const n = q.match(/\b(?:last|past)\s+(\d{1,2})\s+(day|week)s?\b/);
  if (n) {
    const days = Number(n[1]) * (n[2] === "week" ? 7 : 1);
    return { from: midnight(now, 1 - days), to: now, label: days === 1 ? "today" : `the last ${days} days` };
  }
  if (/\blast night\b/.test(q)) return { from: midnight(now, -1) + 18 * HOUR, to: Math.min(now, midnight(now) + 9 * HOUR), label: "last night" };
  if (/\byesterday\b/.test(q)) return { from: midnight(now, -1), to: midnight(now), label: "yesterday" };
  if (/\b(today|this morning|tonight)\b/.test(q)) return { from: midnight(now), to: now, label: "today" };
  // A week starts on Monday.
  const monday = midnight(now, -((new Date(now).getDay() + 6) % 7));
  if (/\blast week\b/.test(q)) return { from: midnight(monday, -7), to: monday, label: "last week" };
  if (/\bthis week\b/.test(q)) return { from: monday, to: now, label: "this week" };
  const d = new Date(now);
  const first = new Date(d.getFullYear(), d.getMonth(), 1).getTime();
  if (/\blast month\b/.test(q)) return { from: new Date(d.getFullYear(), d.getMonth() - 1, 1).getTime(), to: first, label: "last month" };
  if (/\bthis month\b/.test(q)) return { from: first, to: now, label: "this month" };
  const w = WEEKDAYS.findIndex((x) => new RegExp(`\\b${x}\\b`).test(q));
  if (w >= 0) {
    const back = (d.getDay() - w + 7) % 7 || 7;
    return { from: midnight(now, -back), to: midnight(now, 1 - back), label: `on ${WEEKDAYS[w]!.replace(/^./, (c) => c.toUpperCase())}` };
  }
  return undefined;
}

// What people call things, and what the recorded operation is called.
const WORDS: [RegExp, string][] = [
  [/\brestart|reboot/, "restart"],
  [/\bback(ed|s|ing)?[ -]?up/, "backup"],
  [/\brestor|brought back|bring back/, "restore"],
  [/\binstall/, "install"],
  [/\b(updat|upgrad)/, "update"],
  [/\b(approv|said yes|allowed)/, "approve"],
  [/\b(delet|remov|uninstall)/, "remove"],
  [/\b(lock)/, "lock"],
  [/\b(invit|new (person|people|colleague|user)|added (a |an )?(person|user))/, "user"],
];

/** The filters a question stands for; empty when nothing in it was understood. */
export function readAsk(text: string, ctx: { people: Record<string, string>; apps: Record<string, string>; me?: string }, now = Date.now()): Asked {
  const q = ` ${text.toLowerCase().replace(/['’]s\b/g, "").replace(/[^\p{L}\p{N}@._-]+/gu, " ").trim()} `;
  const has = (w: string) => w.length > 1 && q.includes(` ${w.toLowerCase()} `);
  const out: Asked = {};
  const span = spanOf(q, now);
  if (span) out.span = span;
  // A full name or username before a first name, as two people may share one.
  const person = Object.entries(ctx.people).find(([u, n]) => has(n) || has(u)) ?? Object.entries(ctx.people).find(([, n]) => has(n.split(" ")[0] ?? ""));
  if (person) out.actor = person[0];
  else if (ctx.me && /\b(did i|i did|have i|my (own )?(changes|actions))\b/.test(q)) out.actor = ctx.me;
  // The longest title first: "Meet" must not win over "Meet Notes".
  const app = Object.entries(ctx.apps).sort((x, y) => y[1].length - x[1].length).find(([n, t]) => has(t) || has(n));
  if (app) out.target = `app/${app[0]}`;
  if (/\b(broke|broken|outages?|incidents?|attack(s|ed)?|crash(es|ed)?|(?<!shut )down|off ?line)\b/.test(q)) out.kind = "incident";
  else if (/\b(fail|went wrong|go through|did not work|refused|rolled back|error)/.test(q)) out.kind = "failed";
  else if (/\b(security|admin rights|second factor|codes? from the phone|(lost|new) phone|became (an )?admin|new admin|impersonat)/.test(q)) out.kind = "security";
  else if (/\bagents?\b/.test(q)) out.kind = "agent";
  else if (/\b(operator|platform|by itself|automatic)/.test(q)) out.kind = "operator";
  else if (/\bmachines? (join|leave|left|added)/.test(q)) out.kind = "machine";
  else if (!out.actor && /\bpeople\b/.test(q)) out.kind = "person";
  const word = WORDS.find(([r]) => r.test(q));
  if (word) out.word = word[1];
  return out;
}

/** How many days back a span needs the log: one of the periods the page reads. */
export const needs = (s: Span, now = Date.now()): "7" | "30" | "90" => (now - s.from <= 7 * DAY ? "7" : now - s.from <= 30 * DAY ? "30" : "90");
