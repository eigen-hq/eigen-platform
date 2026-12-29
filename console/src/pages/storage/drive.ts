// A disk, solid and lit (E-1770), on the stage all our solid pictures share.
import { dice, fit, hand, loop, palette } from "../../ds/motion";
import { T, floor, glass, lacquer, metal, motes, outline, plate, seam, shine, solid, stage, type Stage } from "../../ds/viz/stage";
import { BLOCK, CASE, DEEP, FILL, GAP, PAD, RIM, RISE, TURN, lying, type Plan } from "./driveplan";

export type Drive = { a: number; b: number; plan: Plan; /** Each tile's own color, in their order. */ colors: string[]; bad: boolean; /** Nobody knows what is on it. */ dead: boolean; /** The app one looks at. */ hot: string };
const R = 18, UP = CASE - DEEP;

/** Draws it and keeps it alive; place lays what is written on an app onto it. */
export function drive(el: HTMLCanvasElement, get: () => Drive, place: (i: number, matrix: string, shown: number) => void, write: (of: "system" | "free", matrix: string, shown: number) => void) {
  const look = palette(), at = hand(el, el.parentElement!), dots = dice(7);
  let on: Stage | undefined, made = "", tray: T.Group, fill: T.Group | undefined, light: ReturnType<typeof motes> | undefined;
  let blocks: { mesh: T.Mesh; key: string; y: number; v: number; wait: number }[] = [], level = 0, turn = TURN;
  let seeds: number[][] = [];

  function build(d: Drive, c: ReturnType<typeof look>, first: boolean) {
    on?.dispose();
    const { a, b, plan: p } = d, W = a + 2 * RIM, H = b + 2 * RIM;
    on = stage(RISE, Math.max(W, 160) * 0.95, c.dark);
    tray = new T.Group();
    on.scene.add(tray);
    const body = metal(c.dark), wall = plate(-W / 2, -H / 2, W, H, R);
    tray.add(solid(plate(-W / 2, -H / 2, W, H, R), UP, 1, body));
    wall.holes.push(new T.Path(plate(-a / 2, -b / 2, a, b, R - RIM).getPoints(14).reverse()));
    const ring = solid(wall, CASE, 1.4, body), ground = solid(plate(-a / 2 - 1, -b / 2 - 1, a + 2, b + 2, R - RIM), 1, 0, floor(c.dark));
    ground.position.y = UP - 0.5;
    tray.add(ring, ground);
    blocks = [];
    fill = light = undefined;
    if (d.dead) return;
    const line = seam(plate(-W / 2, -H / 2, W, H, R), 1.1, c, d.bad);
    line.position.y = CASE * 0.42;
    tray.add(line, shine(W, H, R, c, d.bad));
    const x = -a / 2 + PAD, y = -b / 2 + PAD, h = b - 2 * PAD, { aw, ah } = p;
    fill = new T.Group();
    fill.position.set(x, UP + 0.5, 0);
    tray.add(fill);
    const open: [number, number][] = [[0, y], [p.level, y], [p.level, y + h], [0, y + h]];
    if (aw && ah < h - 1 && aw < p.level - 1) open.splice(0, 1, [0, y + ah + GAP], [aw + GAP, y + ah + GAP], [aw + GAP, y]);
    else if (aw && ah < h - 1) ((open[0] = [0, y + ah + GAP]), (open[1] = [p.level, y + ah + GAP]));
    else if (aw && aw < p.level - 1) ((open[0] = [aw + GAP, y]), (open[3] = [aw + GAP, y + h]));
    if (!(aw >= p.level - 1 && ah >= h - 1)) {
      const g = solid(outline(open, 8), FILL, 1.6, body);
      g.material = glass(g.geometry, 0, a, c);
      g.castShadow = false;
      fill.add(g);
      const n = Math.round((p.level * h) / 300);
      seeds = Array.from({ length: n }, (_, i) => [(i * 0.7548777) % 1, (i * 0.5698403) % 1, dots() * 40, 0.4 + dots()]).filter(([u, v]) => u! * p.level > aw + 12 || v! * h > ah + 12).filter(([u, v]) => u! * p.level > 96 || v! < 0.72) as number[][];
      if (seeds.length) {
        light = motes(seeds.length, c, 4.5 * Math.min(2, devicePixelRatio || 1));
        light.renderOrder = 2;
        fill.add(light);
      }
    }
    p.tiles.forEach((t, i) => {
      const inX = t.x > 1 ? GAP / 2 : 0, inY = t.y > 1 ? GAP / 2 : 0, w = t.w - inX - (t.x + t.w < aw - 1 ? GAP / 2 : 0), dp = t.h - inY - (t.y + t.h < ah - 1 ? GAP / 2 : 0);
      const [r, g, bl] = c.css(d.colors[i]!), k = Math.min(r, g, bl) > 220 ? 266 : 300, m = solid(plate(-w / 2, -dp / 2, w, dp, Math.min(9, Math.min(w, dp) * 0.24)), BLOCK, 2, lacquer(new T.Color().setRGB(r / k, g / k, bl / k, T.SRGBColorSpace)));
      // The largest stands in the front corner: the tiles' top is the front.
      m.position.set(x + t.x + inX + w / 2, UP + 0.5, b / 2 - PAD - (t.y + inY + dp / 2));
      tray.add(m);
      blocks.push({ mesh: m, key: t.key, y: first ? 60 : 0, v: 0, wait: first ? 0.25 + i * 0.05 : 0 });
    });
    if (first) level = 0;
  }

  const run = loop(el, (dt, t, live) => {
    const { w, h, dpr } = fit(el), c = look(), d = get();
    if (!w || !h) return;
    const key = [d.a, d.b, d.bad, d.dead, c.dark, c.ramp.join(), d.plan.level, d.plan.aw, d.colors.join(), d.plan.tiles.map((x) => [x.key, x.x, x.y, x.w, x.h])].join();
    let moved = false;
    if (key !== made) {
      build(d, c, !made && live);
      made = key;
      moved = true;
      if (!live) level = 1;
    }
    at.ease(dt);
    const lean = live ? (at.x / w - 0.5) * at.on * 0.12 : 0;
    if (Math.abs(TURN + lean - turn) > 1e-5) moved = true;
    turn = TURN + lean;
    tray.rotation.y = turn;
    if (level < 1) {
      level = Math.min(1, level + dt * 1.3);
      moved = true;
    }
    if (fill) fill.scale.x = Math.max(0.001, 1 - (1 - level) ** 3);
    // Everything stands so that the picture's middle is the tray's.
    const down = (CASE / 2) * Math.cos(RISE), cy = h / 2 + down + 6;
    tray.position.y = -(down + 6) / Math.cos(RISE);
    on!.scene.children.forEach((o) => o instanceof T.Mesh && (o.position.y = tray.position.y));
    const few = d.plan.tiles.map((x) => x.of);
    blocks.forEach((b, i) => {
      b.wait -= dt;
      const to = d.hot && (b.key === d.hot || few[i]?.includes(d.hot.slice(d.hot.indexOf(":") + 1))) ? 13 : 0;
      if (!live) b.y = to;
      else if (b.wait <= 0 && (Math.abs(b.y - to) > 0.02 || Math.abs(b.v) > 0.02)) {
        b.v += ((to - b.y) * 190 - b.v * 21) * dt;
        b.y += b.v * dt;
        moved = true;
      }
      const m = b.mesh;
      m.position.y = UP + 0.5 + Math.max(-1, b.y);
      m.visible = b.wait <= 0 || !live;
      place(i, lying(turn, m.position.x, m.position.y + BLOCK, m.position.z, w / 2, cy), m.visible ? Math.min(1, Math.max(0, 1.4 - b.y / 60)) : 0);
    });
    // What is written on the ground and on the glass, along its front or back edge.
    const used = d.plan.level, left = -d.a / 2 + PAD, back = -d.b / 2 + PAD;
    write("free", lying(turn, left + used + (d.plan.aw >= used - 1 && d.plan.ah > d.b / 2 ? BLOCK + 6 : 12), tray.position.y + UP + 1, back + 8, w / 2, h / 2), level);
    write("system", lying(turn, left + 12, tray.position.y + UP + FILL, back + 8, w / 2, h / 2), level);
    if (light) {
      const p = light.geometry.getAttribute("position") as T.BufferAttribute, wide = d.plan.level - 28, deep = d.b - 2 * PAD - 28;
      seeds.forEach(([u, v, s, k], i) => p.setXYZ(i, 14 + wide * u! + Math.sin(t * 0.31 * k! + s!) * 5, FILL + 0.6, deep / 2 - deep * v! + Math.cos(t * 0.27 * k! + s! * 2) * 5));
      p.needsUpdate = true;
    }
    on!.draw(el, w, h, dpr, moved);
  }, 24);
  return {
    kick: run.kick,
    stop() {
      run.stop();
      at.stop();
      on?.dispose();
    },
  };
}
