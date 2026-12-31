// The cell as a living thing (E-680): a membrane of light around what is in
// it. What arrives comes in through the membrane and makes it swing; what is
// being set up draws light from it; what is ready sends a ring through it.
// Everything has weight: it keeps its distance, drifts on a slow current and
// gives way to the pointer. The things themselves are elements of the page
// (data-body), so their logos stay sharp and can be pressed.
import { along, dice, drift, fit, hand, loop, palette, spark, type RGB } from "../motion";
import type { Spark } from "./stamps";

/** Where a thing stands: coming (outside, not in yet), in (chosen), work (being set up), ready. */
export type Phase = "out" | "in" | "work" | "ready";
export type Body = { id: string; phase: Phase; /** Its size in pixels. */ size: number; /** A person: they stand nearer to the skin when it gets full. */ who?: boolean };
type B = Body & { x: number; y: number; vx: number; vy: number; a: number; seed: number; born: number; el?: HTMLElement; gone: boolean; k: number; /** How far from the middle, and how much of its size there is room for. */ reach: number; fit: number };
type Ring = { x: number; y: number; r: number; v: number; a: number };
type Bit = { x: number; y: number; vx: number; vy: number; to: B; age: number; k: number };

const N = 108; // points of the membrane
// The light around the skin: many wide strokes, each a little of a soft slope, so no edge shows.
const GLOW = Array.from({ length: 14 }, (_, i) => {
  const at = (k: number) => 0.3 * Math.exp(-(((k * 24) / 14 / 9) ** 2));
  return [((i + 1) * 48) / 14, at(i + 0.5) - at(i + 1.5)] as const;
});

export function living(canvas: HTMLCanvasElement, stage: HTMLElement) {
  const ctx = canvas.getContext("2d")!, paint = palette(true), at = hand(canvas, stage), R = dice(7);
  // The membrane: how far each point is off its circle, and how fast it moves.
  const off = new Float32Array(N), vel = new Float32Array(N);
  let all: B[] = [], rings: Ring[] = [], bits: Bit[] = [], stirred = 0, radius = 0, want = 0, wake = 0, awake = 0, copy = 0, copied = 0, age = 0;
  let sparks: Spark[] = [], of: unknown;

  const kick = (angle: number, force: number, wide = 5) => {
    const i = Math.round((((angle / (2 * Math.PI)) % 1) + 1) * N) % N;
    for (let d = -wide * 2; d <= wide * 2; d++) vel[(i + d + N) % N]! += force * Math.exp(-(d * d) / (wide * wide));
  };

  const run = loop(canvas, (dt, t, live) => {
    const { w, h, dpr } = fit(canvas), c = paint();
    if (!w || !h) return;
    if (of !== c) {
      of = c;
      sparks = Array.from({ length: 24 }, (_, i) => spark(along(c.ramp, i / 23)));
    }
    age += dt;
    at.ease(dt);
    const cx = w / 2, cy = h / 2, most = Math.min(w, h) * 0.5 - 26;
    const inside = all.filter((b) => !b.gone && b.phase !== "out"), outside = all.filter((b) => !b.gone && b.phase === "out");
    want = most * (outside.length ? 0.82 : 0.94) * (0.8 + Math.min(1, inside.length / 6) * 0.2);
    const ease = (from: number, to: number, speed: number) => (live ? from + (to - from) * (1 - Math.exp(-dt * speed)) : to);
    radius = radius ? ease(radius, want, 3) : live ? want * 0.3 : want;
    awake = ease(awake, wake, 2.5);
    copied = ease(copied, copy, 2.5);

    // The membrane swings like a string that is closed.
    if (live) {
      // In small steps: a slow machine draws fewer pictures, and the string must not tear.
      for (let left = dt * 60; left > 0.001; left -= 1) {
        const s = Math.min(1, left);
        for (let i = 0; i < N; i++) {
          const l = off[(i + N - 1) % N]!, r = off[(i + 1) % N]!, a = (i / N) * 6.283;
          vel[i]! += (-off[i]! * 0.02 + (l + r - 2 * off[i]!) * 0.24 + drift(Math.cos(a) * 1.5, Math.sin(a) * 1.5, t * 0.5) * radius * 0.0016) * s;
        }
        stirred = Math.min(1, vel.reduce((q, v) => q + Math.abs(v), 0) / N / 1.6);
        for (let i = 0; i < N; i++) (vel[i]! *= Math.pow(0.955, s)), (off[i]! += vel[i]! * s);
      }
      // The pointer at the skin presses it.
      if (at.on > 0.05) {
        const dx = at.x - cx, dy = at.y - cy, d = Math.hypot(dx, dy);
        if (Math.abs(d - radius) < 70) kick(Math.atan2(dy, dx), (d < radius ? 1 : -1) * 0.05 * at.on * (1 - Math.abs(d - radius) / 70), 6);
      }
    }

    // Where each thing would like to be: on a ring around the middle, each with
    // room for its size. When one ring is too full, the people take one of
    // their own; when that is too full as well, everything on it gets smaller.
    const little = Math.min(w, h) < 420, gap = little ? 8 : 22, sway = little ? 3 : 9, turn = -Math.PI / 2 + (live ? t * 0.035 : 0);
    const need = (list: B[]) => list.reduce((n, b) => n + b.size + gap, 0);
    const place = (list: B[], r: number) => {
      const all = need(list), fits = Math.min(1, (r * 6.283) / all);
      let on = -(list[0]?.size ?? 0) / 2 - gap / 2;
      for (const b of list) (b.a = turn + ((on + (b.size + gap) / 2) / all) * 6.283), (on += b.size + gap), (b.reach = r), (b.fit = fits);
    };
    const one = want * (inside.length < 3 ? 0.6 : 0.64), folk = inside.filter((b) => b.who), apps = inside.filter((b) => !b.who);
    if (need(inside) > one * 6.283 && folk.length && apps.length) place(apps, want * 0.53), place(folk, want * 0.84);
    else place(inside, one);
    outside.forEach((b, i) => {
      b.fit = 1;
      b.reach = want + b.size / 2 + 16;
      b.a = -0.62 + (i - (outside.length - 1) / 2) * ((b.size + 12) / b.reach);
    });
    for (const b of all) {
      const s = b.size / 2, reach = b.reach;
      let tx = cx + Math.cos(b.a) * reach, ty = cy + Math.sin(b.a) * reach;
      if (live && !b.gone) {
        tx += drift(b.seed, b.seed * 0.7, t * 0.5) * sway;
        ty += drift(b.seed * 1.3, b.seed, t * 0.45) * sway;
        const dx = b.x - at.x, dy = b.y - at.y, d = Math.hypot(dx, dy) || 1;
        if (d < 110) (tx += (dx / d) * (110 - d) * 0.32 * at.on), (ty += (dy / d) * (110 - d) * 0.32 * at.on);
      }
      if (b.gone) {
        const d = Math.hypot(b.x - cx, b.y - cy) || 1;
        tx = b.x + ((b.x - cx) / d) * 160;
        ty = b.y + ((b.y - cy) / d) * 160;
        b.k = ease(b.k, 0, 9);
      } else b.k = ease(b.k, b.fit, 7);
      if (live) {
        const was = Math.hypot(b.x - cx, b.y - cy);
        b.vx += (tx - b.x) * 34 * dt;
        b.vy += (ty - b.y) * 34 * dt;
        const slow = Math.exp(-dt * 6.4);
        b.vx *= slow;
        b.vy *= slow;
        b.x += b.vx * dt;
        b.y += b.vy * dt;
        const now = Math.hypot(b.x - cx, b.y - cy);
        // Through the skin, in or out: it gives.
        if (was > radius !== now > radius) kick(Math.atan2(b.y - cy, b.x - cx), (now < was ? -1 : 1) * 3.4, 6);
      } else (b.x = tx), (b.y = ty);
      if (b.el) {
        b.el.style.transform = `translate(${(b.x - s).toFixed(1)}px, ${(b.y - s).toFixed(1)}px) scale(${b.k.toFixed(3)})`;
        b.el.style.opacity = Math.min(1, (b.k / b.fit) * 1.4).toFixed(2);
      }
    }
    if (all.some((b) => b.gone && b.k < 0.02)) all = all.filter((b) => !(b.gone && b.k < 0.02));

    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
    const css = (q: RGB, a: number) => `rgba(${q[0] | 0},${q[1] | 0},${q[2] | 0},${a.toFixed(3)})`;
    const hue = (k: number) => along(c.ramp, 0.5 - Math.cos(k * 6.283) * 0.5); // out and back, so the circle closes
    const point = (i: number, r: number, x0 = cx, y0 = cy, k = 1): [number, number] => {
      const j = ((i % N) + N) % N, a = (j / N) * 6.283, q = (r + off[j]!) * k;
      return [x0 + Math.cos(a) * q, y0 + Math.sin(a) * q];
    };
    const outline = (r: number, x0 = cx, y0 = cy, k = 1) => {
      ctx.beginPath();
      for (let i = 0; i <= N; i++) {
        const [x, y] = point(i, r, x0, y0, k), [px, py] = point(i - 1, r, x0, y0, k);
        if (i) ctx.quadraticCurveTo(px, py, (px + x) / 2, (py + y) / 2);
        else ctx.moveTo((px + x) / 2, (py + y) / 2);
      }
      ctx.closePath();
    };

    // The copy of the cell, a little further away.
    if (copied > 0.01) {
      const x0 = cx + most * 0.9, y0 = cy + most * 0.8, k = 0.17 * copied;
      outline(radius, x0, y0, k);
      ctx.fillStyle = css(along(c.ramp, 0.1), 0.14 * copied);
      ctx.fill();
      ctx.lineWidth = 1.5;
      ctx.strokeStyle = css(along(c.ramp, 0.1), 0.75 * copied);
      ctx.stroke();
      for (let i = 0; i < 7; i++) {
        const q = (age * 0.22 + i / 7) % 1, a = Math.atan2(y0 - cy, x0 - cx), far = Math.hypot(x0 - cx, y0 - cy);
        const d = radius + (far - radius - radius * k) * q, z = 9 * Math.sin(q * 3.14);
        ctx.globalAlpha = copied * Math.sin(q * 3.14);
        ctx.drawImage(sparks[3]!.img, cx + Math.cos(a) * d - z / 2, cy + Math.sin(a) * d - z / 2, z, z);
      }
      ctx.globalAlpha = copied * 0.9;
      if (most > 150) {
        ctx.font = `500 12px ${getComputedStyle(stage).fontFamily}`;
        ctx.textAlign = "center";
        ctx.fillStyle = css(c.ink, 0.7);
        ctx.fillText("Its copy", x0, y0 + 4);
      }
      ctx.globalAlpha = 1;
    }

    // What is in it glows: more, the more it holds, and once it thinks.
    const lift = 0.14 + Math.min(0.2, inside.length * 0.03) + awake * 0.1, soft = c.dark ? 1 : 0.75;
    outline(radius);
    ctx.save();
    ctx.clip();
    for (let i = 0; i < 3; i++) {
      const a = t * (0.11 + i * 0.03) + i * 2.1, x = cx + Math.cos(a) * radius * 0.42, y = cy + Math.sin(a) * radius * 0.42;
      const g = ctx.createRadialGradient(x, y, 0, x, y, radius * 1.05), q = along(c.ramp, [0.05, 0.42, 0.78][i]!);
      g.addColorStop(0, css(q, lift * soft));
      g.addColorStop(1, css(q, 0));
      ctx.fillStyle = g;
      ctx.fillRect(cx - radius * 1.3, cy - radius * 1.3, radius * 2.6, radius * 2.6);
    }
    ctx.restore();

    // The skin: wide and faint, then thin and clear, its color going round.
    const round = ctx.createConicGradient(live ? t * 0.07 : 0, cx, cy);
    for (let i = 0; i <= 12; i++) round.addColorStop(i / 12, css(hue(i / 12), 1));
    ctx.strokeStyle = round;
    outline(radius);
    const bright = 1 + awake * 0.35 + stirred * 0.8;
    for (const [width, a] of GLOW) {
      ctx.lineWidth = width;
      ctx.globalAlpha = a * bright;
      ctx.stroke();
    }
    ctx.lineWidth = 2;
    ctx.globalAlpha = Math.min(1, 0.95 * bright);
    ctx.stroke();
    ctx.globalAlpha = 1;
    // Light that runs along it.
    if (live) for (let i = 0; i < 26; i++) {
      const q = (i / 26 + t * (0.012 + (i % 5) * 0.006) * (i % 2 ? 1 : -1) + 40) % 1, [x, y] = point(Math.floor(q * N), radius + drift(i, i * 2, t) * 5), z = 5 + (i % 4) * 2.4;
      ctx.globalAlpha = 0.35 + 0.4 * Math.abs(Math.sin(t * 0.8 + i));
      ctx.drawImage(sparks[Math.floor((0.5 - Math.cos(q * 6.283) * 0.5) * 23)]!.img, x - z / 2, y - z / 2, z, z);
    }

    // What is being set up draws light from the skin.
    if (live) {
      for (const b of all) if (b.phase === "work" && !b.gone && R() < dt * 26) {
        const a = b.a + (R() - 0.5) * 1.5, [x, y] = [cx + Math.cos(a) * radius, cy + Math.sin(a) * radius];
        bits.push({ x, y, vx: (R() - 0.5) * 60, vy: (R() - 0.5) * 60, to: b, age: 0, k: R() });
      }
      bits = bits.filter((p) => p.age < 2.2 && !p.to.gone && Math.hypot(p.to.x - p.x, p.to.y - p.y) > p.to.size * 0.3);
      for (const p of bits) {
        p.age += dt;
        const pull = 5 + p.age * 16;
        p.vx = p.vx * Math.exp(-dt * 2.4) + (p.to.x - p.x) * pull * dt;
        p.vy = p.vy * Math.exp(-dt * 2.4) + (p.to.y - p.y) * pull * dt;
        p.x += p.vx * dt;
        p.y += p.vy * dt;
        const z = 5 + p.k * 6;
        ctx.globalAlpha = Math.min(1, p.age * 4) * 0.9;
        ctx.drawImage(sparks[Math.floor(p.k * 23)]!.img, p.x - z / 2, p.y - z / 2, z, z);
      }
      // What is ready sends a ring.
      rings = rings.filter((q) => q.a > 0.01);
      ctx.save();
      outline(radius);
      ctx.clip();
      for (const q of rings) {
        q.r += q.v * dt;
        q.a *= Math.exp(-dt * 2);
        ctx.globalAlpha = q.a;
        ctx.lineWidth = 2;
        ctx.strokeStyle = css(along(c.ramp, 0.3), 1);
        ctx.beginPath();
        ctx.arc(q.x, q.y, q.r, 0, 6.284);
        ctx.stroke();
      }
      ctx.restore();
    }
    ctx.globalAlpha = 1;
  });

  return {
    set(now: Body[], o: { awake: boolean; copy: boolean }) {
      wake = o.awake ? 1 : 0;
      copy = o.copy ? 1 : 0;
      const w = canvas.clientWidth, h = canvas.clientHeight, far = Math.hypot(w, h) * 0.42;
      for (const b of now) {
        const old = all.find((x) => x.id === b.id && !x.gone);
        if (old) {
          if (old.phase !== "ready" && b.phase === "ready" && old.phase !== "out") {
            rings.push({ x: old.x, y: old.y, r: old.size * 0.5, v: 260, a: 0.8 });
            kick(old.a, 3, 9);
          }
          Object.assign(old, b);
        } else {
          const a = R() * 6.283;
          all.push({ ...b, x: w / 2 + Math.cos(a) * far, y: h / 2 + Math.sin(a) * far, vx: 0, vy: 0, a, seed: R() * 60, born: age, gone: false, k: 0, reach: far, fit: 1 });
        }
      }
      for (const b of all) {
        if (!now.some((x) => x.id === b.id)) b.gone = true;
        b.el = stage.querySelector<HTMLElement>(`[data-body="${CSS.escape(b.id)}"]`) ?? b.el;
      }
      run.kick();
    },
    /** Something landed: the whole skin answers. */
    beat(force = 2.2) {
      for (let i = 0; i < N; i++) vel[i]! += force * (0.7 + 0.3 * Math.sin((i / N) * 6.283 * 3));
      run.kick();
    },
    stop() {
      run.stop();
      at.stop();
    },
  };
}
