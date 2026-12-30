// A solid picture that lives (E-1770): it leans to the pointer, its parts
// drop into place, the one looked at rises, and what is written on them lies
// on them. Whoever shows one builds its parts; this keeps them moving. It
// works in the painter's worker (painter.ts): the page asks for each picture
// and never waits for it (solid.ts).
import type { RGB } from "../motion";
import { nimble, stage, T, type Stage } from "./stage";
import { lying, RISE, TURN } from "./view";

/** The look's colors: its gradient, and any color the styles name. */
export type Look = { dark: boolean; ramp: RGB[]; css: (color: string) => RGB };
/** One thing that stands there and rises by itself. */
export type Part = { key: string; body: T.Object3D; /** What is written on it: where its top is, seen from the body. */ up?: number; /** It rises for these too. */ also?: string[]; /** It lies in what fills and comes up with it. */ fills?: boolean };
export type Set = { all: T.Group; parts: Part[]; /** How far to each side the light has to reach. */ reach: number; /** The height the picture is centered on. */ mid: number; /** Called while it comes up, from 0 to 1: what fills. */ fill?: (k: number) => void; /** How much of it fills in a second. */ pace?: number; /** When the first part drops, and how long after it the next, in seconds. */ drop?: [number, number]; /** With another one it fills anew. */ play?: string };
export type Build = (data: never, c: Look) => Set;

/** What the page wants to see next. */
export type Ask = { /** Says when it has to be built anew. */ key: string; w: number; h: number; dpr: number; /** The time since the last one, in seconds. */ dt: number; /** How far it turns to the pointer. */ lean: number; hot: string; /** How far the one looked at rises. */ lift: number; /** What is lit on it is drawn by the page: without a graphics card nothing has to rise as well. */ firm?: boolean; /** Whether things may move. */ moving: boolean };
export type Seen = { image?: ImageBitmap; /** Where what is written on each part lies, and how much of it shows. */ at: [key: string, matrix: string, shown: number][]; /** Nothing moves any more: the same ask gives the same picture. */ still: boolean };

/** One picture, kept from one ask to the next. */
export function diorama() {
  let on: Stage | undefined, set: Set | undefined, made = "", turn = TURN, level = 0, stood = "";
  let moves: { y: number; v: number; wait: number; base: number }[] = [];
  return {
    see(q: Ask, build: (c: Look) => Set, c: Look): Seen {
      const live = q.moving && nimble(), lean = live ? q.lean : 0, { w, h, dt } = q, up = q.firm && !nimble() ? 0 : q.lift;
      let moved = false;
      if (q.key !== made) {
        const first = !made && live, was = set?.play;
        on?.dispose();
        set = build(c);
        const [from, each] = set.drop ?? [0.15, 0.05];
        on = stage(RISE, set.reach, c.dark);
        on.scene.add(set.all);
        moves = set.parts.map((p, i) => ({ y: first ? 60 : 0, v: 0, wait: first ? from + i * each : 0, base: p.body.position.y }));
        made = q.key;
        moved = true;
        level = first || (live && set.play !== was) ? 0 : 1;
        set.fill?.(level);
      }
      const { all, parts, mid } = set!;
      if (Math.abs(TURN + lean - turn) > 1e-5) moved = true;
      all.rotation.y = turn = TURN + lean;
      all.position.y = -mid;
      if (!live && level < 1) {
        level = 1;
        set!.fill?.(1);
        moved = true;
      }
      if (level < 1) {
        level = Math.min(1, level + dt * (set!.pace ?? 0.9));
        set!.fill?.(1 - (1 - level) ** 3);
        moved = true;
      }
      const cy = h / 2 + mid * Math.cos(RISE), at: Seen["at"] = [];
      let waits = false;
      parts.forEach((p, i) => {
        const m = moves[i]!, b = p.body.position, lies = () => lying(turn, b.x, b.y + p.up!, b.z, w / 2, cy);
        if (p.fills) return void at.push([p.key, lies(), level]);
        const to = q.hot && (q.hot === p.key || p.also?.includes(q.hot)) ? up : 0;
        m.wait -= dt;
        if (!live) m.y = to;
        else if (m.wait > 0) waits = true;
        else if (Math.abs(m.y - to) > 0.02 || Math.abs(m.v) > 0.02) {
          m.v += ((to - m.y) * 190 - m.v * 21) * dt;
          m.y += m.v * dt;
          moved = true;
        }
        b.y = m.base + Math.max(-1, m.y);
        p.body.visible = m.wait <= 0 || !live;
        if (p.up !== undefined) at.push([p.key, lies(), p.body.visible ? Math.min(1, Math.max(0, 1.4 - m.y / 60)) : 0]);
      });
      // Where nothing runs, what one looks at still jumps to its place.
      const stands = `${live} ${up ? q.hot : ""}`, image = on!.draw(w, h, q.dpr, moved || stands !== stood);
      stood = stands;
      return { image, at, still: !moved && !waits };
    },
    stop: () => on?.dispose(),
  };
}
