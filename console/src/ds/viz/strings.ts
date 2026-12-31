// Lines as strings (E-584): each has weight and tension, so the pointer
// plucks it, it swings on and comes to rest; a slow current moves it
// meanwhile. What runs through a line runs as bits, in bursts, both ways
// where it is asked and answered. The map and Start's small map draw with
// it; a page says what each line is, never how it moves.
import { along, drift, fit, hand, loop, palette, shown, spark, type RGB } from "../motion";
import type { Spark } from "./stamps";
import { walk } from "./walk";

export type Strand = {
  id: string;
  /** Its path, in the picture's units. */
  d: string;
  /** Its color as the styles name it; without one it takes the gradient's at its place. */
  color?: string;
  /** How much runs through it: 0 nothing, 1 the most. */
  flow: number;
  /** Answers come back on it. */
  both?: boolean;
  /** How it stands: rest, lit (looked at), dim (something else is), cut (it does not work), away (not shown). */
  look?: "lit" | "dim" | "cut" | "away";
  /** Drawn as a dashed line: it leaves the cell. */
  dashed?: boolean;
  /** Wider than a wire, in pixels: what was measured on it. */
  band?: number;
};
type S = Strand & {
  /** How many points it has; none until it shows for the first time. */
  n: number; len: number; x: Float32Array; y: Float32Array; nx: Float32Array; ny: Float32Array; o: Float32Array; v: Float32Array; px: Float32Array; py: Float32Array;
  seed: number; a: number; glow: number; run: number; rgb: RGB; css: string; stir: number;
};

const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
const hash = (n: number) => {
  const x = Math.sin(n * 127.1 + 311.7) * 43758.5453;
  return x - Math.floor(x);
};
const css = (c: RGB, a: number) => `rgba(${c[0] | 0},${c[1] | 0},${c[2] | 0},${a.toFixed(3)})`;

export function strings(el: HTMLCanvasElement, o: { /** The picture's width in its own units. */ width: number; /** Where the pointer counts; the canvas itself without one. */ area?: HTMLElement; /** How far the light of the pointer reaches, in pixels. */ reach?: number; near?: (id: string) => void }) {
  const ctx = el.getContext("2d")!, paint = palette(), at = hand(el, o.area), reach = o.reach ?? 150;
  let all: S[] = [], want: Strand[] = [], scale = 0, was = "", stamp: unknown;
  const glows = new Map<string, Spark>();

  const none = new Float32Array(0);
  function take(s: Strand, old?: S): S {
    return { ...s, n: 0, len: 0, x: none, y: none, nx: none, ny: none, o: old?.o ?? none, v: old?.v ?? none, px: none, py: none, seed: old?.seed ?? hash(s.id.length + s.id.split("").reduce((k, c) => k * 1.3 + c.charCodeAt(0), 7)) * 100, a: old?.a ?? 0, glow: old?.glow ?? 0, run: old?.run ?? 0, rgb: [0, 0, 0], css: "", stir: 0 };
  }
  /** Where its points lie. Only for one that shows: most of a map's never do. */
  function shape(q: S): void {
    let own = walk(q.d);
    if (!own) {
      path.setAttribute("d", q.d);
      const long = path.getTotalLength();
      own = { long, steps: (n) => Array.from({ length: n }, (_, i) => path.getPointAtLength((long * i) / (n - 1))).map((p) => [p.x, p.y]) };
    }
    const len = own.long * scale, n = Math.max(6, Math.min(44, Math.round(len / 13))), f = () => new Float32Array(n);
    Object.assign(q, { n, len, x: f(), y: f(), nx: f(), ny: f(), px: f(), py: f() });
    if (q.o.length !== n) [q.o, q.v] = [f(), f()];
    own.steps(n).forEach(([x, y], i) => ((q.x[i] = x * scale), (q.y[i] = y * scale)));
    for (let i = 0; i < n; i++) {
      const a = Math.max(0, i - 1), b = Math.min(n - 1, i + 1), dx = q.x[b]! - q.x[a]!, dy = q.y[b]! - q.y[a]!, d = Math.hypot(dx, dy) || 1;
      q.nx[i] = -dy / d;
      q.ny[i] = dx / d;
    }
  }

  /** One step of every string: tension, the current, and the pointer that drags at it. */
  function swing(s: S, dt: number, t: number) {
    const { n, o: off, v } = s, R = 54;
    let stir = 0;
    for (let i = 1; i < n - 1; i++) {
      const rest = Math.sin((Math.PI * i) / (n - 1)) * drift(s.seed + i * 0.16, s.seed * 3.1, t * 0.8) * Math.min(3.2, s.len * 0.012);
      let f = 1500 * (off[i - 1]! + off[i + 1]! - 2 * off[i]!) - 70 * (off[i]! - rest) - 4.6 * v[i]!;
      if (at.on > 0.02) {
        const dx = at.x - s.x[i]! - s.nx[i]! * off[i]!, dy = at.y - s.y[i]! - s.ny[i]! * off[i]!, d2 = dx * dx + dy * dy;
        if (d2 < R * R) {
          const k = (1 - Math.sqrt(d2) / R) ** 2 * at.on;
          f += k * ((dx * s.nx[i]! + dy * s.ny[i]!) * 190 + (at.vx * s.nx[i]! + at.vy * s.ny[i]!) * 11);
        }
      }
      v[i] = Math.max(-900, Math.min(900, v[i]! + f * dt));
      stir += Math.abs(v[i]!);
    }
    for (let i = 1; i < n - 1; i++) off[i] = Math.max(-34, Math.min(34, off[i]! + v[i]! * dt));
    s.stir += (Math.min(1, stir / n / 90) - s.stir) * 0.08;
  }

  function trace(s: S) {
    ctx.beginPath();
    ctx.moveTo(s.px[0]!, s.py[0]!);
    for (let i = 1; i < s.n - 1; i++) ctx.quadraticCurveTo(s.px[i]!, s.py[i]!, (s.px[i]! + s.px[i + 1]!) / 2, (s.py[i]! + s.py[i + 1]!) / 2);
    ctx.lineTo(s.px[s.n - 1]!, s.py[s.n - 1]!);
  }

  const run = loop(el, (dt, t, live) => {
    const { w, h, dpr } = fit(el), c = paint();
    if (!w) return;
    const k = w / o.width;
    if (Math.abs(k - scale) > 1e-4 || want.length !== all.length || want.some((s, i) => all[i]!.id !== s.id || all[i]!.d !== s.d)) {
      scale = k;
      const old = new Map(all.map((s) => [s.id, s]));
      all = want.map((s) => take(s, old.get(s.id)));
      stamp = undefined;
    } else want.forEach((s, i) => Object.assign(all[i]!, s));
    if (stamp !== c) {
      stamp = c;
      glows.clear();
    }
    if (live) at.ease(dt);
    else at.on = 0;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    ctx.lineCap = "round";
    ctx.lineJoin = "round";

    let best = "", bd = 11;
    for (const s of all) {
      const ease = live ? 1 - Math.exp(-dt * 9) : 1;
      s.a += ((s.look === "away" ? 0 : s.look === "dim" ? 0.16 : 1) - s.a) * ease;
      s.glow += ((s.look === "lit" ? 1 : 0) - s.glow) * ease;
      if (s.look === "away" && s.a < 0.01) {
        s.a = 0;
        continue;
      }
      if (!s.n) shape(s);
      s.rgb = shown(s.look === "cut" ? c.bad : s.color ? c.css(s.color) : along(c.ramp, s.x[0]! / w), c.dark);
      if (live) for (let i = 0; i < 3; i++) swing(s, dt / 3, t); // steps under 0.025 s, or a slow frame shakes it apart
      let close = 1e9;
      for (let i = 0; i < s.n; i++) {
        s.px[i] = s.x[i]! + s.nx[i]! * s.o[i]!;
        s.py[i] = s.y[i]! + s.ny[i]! * s.o[i]!;
        close = Math.min(close, Math.hypot(s.px[i]! - at.x, s.py[i]! - at.y));
      }
      if (at.on > 0.4 && s.look !== "away" && s.look !== "dim" && close < bd) [best, bd] = [s.id, close];
      if (s.a < 0.01) continue;

      // The band of what was measured, then the wire itself.
      trace(s);
      if (s.band) {
        ctx.strokeStyle = css(s.rgb, s.a * (c.dark ? 0.16 : 0.14));
        ctx.lineWidth = s.band * 2.4;
        ctx.stroke();
      }
      ctx.setLineDash(s.look === "cut" ? [2, 7] : s.dashed ? [2, 6] : []);
      const lit = Math.max(s.glow, s.band ? 0.45 : 0), wire = 0.15 + 0.06 * s.stir;
      ctx.strokeStyle = s.look === "cut" ? css(s.rgb, s.a * 0.75) : css(mix(c.ink, s.rgb, lit), s.a * (wire + (s.dashed ? 0.12 : 0) + lit * 0.6));
      ctx.lineWidth = 1.2 + s.glow * 0.9;
      ctx.stroke();
      ctx.setLineDash([]);

      // Near the pointer the wire takes its own color, as under a lamp.
      if (at.on > 0.02 && s.look !== "dim" && close < reach) {
        ctx.lineWidth = 1.7;
        for (let i = 1; i < s.n; i++) {
          const d = Math.hypot((s.px[i]! + s.px[i - 1]!) / 2 - at.x, (s.py[i]! + s.py[i - 1]!) / 2 - at.y);
          if (d > reach) continue;
          ctx.strokeStyle = css(s.rgb, s.a * at.on * (1 - d / reach) ** 1.4);
          ctx.beginPath();
          ctx.moveTo(s.px[i - 1]!, s.py[i - 1]!);
          ctx.lineTo(s.px[i]!, s.py[i]!);
          ctx.stroke();
        }
      }
    }

    // The bits, over all wires.
    ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
    for (const s of all) {
      if (!live || s.a < 0.05 || s.look === "cut" || s.flow <= 0) continue;
      s.run += dt * (34 + 62 * s.flow + 70 * s.stir + 26 * s.glow);
      const key = css(s.rgb, 1), lamp = glows.get(key) ?? glows.set(key, spark(s.rgb, 0.06)).get(key)!;
      for (const way of s.both ? [1, -1] : [1]) bits(s, way, c.dark, lamp, t);
    }
    ctx.globalCompositeOperation = "source-over";
    ctx.globalAlpha = 1;
    if (best !== was) o.near?.((was = best));
  });

  function bits(s: S, way: number, dark: boolean, lamp: Spark, t: number) {
    const fine = Math.max(0.5, Math.min(1, scale * 1.2)), gap = 6.5 * fine, slots = Math.floor(s.len / gap), base = Math.floor(s.run / gap), part = s.run - base * gap;
    const side = (1.8 + 1.3 * s.flow + 0.5 * s.glow) * fine, lane = s.both ? way * (1.6 * fine + (s.band ?? 0) * 0.55) : 0, full = 0.3 + 0.62 * s.flow;
    ctx.fillStyle = css(dark ? mix(s.rgb, [255, 255, 255], 0.42) : s.rgb, 1);
    for (let k = 0; k <= slots; k++) {
      const id = k - base, n = id + way * 5000 + s.seed * 13;
      // Bursts: whole stretches with data, then a pause, as traffic comes.
      const burst = 0.5 + 0.5 * Math.sin(n * 0.21 + s.seed) * Math.sin(n * 0.083 + 1.7 * way);
      if (burst > full || hash(n) > 0.5 + 0.35 * s.flow) continue;
      let q = (k * gap + part) / s.len;
      if (q > 1) continue;
      const ends = Math.min(1, q * 9, (1 - q) * 9);
      if (way < 0) q = 1 - q;
      const f = q * (s.n - 1), i = Math.min(s.n - 2, Math.floor(f)), r = f - i;
      const x = s.px[i]! + (s.px[i + 1]! - s.px[i]!) * r + s.nx[i]! * lane, y = s.py[i]! + (s.py[i + 1]! - s.py[i]!) * r + s.ny[i]! * lane;
      const by = Math.max(0, 1 - Math.hypot(x - at.x, y - at.y) / reach) * at.on, flick = 0.72 + 0.28 * Math.sin(t * 9 + n * 3.3);
      const z = side * (0.75 + 0.6 * hash(n + 9)) * (1 + by * 0.5);
      ctx.globalAlpha = Math.min(1, s.a * ends * flick * (0.5 + 0.35 * s.flow + 0.5 * Math.max(by, s.glow)));
      ctx.fillRect(x - z / 2, y - z / 2, z, z);
      if (hash(n + 4) < 0.34) {
        ctx.globalAlpha *= dark ? 0.75 : 0.35;
        ctx.drawImage(lamp.img, x - z * 3.2, y - z * 3.2, z * 6.4, z * 6.4);
      }
    }
  }
  const mix = (a: RGB, b: RGB, q: number): RGB => [a[0] + (b[0] - a[0]) * q, a[1] + (b[1] - a[1]) * q, a[2] + (b[2] - a[2]) * q];

  return {
    set(strands: Strand[]) {
      want = strands;
      run.kick();
    },
    stop() {
      run.stop();
      at.stop();
    },
  };
}
