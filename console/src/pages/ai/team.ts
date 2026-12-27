// The agents as a team (E-577): what each does in its own words, what it
// may do by itself, its week, and what its tasks were for. Pure, from what
// the API answers.
import type { components } from "../../lib/api/schema";
import { agentName, type Task } from "../../lib/task.ts";
import type { IconName } from "@cell/ui/icons";

export type Agent = components["schemas"]["Agent"];

/** A few things as a sentence: "a", "a and b", "a, b and c". */
export const and = (xs: string[]) => (xs.length > 2 ? `${xs.slice(0, -1).join(", ")} and ${xs.at(-1)}` : xs.join(" and "));

/** The kinds of task it takes now. */
const kinds = (a: Agent) => a.kinds.filter((k) => !a.withoutKinds?.includes(k));

const JOB: Record<string, [says: string, icon: IconName, short: string]> = {
  diagnose: ["find out why something does not work", "search", "Finds causes"],
  package: ["make new software ready to install", "apps", "Packs apps"],
  ask: ["answer what you ask", "chat", "Answers"],
  request: ["prepare what your staff ask for", "team", "Staff requests"],
  alert: ["look into what an app should not have done", "shield", "Alarms"],
  round: ["take round tasks", "robot", "routine check"],
};
/** What it does as signs, each with a word or two. */
export const signs = (a: Agent): { icon: IconName; word: string }[] => kinds(a).map((k) => ({ icon: signOf(k), word: JOB[k]?.[2] ?? k }));
/** The sign of a kind of task. */
export const signOf = (kind: string): IconName => JOB[kind]?.[1] ?? "robot";
const FOR: Record<string, string> = { ask: "Questions", diagnose: "Finding causes", package: "New apps", request: "What staff ask for", alert: "Alarms" };
/** What a kind of task is for, as a person names it. */
export const purpose = (kind: string) => FOR[kind] ?? "Other work";
type Score = { tasks: number; helped: number; stopped: number; open: number };
/** How many tasks ended without helping: failed, or rated down. */
export const missedOf = (r: Score) => r.tasks - r.open - r.stopped - r.helped;
/** How the work went, in a few words. */
export function wentWell(r: Score): string {
  const n = r.tasks - r.open - r.stopped, bad = missedOf(r);
  if (!n) return "Too early to say";
  if (!bad) return n === 1 ? "One task, and it helped" : `All ${n} tasks helped`;
  if (bad === n) return n === 1 ? "The one task did not help" : `None of ${n} tasks helped`;
  return `${r.helped} of ${n} tasks helped`;
}
/** What it does, in its own words. */
export function job(a: Agent): string {
  const k = kinds(a);
  return k.length ? `I ${and(k.map((x) => JOB[x]?.[0] ?? `take ${x} tasks`))}.` : "I take no new work until you give me some.";
}

/** A tool, read from its name: listApps is "list apps", listMCPTools "list mcp tools". */
export const toolWords = (id: string) => id.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/([A-Z]+)([A-Z][a-z])/g, "$1 $2").toLowerCase();

/** A task is an agent's when it names the agent or the agent took it; any other is of each agent of its kind. */
export function isOf(a: Agent, x: Task): boolean {
  const n = agentName(x);
  return n ? n === a.name : kinds(a).includes(x.kind);
}

/** alone: it does it; asks: it waits for a yes; no: the platform refuses it. */
export type Mode = "alone" | "asks" | "no";
export const MODE: Record<Mode, string> = { alone: "By itself", asks: "Asks you", no: "Not at all" };

/**
 * What an agent may do, in a person's words: the tools behind it, the kind
 * of change its askFirst names (E-205), and whether it always waits for a
 * person, whatever is set, unless one asked for it (E-690).
 */
type Kind = "update" | "restart" | "call";
export type Power = { key: string; icon: IconName; title: string; note: string; tools: string[]; kind?: Kind; always?: boolean };
export const POWERS: Power[] = [
  { key: "look", icon: "eye", title: "Look into an app", note: "State, log and use. Never a password or a key.", tools: ["appLogs", "appEvents", "appUsage", "listPods"] },
  { key: "restart", icon: "reset", title: "Restart an app", note: "The operator checks that it comes back.", tools: ["restartApp"], kind: "restart" },
  { key: "update", icon: "sliders", title: "Change or update an app", note: "Backed up first, and it goes back if it fails. What you set stays, unless you ask.", tools: ["updateApp"], kind: "update" },
  { key: "install", icon: "plus", title: "Install an app", note: "From the catalog. Other software waits for you.", tools: ["installApp"] },
  // Calls an admin's rule lets run by themselves inside an app (E-608, E-614).
  { key: "call", icon: "tools", title: "Work inside an app", note: "Calls you let run by themselves, backed up first. Others wait for you.", tools: ["callAppApi", "callAppTool"], kind: "call" },
  { key: "restore", icon: "backup", title: "Restore a backup", note: "Only when you ask it to. Its own idea waits for you.", tools: ["restoreApp"], always: true },
  { key: "remove", icon: "x", title: "Remove an app", note: "Only when you ask it to, and the data stays. Its own idea waits for you.", tools: ["removeApp"], always: true },
  { key: "settings", icon: "set", title: "Change the cell's settings", note: "At once when you ask for one without a password or key. The rest waits for you.", tools: ["setModels", "setMail", "setBackupTarget", "setMailDomain", "setDNSZone", "setDNSRecords", "setProtection"], always: true },
  { key: "outside", icon: "globe", title: "Act outside the cell", note: "It reads in systems you lent it, and does there what you ask for.", tools: ["callMCPTool"], always: true },
];

const has = (a: Agent, p: Power) => p.tools.filter((t) => (a.allTools ?? a.tools).includes(t));
/** Where it stands for this agent; undefined when it is not its job at all. */
export function mode(a: Agent, p: Power): Mode | undefined {
  const t = has(a, p);
  if (!t.length) return undefined;
  if (t.every((x) => a.withoutTools?.includes(x))) return "no";
  return p.always || (p.kind && a.askFirst?.includes(p.kind)) ? "asks" : "alone";
}
/** What one may pick for it. */
export const modes = (p: Power): Mode[] => (p.always ? ["asks", "no"] : p.kind ? ["alone", "asks", "no"] : ["alone", "no"]);

/** The change of the agent that sets it, over the agent as it stands now. */
export function setMode(now: Agent, p: Power, to: Mode): { withoutTools: string[]; askFirst?: Kind[]; version?: string } {
  const t = has(now, p);
  const without = (now.withoutTools ?? []).filter((x) => !t.includes(x));
  const first = (now.askFirst ?? []).filter((k): k is Kind => (k === "update" || k === "restart" || k === "call") && k !== p.kind);
  return { withoutTools: to === "no" ? [...without, ...t] : without, ...(p.kind && to !== "no" && { askFirst: to === "asks" ? [...first, p.kind] : first }), version: now.version };
}

/** When a task counts: its end, or its start while it runs. */
export const when = (x: Task) => x.finishedAt ?? x.createdAt;
/** It ended without an answer, and no person stopped it. */
export const failed = (x: Task) => x.phase === "Failed" && !x.stopped;

/** Within today and the six days before it: the seven days every count and picture of a week shows. */
export const inWeek = (at: string, now = Date.now()) => {
  const first = new Date(now);
  first.setDate(first.getDate() - 6);
  return Date.parse(at) >= first.setHours(0, 0, 0, 0);
};

export type Day = { key: string; label: string; title: string; today: boolean; done: number; bad: number };
/** The last seven days of an agent's finished work, oldest first. */
export function days(tasks: Task[], now = Date.now()): Day[] {
  return Array.from({ length: 7 }, (_, i) => {
    const d = new Date(now);
    d.setDate(d.getDate() - (6 - i));
    const key = d.toDateString();
    const on = tasks.filter((x) => x.finishedAt && new Date(x.finishedAt).toDateString() === key);
    return { key, label: d.toLocaleDateString("en", { weekday: "narrow" }), title: i === 6 ? "Today" : d.toLocaleDateString("en", { weekday: "long" }), today: i === 6, done: on.filter((x) => x.phase === "Succeeded").length, bad: on.filter(failed).length };
  });
}

export type Shelf = { key: string; title: string; app?: string; icon: IconName; tasks: Task[]; latest: string };
const ABOUT: Partial<Record<Task["kind"], [string, IconName]>> = { package: ["New apps", "plus"], ask: ["Questions", "chat"], request: ["What staff ask for", "team"], round: ["My routine checks", "sun"] };
/** The tasks by what they were for: the app, else the kind of work; the newest first. */
export function shelves(tasks: Task[], title: (app: string) => string): Shelf[] {
  const out = new Map<string, Shelf>();
  for (const x of tasks) {
    const about = x.kind === "package" || !x.app ? (ABOUT[x.kind] ?? ["The cell itself", "server" as IconName]) : undefined;
    const key = about ? about[0] : `app/${x.app}`;
    const s = out.get(key) ?? { key, title: about ? about[0] : title(x.app), app: about ? undefined : x.app, icon: about?.[1] ?? "apps", tasks: [], latest: "" };
    s.tasks.push(x);
    if (when(x) > s.latest) s.latest = when(x);
    out.set(key, s);
  }
  return [...out.values()].sort((a, b) => b.latest.localeCompare(a.latest));
}
