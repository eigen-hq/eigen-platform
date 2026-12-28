// The knowledge as a living memory (E-468, E-584): one body, like a brain,
// in which each group (an app, what people shared, the guide) has its own
// region, as big as what it knows, linked groups side by side. Only the
// regions are laid out by force, so any number of entries places in a
// moment and always the same way. Pure: the canvas only draws what this
// computes.
import type { components } from "./api/schema";
import { bare } from "./guide.ts";

type Graph = components["schemas"]["ContextGraph"];
type Entry = Graph["entries"][number];

export type KKind = "hub" | "document" | "ticket" | "person" | "company" | "guide" | "note";
export type KNode = { id: string; label: string; kind: KKind; group: string };
export type KEdge = { a: string; b: string; kind: "app" | "ref" | "cross" };
export type P3 = { x: number; y: number; z: number };

/** The group an entry belongs to: its app, the guide, or what people shared. */
export const groupOf = (e: { app?: string; kind?: string }) => e.app || (e.kind === "guide" ? "/guide" : "/people");
export const hubId = (group: string) => `hub:${group}`;

/** The nodes and edges of the newest entries (at most cap), with a hub per group. */
export function graphOf(g: Graph, title: (group: string) => string, cap = 400): { nodes: KNode[]; edges: KEdge[] } {
  const shown: Entry[] = g.entries.filter((e) => e.kind !== "reference").slice(0, cap);
  const at = new Map(shown.map((e) => [e.id, e]));
  const groups = [...new Set(shown.map(groupOf))];
  const nodes: KNode[] = [
    ...groups.map((k) => ({ id: hubId(k), label: title(k), kind: "hub" as const, group: k })),
    ...shown.map((e) => ({ id: e.id, label: bare(e.title), kind: (e.kind ?? (e.app ? "document" : "note")) as KKind, group: groupOf(e) })),
  ];
  const edges: KEdge[] = [
    ...shown.map((e) => ({ a: e.id, b: hubId(groupOf(e)), kind: "app" as const })),
    ...g.links.flatMap((l) => {
      const x = at.get(l.from), y = at.get(l.to);
      return x && y ? [{ a: x.id, b: y.id, kind: groupOf(x) === groupOf(y) ? ("ref" as const) : ("cross" as const) }] : [];
    }),
  ];
  return { nodes, edges };
}

/** A seeded random number, so the same entries land in the same places. */
function rnd(seed: number) {
  let s = seed;
  return () => ((s = (s * 16807) % 2147483647), s / 2147483647);
}

/** How far the body reaches from its middle: long, a little flat, as deep as high. */
export const BODY: P3 = { x: 330, y: 215, z: 235 };

let last: { of: string; at: Map<string, P3> } | undefined;
/** Where each entry lies. Each change in the cell reads the knowledge again; it is laid out anew only when what is known changed. */
export function layout(nodes: KNode[], edges: KEdge[]): Map<string, P3> {
  const of = `${nodes.map((n) => n.id).join()}|${edges.map((e) => e.a + e.b).join()}`;
  if (last?.of !== of) last = { of, at: lay(nodes, edges) };
  return last.at;
}
/** Where every node sits: the groups' regions by force inside the body, the entries spread through their region. */
function lay(nodes: KNode[], edges: KEdge[]): Map<string, P3> {
  const R = rnd(7);
  const hubs = nodes.filter((n) => n.kind === "hub");
  const size = new Map<string, number>();
  for (const n of nodes) if (n.kind !== "hub") size.set(n.group, (size.get(n.group) ?? 0) + 1);
  const total = Math.max(1, nodes.length - hubs.length);
  // In units of the body: a region's radius by its share of everything known.
  const room = (g: string) => Math.max(0.24, 0.74 * Math.cbrt((size.get(g) ?? 0) / total));
  const groupOfNode = new Map(nodes.map((n) => [n.id, n.group]));
  // How strongly two groups are linked: the entries linked across them.
  const pull = new Map<string, number>();
  for (const e of edges) {
    if (e.kind !== "cross") continue;
    const k = [groupOfNode.get(e.a)!, groupOfNode.get(e.b)!].sort().join("\n");
    pull.set(k, (pull.get(k) ?? 0) + 1);
  }
  const H = hubs.map((h) => ({ g: h.group, r: room(h.group), x: (R() - 0.5) * 1.4, y: (R() - 0.5) * 1.4, z: (R() - 0.5) * 1.4 }));
  if (H.length === 1) Object.assign(H[0]!, { x: 0, y: 0, z: 0 });
  for (let it = 0; it < 260; it++) {
    const cool = 1 - it / 300;
    for (let i = 0; i < H.length; i++)
      for (let j = i + 1; j < H.length; j++) {
        const a = H[i]!, b = H[j]!;
        const dx = a.x - b.x, dy = a.y - b.y, dz = a.z - b.z, d = Math.hypot(dx, dy, dz) || 0.01;
        const want = (a.r + b.r) * 1.12, k = pull.get([a.g, b.g].sort().join("\n")) ?? 0;
        // Apart until their regions clear each other; linked groups pull back in.
        const f = (d < want ? (want - d) * 0.22 : -(d - want) * Math.min(0.05, 0.006 * k)) * cool;
        for (const [o, s] of [[a, 1], [b, -1]] as const) (o.x += (dx / d) * f * s), (o.y += (dy / d) * f * s), (o.z += (dz / d) * f * s);
      }
    // Inside the body.
    for (const n of H) {
      const d = Math.hypot(n.x, n.y, n.z), most = Math.max(0, 0.98 - n.r * 0.62);
      if (d > most) (n.x *= most / d), (n.y *= most / d), (n.z *= most / d);
    }
  }
  const at = new Map(H.map((h) => [h.g, h]));
  const place = (x: number, y: number, z: number): P3 => ({ x: x * BODY.x, y: y * BODY.y, z: z * BODY.z });
  const out = new Map<string, P3>();
  for (const h of hubs) out.set(h.id, place(at.get(h.group)!.x, at.get(h.group)!.y, at.get(h.group)!.z));
  for (const n of nodes) {
    if (n.kind === "hub") continue;
    const c = at.get(n.group)!, q = c.r * (0.3 + 0.75 * Math.cbrt(R())), u = R() * 2 - 1, a = R() * 6.2832, s = Math.sqrt(1 - u * u);
    let [x, y, z] = [c.x + Math.cos(a) * s * q, c.y + u * q, c.z + Math.sin(a) * s * q];
    const d = Math.hypot(x, y, z);
    if (d > 0.95) [x, y, z] = [(x * 0.95) / d, (y * 0.95) / d, (z * 0.95) / d];
    out.set(n.id, place(x, y, z));
  }
  return out;
}

/** The body breathes and a slow current moves through it: where a point is at a time. The shader in ds/viz/cloud.ts says the same. */
export function drifting(p: P3, t: number, much = 1): P3 {
  const b = 1 + 0.016 * Math.sin(t * 0.8) * much;
  return {
    x: p.x * b + (Math.sin(p.y * 0.013 + t * 0.42) * 7 + Math.sin(p.z * 0.019 - t * 0.31) * 5) * much,
    y: p.y * b + (Math.sin(p.z * 0.014 + t * 0.37 + 1.3) * 7 + Math.sin(p.x * 0.017 + t * 0.27) * 5) * much,
    z: p.z * b + (Math.sin(p.x * 0.011 - t * 0.33 + 2.1) * 7 + Math.sin(p.y * 0.018 + t * 0.29) * 4) * much,
  };
}

export type Cam = { yaw: number; pitch: number; dist: number; tx: number; ty: number; tz: number };

/** A point as the camera sees it: where on the canvas, how big (f), how far (z); null behind the camera. */
export function project(p: P3, cam: Cam, w: number, h: number): { x: number; y: number; f: number; z: number } | null {
  let x = p.x - cam.tx, y = p.y - cam.ty, z = p.z - cam.tz;
  const cy = Math.cos(cam.yaw), sy = Math.sin(cam.yaw);
  [x, z] = [x * cy - z * sy, x * sy + z * cy];
  const cp = Math.cos(cam.pitch), sp = Math.sin(cam.pitch);
  [y, z] = [y * cp - z * sp, y * sp + z * cp];
  const zz = z + cam.dist;
  if (zz < 30) return null;
  const f = (Math.min(w, 900) * 0.62) / zz;
  return { x: w / 2 + x * f, y: h / 2 + y * f, f, z: zz };
}

/** A node and the nodes one edge away. */
export function around(edges: KEdge[], id: string): Set<string> {
  const s = new Set([id]);
  for (const e of edges) {
    if (e.a === id) s.add(e.b);
    if (e.b === id) s.add(e.a);
  }
  return s;
}
