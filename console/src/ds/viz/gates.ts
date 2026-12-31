// The gates in the wall of the house, alive (E-587): the wall is a curtain
// of light. What a closed gate keeps out runs up against it and is thrown
// back; where a gate is open the curtain parts and it walks through; a
// limit squeezes a stream, so only so much of it gets through.
import { dice, drift, fit, hand, lights, lit, loop, palette, spark, spread } from "../motion";
import { icons, type IconName } from "@cell/ui/icons";
import { placeOf } from "../where";
import { critter } from "./critter";
import { drawFoe } from "./shield";
import { stamps, type Spark } from "./stamps";

export type Gate = {
  key: string;
  side: "in" | "out";
  way: "stop" | "narrow";
  on: boolean;
  /** It should be closed. */
  gap: boolean;
  /** Somebody else's list: drawn as outlines. */
  hollow?: boolean;
  /** How many stand at it. */
  n: number;
  /** How wide the stream is that gets through, of 34. */
  wide: number;
  icon: IconName;
};
// In the gate's own direction: s is below 0 before the wall and above it behind.
type Body = { s: number; y: number; vs: number; vy: number; home: number; seed: number; path?: Path2D; show: number };
type Grain = { s: number; v: number; sp: number; seed: number; back: number; size: number };
type Row = { cy: number; up: number; from: number; to: number; x0: number; wall: number; x1: number };

const FULL = 34, EDGE = 16;
/** How far before the wall somebody at height y stops: at the switch, or above and below it at the curtain. */
const face = (y: number) => Math.max(EDGE, 10 + Math.sqrt(Math.max(0, 28 * 28 - y * y)));

/** The canvas lies over the host; each gate's row carries data-gate, its wall data-wall with the switch in it, its two ways data-lane near and far. */
export function gates(el: HTMLCanvasElement, host: HTMLElement, get: () => Gate[]) {
  const ctx = el.getContext("2d")!, look = palette(), R = dice(31), at = hand(el, host), glow = lights(), dots = stamps(ctx);
  const bodies = new Map<string, Body[]>(), grains = new Map<string, Grain[]>(), bumps: { key: string; y: number; t: number; way: number }[] = [];
  const beads = Array.from({ length: 1600 }, () => ({ u: R(), v: spread(R), sp: 0.5 + R(), s: 2.2 + R() * R() * 3.4, seed: R() * 40 }));
  let rows = new Map<string, Row>(), warn: Spark | undefined, of: unknown;

  function measure() {
    const o = el.getBoundingClientRect();
    rows = new Map([...host.querySelectorAll<HTMLElement>("[data-gate]")].map((g) => {
      const b = g.getBoundingClientRect(), w = g.querySelector("[data-wall] > *")!.getBoundingClientRect(), [near, far] = ["near", "far"].map((k) => g.querySelector(`[data-lane="${k}"]`)!.getBoundingClientRect());
      const left = near!.left < far!.left, cy = w.top + w.height / 2, over = g.querySelector("[data-label]")!.getBoundingClientRect().bottom;
      // On a phone the name stands above the lane, and nobody runs over it.
      return [g.dataset.gate!, { cy: cy - o.top, up: over < cy ? Math.min(25, Math.max(6, cy - over - 10)) : 25, from: b.top - o.top, to: b.bottom - o.top, wall: w.left + w.width / 2 - o.left, x0: (left ? near!.left : near!.right) - o.left, x1: (left ? far!.right : far!.left) - o.left }];
    }));
  }
  const sized = new ResizeObserver(() => (measure(), run.kick()));

  const smooth = (x: number) => x * x * (3 - 2 * x), clamp = (x: number) => Math.max(0, Math.min(1, x));
  const run = loop(el, (dt, t, live) => {
    const { w, h, dpr } = fit(el), c = look(), list = get();
    if (!w || !rows.size) return;
    if (of !== c) {
      of = c;
      warn = spark(c.css("var(--warn)"));
    }
    const all = glow(c), tone = c.css("var(--warn)");
    at.ease(dt);
    for (let i = bumps.length - 1; i >= 0; i--) if ((bumps[i]!.t += dt) > 1.2) bumps.splice(i, 1);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    const mode = c.dark ? "lighter" : "source-over";
    // On a phone the gates are taller than the screen: only what is in view is drawn, with fewer lights. A still picture is drawn once, so whole.
    const from = live ? -placeOf(el).top - 30 : -Infinity, to = live ? from + innerHeight + 60 : Infinity, share = w < 480 ? 0.7 : 1;

    // The streams of what is only limited.
    ctx.globalCompositeOperation = mode;
    for (const g of list) {
      const r = rows.get(g.key);
      if (!r || g.way !== "narrow" || r.cy < from || r.cy > to) continue;
      const dir = Math.sign(r.wall - r.x0) || 1, near = Math.abs(r.wall - r.x0), far = Math.abs(r.x1 - r.wall), many = Math.round(Math.min(900, (near + far) * 1.05 * share));
      let gs = grains.get(g.key);
      if (!gs || gs.length !== many) grains.set(g.key, (gs = Array.from({ length: many }, () => ({ s: -near + R() * (near + far), v: R() * 2 - 1, sp: 0.75 + R() * 0.5, seed: R() * 40, back: 0, size: 2.6 + R() * R() * 3.6 }))));
      const half = (g.on ? g.wide : FULL) / 2, slim = half / (FULL / 2);
      for (const q of gs) {
        // Before the wall the stream is as wide as it comes; at it, as wide as the limit lets.
        const neck = smooth(clamp((q.s + 92) / 78)), room = q.s > -EDGE ? half : FULL / 2 + (half - FULL / 2) * neck;
        // Who does not fit turns back at the wall.
        const stays = g.on && q.seed % 1 > Math.max(0.3, slim * 1.1);
        if (live) {
          q.s += (q.back ? -q.back : 64 + 120 * (1 - slim) * neck) * q.sp * dt;
          if (stays && !q.back && q.s > -EDGE - 4) {
            q.back = 60 + R() * 50;
            if (R() < 0.12) bumps.push({ key: g.key, y: r.cy + q.v * FULL * 0.5, t: 0, way: dir * 0.4 });
          }
          if (q.back) q.back *= Math.exp(-dt * 0.9);
          if (q.s > far || (q.back && q.back < 16)) {
            q.s = -near;
            q.back = 0;
          }
        } else if (stays && q.s > -EDGE) continue;
        const wideAt = stays ? FULL / 2 * (0.75 + 0.35 * neck) : room, x = r.wall + q.s * dir, sway = drift(q.seed, q.s * 0.02, t) * 2.4;
        let y = r.cy + q.v * wideAt + sway * (1 - neck * 0.6);
        const my = y - at.y, mx = x - at.x, d = Math.hypot(mx, my) || 1;
        y += (my / d) * 16 * at.on * Math.max(0, 1 - d / 44) ** 2;
        const ends = Math.min(1, (q.s + near) / 40, (far - q.s) / 60) * (q.back ? clamp(q.back / 60) : 1);
        const alpha = clamp(ends * (q.s > 0 ? 0.95 : 0.72) * (0.75 + 0.25 * Math.sin(t * 2 + q.seed * 6)));
        const z = q.size * 1.7;
        dots.put(!g.on && g.gap ? warn! : lit(all, clamp(x / w * 0.9 + 0.05)), x, y, z, alpha);
      }
    }
    dots.flush(dpr);

    // The wall, one per side: a curtain of light that falls from the first gate to the last.
    for (const side of ["in", "out"] as const) {
      const own = list.filter((g) => g.side === side && rows.has(g.key));
      if (!own.length) continue;
      const top = rows.get(own[0]!.key)!.from, bottom = rows.get(own.at(-1)!.key)!.to, X = rows.get(own[0]!.key)!.wall, tall = bottom - top;
      const g = ctx.createLinearGradient(X - 26, 0, X + 26, 0), ink = c.ink.map(Math.round).join();
      g.addColorStop(0, `rgba(${ink},0)`);
      g.addColorStop(0.5, `rgba(${ink},${c.dark ? 0.16 : 0.09})`);
      g.addColorStop(1, `rgba(${ink},0)`);
      ctx.globalAlpha = 1;
      ctx.fillStyle = g;
      ctx.fillRect(X - 26, top, 52, tall);
      const many = Math.round(Math.min(beads.length, tall * 4.2) * share);
      for (let i = 0; i < many; i++) {
        const b = beads[i]!, y = top + ((b.u + (live ? t * b.sp * 26 : 0) / tall) % 1) * tall;
        if (y < from || y > to) continue;
        let x = X + b.v * 8, img = lit(all, clamp((y - top) / tall)), alpha = 0.9 * (0.7 + 0.3 * Math.sin(t * 2.4 + b.seed * 5));
        for (const q of own) {
          const r = rows.get(q.key)!, dy = (y - r.cy) / 27;
          if (q.on || Math.abs(dy) > 1.5) continue;
          // An open gate: the light goes around it.
          const f = Math.sqrt(Math.max(0, 1 - Math.min(1, Math.abs(dy)) ** 2));
          x += (b.v < 0 ? -1 : 1) * f * 36;
          if (q.gap && Math.abs(dy) < 1.2) img = warn!;
        }
        for (const q of bumps) {
          const r = rows.get(q.key);
          if (r && Math.abs(r.wall - X) < 2 && q.y >= top && q.y <= bottom) x += q.way * 13 * Math.exp(-(((y - q.y) / (9 + q.t * 60)) ** 2)) * Math.exp(-q.t * 4.2) * Math.cos(q.t * 17);
        }
        const mx = x - at.x, my = y - at.y, d = Math.hypot(mx, my) || 1;
        x += (mx / d) * 18 * at.on * Math.max(0, 1 - d / 46) ** 2;
        dots.put(img, x, y, b.s * 1.9, alpha * Math.min(1, (y - top) / 14 + 0.2, (bottom - y) / 14 + 0.2));
      }
      dots.flush(dpr);
    }

    // Who comes to the gates.
    ctx.globalCompositeOperation = "source-over";
    for (const g of list) {
      const r = rows.get(g.key);
      if (!r || g.way !== "stop") continue;
      const dir = Math.sign(r.wall - r.x0) || 1, near = Math.abs(r.wall - r.x0), far = Math.abs(r.x1 - r.wall), color = g.gap && !g.on ? tone : c.ink, size = 9;
      // As many as have room before the wall.
      const many = Math.min(g.n, Math.max(3, Math.floor(near / 16)));
      let bs = bodies.get(g.key);
      if (!bs || bs.length !== many) {
        const per = Math.max(1, Math.floor((near - 24) / 22));
        bodies.set(g.key, (bs = Array.from({ length: many }, (_, i) => ({ s: g.on ? -EDGE - 12 - (i % per) * 22 : -near + ((i + 0.5) / many) * (near + far), y: 0, vs: 0, vy: 0, home: (many > per ? (Math.floor(i / per) - 0.5) * 21 : 0) + (R() - 0.5) * (many > 7 ? 34 : 16), seed: R() * 40, path: g.side === "in" ? new Path2D(critter(`${g.key}${i}`, 0, 0, size)) : undefined, show: 1 }))));
        for (const b of bs) b.y = b.home;
      }
      for (const b of bs) {
        const x = r.wall + b.s * dir;
        if (live) {
          const mx = x - at.x, my = r.cy + b.y - at.y, d = Math.hypot(mx, my) || 1, f = at.on * Math.max(0, 1 - d / 56) ** 2;
          b.vy += (-(b.y - (g.on || Math.abs(b.s) > 70 ? b.home : b.home * 0.25)) * (g.on ? 14 : 34) + (my / d) * 1900 * f + drift(b.seed, b.s * 0.03, t * 2) * 60) * dt;
          b.vy *= Math.exp(-dt * 5);
          b.vs += (mx / d) * dir * 1900 * f * dt;
          if (g.on) {
            // It takes a run, each in its own time, hits the curtain and is thrown back.
            b.vs += (70 + 210 * Math.sin(t * (0.8 + (b.seed % 1) * 0.7) + b.seed * 9)) * dt;
            b.vs = Math.min(b.vs, 150);
            const stop = face(b.y);
            if (b.s > 0) (b.vs = -220), (b.s = Math.min(b.s, 20));
            else if (b.s > -stop && b.vs > 0) {
              if (b.s < 4 - stop) b.s = -stop;
              bumps.push({ key: g.key, y: r.cy + b.y, t: 0, way: dir * Math.min(1, b.vs / 110) });
              if (bumps.length > 24) bumps.shift();
              b.vs = -(70 + R() * R() * 230);
              b.vy += (R() - 0.5) * 160;
            }
            if (b.s < -near + 10) b.vs = Math.abs(b.vs) * 0.4;
          } else {
            const pace = 46 + (b.seed % 1) * 26;
            b.vs += (pace - b.vs) * Math.min(1, dt * 3);
            if (b.s > far - 6) (b.s = -near), (b.show = 0);
          }
          b.s = Math.max(-near, b.s + b.vs * dt);
          b.y = Math.max(-r.up, Math.min(25, b.y + b.vy * dt));
          b.show = Math.min(1, b.show + dt * 2.5);
        }
      }
      // They elbow each other, so a crowd stays a crowd of single ones.
      if (g.on)
        for (let n = live ? 2 : 12; n--; )
          for (let i = 0; i < bs.length; i++) {
            const p = bs[i]!;
            for (let j = i + 1; j < bs.length; j++) {
              const q = bs[j]!, ds = q.s - p.s, dy = q.y - p.y, d = Math.hypot(ds, dy) || 1, f = Math.max(0, 23 - d) / 2 / d;
              p.s -= ds * f;
              q.s += ds * f;
              p.y -= dy * f;
              q.y += dy * f;
            }
            p.y = Math.max(-r.up, Math.min(25, p.y));
            if (p.s < 0) p.s = Math.max(-near, Math.min(p.s, -face(p.y)));
          }
      for (const b of bs) {
        const X = r.wall + b.s * dir, Y = r.cy + b.y;
        ctx.globalAlpha = clamp(b.show * (g.on ? 1 : Math.min(1, (far - b.s) / 40, (Math.abs(b.s) - 24) / 16)) * (g.hollow && !g.on ? 0.6 : 1));
        ctx.save();
        ctx.translate(X, Y);
        if (b.path) {
          ctx.rotate(live ? Math.sin(t * 5 + b.seed * 7) * 0.16 + Math.max(-0.5, Math.min(0.5, b.vs / 500)) * dir : 0);
          drawFoe(ctx, b.path, color, b.s > 0 ? c.css("var(--bg-page)") : c.surface, size, g.hollow);
        } else {
          ctx.fillStyle = `rgb(${color.map(Math.round).join()})`;
          ctx.beginPath();
          ctx.arc(0, 0, 11, 0, 7);
          ctx.fill();
          ctx.fillStyle = `rgb(${c.css("var(--bg-page)").map(Math.round).join()})`;
          ctx.scale(13 / 256, 13 / 256);
          ctx.translate(-128, -128);
          ctx.fill(icon(g.icon));
        }
        ctx.restore();
      }
    }
    ctx.globalAlpha = 1;
  });
  const drawn = new Map<string, Path2D>();
  const icon = (k: IconName) => drawn.get(k) ?? (drawn.set(k, new Path2D(icons[k])), drawn.get(k)!);
  sized.observe(host);
  return {
    /** A gate changed: what stands at it starts from where it is, and the rows may have moved. */
    kick: () => (measure(), run.kick()),
    stop: () => (run.stop(), at.stop(), sized.disconnect()),
  };
}
