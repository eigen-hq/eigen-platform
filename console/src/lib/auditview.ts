// The audit log as its area page tells it (E-552): the head's sentences,
// the actions per day by who did them, the people and apps most acted on,
// and where each target of an action leads.
import type { components } from "./api/schema";
import { failed } from "./audit.ts";
import { plural } from "./text.ts";
import { lastDays } from "./time.ts";

type Action = components["schemas"]["Action"];

/** The head: how many actions, by whom, and how many did not go through. `more`: older pages are not read yet. */
export function headOf(actions: Action[], days: number, more: boolean): { title: string; sub: string } {
  const n = actions.length;
  if (!n && !more) return { title: `Nothing changed in the last ${days} days.`, sub: "Every change by a person, an agent or the operator would stand here, with who did it and when." };
  const by = (k: Action["actorKind"]) => actions.filter((a) => a.actorKind === k).length;
  const parts = [
    by("person") && `${by("person")} by people`,
    by("agent") && `${by("agent")} by agents`,
    by("operator") && `${by("operator")} by the operator`,
    by("machine") && `${by("machine")} by machines`,
  ].filter(Boolean);
  const bad = actions.filter(failed).length;
  const sec = actions.filter((a) => a.security).length;
  const sub = [
    `${parts.join(", ")}.`,
    bad ? `${bad} did not go through.` : "",
    sec ? `${sec} touched security; the admins were told by mail.` : "",
  ]
    .filter(Boolean)
    .join(" ");
  return { title: `${more ? "More than " : ""}${plural(n, "action")} in the last ${days} days.`, sub };
}

/** The last n days, oldest first, each with its actions by people, by agents, and by the operator and machines. */
export const perDay = (actions: Action[], n: number, now = Date.now()) =>
  lastDays(actions, (a) => a.startedAt, n, now).map((d) => ({
    label: d.day,
    parts: [d.items.filter((a) => a.actorKind === "person").length, d.items.filter((a) => a.actorKind === "agent").length, d.items.filter((a) => a.actorKind === "operator" || a.actorKind === "machine").length],
  }));

/** The values most often seen, the most first: who acted, or what was acted on. */
export function top(values: string[], n = 6): [string, number][] {
  const count = new Map<string, number>();
  for (const v of values) count.set(v, (count.get(v) ?? 0) + 1);
  return [...count].sort((x, y) => y[1] - x[1] || x[0].localeCompare(y[0])).slice(0, n);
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
  return `${{ app: "app", change: "change", node: "machine", user: "person", group: "group" }[kind] ?? kind} ${name}`;
}
