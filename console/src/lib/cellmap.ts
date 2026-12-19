// The map of the cell (E-530, E-552, the design's mapPage): on top the
// world, under it the sign-in everyone comes through, then the apps, and at
// the bottom the services they share. Every line is a fact of the platform:
// what an app's manifest declares, what the boundary reads, what the wiring
// measured. Pure: the SVG only draws where this puts things.
import type { components } from "./api/schema";
import { obj } from "./change.ts";
import { hostLogo, providerLogo, providerTitle } from "./boundary.ts";

type S = components["schemas"];
type App = S["App"];

export type Svc = "db" | "files" | "mail" | "ai" | "know" | "tools";
export type World = "net" | "lan" | "prov" | "mx" | "bk";
export type Used = { count: number; unit: NonNullable<S["WiringLink"]["used"]>["unit"] };
export type MApp = { name: string; title: string; app: App; x: number; y: number; uses: Svc[]; signIn: boolean; out: World[]; /** It has a web page people open (not a database block or a service without one). */ web: boolean };
export type MSvc = { key: Svc; title: string; sub: string; metric: string; users: string[]; x: number; cx: number };
export type MWorld = { key: World; title: string; sub: string; x: number; y: number; apps: string[]; to: "gate" | Svc | "apps" | "frame"; /** Who it is, by name, with the names a logo may be filed under. */ who?: { title: string; logo: string[] }[] };
export type MLink = { from: string; to: string; via: S["WiringLink"]["via"]; used?: Used };
export type CellMap = {
  apps: MApp[];
  services: MSvc[];
  world: MWorld[];
  links: MLink[];
  /** What was measured on an app's line to a service. */
  measured: Map<string, Used>;
  gate: { y: number; web: number; open: number; people: number; agents: number };
  frame: { x: number; y: number; w: number; h: number };
  rows: number[];
  sy: number;
  /** The picture's size in its own units. */
  width: number;
  height: number;
  /** The picture for a phone: small services, the world's chips short. */
  tall: boolean;
  problems: string[];
};

export const SW = 140;
export const SH = 134;
const FX = 24, FW = 952, FY = 118, GY = 188, AY = 290, ROW = 104, PER = 12;

const SVCS: [Svc, string, string][] = [
  ["db", "Databases", "one for each app"],
  ["files", "Storage", "files and photos"],
  ["mail", "Mail", "send and receive"],
  ["ai", "AI", "through one gateway"],
  ["know", "Knowledge", "for every app"],
  ["tools", "Tools", "for agents"],
];

const n = (v: number) => v.toLocaleString("en");
/** A count short enough for a card: 26K, 1.2M. */
const k = (v: number) => new Intl.NumberFormat("en", { notation: "compact", maximumFractionDigits: 1 }).format(v);
/** A measured number in its own unit, never as bytes. */
export function amount(u: Used): string {
  const words: Record<Used["unit"], [string, string]> = { calls: ["call", "calls"], toolCalls: ["tool call", "tool calls"], actions: ["action", "actions"], tokens: ["token", "tokens"], busyMinutes: ["busy minute", "busy minutes"] };
  return `${n(u.count)} ${words[u.unit][u.count === 1 ? 0 : 1]}`;
}
const add = (m: Map<string, Used>, key: string, u: Used) => {
  const was = m.get(key);
  m.set(key, was && was.unit === u.unit ? { ...was, count: was.count + u.count } : u);
};

/** The map from what the API answers; boundary and wiring may be absent (a source that failed). */
export function cellMap(apps: App[], wiring: S["Wiring"] | undefined, boundary: S["Boundary"] | undefined, knows: Map<string, number>): CellMap {
  const company = apps.filter((a) => !a.copyOf);
  const shown = company.length ? company : apps;
  const per = Math.min(PER, Math.max(1, shown.length));
  const rows = Math.max(1, Math.ceil(shown.length / per));
  const b = new Map((boundary?.apps ?? []).map((x) => [x.name, x]));
  const wl = wiring?.links ?? [];
  const app = (id: string) => (id.startsWith("app/") ? id.slice(4) : "");

  const placed: MApp[] = shown.map((a, i) => {
    const r = Math.floor(i / per), inRow = Math.min(per, shown.length - r * per), c = i % per;
    const span = FW - 92, x = FX + 46 + (inRow > 1 ? (c * span) / (per - 1) : span / 2);
    const spec = obj(a.spec), needs = obj(spec.needs), ba = b.get(a.name);
    const uses: Svc[] = [];
    if (needs.database || needs.sharedDatabase || wl.some((l) => l.via === "sharedDatabase" && app(l.from) === a.name)) uses.push("db");
    if (a.data || (Array.isArray(needs.volumes) && needs.volumes.length) || needs.bucket) uses.push("files");
    if (a.mail || needs.mailboxes) uses.push("mail");
    if ((ba?.models.length ?? 0) > 0 || (Array.isArray(needs.models) && needs.models.length) || wl.some((l) => l.via === "model" && app(l.from) === a.name)) uses.push("ai");
    if ((knows.get(a.name) ?? 0) > 0) uses.push("know");
    if (spec.mcp) uses.push("tools");
    const out: World[] = [];
    if (ba?.internet) out.push("net");
    if (ba?.devices?.length) out.push("lan");
    // Without the boundary, an app that asks nobody to sign in says so itself.
    const signIn = ba ? ba.wayIn !== "none" : !a.open;
    return { name: a.name, title: a.title || a.name, app: a, x, y: AY + r * ROW, uses, signIn, out, web: boundary ? !ba?.kind : !!a.url }; // until it is known who gets in, an app without an address is not "open"
  });

  const lastRow = AY + (rows - 1) * ROW;
  const sy = lastRow + 156;
  const sg = (FW - 40 - SVCS.length * SW) / (SVCS.length - 1);
  // What the wiring measured per app and service, and between apps.
  const measured = new Map<string, Used>();
  const links: MLink[] = [];
  const names = new Set(placed.map((a) => a.name));
  for (const l of wl) {
    if (!l.used) {
      if (names.has(app(l.from)) && names.has(app(l.to)) && app(l.from) !== app(l.to)) links.push({ from: app(l.from), to: app(l.to), via: l.via });
      continue;
    }
    const u = { count: l.used.count, unit: l.used.unit };
    if (l.via === "model" && names.has(app(l.from))) add(measured, `${app(l.from)}|ai`, u);
    else if (l.via === "sharedDatabase" && names.has(app(l.from))) add(measured, `${app(l.from)}|db`, u);
    else if (l.via === "tools" && names.has(app(l.to))) add(measured, `${app(l.to)}|tools`, u);
    if (names.has(app(l.from)) && names.has(app(l.to)) && app(l.from) !== app(l.to)) links.push({ from: app(l.from), to: app(l.to), via: l.via, used: u });
  }
  const users = (k: Svc) => placed.filter((a) => a.uses.includes(k)).map((a) => a.name);
  const tokens = [...measured].filter(([k, u]) => k.endsWith("|ai") && u.unit === "tokens").reduce((s, [, u]) => s + u.count, 0);
  const toolCalls = [...measured].filter(([k]) => k.endsWith("|tools")).reduce((s, [, u]) => s + u.count, 0);
  const entries = [...knows.values()].reduce((s, v) => s + v, 0);
  const span = wiring ? { "1h": "last hour", "24h": "24 h", "7d": "7 days", "30d": "30 days" }[wiring.range] : "";
  const metric: Record<Svc, string> = {
    db: `${users("db").length} ${users("db").length === 1 ? "app" : "apps"}`,
    files: `${users("files").length} ${users("files").length === 1 ? "app" : "apps"}`,
    mail: `${users("mail").length} ${users("mail").length === 1 ? "app sends" : "apps send"}`,
    ai: tokens ? `${k(tokens)} tokens, ${span}` : `${users("ai").length} ${users("ai").length === 1 ? "app" : "apps"}`,
    know: `${k(entries)} ${entries === 1 ? "entry" : "entries"}`,
    tools: toolCalls ? `${k(toolCalls)} calls, ${span}` : `${users("tools").length} ${users("tools").length === 1 ? "app offers" : "apps offer"} them`,
  };
  const services: MSvc[] = SVCS.map(([key, title, sub], j) => {
    const x = FX + 20 + j * (SW + sg);
    return { key, title, sub, metric: metric[key], users: users(key), x, cx: x + SW / 2 };
  });
  const at = (k: Svc) => services.find((s) => s.key === k)!.cx;

  // The world: only what is there.
  const by = sy + SH + 108;
  const world: MWorld[] = [];
  const reach = boundary?.reach;
  const net = placed.filter((a) => a.out.includes("net")).map((a) => a.name);
  if (reach === "internet" || net.length)
    world.push({ key: "net", title: "Internet", sub: reach === "internet" ? "people and visitors" : "apps reach websites", x: 330, y: 58, apps: net, to: "gate" });
  const lan = placed.filter((a) => a.out.includes("lan")).map((a) => a.name);
  if (reach === "network" || lan.length) {
    const what = (boundary?.apps ?? []).flatMap((x) => x.devices ?? []).map((d) => d.purpose)[0];
    world.push({ key: "lan", title: "Company network", sub: what ?? "people come in from the office", x: 690, y: 58, apps: lan, to: "gate" });
  }
  const outside = (boundary?.models.providers ?? []).filter((p) => !p.inside && p.users.length);
  if (outside.length)
    world.push({ key: "prov", title: outside.length === 1 ? providerTitle(outside[0]!) : "AI providers", sub: outside.length === 1 ? "AI models" : outside.map(providerTitle).join(", "), x: at("ai"), y: by, apps: users("ai"), to: "ai", who: outside.map((p) => ({ title: providerTitle(p), logo: providerLogo(p) })) });
  const mail = boundary?.exits.find((e) => e.kind === "mail");
  if (mail) world.push({ key: "mx", title: "Mail world", sub: mail.host ? `by ${mail.host.split(".").slice(-2).join(".")}` : "our own server", x: at("mail"), y: by, apps: users("mail"), to: "mail", who: mail.host ? [{ title: mail.host, logo: [mail.service ?? "", ...hostLogo(mail.host)].filter(Boolean) }] : undefined });
  const backup = boundary?.exits.find((e) => e.kind === "backup");
  if (backup) world.push({ key: "bk", title: "Backups", sub: [backup.encrypted ? "encrypted" : "not encrypted", backup.region].filter(Boolean).join(", "), x: at("tools"), y: by, apps: [], to: "frame", who: backup.service || backup.host ? [{ title: backup.service ?? backup.host!, logo: [backup.service ?? "", ...(backup.host ? hostLogo(backup.host) : [])].filter(Boolean) }] : undefined });

  const people = boundary?.people.length ?? 0;
  const agents = new Set((wiring?.nodes ?? []).filter((x) => x.kind === "agent").map((x) => x.id)).size;
  return {
    apps: placed,
    services,
    world,
    links,
    measured,
    gate: { y: GY, web: placed.filter((a) => a.web).length, open: placed.filter((a) => a.web && !a.signIn).length, people, agents },
    frame: { x: FX, y: FY, w: FW, h: sy + SH + 20 - FY },
    rows: Array.from({ length: rows }, (_, r) => AY + r * ROW),
    sy,
    width: 1000,
    tall: false,
    height: world.some((w) => w.y === by) ? by + 40 : sy + SH + 40,
    problems: [...(wiring?.problems ?? []), ...(boundary?.problems ?? [])],
  };
}

/** The same map for a narrow screen: as wide as the screen is, in its pixels, and as many rows as that takes. */
export function tall(m: CellMap, width: number): CellMap {
  const W = Math.max(320, width), FX = 8, FW = W - 2 * FX, per = Math.max(3, Math.floor(FW / 84)), col = FW / per;
  const above = m.world.filter((w) => w.to === "gate"), below = m.world.filter((w) => w.to !== "gate").sort((a, b) => a.x - b.x);
  const fy = above.length ? 74 : 12, gy = fy + 58, ay = gy + 76, row = 96, rows = Math.max(1, Math.ceil(m.apps.length / per));
  const sy = ay + (rows - 1) * row + 134, end = sy + 92, by = end + 62, pitch = (FW - 12) / m.services.length;
  const services = m.services.map((s, j) => ({ ...s, x: FX + 6 + j * pitch, cx: FX + 6 + (j + 0.5) * pitch }));
  const spread = (i: number, n: number) => FX + (FW * (i + 0.5)) / n;
  return {
    ...m,
    apps: m.apps.map((a, i) => ({ ...a, x: FX + col * ((i % per) + 0.5), y: ay + Math.floor(i / per) * row })),
    services,
    world: [...above.map((w, i) => ({ ...w, x: spread(i, above.length), y: 34 })), ...below.map((w, i) => ({ ...w, x: spread(i, below.length), y: by }))],
    gate: { ...m.gate, y: gy },
    frame: { x: FX, y: fy, w: FW, h: end - fy },
    rows: Array.from({ length: rows }, (_, r) => ay + r * row),
    sy,
    width: W,
    height: below.length ? by + 56 : end + 12,
    tall: true,
  };
}

/**
 * The way of an app's line to a service in the tall map: out between two
 * columns, down beside the apps under it, then to the service. `lane` keeps
 * the lines of one gap apart.
 */
export function gutter(m: CellMap, a: { x: number; y: number }, px: number, lane: number): string {
  const last = m.rows[m.rows.length - 1]!, y1 = a.y + 50, y2 = m.sy - 2, f = (v: number) => v.toFixed(1);
  if (a.y === last) return `M${f(a.x)} ${y1} C${f(a.x)} ${y1 + 44} ${f(px)} ${y2 - 44} ${f(px)} ${y2}`;
  const per = m.apps.filter((x) => x.y === m.rows[0]).length, half = m.frame.w / per / 2;
  const right = px >= a.x ? a.x + half < m.frame.x + m.frame.w - 4 : a.x - half < m.frame.x + 4;
  const gx = a.x + (right ? half : -half) + (((lane * 5) % 7) - 3) * 2.6;
  return `M${f(a.x)} ${y1} C${f(a.x)} ${y1 + 16} ${f(gx)} ${y1 + 2} ${f(gx)} ${y1 + 40} V${last + 44} C${f(gx)} ${last + 88} ${f(px)} ${y2 - 40} ${f(px)} ${y2}`;
}

/** What is lit when something is picked: itself and what it is wired to. */
export function related(m: CellMap, sel: string): Set<string> {
  const s = new Set([sel]);
  const a = m.apps.find((x) => x.name === sel);
  if (a) {
    a.uses.forEach((k) => s.add(k));
    a.out.forEach((k) => s.add(k));
    if (a.signIn) s.add("login");
    for (const l of m.links) if (l.from === sel || l.to === sel) s.add(l.from).add(l.to);
  }
  const svc = m.services.find((x) => x.key === sel);
  if (svc) {
    svc.users.forEach((u) => s.add(u));
    m.world.filter((w) => w.to === sel).forEach((w) => s.add(w.key));
  }
  const w = m.world.find((x) => x.key === sel);
  if (w) {
    w.apps.forEach((u) => s.add(u));
    if (w.to !== "apps" && w.to !== "frame") s.add(w.to === "gate" ? "login" : w.to);
  }
  if (sel === "login") m.apps.filter((x) => x.signIn).forEach((x) => s.add(x.name));
  return s;
}
