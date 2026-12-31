// What everything that is drawn as it moves shares (E-584): the loading
// light, the map's strings and the knowledge cloud. One loop that rests
// while nobody can see it, the pointer as something with weight, a slow
// current that carries every point a little, and the look's colors.
import { theme } from "@cell/ui/theme";
import { moves } from "./alive";
import { placeOf } from "./where";
import type { Spark } from "./viz/stamps";

// One clock for all pictures on the page (E-1126). While someone points,
// types or scrolls, and for a moment after a picture changed, it draws every
// frame. After that a picture where light only breathes needs fewer for the
// same look, and every picture does while the person works in another window.
// The computer rests in between; one pace is drawn in one frame.
const TOUCHED = 2000, CHANGED = 4000;
type Run = { el: Element; /** When it is to be drawn again. */ next: number; step(now: number): void };
const runs = new Set<Run>();
/** How large each picture is. The browser says so once it has laid out the page; asking it each time would have it do that again for every frame (E-1910). */
const sizes = new WeakMap<Element, [number, number]>();
const sized = new ResizeObserver((all) => {
  for (const { target } of all) {
    sizes.set(target, [target.clientWidth, target.clientHeight]);
    kicks.get(target)?.();
  }
});
const kicks = new WeakMap<Element, () => void>();
let raf = 0, nap: ReturnType<typeof setTimeout> | 0 = 0, awake = 0, rest = 0;
function tick(now: number) {
  raf = 0;
  if (now < rest) return void (raf = requestAnimationFrame(tick));
  const began = performance.now();
  for (const r of [...runs]) if (now < awake || now > r.next - 5) r.step(now);
  // Pictures that take this computer long leave the page as long again for the pointer, the wheel and what is typed.
  const end = performance.now();
  rest = end - began > 12 ? 2 * end - began : 0;
  if (!runs.size) return;
  const wait = now < awake ? 0 : Math.min(...[...runs].map((r) => r.next)) - now;
  if (wait < 20) raf = requestAnimationFrame(tick);
  else nap = setTimeout(turn, wait - 9);
}
function turn() {
  if (nap) clearTimeout(nap);
  nap = 0;
  if (runs.size) raf ||= requestAnimationFrame(tick);
}
const touched = () => {
  awake = performance.now() + TOUCHED;
  if (nap) turn();
};
for (const e of ["pointermove", "pointerdown", "keydown", "wheel", "scroll"]) addEventListener(e, touched, { passive: true, capture: true });

/** Runs frame while the element is in sight and the look lets things move; kick() draws once more, also when all stands still. pace is how many frames a second look like every frame once nobody touches the page: 20 where things move a few pixels a second, 60 where they run. */
export function loop(el: Element, frame: (dt: number, t: number, live: boolean) => void, pace = 60) {
  let last = 0, seen = true, gone = false, t = Math.random() * 100, busy = 0;
  const run: Run = {
    el,
    next: 0,
    step(now) {
      const live = moves(), dt = Math.min(0.05, last ? (now - last) / 1000 : 0.016);
      last = now;
      if (live) t += dt;
      run.next = now < busy ? now : now + 1000 / (document.hasFocus() ? pace : Math.min(pace, 30));
      frame(dt, t, live);
      if (live && seen && !document.hidden) return;
      last = 0;
      runs.delete(run);
    },
  };
  const kick = () => {
    if (gone) return;
    busy = performance.now() + CHANGED;
    run.next = 0;
    runs.add(run);
    turn();
  };
  kicks.set(el, kick);
  sized.observe(el);
  const sight = new IntersectionObserver(([e]) => (seen = !!e?.isIntersecting) && kick());
  sight.observe(el);
  // Another tone or look, or the tab comes back.
  const look = new MutationObserver(kick);
  look.observe(document.documentElement, { attributes: true });
  document.addEventListener("visibilitychange", kick);
  kick();
  return {
    kick,
    stop() {
      gone = true;
      runs.delete(run);
      sized.unobserve(el);
      sight.disconnect();
      look.disconnect();
      document.removeEventListener("visibilitychange", kick);
    },
  };
}

export type Hand = { x: number; y: number; vx: number; vy: number; /** 0 away, 1 there; it comes and goes softly. */ on: number; ease(dt: number): void; stop(): void };
/** The pointer over an element, with a little weight: it follows, and leaves softly. */
export function hand(el: HTMLElement, area: HTMLElement = el): Hand {
  let tx = 0, ty = 0, over = false;
  const h: Hand = {
    x: 0, y: 0, vx: 0, vy: 0, on: 0,
    ease(dt) {
      const k = 1 - Math.exp(-dt * 14), px = h.x, py = h.y;
      h.x += (tx - h.x) * k;
      h.y += (ty - h.y) * k;
      h.vx = (h.x - px) / Math.max(dt, 0.001);
      h.vy = (h.y - py) / Math.max(dt, 0.001);
      h.on += ((over ? 1 : 0) - h.on) * (1 - Math.exp(-dt * (over ? 8 : 3)));
    },
    stop() {
      area.removeEventListener("pointermove", move);
      area.removeEventListener("pointerleave", away);
    },
  };
  const move = (e: PointerEvent) => {
    if (e.pointerType === "touch") return;
    const r = placeOf(el);
    tx = e.clientX - r.left;
    ty = e.clientY - r.top;
    if (!over && h.on < 0.05) [h.x, h.y] = [tx, ty];
    over = true;
  };
  const away = () => (over = false);
  area.addEventListener("pointermove", move, { passive: true });
  area.addEventListener("pointerleave", away);
  return h;
}

/** A slow current: sines that never line up, so nothing repeats to the eye. */
export const drift = (a: number, b: number, t: number) => Math.sin(a * 1.7 + t * 0.9) * 0.5 + Math.sin(b * 2.3 - t * 0.63 + a) * 0.3 + Math.sin((a + b) * 0.9 + t * 1.31) * 0.2;

/** A seeded random number, so the same thing looks the same each time. */
export function dice(seed: number) {
  let s = seed;
  return () => ((s = (s * 16807) % 2147483647), s / 2147483647);
}

export type RGB = [number, number, number];
const probe = document.createElement("canvas").getContext("2d", { willReadFrequently: true })!;
const read = new Map<string, RGB>();
/** Any CSS color as 0 to 255, also one the tokens mix. */
export function rgb(css: string): RGB {
  let c = read.get(css);
  if (!c) {
    probe.canvas.width = probe.canvas.height = 1;
    probe.clearRect(0, 0, 1, 1);
    probe.fillStyle = "#888";
    probe.fillStyle = css;
    probe.fillRect(0, 0, 1, 1);
    const [r, g, b] = probe.getImageData(0, 0, 1, 1).data;
    read.set(css, (c = [r!, g!, b!]));
  }
  return c;
}
const blend = (a: RGB, b: RGB, k: number): RGB => [a[0] + (b[0] - a[0]) * k, a[1] + (b[1] - a[1]) * k, a[2] + (b[2] - a[2]) * k];

const light = (c: RGB) => (0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]) / 255;
/** A color that still shows on the look's ground: a dark brand glows on dark, a pale one deepens on paper. */
export function shown(c: RGB, dark: boolean): RGB {
  const l = light(c);
  if (dark) return l < 0.42 ? blend(c, [255, 255, 255], (0.42 - l) * 1.1) : c;
  return l > 0.55 ? blend(c, [0, 0, 0], (l - 0.55) * 0.9) : c;
}

const STEPS = 24;
export type Paint = { ink: RGB; surface: RGB; accent: RGB; bad: RGB; ok: RGB; /** The look's gradient, in steps. */ ramp: RGB[]; dark: boolean; /** Any color the styles name, resolved. */ css: (color: string) => RGB };
/** How far along the gradient what is fine goes: green over blue to violet. Orange and red mean something to do (E-587). */
export const CALM = 0.5;

let stamp: string | undefined, looks: [Paint?, Paint?] = [];
/** The look's colors, as numbers for a canvas, read again only when the look changed and once for all pictures; whole takes the gradient to its end, for a picture that tells no state. */
export function palette(whole = false): () => Paint {
  return () => {
    const root = document.documentElement, now = root.getAttribute("style") ?? "";
    if (now !== stamp) [stamp, looks] = [now, []];
    return (looks[+whole] ??= paint(root, whole));
  };
}
const asked = document.createElement("i");
asked.style.display = "none";
/** A color made of the look's own. On an element that stays, unlike the pictures, and that nothing lays out. */
function mixed(color: string): RGB {
  if (!asked.isConnected) document.documentElement.append(asked);
  asked.style.color = color;
  return rgb(getComputedStyle(asked).color);
}
function paint(root: HTMLElement, whole: boolean): Paint {
  const s = getComputedStyle(root), v = (n: string) => rgb(s.getPropertyValue(n).trim() || "#888"), dark = root.style.colorScheme !== "light", known = new Map<string, RGB>();
  return {
    ink: v("--ink"), surface: v("--surface"), accent: v("--accent"), bad: v("--bad"), ok: v("--ok"), dark,
    ramp: Array.from({ length: STEPS }, (_, i) => rgb(theme.ramp((i / (STEPS - 1)) * (whole ? 1 : CALM)))),
    css(color) {
      let c = known.get(color);
      if (!c) {
        const name = /^var\((--[\w-]+)\)$/.exec(color)?.[1];
        known.set(color, (c = name ? v(name) : color.includes("var(") ? mixed(color) : rgb(color)));
      }
      return c;
    },
  };
}
/** A color along the gradient, 0 to 1. */
export const along = (ramp: RGB[], k: number): RGB => ramp[Math.max(0, Math.min(ramp.length - 1, Math.round(k * (ramp.length - 1))))]!;

/** A soft point of light, drawn once and stamped from then on. */
export function spark(c: RGB, core = 0.16): Spark {
  const S = 32, el = new OffscreenCanvas(S, S), x = el.getContext("2d")!;
  const g = x.createRadialGradient(S / 2, S / 2, 0, S / 2, S / 2, S / 2), at = (a: number) => `rgba(${c.map(Math.round).join()},${a})`;
  g.addColorStop(0, at(1));
  g.addColorStop(core, at(0.95));
  g.addColorStop(core + 0.12, at(0.3));
  g.addColorStop(1, at(0));
  x.fillStyle = g;
  x.fillRect(0, 0, S, S);
  return { img: el.transferToImageBitmap(), c, core };
}

const LIGHTS = 24;
const glows = new WeakMap<Paint, Spark[]>();
/** Points of light along the look's gradient, painted again only when the look changes and shared by all pictures; in plain ink where the look is calm. */
export function lights(): (c: Paint) => Spark[] {
  return (c) => {
    let out = glows.get(c);
    if (!out) glows.set(c, (out = Array.from({ length: LIGHTS }, (_, i) => spark(theme.level ? along(c.ramp, i / (LIGHTS - 1)) : c.ink))));
    return out;
  };
}
/** The point of light for a place along the gradient, 0 to 1. */
export const lit = (of: Spark[], k: number) => of[Math.max(0, Math.min(LIGHTS - 1, Math.floor(k * LIGHTS)))]!;
/** A normal spread around 0, about -1 to 1. */
export const spread = (r: () => number) => (r() + r() + r() - 1.5) / 1.5;

/** The size of its box in CSS pixels, and how fine the screen is. */
export function box(el: Element, most = 2): { w: number; h: number; dpr: number } {
  const [w, h] = sizes.get(el) ?? [el.clientWidth, el.clientHeight];
  return { w, h, dpr: Math.min(most, devicePixelRatio || 1) };
}
/** Sizes a canvas to its box in device pixels; answers its size in CSS pixels. */
export function fit(el: HTMLCanvasElement, most = 2): { w: number; h: number; dpr: number } {
  const { w, h, dpr } = box(el, most);
  const [W, H] = [Math.round(w * dpr), Math.round(h * dpr)];
  if (el.width !== W || el.height !== H) [el.width, el.height] = [W, H];
  return { w, h, dpr };
}
