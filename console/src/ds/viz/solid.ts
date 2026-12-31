// The page's side of a solid picture (E-1829): it says what is to be seen and
// where the pointer is, the painter (painter.ts) draws it in a worker of its
// own, and what comes back is only put into place. One picture is asked for
// at a time, so a slow computer shows fewer of them and stays quick itself.
import type { Kind } from "../../pages/solids";
import { box, hand, loop, palette, type Paint, type RGB } from "../motion";
import { placeOf } from "../where";
import type { Order, Reply } from "./painter";
import { pointed, type Box } from "./view";

/** What the pictures name themselves; what their data name comes along. */
const NAMED = ["--mute", "--hl3", "--warn", "--app-mono"].map((n) => `var(${n})`);
const COLOR = /^(#|var\(--|color-mix\(|rgb|hsl|okl)/;
function colors(data: unknown, c: Paint, out: Record<string, RGB> = Object.fromEntries(NAMED.map((n) => [n, c.css(n)]))): Record<string, RGB> {
  if (typeof data === "string") COLOR.test(data) && (out[data] = c.css(data));
  else if (data && typeof data === "object") for (const x of Object.values(data)) colors(x, c, out);
  return out;
}

let painter: Worker | undefined, count = 0;
const waiting = new Map<number, (r: Reply) => void>();
function hire(): Worker {
  if (painter) return painter;
  const w = (painter = new Worker(new URL("./painter.ts", import.meta.url), { type: "module" }));
  w.onmessage = ({ data }: MessageEvent<Reply>) => {
    const to = waiting.get(data.id);
    if (to) to(data);
    else if ("image" in data) data.image?.close();
  };
  // It did not come at all: every picture is left out, and the next page tries anew.
  w.onerror = (e) => {
    if (painter === w) painter = undefined;
    for (const [id, to] of [...waiting]) to({ id, failed: e.message });
    w.terminate();
  };
  return w;
}

/** While nothing else happens: the first picture then opens as smoothly as the next. */
export function warm(): void {
  const { dark, ramp } = palette()();
  hire().postMessage({ id: 0, warm: { dark, ramp } } satisfies Order);
}

export type Shown = { data: unknown; hot: string; lift?: number; /** It does not turn to the pointer: something drawn by the page lies on it. */ firm?: boolean };
const LIFT = 12;
/** Shows one in the canvas and keeps it alive. place lays what is written on a part onto it; none is called where this browser cannot draw in 3D. */
export function solid(el: HTMLCanvasElement, kind: Kind, get: () => Shown, place: (key: string, matrix: string, shown: number) => void, none: () => void) {
  const w = hire(), id = ++count, look = palette(), at = hand(el, el.parentElement!), out = el.getContext("bitmaprenderer")!;
  /** Where what is written on each part lies: it is moved only when that changed. */
  const laid = new Map<string, [matrix: string, shown: number]>();
  let boxes: Box[] = [], mid = 0;
  let data = "", from: unknown, seen: Paint | undefined, was = "", still = false, waits = false, again = false, time = 0, build = 0;
  const run = loop(el, (dt, _t, moving) => {
    const { w: wide, h, dpr } = box(el), c = look(), d = get();
    if (!wide || !h) return;
    at.ease(dt);
    // On a slow computer it takes larger steps, it does not take longer.
    time = Math.min(0.12, time + dt);
    // What stands still is asked for again only when the last one is here.
    if (waits) return void (again ||= !moving);
    const text = d.data === from ? data : JSON.stringify(d.data), fresh = text !== data, other = c !== seen;
    from = d.data;
    if (fresh || other) build++;
    const ask = { key: String(build), w: wide, h, dpr, lean: moving && !d.firm ? Math.round((at.x / wide - 0.5) * at.on * 0.12 * 1e4) / 1e4 : 0, hot: d.hot, lift: d.lift ?? LIFT, firm: d.firm, moving }, now = JSON.stringify(ask);
    if (still && now === was) return;
    const order: Order = { id, kind, ask: { ...ask, dt: time }, ...(fresh ? { data: text } : {}), ...(fresh || other ? { look: { dark: c.dark, ramp: c.ramp, colors: colors(d.data, c) } } : {}) };
    [data, seen, was, waits, time] = [text, c, now, true, 0];
    w.postMessage(order);
  }, 24);
  waiting.set(id, (r) => {
    waits = false;
    if ("failed" in r) {
      console.error("a picture was left out:", r.failed);
      stop();
      return none();
    }
    if (r.image) {
      // Handing it over leaves the canvas at 300 by 150, and the styles would press the picture into that shape.
      const { width, height } = r.image;
      if (el.width !== width || el.height !== height) [el.width, el.height] = [width, height];
      out.transferFromImageBitmap(r.image);
    }
    for (const [key, matrix, shown] of r.at) {
      const was = laid.get(key);
      if (was?.[0] === matrix && was[1] === shown) continue;
      laid.set(key, [matrix, shown]);
      place(key, matrix, shown);
    }
    // It begins to move once it is there, not while it was built.
    if (r.boxes) (boxes = r.boxes), (time = 0);
    mid = r.mid;
    still = r.still;
    if (again) (again = false), run.kick();
  });
  function stop() {
    if (!waiting.delete(id)) return;
    run.stop();
    at.stop();
    w.postMessage({ id, gone: true } satisfies Order);
  }
  return {
    kick: run.kick,
    stop,
    /** Something else is written on it now. */
    lay: () => laid.forEach((l, key) => place(key, ...l)),
    /** The part the pointer is at. */
    at(e: { clientX: number; clientY: number }): string {
      const r = placeOf(el), { w: wide, h } = box(el), d = get();
      return pointed(boxes, e.clientX - r.left - wide / 2, e.clientY - r.top - h / 2, mid, d.hot, d.lift ?? LIFT);
    },
  };
}
