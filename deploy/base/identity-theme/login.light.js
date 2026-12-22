// The light on the sign-in pages (E-586): the product's mark, made of points
// of light, that wakes up as a face. It looks where the person types, shuts
// its eyes at a password and says with its face how it went. The poses are
// the console's mascot's (console/src/ds/mascot.ts), so it is the same one.
const root = document.documentElement, cv = document.querySelector(".light"), ctx = cv.getContext("2d");
const still = matchMedia("(prefers-reduced-motion: reduce)");
// The code step on a phone (E-586): the face stands still there, so nothing
// competes with the keyboard and the password manager's suggestion.
const calm = !!document.querySelector("#otp") && matchMedia("(pointer: coarse)").matches;
const dark = () => root.dataset.tone !== "light";

const POSE = { face: 1, eyeW: 1, eyeH: 1, eyeY: 0, eyeL: 1, eyeR: 1, lx: 0, ly: 0, smile: 30, mouth: 0, tilt: 0 };
const MOODS = {
  mark: { face: 0 },
  awake: {},
  hello: { smile: 36, mouth: 6, tilt: 9 },
  ask: { tilt: 10, eyeL: 0.88, eyeR: 1.15, smile: 16 },
  shut: { eyeH: 0.13, eyeW: 1.35, smile: 26, eyeY: 4 },
  peek: { eyeL: 0.95, eyeR: 0.13, eyeW: 1.1, smile: 34, tilt: 5 },
  happy: { eyeH: 0.4, eyeW: 1.15, eyeY: -4, smile: 38, mouth: 8 },
  sorry: { smile: -14, tilt: -9, eyeH: 0.78, eyeY: 4, ly: 0.5 },
};
const start = cv.dataset.mood;
let mood = "mark", rest = start, wakes = still.matches || calm ? 0 : 1.5;
const pose = { ...POSE, face: still.matches || calm ? 1 : 0 };

// Where a part of the face stands in a pose, in the mark's square of 160:
// its middle, its size, its turn.
const mix = (a, b, k) => a + (b - a) * k;
function parts(p, blink) {
  const L = p.face, x = 9 * p.lx * L, y = (6 * p.ly + p.eyeY) * L, w = mix(90, 26 * p.eyeW, L), h = 58 * p.eyeH * (0.12 + 0.88 * blink);
  const B = mix(40, 15, L), mx = mix(140, 80 + x * 0.6, L), my = mix(140, 128 + y * 0.5 - Math.min(0, p.smile) * 0.25, L), E = mix(80, Math.max(6, 30 + p.mouth), L);
  return [
    [mix(45, 52, L) + x, mix(20, 56, L) + y, w, mix(40, h * p.eyeL, L), 0],
    [mix(45, 108, L) + x, mix(70, 56, L) + y, w, mix(40, h * p.eyeR, L), 0],
    [mx, my, E + B, B, mix(0, p.smile, L), -1],
    [mx, my, E + B, B, mix(-90, -p.smile, L), 1],
  ];
}

// The gradient of the look, and a point of light in each of its colors.
const STEPS = 24;
let sparks = [], painted = "";
function paint() {
  const now = root.dataset.tone ?? "";
  if (sparks.length && now === painted) return;
  painted = now;
  const css = getComputedStyle(root), g = [1, 2, 3, 4].map((i) => css.getPropertyValue(`--g${i}`).match(/[\d.]+/g).map(Number));
  sparks = Array.from({ length: STEPS }, (_, i) => {
    const at = (i / STEPS) * 3, a = g[Math.floor(at)], b = g[Math.floor(at) + 1], k = at % 1, dh = ((b[2] - a[2] + 540) % 360) - 180;
    const c = (al) => `oklch(${mix(a[0], b[0], k) + (dark() ? 0.06 : 0)} ${mix(a[1], b[1], k)} ${a[2] + dh * k} / ${al})`;
    const el = document.createElement("canvas"), x = ((el.width = el.height = 32), el.getContext("2d")), r = x.createRadialGradient(16, 16, 0, 16, 16, 16);
    r.addColorStop(0, c(1));
    r.addColorStop(0.16, c(0.95));
    r.addColorStop(0.28, c(0.3));
    r.addColorStop(1, c(0));
    x.fillStyle = r;
    x.fillRect(0, 0, 32, 32);
    return el;
  });
}

const R = Math.random, drift = (a, b, t) => Math.sin(a * 1.7 + t * 0.9) * 0.5 + Math.sin(b * 2.3 - t * 0.63 + a) * 0.3 + Math.sin((a + b) * 0.9 + t * 1.31) * 0.2;
let ps = [], W = 0, H = 0;
function born() {
  const n = W < 900 ? 1100 : 4400, had = [0, 0, 0, 0];
  ps = Array.from({ length: n }, (_, i) => {
    // Evenly spread over its part (the R2 sequence), so the shape is crisp.
    // One in six belongs to no part: it circles around the face.
    const free = i % 6 === 0, part = free ? -1 : [0, 0, 1, 1, 2, 2, 2, 3, 3, 3][i % 10], a = R() * 6.283, far = 0.5 + R() * 0.7, j = free ? R() * 999 : had[part]++;
    return { x: W * 0.5 + Math.cos(a) * W * far, y: H * 0.5 + Math.sin(a) * H * far, vx: -Math.sin(a) * 420, vy: Math.cos(a) * 300, part, u: ((j * 0.7548777) % 1) - 0.5, v: ((j * 0.5698403) % 1) - 0.5, s: 2 + R() * R() * 5, k: 18 + R() * 46, seed: R() * 40 };
  });
}

let mx = 0, my = 0, pvx = 0, pvy = 0, near = 0, over = false, moved = -9;
addEventListener("pointermove", (e) => {
  if (e.pointerType === "touch") return;
  pvx = e.clientX - mx;
  pvy = e.clientY - my;
  [mx, my, over, moved] = [e.clientX, e.clientY, true, t];
}, { passive: true });
document.documentElement.addEventListener("pointerleave", () => (over = false));

let t = 0, age = 0, last = 0, raf = 0, blinkAt = 4, beats = [], look = null, off = false, shake = start === "sorry" ? 1 : 0;
function frame(now) {
  raf = 0;
  const live = !still.matches && !calm, dt = Math.min(0.05, last ? (now - last) / 1000 : 0.016);
  last = now;
  t += dt;
  age += dt;
  const dpr = Math.min(2, devicePixelRatio || 1), w = cv.clientWidth, h = cv.clientHeight;
  if (w !== W || h !== H || cv.width !== Math.round(w * dpr)) {
    const first = !ps.length;
    [W, H, cv.width, cv.height] = [w, h, Math.round(w * dpr), Math.round(h * dpr)];
    if (first) born();
  }
  paint();
  if (mood === "mark" && age > wakes) {
    // Awake: a short hello first.
    mood = rest === "awake" && live ? "hello" : rest;
    setTimeout(() => mood === "hello" && (mood = rest), 1900);
  }

  // Where the face stands: beside the form, on a narrow screen above it.
  const wide = W >= 900, side = wide ? Math.min(W * 0.34, H * 0.56) : Math.min(W * 0.42, 190), box = cv.getBoundingClientRect();
  const cx = wide ? W * 0.7 : W / 2, cy = wide ? H * 0.5 : 60 + side * 0.62, S = side / 160;

  const to = { ...POSE, ...MOODS[mood] };
  // It looks at what is typed, else at the pointer.
  if (look && mood !== "sorry") [to.lx, to.ly] = [look.x, look.y];
  else if (over && t - moved < 6) {
    const dx = mx - box.left - cx, dy = my - box.top - cy, d = Math.hypot(dx, dy) || 1, f = Math.min(1, d / side) * 1.5;
    [to.lx, to.ly] = [(dx / d) * f, (dy / d) * f];
  } else if (mood === "awake" || mood === "hello") [to.lx, to.ly] = [Math.sin(t * 0.7) * 0.5, Math.cos(t * 0.5) * 0.3];
  const ease = live ? 1 - Math.exp(-dt * 8) : 1;
  for (const k in POSE) pose[k] += (to[k] - pose[k]) * ease;
  const blink = live && t > blinkAt ? Math.min(1, Math.abs(t - blinkAt - 0.08) / 0.08) : 1;
  if (t > blinkAt + 0.16) blinkAt = t + 2.4 + R() * 3.4;
  const rects = parts(pose, blink), hello = mood === "hello" && live ? Math.sin(t * 5) : 1;
  shake *= Math.exp(-dt * 2.2);
  const turn = (pose.tilt * hello * pose.face * Math.PI) / 180, ct = Math.cos(turn), st = Math.sin(turn), sx = live ? Math.sin(t * 34) * shake * 16 : 0;

  // A small face is made of smaller points; on paper they are a little bolder.
  const size = Math.max(0.62, Math.min(1, side / 440)) * (dark() ? 2.1 : 2.5);
  near += ((over ? 1 : 0) - near) * (1 - Math.exp(-dt * 6));
  beats = beats.filter((b) => (b.at += dt * 1.5) < 2);
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, W, H);
  ctx.globalCompositeOperation = dark() ? "lighter" : "source-over";
  for (const p of ps) {
    let tx, ty, hit = 0;
    if (p.part < 0) {
      const a = p.seed * 6.283 + t * (0.1 + (p.u + 0.5) * 0.26), q = side * (0.78 + (p.v + 0.5) * 1.1);
      tx = cx + Math.cos(a) * q * 1.05;
      ty = cy + Math.sin(a + p.seed) * q * 0.72;
    } else {
      const [x, y, w, h, deg, arm] = rects[p.part], a = (deg * Math.PI) / 180;
      // Round ends, along the longer side.
      const rr = Math.min(w, h) / 2, soft = mix(0.12, 1, pose.face), tall = h > w, out = Math.max(0, (tall ? Math.abs(p.v) * h - h / 2 : Math.abs(p.u) * w - w / 2) + rr) / rr, thin = 1 - soft * (1 - Math.sqrt(Math.max(0, 1 - out * out)));
      let lx = p.u * w * (tall ? thin : 1), ly = p.v * h * (tall ? 1 : thin);
      if (arm) lx += (arm * (w - h)) / 2;
      const gx = x + lx * Math.cos(a) - ly * Math.sin(a) - 80, gy = y + lx * Math.sin(a) + ly * Math.cos(a) - 80, r = Math.hypot(gx, gy) / 80;
      for (const b of beats) hit += Math.exp(-(((r - b.at) / 0.16) ** 2));
      const grow = S * (1 + hit * 0.09), sway = live ? side * 0.007 : 0;
      tx = cx + sx + (gx * ct - gy * st) * grow + drift(p.v * 7, p.u * 5 + p.part, t * 1.4) * sway;
      ty = cy + (gx * st + gy * ct) * grow + drift(p.u * 6 + 3, p.v * 7, t * 1.25) * sway;
    }
    if (!live) [p.x, p.y] = [tx, ty];
    else {
      // On the way in they swirl; then they hold their place, some firmer than others.
      const k = (p.part < 0 ? 4 : p.k * 1.7) * Math.min(1, age * 0.9), damp = Math.exp(-dt * (p.part < 0 ? 2.2 : 8.5));
      p.vx += (tx - p.x) * k * dt;
      p.vy += (ty - p.y) * k * dt;
      if (off) {
        // Signed in: the light runs together around the face.
        const dx = p.x - cx, dy = p.y - cy;
        p.vx += (-dy * 9 - dx * 3) * dt;
        p.vy += (dx * 9 - dy * 3) * dt;
      }
      const dx = p.x - mx + box.left, dy = p.y - my + box.top, d = Math.hypot(dx, dy) || 1, f = near * Math.max(0, 1 - d / 110) ** 2;
      p.vx = (p.vx + ((dx / d) * 2800 + pvx * 130) * f * dt) * damp;
      p.vy = (p.vy + ((dy / d) * 2800 + pvy * 130) * f * dt) * damp;
      p.x += p.vx * dt;
      p.y += p.vy * dt;
    }
    const tw = live ? 0.74 + 0.26 * Math.sin(t * 2.1 + p.seed * 5) : 0.9, z = p.s * (1 + hit * 0.5) * size;
    ctx.globalAlpha = Math.min(1, ((p.part < 0 ? 0.36 : 0.82) * tw + hit * 0.5) * (dark() ? 1 : 0.95));
    const i = Math.floor(Math.max(0, Math.min(0.999, (p.x - cx) / (side * 1.7) + 0.5 + drift(p.y * 0.01, p.x * 0.008, t * 0.5) * 0.14)) * STEPS);
    ctx.drawImage(sparks[i], p.x - z / 2, p.y - z / 2, z, z);
  }
  pvx *= 0.8;
  pvy *= 0.8;
  if (live && !document.hidden) kick();
  else last = 0;
}
const kick = () => void (raf ||= requestAnimationFrame(frame));
document.addEventListener("visibilitychange", kick);
still.addEventListener("change", kick);
addEventListener("resize", kick);
new MutationObserver(kick).observe(root, { attributes: true });
kick();

// What the person does, and how the face takes it.
let touched = start !== "sorry";
const secret = (el) => el.matches?.('input[type="password"], .input-group input');
function feel(next) {
  if (age < 0.9) wakes = Math.min(wakes, 0.9);
  else mood = next;
  rest = next;
  kick();
}
function read(el) {
  // After something went wrong it stays sorry until the person tries again.
  if (!touched || !el.matches?.(".input")) return (look = null);
  if (secret(el)) {
    look = null;
    return feel(el.type === "password" ? "shut" : "peek");
  }
  const r = el.getBoundingClientRect(), c = cv.getBoundingClientRect();
  const wide = W >= 900, at = Math.min(1, el.value.length / 22), y = (r.top + r.height / 2 - c.top) / Math.max(1, innerHeight) - 0.5;
  look = el.value ? { x: wide ? -1.5 + at * 0.7 : -0.9 + at * 1.8, y: wide ? y * 2.4 : 1.3 } : null;
  feel("awake");
}
addEventListener("focusin", (e) => read(e.target));
addEventListener("focusout", () => {
  look = null;
  feel(touched && start === "sorry" ? "awake" : start);
});
addEventListener("input", (e) => {
  touched = true;
  read(e.target);
  beats.push({ at: 0 });
  if (beats.length > 6) beats.shift();
  // Six digits are a whole code: no need to press anything.
  if (e.target.id === "otp" && /^\d{6}$/.test(e.target.value)) e.target.form.requestSubmit();
});
new MutationObserver(() => document.activeElement && document.querySelector(".input-group input:focus, .reveal:focus") && read(document.querySelector(".input-group input[type=text]") ?? document.querySelector(".input-group input")))
  .observe(document.body, { subtree: true, attributes: true, attributeFilter: ["type"] });
addEventListener("submit", (e) => {
  // The sixth digit already sent the code. Enter right after it must not send
  // it again, nor the empty field of the page that came back: each would count
  // as one more wrong code and lock the account for a while.
  const code = e.target.querySelector("#otp");
  if (off || (code && !code.value.trim())) return e.preventDefault();
  look = null;
  off = true;
  beats.push({ at: 0 });
  feel("happy");
});
// Back through the browser's history: the page as it was.
addEventListener("pageshow", (e) => {
  if (!e.persisted) return;
  off = false;
  for (const b of document.querySelectorAll("[type=submit]:disabled")) b.disabled = false;
  feel(start);
});
// A wrong password: the name is there, so the password is what to type.
const name = document.querySelector("#username");
if (start === "sorry" && name?.value) document.querySelector("#password")?.focus();
if (document.activeElement) read(document.activeElement);
