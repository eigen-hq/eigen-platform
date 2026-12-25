// The audit log as its area page tells it (E-552): the head's sentences,
// the people and apps most acted on, the actions by day or by who did them,
// and where each target of an action leads.
import type { components } from "./api/schema";
import { failed, incident } from "./audit.ts";
import { word, Word } from "./soul.ts";
import { plural } from "./text.ts";
import { agentLabel } from "./who.ts";
import { groupName } from "./groupname.ts";

type Action = components["schemas"]["Action"];

/** What broke meanwhile, and whether it is over. */
function incidents(all: Action[]): string {
  const n = all.length, open = all.filter((a) => !a.endedAt).length;
  if (!n) return "";
  if (n === 1) return open ? " One incident, not over yet." : " One incident, and it is over.";
  if (!open) return ` ${Word(n)} incidents, and all are over.`;
  return open === n ? ` ${Word(n)} incidents, none of them over yet.` : ` ${Word(n)} incidents, ${word(open)} of them not over yet.`;
}

/** How many the log shows, `broke` when it is narrowed to what broke. */
export const counted = (n: number, broke: boolean): string => (broke ? plural(n, "incident") : plural(n, "action"));

/** The head: how many actions, by whom, how many did not go through, and what broke. `more`: older pages are not read yet. */
export function headOf(all: Action[], days: number, more: boolean): { title: string; sub: string } {
  // What the platform only noticed is nothing anybody did.
  const actions = all.filter((a) => !incident(a)), broke = incidents(all.filter(incident));
  const n = actions.length, span = `the last ${days} days`;
  if (!n && !more) return { title: "Nothing changed yet.", sub: `Not in ${span}.${broke}` };
  const bad = actions.filter(failed).length;
  const sec = actions.filter((a) => a.security).length;
  return {
    title: bad ? `${Word(bad)} of ${more ? "more than " : ""}${plural(n, "action")} did not go through.` : more ? `More than ${plural(n, "action")}, and all went through.` : n === 1 ? "One action, and it went through." : n === 2 ? "Both actions went through." : `All ${n} actions went through.`,
    sub: `In ${span}.${sec ? ` ${Word(sec)} touched security.` : ""}${broke}`,
  };
}

/** The values most often seen, the most first: who acted, or what was acted on. */
export function top(values: string[], n = 6): [string, number][] {
  const count = new Map<string, number>();
  for (const v of values) count.set(v, (count.get(v) ?? 0) + 1);
  return [...count].sort((x, y) => y[1] - x[1] || x[0].localeCompare(y[0])).slice(0, n);
}

/** The items by a key, in the order the keys first appear. */
export function grouped<T>(items: T[], key: (x: T) => string): [string, T[]][] {
  const by = new Map<string, T[]>();
  for (const x of items) by.set(key(x), [...(by.get(key(x)) ?? []), x]);
  return [...by];
}

/** Where a target leads in the console, if anywhere. */
export function targetHref(t: string): string | undefined {
  const [kind, name] = [t.slice(0, t.indexOf("/")), t.slice(t.indexOf("/") + 1)];
  if (!name || kind === t) return undefined;
  const at = encodeURIComponent(name);
  return { app: `/apps/${at}`, change: `/changes/${at}`, node: "/machines", user: "/team", group: "/access" }[kind];
}

/** A target in words: app/wiki with its title, user/alice with her name. */
export function targetWord(t: string, title: (kind: string, name: string) => string | undefined = () => undefined): string {
  if (t === "cell") return "the cell's settings";
  const i = t.indexOf("/");
  if (i < 0) return t;
  const kind = t.slice(0, i);
  const name = t.slice(i + 1);
  const known = title(kind, name);
  if (known) return known;
  if (kind === "group" && groupName(name) !== name) return groupName(name);
  if (kind === "user" || kind === "deploy") return name;
  if (kind === "agent") return `the ${agentLabel(name)}`;
  return `${{ app: "app", change: "change", node: "machine", group: "the group" }[kind] ?? kind} ${name}`;
}
