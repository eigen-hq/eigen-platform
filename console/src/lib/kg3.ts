// The knowledge as a space (E-468, E-552): each group (an app, what people
// shared, the guide) a hub, its entries on a shell around it, linked groups
// as neighbors. Only the hubs are laid out by force, so any number of
// entries places in a moment and always the same way. Pure: the canvas only
// draws what this computes.
import type { components } from "./api/schema";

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
    ...shown.map((e) => ({ id: e.id, label: e.title.replace(/^Guide: /, ""), kind: (e.kind ?? (e.app ? "document" : "note")) as KKind, group: groupOf(e) })),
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

/** Where every node sits: hubs by force (linked groups pull together), members on a shell around their hub. */
export function layout(nodes: KNode[], edges: KEdge[]): Map<string, P3> {
  const R = rnd(7);
  const hubs = nodes.filter((n) => n.kind === "hub");
  const size = new Map<string, number>();
  for (const n of nodes) if (n.kind !== "hub") size.set(n.group, (size.get(n.group) ?? 0) + 1);
  const shell = (g: string) => 60 + Math.sqrt(size.get(g) ?? 0) * 14;
  const groupOfNode = new Map(nodes.map((n) => [n.id, n.group]));
  // How strongly two groups are linked: the entries linked across them.
  const pull = new Map<string, number>();
  for (const e of edges) {
    if (e.kind !== "cross") continue;
    const [a, b] = [groupOfNode.get(e.a)!, groupOfNode.get(e.b)!].sort();
    pull.set(`${a}\n${b}`, (pull.get(`${a}\n${b}`) ?? 0) + 1);
  }
  const H = hubs.map((h) => ({ g: h.group, x: (R() - 0.5) * 400, y: (R() - 0.5) * 400, z: (R() - 0.5) * 400, vx: 0, vy: 0, vz: 0 }));
  for (let it = 0; it < 300; it++) {
    const cool = 1 - it / 350;
    for (let i = 0; i < H.length; i++)
      for (let j = i + 1; j < H.length; j++) {
        const a = H[i]!, b = H[j]!;
        const dx = a.x - b.x, dy = a.y - b.y, dz = a.z - b.z;
        const d = Math.sqrt(dx * dx + dy * dy + dz * dz) || 1;
        const want = shell(a.g) + shell(b.g) + 40;
        // Apart until their shells clear each other; linked groups pull back in.
        let f = d < want ? (want - d) * 0.05 : 0;
        const k = pull.get([a.g, b.g].sort().join("\n"));
        if (k) f -= (d - want) * Math.min(0.02, 0.004 * k);
        a.vx += (dx / d) * f; a.vy += (dy / d) * f; a.vz += (dz / d) * f;
        b.vx -= (dx / d) * f; b.vy -= (dy / d) * f; b.vz -= (dz / d) * f;
      }
    for (const n of H) {
      n.vx -= n.x * 0.004; n.vy -= n.y * 0.004; n.vz -= n.z * 0.004;
      n.x += n.vx * cool; n.y += n.vy * cool; n.z += n.vz * cool;
      n.vx *= 0.55; n.vy *= 0.55; n.vz *= 0.55;
    }
  }
  const out = new Map<string, P3>();
  const hubAt = new Map(H.map((h) => [h.g, h]));
  for (const h of hubs) out.set(h.id, { x: hubAt.get(h.group)!.x, y: hubAt.get(h.group)!.y, z: hubAt.get(h.group)!.z });
  // Members spread evenly on a sphere around their hub (a Fibonacci sphere).
  const seen = new Map<string, number>();
  const ga = Math.PI * (3 - Math.sqrt(5));
  for (const n of nodes) {
    if (n.kind === "hub") continue;
    const c = hubAt.get(n.group)!, total = size.get(n.group)!, i = seen.get(n.group) ?? 0;
    seen.set(n.group, i + 1);
    const y = 1 - ((i + 0.5) / total) * 2, r = Math.sqrt(1 - y * y), t = i * ga, s = shell(n.group) * (0.75 + 0.25 * R());
    out.set(n.id, { x: c.x + Math.cos(t) * r * s, y: c.y + y * s, z: c.z + Math.sin(t) * r * s });
  }
  return out;
}

/** The same space lying on its longest side, for a screen that is wider than high. */
export function lying(pos: Map<string, P3>): Map<string, P3> {
  const span = (k: "x" | "y" | "z") => Math.max(...[...pos.values()].map((p) => p[k])) - Math.min(...[...pos.values()].map((p) => p[k]));
  return pos.size && span("y") > span("x") ? new Map([...pos].map(([id, p]) => [id, { x: p.y, y: p.x, z: p.z }])) : pos;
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
