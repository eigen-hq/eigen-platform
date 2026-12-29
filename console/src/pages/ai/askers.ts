// Who asks the models, put together from the API's lists: what each spent
// this month, its own budget, its days, and where it lives in the console.
import type { components } from "../../lib/api/schema";
import { who, whoKey, type Who } from "../../lib/spend";
import { serviceOf } from "../../lib/keyhelp";
import { cap } from "./words";

type S = components["schemas"];
export type Provider = S["ModelProviderView"];

export type AIData = {
  models: S["Models"];
  spend: S["ModelsSpend"];
  budget: S["ModelsBudgetView"];
  usage?: S["ModelsUsage"];
  tokens?: S["ModelsTokens"];
  offered?: S["OfferedModels"][];
  jobs?: S["ModelJob"][];
  cell?: S["CellModel"][];
  people?: S["AssistantsOverview"];
  remote?: S["RemoteAgent"][];
  mcp?: S["MCPServer"][];
  apps?: S["App"][];
  actions?: S["ActionPage"];
};

export type Asker = {
  key: string;
  who: Who;
  /** What people call it, or the person it belongs to. */
  name: string;
  title: string;
  /** What it is, in two or three words. */
  note: string;
  spent: number;
  /** Its own budget; 0 is none. */
  cap: number;
  /** Where it lives. */
  href?: string;
  flag?: "stopped" | "nearly";
  /** Tokens per day, today last. */
  days: number[];
  last24h: number;
  usualDay: number;
};

/** From this many times its usual day on, someone's use is worth a word. */
export const UNUSUAL = 3;
/** How many times its usual day it asked in the last one; 0 while the usual day is too small to tell. */
export const growth = (u: Asker) => (u.usualDay >= 1000 ? u.last24h / u.usualDay : 0);

/** Where a provider's models run, as people name it. */
export const host = (p: { provider: string; baseUrl?: string; name: string }) =>
  p.provider === "anthropic" ? "Anthropic" : p.provider === "cell" ? "Your cell" : serviceOf(p)?.title ?? (p.baseUrl && URL.canParse(p.baseUrl) ? new URL(p.baseUrl).hostname.replace(/^api\./, "") : p.name);

/** The names its logo may be filed under: its own or the host it answers at. */
export const hostLogo = (p: { provider: string; baseUrl?: string; name: string }) => [
  p.name,
  ...(p.baseUrl && URL.canParse(p.baseUrl) ? [new URL(p.baseUrl).hostname.split(".").at(-2) ?? ""] : []),
  ...(p.provider === "anthropic" ? ["anthropic"] : []),
];

/** A provider's own name of a model the gateway names provider/model: prices go by it. */
export const bare = (m: string) => (m.includes("/") ? m.slice(m.indexOf("/") + 1) : m);

const WORDS: Record<Who["kind"], (name: string) => [string, string]> = {
  agent: (n) => [`${cap(n)} agent`, "Runs the cell"],
  app: (n) => [n, "App"],
  key: (n) => [`${n} key`, "Key from outside"],
  assistant: (n) => [`${n}'s assistant`, "Personal assistant"],
  person: (n) => [n, "Pictures and videos"],
  own: (n) => [`${n}'s own apps`, "Own apps"],
  search: () => ["Knowledge search", "Finds things in your documents"],
  other: (n) => [n, "Account at the model gateway"],
};
const HREF: Partial<Record<Who["kind"], (name: string) => string>> = {
  agent: () => "/agents",
  app: (n) => `/apps/${encodeURIComponent(n)}`,
  assistant: () => "/assistant",
  search: () => "/knowledge",
};

/** Everyone who spends, asks or has a budget: who costs most first. */
export function askers(d: AIData): Asker[] {
  const b = d.budget, sp = b.spent;
  const all = new Map<string, Asker>();
  const person = (u: string) => d.people?.people.find((p) => p.person === u)?.name ?? u;
  const named = (w: Who) => (w.kind === "app" ? d.apps?.find((a) => a.name === w.name)?.title || w.name : w.kind === "assistant" || w.kind === "person" || w.kind === "own" ? person(w.name) : w.name);
  const at = (w: Who) => {
    const k = whoKey(w);
    let u = all.get(k);
    if (!u) {
      const name = named(w);
      const [title, note] = WORDS[w.kind](name);
      all.set(k, (u = { key: k, who: w, name, title, note, spent: 0, cap: 0, href: HREF[w.kind]?.(w.name), days: [], last24h: 0, usualDay: 0 }));
    }
    return u;
  };
  const add = (kind: Who["kind"], spent: Record<string, number>, caps: Record<string, number>, stop: string[], near: string[]) => {
    for (const [n, v] of Object.entries(spent)) at({ kind, name: n }).spent = v;
    for (const [n, v] of Object.entries(caps)) at({ kind, name: n }).cap = v;
    for (const n of new Set([...stop, ...near])) at({ kind, name: n }).flag = stop.includes(n) ? "stopped" : "nearly";
  };
  add("agent", sp.agents, b.agents, sp.agentsReached, sp.agentsNearly);
  add("app", sp.apps, b.apps, sp.appsReached, sp.appsNearly);
  add("key", sp.keys, b.keys, sp.keysReached, sp.keysNearly);
  add("own", sp.people, b.ownApps ? Object.fromEntries(Object.keys(sp.people).map((p) => [p, b.ownApps])) : {}, sp.peopleReached, sp.peopleNearly);
  if (sp.knowledge > 0 || b.knowledge > 0) Object.assign(at({ kind: "search", name: "" }), { spent: sp.knowledge, cap: b.knowledge, flag: sp.knowledgeReached ? "stopped" : undefined });
  for (const p of d.people?.people ?? []) if (p.spent > 0) Object.assign(at({ kind: "assistant", name: p.person }), { spent: p.spent, cap: p.limit, flag: p.reached ? "stopped" : undefined });
  // Who has no line in the budget still has what its models cost.
  const paid = new Map<string, number>();
  for (const m of d.spend.models) paid.set(at(who(m.account)).key, (paid.get(whoKey(who(m.account))) ?? 0) + m.spent);
  for (const [k, v] of paid) all.get(k)!.spent ||= v;
  for (const a of d.usage?.accounts ?? []) at(who(a.account));
  for (const a of d.tokens?.accounts ?? []) {
    const u = at(who(a.account));
    u.days = a.days.map((x, i) => x.tokens + (u.days[i] ?? 0));
    u.last24h += a.last24h;
    u.usualDay += a.usualDay;
  }
  return [...all.values()].sort((x, y) => y.spent - x.spent || y.last24h - x.last24h);
}
