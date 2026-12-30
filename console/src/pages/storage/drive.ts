// A disk, solid and lit (E-1770), on the stage all our solid pictures share.
import { fit, hand, loop, palette } from "../../ds/motion";
import { T, dashes, floor, glass, lacquer, metal, nimble, plate, ready, seam, shade, shine, solid, stage, type Stage } from "../../ds/viz/stage";
import { BLOCK, CASE, DEEP, GAP, PAD, RIM, RISE, TURN, lying, type Plan } from "./driveplan";

export type Drive = { a: number; b: number; plan: Plan; /** Each tile's own color, in their order. */ colors: string[]; /** Little room is left. */ short: boolean; /** Nobody knows what is on it. */ dead: boolean; /** The app one looks at. */ hot: string };
const UP = CASE - DEEP;

/** Draws it and keeps it alive; place lays what is written on a part onto it: the apps in their order, the system as -1. */
export function drive(el: HTMLCanvasElement, get: () => Drive, place: (i: number, matrix: string, shown: number) => void) {
  ready();
  const look = palette(), at = hand(el, el.parentElement!);
  let on: Stage | undefined, made = "", tray: T.Group, fill: T.Group | undefined;
  let blocks: { mesh: T.Mesh; key: string; y: number; v: number; wait: number }[] = [], level = 0, turn = TURN;

  function build(d: Drive, c: ReturnType<typeof look>, first: boolean) {
    on?.dispose();
    const { a, b, plan: p } = d, W = a + 2 * RIM, H = b + 2 * RIM, R = Math.min(18, H * 0.2), inner = Math.max(2, R - RIM);
    on = stage(RISE, Math.max(W, 160) * 0.95, c.dark);
    tray = new T.Group();
    on.scene.add(tray);
    blocks = [];
    fill = undefined;
    if (d.dead) return void tray.add(dashes(plate(-W / 2, -H / 2, W, H, R), 0.9, c.css("var(--mute)")));
    const body = metal(c.dark), wall = plate(-W / 2, -H / 2, W, H, R);
    tray.add(solid(plate(-W / 2, -H / 2, W, H, R), UP, 1, body));
    wall.holes.push(new T.Path(plate(-a / 2, -b / 2, a, b, inner).getPoints(14).reverse()));
    const ring = solid(wall, CASE, 1.4, body), ground = solid(plate(-a / 2 - 1, -b / 2 - 1, a + 2, b + 2, inner), 1, 0, floor(c.dark));
    ground.position.y = UP - 0.5;
    const line = seam(plate(-W / 2, -H / 2, W, H, R), 1.1, c, d.short ? c.css("var(--warn)") : undefined);
    line.position.y = CASE * 0.42;
    tray.add(ring, ground, line);
    const under = shade(W, H, R, 11, c.dark ? 0.55 : 0.3), inside = shade(p.level + 2, b, 6, 4, c.dark ? 0.6 : 0.34);
    under.position.set(CASE * 0.3, 0.2, CASE * 0.16);
    inside.position.set(-a / 2 + PAD + p.level / 2 + 2, UP + 0.6, 1);
    tray.add(under);
    if (p.level) tray.add(inside);
    if (!d.short) tray.add(shine(W, H, R, c));
    // Each part is square to its neighbor and round where the case is.
    const x = -a / 2 + PAD, h = b - 2 * PAD, corner = Math.max(inner - PAD, 2), full = p.level > a - 2 * PAD - corner;
    fill = new T.Group();
    fill.position.set(x, UP + 0.5, 0);
    tray.add(fill);
    const own = p.own - (p.tiles.length ? GAP / 2 : 0);
    if (own > 3) {
      const g = solid(plate(0, -h / 2, own, h, [corner, p.tiles.length || !full ? 2.5 : corner, p.tiles.length || !full ? 2.5 : corner, corner]), BLOCK, 0.9, body);
      g.material = glass(g.geometry, 0, a, c);
      fill.add(g);
    }
    p.tiles.forEach((t, i) => {
      const inX = t.x > 1 ? GAP / 2 : 0, inY = t.y > 1 ? GAP / 2 : 0, w = t.w - inX - (t.x + t.w < p.level - 1 ? GAP / 2 : 0), dp = t.h - inY - (t.y + t.h < h - 1 ? GAP / 2 : 0);
      const [r, g, bl] = c.css(d.colors[i]!), k = Math.min(r, g, bl) > 220 ? 262 : 300, m = solid(plate(-w / 2, -dp / 2, w, dp, [[t.x < 1, t.y < 1], [full && t.x + t.w > p.level - 1, t.y < 1], [full && t.x + t.w > p.level - 1, t.y + t.h > h - 1], [t.x < 1, t.y + t.h > h - 1]].map((q) => (q.every(Boolean) ? corner : 2.5))), BLOCK, 0.9, lacquer(new T.Color().setRGB(r / k, g / k, bl / k, T.SRGBColorSpace)));
      // The largest stands at the front: the tiles' top is the front.
      m.position.set(x + t.x + inX + w / 2, UP + 0.5, h / 2 - (t.y + inY + dp / 2));
      tray.add(m);
      blocks.push({ mesh: m, key: t.key, y: first ? 60 : 0, v: 0, wait: first ? 0.45 + i * 0.06 : 0 });
    });
    if (first) level = 0;
  }

  let stood = "";
  const run = loop(el, (dt, _t, moving) => {
    const live = moving && nimble();
    const { w, h, dpr } = fit(el), c = look(), d = get();
    if (!w || !h) return;
    const key = [d.a, d.b, d.short, d.dead, c.dark, c.ramp.join(), d.plan.level, d.plan.own, d.colors.join(), d.plan.tiles.map((x) => [x.key, x.x, x.y, x.w, x.h])].join();
    let moved = false;
    if (key !== made) {
      build(d, c, !made && live);
      made = key;
      moved = true;
    }
    if (!live) level = 1;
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
    const few = d.plan.tiles.map((x) => x.of);
    blocks.forEach((b, i) => {
      b.wait -= dt;
      const to = d.hot && (b.key === d.hot || few[i]?.includes(d.hot)) ? 13 : 0;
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
    place(-1, lying(turn, -d.a / 2 + PAD + d.plan.own / 2, tray.position.y + UP + 0.5 + BLOCK, 0, w / 2, h / 2), level);
    // Where nothing runs, what one looks at still jumps to its place.
    const stands = `${live} ${d.hot}`;
    on!.draw(el, w, h, dpr, moved || stands !== stood);
    stood = stands;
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
