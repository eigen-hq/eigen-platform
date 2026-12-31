// The layers of protection as shells of light around the house (E-587), the
// outermost first. Each streams along its arc; one that is not complete has
// a tear its light leaks out of. Who was caught flies at the outer shell,
// and the blow runs through it.
import { theme } from "@cell/ui/theme";
import { along, dice, drift, fit, hand, lights, lit, loop, palette, spark, spread } from "../motion";
import { critter } from "./critter";
import { stamps, type Spark } from "./stamps";

export type State = { shells: { done: boolean; tone: "ok" | "warn" | "bad" }[]; /** The shell that is looked at. */ on: number; caught: number; /** How much taller than round the shells stand, where there is room above them. */ tall?: number };
export type Frame = { /** The drawing's own size; the canvas is wider by pad CSS pixels on every side. */ w: number; h: number; out: number; in: number; base: number; pad: number; /** How thick a shell is, and how many points it has per unit of its radius. */ thick: number; dense: number; small?: boolean };
type P = { i: number; a: number; v: number; s: number; seed: number; dx: number; dy: number; vx: number; vy: number };
type Pen = CanvasRenderingContext2D | OffscreenCanvasRenderingContext2D;
type Foe = { a: number; r: number; v: number; turn: number; spin: number; path: Path2D; out: number };

const RINGS = 14;
export const radius = (o: Frame, i: number, n: number) => o.out - (i * (o.out - o.in)) / Math.max(1, n - 1);
/** Where an open shell has its tear, as a part of its half circle: left and right in turn, beside the labels. */
function tear(r: number, i: number) {
  const deg = r > 190 ? ((Math.acos(180 / r) * 180) / Math.PI) * 0.8 : 24;
  return { at: (i % 2 ? deg : 180 - deg) / 180, half: 9 / r + 0.012 };
}

export function shield(el: HTMLCanvasElement, get: () => State, o: Frame) {
  const ctx = el.getContext("2d")!, look = palette(), R = dice(23), at = hand(el, el.parentElement!), glow = lights(), dots = stamps(ctx);
  const ps: P[] = [], foes: Foe[] = [], blows: { a: number; t: number }[] = [];
  const tints = new Map<string, CanvasGradient>();
  const glass = new OffscreenCanvas(1, 1);
  let glassed = "", by: unknown, made = -1, next = 0.6, reds: Record<string, Spark> = {}, of: unknown;

  function born(n: number) {
    made = n;
    ps.length = 0;
    for (let i = 0; i < n; i++) {
      const many = Math.round(radius(o, i, n) * o.dense);
      for (let j = 0; j < many; j++) ps.push({ i, a: (j + R()) / many, v: spread(R), s: 0.75 + R() * R() * 1.6, seed: R() * 40, dx: (R() - 0.5) * 60, dy: -R() * 60, vx: 0, vy: 0 });
    }
  }
  const run = loop(el, (dt, t, live) => {
    const { w, h, dpr } = fit(el), c = look(), st = get(), n = st.shells.length, k = (w - o.pad * 2) / o.w;
    if (k <= 0) return;
    if (made !== n) born(n);
    if (of !== c) {
      of = c;
      reds = { warn: spark(c.css("var(--warn)")), bad: spark(c.bad) };
    }
    const all = glow(c), X = o.pad + (o.w / 2) * k, V = st.tall ?? 1, Y = h - o.pad - (o.h - o.base) * k, rim = o.out * k;
    at.ease(dt);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);

    const shells = st.shells.map((s, i) => ({ ...s, r: radius(o, i, n), ...tear(radius(o, i, n), i), on: i === st.on }));
    // Each shell is glass: a glow on its inside that fades toward the house,
    // and a soft edge, open where the shell is.
    const tint = (key: string, r: number, al: (a: number) => number) => {
      key = [key, r, X, Y, c.dark, theme.level].join();
      const kept = tints.get(key);
      if (kept) return kept;
      const g = ctx.createLinearGradient(X - r, 0, X + r, 0);
      for (let i = 0; i <= 24; i++) g.addColorStop(i / 24, `rgba(${(theme.level ? along(c.ramp, 0.1 + (i / 24) * 0.8) : c.ink).map(Math.round).join()},${al(Math.acos(1 - i / 12) / Math.PI)})`);
      if (tints.size > 99) tints.clear();
      tints.set(key, g);
      return g;
    };
    const dent = (a: number) => blows.reduce((n, b) => n + 15 * Math.exp(-(((Math.abs(a - b.a) - b.t * 0.16) / 0.022) ** 2)) * Math.exp(-b.t * 2.6), 0);
    const shelled = (ctx: Pen, of: typeof shells) => {
      for (const s of of) {
        const r = s.r * k, more = s.on ? 2.6 : 1, deep = (o.small ? 5 : 20) * k * (s.on ? 2.2 : 1);
        ctx.lineCap = "round";
        for (const [from, to] of s.done ? [[0, 1]] : [[0, s.at - s.half], [s.at + s.half, 1]].filter(([a, b]) => b! > a!)) {
          // The glow runs out toward a tear instead of ending in an edge.
          const ends = (a: number) => Math.min(1, from ? Math.max(0, a - from) / 0.14 : 1, to! < 1 ? Math.max(0, to! - a) / 0.14 : 1);
          const edge = tint("", r, () => 1), inner = tint(`${from},${to}`, r, ends);
          const arc = (q: number, wide: number, al: number, paint = edge) => {
            ctx.beginPath();
            if (s === shells[0] && blows.length)
              for (let a = from!; a <= to!; a += 0.006) ctx.lineTo(X - (q - dent(a)) * Math.cos(Math.PI * a), Y - (q - dent(a)) * V * Math.sin(Math.PI * a));
            else ctx.ellipse(X, Y, q, q * V, 0, Math.PI * (1 + from!), Math.PI * (1 + to!));
            ctx.lineWidth = wide;
            ctx.globalAlpha = Math.min(1, al);
            ctx.strokeStyle = paint;
            ctx.stroke();
          };
          ctx.lineCap = "butt";
          for (let d = 0; d < RINGS; d++) arc(r - (d + 0.5) * (deep / RINGS), deep / RINGS + 0.4, (c.dark ? 0.1 : 0.2) * more * (1 - d / RINGS) ** 2, inner);
          ctx.lineCap = "round";
          if (!o.small) arc(r, 9, (c.dark ? 0.09 : 0.1) * more);
          arc(r, o.small ? 1.6 : c.dark ? 2 : 3.5, (c.dark ? 0.42 : 0.85) * Math.min(1.9, more));
          ctx.globalAlpha = 1;
        }
      }
    };
    // They stand still but for the outermost while somebody hits it: drawn once, then only laid on.
    const hit = !!blows.length, calm = hit ? shells.slice(1) : shells, now = JSON.stringify([w, h, dpr, V, theme.level, calm]);
    if (now !== glassed || by !== c) {
      [glassed, by] = [now, c];
      [glass.width, glass.height] = [el.width, el.height];
      const pen = glass.getContext("2d")!;
      pen.setTransform(dpr, 0, 0, dpr, 0, 0);
      shelled(pen, calm);
    }
    if (hit) shelled(ctx, shells.slice(0, 1));
    ctx.globalAlpha = 1;
    ctx.drawImage(glass, 0, 0, glass.width / dpr, glass.height / dpr);

    for (let i = blows.length - 1; i >= 0; i--) if ((blows[i]!.t += dt) > 1.6) blows.splice(i, 1);
    ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
    for (const p of ps) {
      const s = shells[p.i]!, way = p.i % 2 ? -1 : 1;
      const a = (((p.a + (way * t * (live ? 5.5 : 0) * (0.7 + (p.seed % 1) * 0.6)) / (s.r * Math.PI)) % 1) + 1) % 1;
      // A light that runs along the shell, and its ends that fade into the ground.
      let alpha = (s.done ? 0.95 : 0.8) * (0.66 + 0.34 * Math.sin(a * 9 * way - t * 1.1 + p.i * 2)) * Math.min(1, Math.min(a, 1 - a) * 22 + 0.25);
      let r = s.r * k + p.v * o.thick * (c.dark ? 1 : 0.55) * (s.on ? 1.5 : 1) * (0.8 + 0.4 * Math.sin(a * 14 + t * 0.6 + p.i)), img = lit(all, a * 0.8 + 0.1 + drift(a * 3, p.i, t * 0.3) * 0.1);
      if (s.on) alpha = Math.min(1, alpha * 1.5 + 0.15);
      if (!s.done) {
        const d = Math.abs(a - s.at) / s.half;
        if (d < 1) {
          // In the tear: hardly any light, and what is there drifts off.
          if (p.seed % 1 > 0.3) continue;
          const f = (t * 0.35 + p.seed) % 1;
          r -= f * f * 34 * k * (o.small ? 0.2 : 1);
          alpha = (1 - f) * 0.9;
          img = reds[s.tone] ?? img;
        } else if (d < 2.6) {
          const f = 1 - (d - 1) / 1.6;
          r += p.v * f * f * o.thick * 1.3;
          alpha = Math.max(alpha, f);
          if (p.seed % 1 < f * 1.4) img = reds[s.tone] ?? img;
        }
      }
      const th = Math.PI * (1 - a);
      if (p.i === 0 && blows.length) r -= dent(a);
      const x = X + r * Math.cos(th), y = Y - r * V * Math.sin(th);
      if (live) {
        const mx = x + p.dx - at.x, my = y + p.dy - at.y, d = Math.hypot(mx, my) || 1, f = o.small ? 0 : at.on * Math.max(0, 1 - d / 46) ** 2, damp = Math.exp(-dt * 6);
        p.vx = (p.vx - p.dx * 46 * dt + ((mx / d) * 1500 + at.vx * 2) * f * dt) * damp;
        p.vy = (p.vy - p.dy * 46 * dt + ((my / d) * 1500 + at.vy * 2) * f * dt) * damp;
        p.dx += p.vx * dt;
        p.dy += p.vy * dt;
      } else p.dx = p.dy = 0;
      const z = p.s * (o.small ? 3.2 : 4.6);
      dots.put(img, x + p.dx, y + p.dy, z, alpha * (c.dark ? 1 : 1.15));
    }
    dots.flush(dpr);

    // Who was caught: as many at once as were really there, six at most.
    ctx.globalCompositeOperation = "source-over";
    if (!o.small && st.caught) {
      if (!live) {
        foes.length = 0;
        for (let i = 0; i < Math.min(6, st.caught); i++) foes.push({ a: [0.16, 0.71, 0.3, 0.86, 0.22, 0.78][i]!, r: rim + 26, v: 0, turn: i, spin: 0, path: new Path2D(critter(`s${i}`, 0, 0, 8)), out: 0 });
      } else if ((next -= dt) < 0 && foes.length < Math.min(6, st.caught)) {
        next = 0.5 + R() * 1.5;
        // Not from right above, where the names are.
        foes.push({ a: R() < 0.5 ? 0.07 + R() * 0.3 : 0.63 + R() * 0.3, r: rim + 40, v: -30 - R() * 50, turn: R() * 6, spin: (R() - 0.5) * 5, path: new Path2D(critter(`s${Math.floor(R() * 99)}`, 0, 0, 8)), out: 0 });
      }
      for (let i = foes.length - 1; i >= 0; i--) {
        const f = foes[i]!;
        if (live) {
          if (!f.out) f.v -= 190 * dt;
          else f.v *= Math.exp(-dt * 1.4);
          f.r += f.v * dt;
          f.turn += f.spin * dt;
          if (!f.out && f.r < rim + 12) {
            f.out = 0.001;
            f.v = 70 + R() * 70;
            f.spin *= 2.4;
            blows.push({ a: f.a, t: 0 });
          } else if (f.out) f.out += dt;
          if (f.out > 1.1) {
            foes.splice(i, 1);
            continue;
          }
        }
        const th = Math.PI * (1 - f.a);
        ctx.globalAlpha = f.out ? Math.max(0, 1 - f.out / 1.1) : Math.min(1, Math.max(0, (rim + 40 - f.r) / 12 + (live ? 0 : 1)));
        ctx.save();
        ctx.translate(X + f.r * Math.cos(th), Y - f.r * V * Math.sin(th));
        ctx.rotate(Math.sin(f.turn) * 0.5);
        drawFoe(ctx, f.path, c.css("var(--ink)"), c.surface, 8);
        ctx.restore();
      }
    }
    ctx.globalAlpha = 1;
  }, o.small ? 20 : 60);
  return { kick: run.kick, stop: () => (run.stop(), at.stop()) };
}

/** An attacker around 0, 0: the creature and its eyes. */
export function drawFoe(ctx: CanvasRenderingContext2D, path: Path2D, color: readonly number[], eyes: readonly number[], r: number, hollow = false) {
  const css = (c: readonly number[]) => `rgb(${c.map(Math.round).join()})`;
  ctx.lineJoin = ctx.lineCap = "round";
  ctx.lineWidth = r * 0.26;
  ctx.fillStyle = ctx.strokeStyle = css(color);
  if (!hollow) ctx.fill(path);
  ctx.stroke(path);
  // Too small for a face.
  if (r < 5) return;
  ctx.strokeStyle = css(hollow ? color : eyes);
  ctx.lineWidth = r * 0.24;
  ctx.beginPath();
  for (const x of [-0.27, 0.27]) {
    ctx.moveTo(x * r, -0.17 * r);
    ctx.lineTo(x * r, 0.17 * r);
  }
  ctx.stroke();
}
