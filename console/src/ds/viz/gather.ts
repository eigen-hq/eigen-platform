// The light a page opens with (E-584): points gather into the sign of the
// page that comes, breathe while the cell answers, give way to the pointer
// and fly apart when the page is there.
import { along, dice, drift, fit, hand, loop, palette, spark } from "../motion";
import { stamps, type Spark } from "./stamps";

export type Sign = { d: string; /** The side of the square its path is drawn in. */ box: number };
type P = { x: number; y: number; vx: number; vy: number; /** Where in the sign, -0.5 to 0.5; a free one circles around it. */ u: number; v: number; free: boolean; s: number; k: number; seed: number };

/** Places evenly spread over the filled parts of a path. */
function places(sign: Sign): [number, number][] {
  const S = 120, el = document.createElement("canvas");
  el.width = el.height = S;
  const x = el.getContext("2d", { willReadFrequently: true })!;
  x.scale(S / sign.box, S / sign.box);
  x.fill(new Path2D(sign.d));
  const a = x.getImageData(0, 0, S, S).data, out: [number, number][] = [];
  for (let i = 0; i < S * S; i++) if (a[i * 4 + 3]! > 90) out.push([(i % S) / S - 0.5, Math.floor(i / S) / S - 0.5]);
  return out;
}

export function gather(el: HTMLCanvasElement, sign: Sign) {
  const ctx = el.getContext("2d")!, look = palette(true), at = hand(el), dots = stamps(ctx), R = dice(11);
  const spots = places(sign), n = el.clientWidth < 600 ? 620 : 1150;
  const ps: P[] = [];
  let sparks: Spark[] = [], of: unknown, gone = 0, age = 0;

  function born(w: number, h: number) {
    for (let i = 0; i < n; i++) {
      const free = i % 5 === 0, [u, v] = free ? [R(), R()] : (spots[Math.floor(R() * spots.length)] ?? [0, 0]);
      const a = R() * 6.283, far = 0.35 + R() * 0.65;
      ps.push({ x: w / 2 + Math.cos(a) * w * 0.5 * far, y: h / 2 + Math.sin(a) * h * 0.62 * far, vx: -Math.sin(a) * 260, vy: Math.cos(a) * 150, u: u + (R() - 0.5) * 0.008, v: v + (R() - 0.5) * 0.008, free, s: 2 + R() * R() * 5, k: 26 + R() * 46, seed: R() * 40 });
    }
  }

  const run = loop(el, (dt, t, live) => {
    const { w, h, dpr } = fit(el), c = look();
    if (!w) return;
    if (!ps.length) born(w, h);
    if (of !== c) {
      of = c;
      sparks = Array.from({ length: 24 }, (_, i) => spark(along(c.ramp, i / 23)));
    }
    at.ease(dt);
    age += dt;
    const side = Math.min(h * 0.62, w * 0.6, 250), cx = w / 2, cy = h / 2;
    // A beat that runs through the sign from its middle, every two seconds.
    const beat = (age * 0.62) % 1.25;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
    for (const p of ps) {
      const r = Math.hypot(p.u, p.v), hit = p.free ? 0 : Math.exp(-(((r * 1.5 - beat) / 0.1) ** 2));
      let tx: number, ty: number;
      if (p.free) {
        // Around the sign on their own slow ways, some near, some far.
        const a = p.seed * 6.283 + t * (0.16 + p.u * 0.34), q = side * (0.66 + p.v * 1.15);
        tx = cx + Math.cos(a) * q * 1.5;
        ty = cy + Math.sin(a * 1.0 + p.seed) * q * 0.62;
      } else {
        const sway = side * 0.016;
        tx = cx + p.u * side * (1 + hit * 0.13) + drift(p.v * 7, p.u * 5, t * 1.4) * sway;
        ty = cy + p.v * side * (1 + hit * 0.13) + drift(p.u * 6 + 3, p.v * 7, t * 1.25) * sway;
      }
      if (!live) [p.x, p.y] = [tx, ty];
      else if (gone) {
        p.vy -= 60 * dt;
      } else {
        const k = p.free ? 5 : p.k * Math.min(1, age * 1.6), damp = Math.exp(-dt * (p.free ? 2.4 : 7.5));
        p.vx = (p.vx + (tx - p.x) * k * dt) * damp;
        p.vy = (p.vy + (ty - p.y) * k * dt) * damp;
        // The pointer parts them, and what it drags along swirls.
        const dx = p.x - at.x, dy = p.y - at.y, d = Math.hypot(dx, dy) || 1, f = at.on * Math.max(0, 1 - d / 95) ** 2;
        p.vx += ((dx / d) * 2600 + at.vx * 3.2) * f * dt;
        p.vy += ((dy / d) * 2600 + at.vy * 3.2) * f * dt;
      }
      p.x += p.vx * dt;
      p.y += p.vy * dt;
      const tw = 0.72 + 0.28 * Math.sin(t * 2.1 + p.seed * 5), fade = gone ? Math.max(0, 1 - (age - gone) / 0.5) : 1;
      const z = p.s * (1 + hit * 0.6) * 2.1, i = Math.floor(Math.max(0, Math.min(0.999, (p.x - cx) / (side * 1.5) + 0.5 + drift(p.y * 0.01, p.x * 0.008, t * 0.5) * 0.14)) * 24);
      dots.put(sparks[i]!, p.x, p.y, z, ((p.free ? 0.4 : 0.85) * tw + hit * 0.5) * fade * (c.dark ? 1 : 0.9));
    }
    dots.flush(dpr);
  });
  return {
    /** The page is there: they fly on, out of its way. */
    release() {
      gone = age;
      const w = el.clientWidth, h = el.clientHeight;
      for (const p of ps) {
        const dx = p.x - w / 2, dy = p.y - h / 2, d = Math.hypot(dx, dy) || 1, v = 320 + R() * 760;
        p.vx += (dx / d) * v + (R() - 0.5) * 160;
        p.vy += (dy / d) * v * 0.8 + (R() - 0.5) * 160;
      }
    },
    stop() {
      run.stop();
      at.stop();
    },
  };
}
