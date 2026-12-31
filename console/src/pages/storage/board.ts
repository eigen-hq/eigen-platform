// A server one can look into (E-1821), on the stage all our solid pictures share.
import type { Look, Part, Set } from "../../ds/viz/diorama";
import { slab } from "../../ds/viz/parts";
import { dashes, glass, metal, plate, shade, solid, T } from "../../ds/viz/stage";
import { CASE, type Block, type Inside } from "./boardplan";

export type Board = { inside: Inside; /** It does not answer: only its outline stands there. */ dead?: boolean; /** Switched off, to see what would happen. */ off?: boolean };

export function build({ inside: p, dead, off }: Board, c: Look): Set {
  const all = new T.Group(), { a, b } = p, set = (parts: Part[], fill?: (k: number) => void): Set => ({ all, parts, reach: Math.max(a, 160) * 0.95, mid: CASE * 0.7, fill });
  if (dead) return all.add(dashes(plate(-a / 2, -b / 2, a, b, Math.min(22, b * 0.2)), 0.9, c.css("var(--mute)"))), set([]);
  const warn = c.css("var(--warn)"), tight = !off && (p.tight.cpu || p.tight.memory || p.tight.disk), up = CASE - 2.4;
  all.add(slab(a, b, CASE, c, off ? c.css("var(--hl3)") : tight && p.tight.disk ? warn : undefined));
  const body = metal(c.dark), idle = new T.MeshPhysicalMaterial({ color: c.dark ? 0x25282e : 0x9aa1ae, roughness: 0.5, metalness: 0.3, clearcoat: 0.6, clearcoatRoughness: 0.3 });
  const fills: ((k: number) => void)[] = [];
  /** The light in a part, colored by where it stands in the case, or orange where little is left. */
  const lit = (g: T.BufferGeometry, x: number, short: boolean) => {
    const m = glass(g, -a / 2 - x, a, c);
    if (short) {
      const t = new T.Color().setRGB(warn[0] / 255, warn[1] / 255, warn[2] / 255, T.SRGBColorSpace);
      Object.assign(m, { map: null, emissiveMap: null, color: t.clone().multiplyScalar(0.82), emissive: t });
    }
    m.emissiveIntensity *= 1.4;
    return m;
  };
  const part = (key: string, x: number, z: number, high: number, at: number): Part => {
    const g = new T.Group();
    g.position.set(x, up, z);
    all.add(g);
    return { key, body: g, up: high, at };
  };
  // Cores and sticks are put in one after the other.
  const plugged: Part[] = [];
  const plug = (key: string, into: Part, at: number) => {
    const g = new T.Group();
    into.body.add(g);
    plugged.push({ key, body: g, base: true, at });
    return g;
  };
  const under = (at: T.Object3D, o: Block, x: number, z: number, soft = 5) => {
    const s = shade(o.w, o.d, 5, soft, c.dark ? 0.6 : 0.34);
    s.position.set(o.x - x + 3, 0.3, o.z - z + 2);
    at.add(s);
  };

  // The processor: a carrier of metal, on it a block for each core.
  const cpu = part("cpu", p.chip.x, p.chip.z, 12, 0.15);
  under(cpu.body, p.chip, p.chip.x, p.chip.z);
  cpu.body.add(solid(plate(-p.chip.w / 2, -p.chip.d / 2, p.chip.w, p.chip.d, 6), 5, 1, body));
  for (const [i, o] of p.cores.entries()) {
    const core = plug(`core/${i}`, cpu, 0.35 + i * Math.min(0.04, 0.4 / p.cores.length));
    const x = o.x - p.chip.x, z = o.z - p.chip.z, r = Math.min(3.5, o.w * 0.2), on = !off && o.lit > 0.04, w = on && o.lit < 1 ? Math.max(3, o.w * o.lit) : o.w;
    if (!on || o.lit < 1) {
      const block = solid(plate(-o.w / 2 + 0.1, -o.d / 2 + 0.1, o.w - 0.2, o.d - 0.2, r), 6, 0.8, idle);
      block.position.set(x, 4.6, z);
      core.add(block);
    }
    if (!on) continue;
    const l = solid(plate(-o.w / 2, -o.d / 2, w, o.d, o.lit < 1 ? [r, 0.8, 0.8, r] : r), o.lit < 1 ? 6.2 : 7, 0.8, body);
    l.material = lit(l.geometry, o.x, p.tight.cpu);
    l.position.set(x, 4.6, z);
    core.add(l);
    fills.push((k) => (l.scale.y = Math.max(0.01, k)));
  }

  // The memory: sticks on their edge, lit one after the other.
  const mid = (p.sticks[0]!.x + p.sticks.at(-1)!.x) / 2, z = p.sticks[0]!.z, memory = part("memory", mid, z, 30, 0.3);
  for (const [i, o] of p.sticks.entries()) {
    const slot = plug(`stick/${i}`, memory, 0.5 + i * Math.min(0.05, 0.4 / p.sticks.length));
    under(memory.body, o, mid, z, 3);
    const foot = solid(plate(-o.w / 2 - 1, -o.d / 2, o.w + 2, o.d, 1.5), 4, 0.6, body), on = !off && o.lit > 0.04;
    foot.position.x = o.x - mid;
    memory.body.add(foot);
    const stick = (d: number, m?: T.Material) => {
      const s = solid(plate(-o.w / 2, -o.d / 2, o.w, d, Math.min(1.6, o.w / 3)), 24, 0.8, m ?? body);
      if (!m) s.material = lit(s.geometry, o.x, p.tight.memory);
      s.position.set(o.x - mid, 3, 0);
      slot.add(s);
      return s;
    };
    if (!on || o.lit < 1) stick(o.d, idle).scale.set(0.96, 0.98, 1);
    if (on) {
      const s = stick(o.lit < 1 ? Math.max(4, o.d * o.lit) : o.d);
      fills.push((k) => (s.scale.y = Math.max(0.01, k)));
    }
  }

  // The disk: the one of the Storage page, small.
  const o = p.disk, disk = part("disk", o.x, o.z, 11, 0.45), R = Math.min(7, o.d * 0.2), wall = plate(-o.w / 2, -o.d / 2, o.w, o.d, R);
  under(disk.body, o, o.x, o.z);
  disk.body.add(solid(plate(-o.w / 2, -o.d / 2, o.w, o.d, R), 5, 0.8, body));
  wall.holes.push(new T.Path(plate(-o.w / 2 + 3, -o.d / 2 + 3, o.w - 6, o.d - 6, R - 2.5).getPoints(12).reverse()));
  disk.body.add(solid(wall, 11, 1, body));
  const well = new T.Mesh(new T.PlaneGeometry(o.w - 5, o.d - 5), new T.MeshPhysicalMaterial({ color: c.dark ? 0x0d0e10 : 0xb3b8c2, roughness: 0.55 }));
  well.rotation.x = -Math.PI / 2;
  well.position.y = 5.2;
  well.receiveShadow = true;
  disk.body.add(well);
  if (!off && o.lit > 0) {
    const w = o.w - 8, h = o.d - 8, len = Math.max(4, w * o.lit), r = Math.max(1, R - 4), l = solid(plate(0, -h / 2, len, h, [r, o.lit > 0.97 ? r : 1.5, o.lit > 0.97 ? r : 1.5, r]), 5.4, 0.7, body);
    l.material = lit(l.geometry, o.x - w / 2, p.tight.disk);
    l.position.set(-w / 2, 5.2, 0);
    disk.body.add(l);
    fills.push((k) => (l.scale.x = Math.max(0.01, k)));
  }
  return set([cpu, memory, disk, ...plugged], (k) => fills.forEach((f) => f(k)));
}
