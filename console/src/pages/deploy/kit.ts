// What an app comes with as things for the picture (ds/viz/Kit): from the
// setup a person edits, or from the manifest an install approves.
import { BLOCKS, ENGINES, has, setupFrom, type BlockKey, type Draft, type Engine, type Setup } from "../../lib/deploy";
import { mark, type Mark } from "../../lib/logos";
import { plural, quantity } from "../../lib/text";
import type { Thing } from "../../ds/viz/Kit.svelte";
import { ic } from "./words";

/** The logo of what runs for a block, where people know one. */
export const blockMark = (k: BlockKey, engine: Engine = "postgres"): Mark | undefined =>
  k === "database" ? mark([engine === "postgres" ? "postgresql" : engine]) : k === "cache" ? mark(["redis"]) : undefined;
const engineName = (e?: string) => ENGINES.find(([k]) => k === (e || "postgres"))?.[1] ?? "PostgreSQL";
/** A block's name on a tile, in a word or two. */
export const SHORT: Record<BlockKey, string> = { internet: "Internet", database: "Database", cache: "Cache", bucket: "Uploads", turn: "Calls", malwareScan: "Virus check", models: "AI models", certificate: "Certificate" };

/** What a draft of the setup brings, against what was found. */
export function draftThings(found: Setup | undefined, d: Draft, personal: boolean): Thing[] {
  const out: Thing[] = [];
  for (const b of BLOCKS) {
    const x = d.blocks[b.key];
    const was = has(found, b.key, personal);
    if ((personal && b.personal) || (!x.use && !was)) continue;
    out.push({ icon: ic(b.icon), mark: blockMark(b.key, d.engine), name: SHORT[b.key], size: b.key === "database" ? engineName(d.engine) : undefined, change: x.use === was ? undefined : x.use ? "+" : "-" });
  }
  const sent = setupFrom(found, d, personal);
  const add = (n: number, icon: Thing["icon"], name: string, changed: unknown, size?: string) => n && out.push({ icon, name, size, change: changed ? "+" : undefined });
  const gb = d.storage.reduce((n, x) => n + (Number(x.size) || 0), 0);
  add(d.storage.length, "files", "Files", sent?.storage, `${Math.round(gb * 10) / 10} GB`);
  if (!personal) {
    add(d.ports.length, "net", plural(d.ports.length, "port"), sent?.ports);
    add(d.hosts.length, "globe", plural(d.hosts.length, "more name"), sent?.hosts);
  }
  add(d.settings.length, "sliders", plural(d.settings.length, "setting"), sent?.settings);
  add(d.secrets.length, "key", `${d.secrets.length} from you`, sent?.secrets);
  return out;
}

type Manifest = { access?: Record<string, unknown>; needs?: Record<string, unknown> };
const list = (x: unknown) => (Array.isArray(x) ? (x as Record<string, string>[]) : []);
/** What a manifest brings: who may open it, whether its gate stands open, and its things. */
export function manifestThings(raw: unknown): { groups: string[]; open: boolean; subdomain?: string; things: Thing[] } {
  const m = (raw && typeof raw === "object" ? raw : {}) as Manifest;
  const needs = m.needs ?? {};
  const db = needs.database as { engine?: Engine; size?: string } | undefined;
  const things: Thing[] = [];
  if (db) things.push({ icon: "db", mark: blockMark("database", db.engine), name: "Database", size: engineName(db.engine) });
  for (const v of list(needs.volumes)) things.push({ icon: "files", name: list(needs.volumes).length > 1 ? v.name! : "Files", size: quantity(v.size ?? "") });
  for (const b of BLOCKS) if (b.key !== "database" && b.key !== "internet" && needs[b.key] && !(Array.isArray(needs[b.key]) && !list(needs[b.key]).length)) things.push({ icon: ic(b.icon), mark: blockMark(b.key), name: SHORT[b.key] });
  if (needs.mail) things.push({ icon: "mail", name: "Sends mail" });
  if (needs.speech) things.push({ icon: "mic", name: "Speech" });
  if (needs.context) things.push({ icon: "know", name: "Knowledge" });
  const creds = list(needs.credentials);
  if (creds.length) things.push({ icon: "key", name: `${creds.length} from you` });
  const ports = list(m.access?.ports);
  if (ports.length) things.push({ icon: "net", name: plural(ports.length, "port") });
  return { groups: (m.access?.groups as string[] | undefined) ?? [], open: (m.access?.auth as { mode?: string } | undefined)?.mode === "none", subdomain: m.access?.subdomain as string | undefined, things };
}
