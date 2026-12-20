// The wiring of the made-up cell (E-530): what its apps declare, and some
// traffic between them, as getWiring answers it.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type Spec = { needs?: { sharedDatabase?: string; models?: { name: string; model?: string }[]; database?: unknown }; source?: { image?: unknown; helm?: unknown }; access?: { platformApi?: string[] } };

const HOUR = 36e5;
const titles: Record<string, string> = { "platform/api": "The platform API", "platform/cell-probes": "The platform's health checks", "model/default": "The cell's usual model", "model/fast": "The cell's fast model" };
const spans: Record<string, number> = { "1h": 1, "24h": 24, "7d": 168, "30d": 720 };

// Measured per week: [from, to, via, unit, count, peak].
const measured: [string, string, S["WiringLink"]["via"], NonNullable<S["WiringLink"]["used"]>["unit"], number, number?][] = [
  ["app/memos", "app/nextcloud", "calls", "calls", 1240],
  ["app/hedgedoc", "app/nextcloud", "calls", "calls", 86],
  ["platform/cell-probes", "app/nextcloud", "calls", "calls", 40320],
  ["app/outline", "app/reports", "sharedDatabase", "busyMinutes", 340, 6],
  ["person/anna", "app/memos", "tools", "toolCalls", 42],
  ["agent/ops", "app/nextcloud", "agent", "actions", 3],
  ["app/memos", "model/claude-sonnet-4-6", "model", "tokens", 182400],
];

export function wiring(c: Cell, now: number, app: string | null, range: string): S["Wiring"] {
  const share = (spans[range] ?? 168) / 168;
  const links: S["WiringLink"][] = [];
  const nodes = new Map<string, S["WiringNode"]>();
  for (const a of c.apps) {
    const spec = a.spec as Spec;
    const id = `app/${a.name}`;
    const block = !!spec.needs?.database && !spec.source?.image && !spec.source?.helm;
    nodes.set(id, { id, kind: block ? "database" : "app", title: a.title || a.name });
    const own = (spec.needs?.database as { engine?: string } | undefined)?.engine;
    if (own && !block) {
      nodes.set(`database/${a.name}`, { id: `database/${a.name}`, kind: "database", title: ({ postgres: "PostgreSQL", mariadb: "MariaDB", mysql: "MySQL" } as Record<string, string>)[own] ?? own });
      links.push({ from: id, to: `database/${a.name}`, via: "ownDatabase", declared: true });
    }
    if (spec.needs?.sharedDatabase) links.push({ from: id, to: `app/${spec.needs.sharedDatabase}`, via: "sharedDatabase", declared: true });
    for (const m of spec.needs?.models ?? []) links.push({ from: id, to: `model/${m.model || "default"}`, via: "model", declared: true });
    if (spec.access?.platformApi?.length) links.push({ from: id, to: "platform/api", via: "platformApi", declared: true });
  }
  const last = new Date(Math.floor(now / HOUR) * HOUR).toISOString();
  for (const [from, to, via, unit, count, peak] of measured) {
    const n = Math.round(count * share);
    if (!n) continue;
    const used = { count: n, unit, ...(peak ? { peak } : {}), ...(unit === "calls" || unit === "toolCalls" || unit === "busyMinutes" ? { last } : {}) };
    const have = links.find((l) => l.from === from && l.to === to && l.via === via);
    if (have) have.used = used;
    else links.push({ from, to, via, declared: false, used });
  }
  const mine = links.filter((l) => !app || l.from === `app/${app}` || l.to === `app/${app}`);
  const ids = new Set(app ? [`app/${app}`] : [...nodes.keys()]);
  for (const l of mine) ids.add(l.from).add(l.to);
  const out = [...ids].sort().map((id) => nodes.get(id) ?? { id, kind: id.split("/")[0] as S["WiringNode"]["kind"], title: titles[id] ?? id.slice(id.indexOf("/") + 1) });
  return { at: new Date(now).toISOString(), since: new Date(now - (spans[range] ?? 168) * HOUR).toISOString(), range: (range in spans ? range : "7d") as S["Wiring"]["range"], ...(app ? { app } : {}), nodes: out, links: mine, problems: [] };
}
