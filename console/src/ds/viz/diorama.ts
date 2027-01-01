// A solid picture that lives (E-1770): it leans to the pointer, its parts
// drop into place, the one looked at rises, and what is written on them lies
// on them. Whoever shows one builds its parts; this keeps them moving. It
// works in the painter's worker (painter.ts): the page asks for each picture
// and never waits for it (solid.ts).
import type { RGB } from "../motion";
import { nimble, stage, T, type Moved, type Stage } from "./stage";
import { lying, RISE, TURN, type Box } from "./view";

/** The look's colors: its gradient, and any color the styles name. */
export type Look = { dark: boolean; ramp: RGB[]; css: (color: string) => RGB };
/** One thing that stands there and rises by itself. */
export type Part = { key: string; body: T.Object3D; /** What is written on it: where its top is, seen from the body. */ up?: number; /** It rises for these too. */ also?: string[]; /** It lies in what fills and comes up with it. */ fills?: boolean; /** Others stand on it: it only comes down with them and is nothing to point at. */ base?: boolean; /** When it drops as the picture opens, in seconds, where that is not simply after the one before. */ at?: number; /** How high above its place it is right now, on its way somewhere. */ over?: () => number };
export type Set = { all: T.Group; parts: Part[]; /** How far to each side the light has to reach. */ reach: number; /** The height the picture is centered on. */ mid: number; /** Called while it comes up, from 0 to 1: what fills. */ fill?: (k: number) => void; /** How much of it fills in a second. */ pace?: number; /** When the first part drops, and how long after it the next, in seconds. */ drop?: [number, number]; /** With another one it fills anew. */ play?: string };
export type Build = (data: never, c: Look) => Set;

/** What the page wants to see next. */
export type Ask = { /** Says when it has to be built anew. */ key: string; w: number; h: number; dpr: number; /** The time since the last one, in seconds. */ dt: number; /** How far it turns to the pointer. */ lean: number; hot: string; /** How far the one looked at rises. */ lift: number; /** What is lit on it is drawn by the page: without a graphics card nothing has to rise as well. */ firm?: boolean; /** Whether things may move. */ moving: boolean };
export type Seen = { image?: ImageBitmap; /** Where what is written on each part lies, and how much of it shows. */ at: [key: string, matrix: string, shown: number][]; /** After it was built: where its parts stand, for the pointer. */ boxes?: Box[]; mid: number; /** Nothing moves any more: the same ask gives the same picture. */ still: boolean };

/** From how far above a part drops; what others stand on is heavy and comes from less far. */
const HIGH = 60, LOW = 34;
/** A swing is worked out in steps this short, so that it is the same on a slow computer. */
const STEP = 1 / 240;
type Move = { y: number; v: number; wait: number; base: number };

/** How much room each part takes where it stands. */
function boxes({ all, parts, mid }: Set): Box[] {
  const [y, turn] = [all.position.y, all.rotation.y], one = new T.Box3(), part = new T.Box3();
  all.position.y = all.rotation.y = 0;
  all.updateMatrixWorld(true);
  const out = parts.flatMap((p): Box[] => {
    part.makeEmpty();
    // Its soft shadow is no part of it; what is only an outline casts none and is.
    p.body.traverse((o) => (o as T.Mesh).isMesh && (o.castShadow || o.userData.outline) && part.union(one.setFromObject(o)));
    return p.fills || p.base || part.isEmpty() ? [] : [{ key: p.key, min: part.min.toArray(), max: part.max.toArray() }];
  });
  [all.position.y, all.rotation.y] = [y, turn];
  return out;
}

/** One picture, kept from one ask to the next. */
export function diorama() {
  let on: Stage | undefined, set: Set | undefined, made = "", lean = 0, level = 0, stood = "", size = "";
  let moves = new Map<string, Move>();
  return {
    async see(q: Ask, build: (c: Look) => Set, c: Look): Promise<Seen> {
      const { w, h, dt } = q, up = q.firm && !nimble() ? 0 : q.lift;
      let moved: Moved = "", fresh: Box[] | undefined;
      if (q.key !== made) {
        const was = set, old = moves, next = build(c);
        on?.dispose();
        on = stage(RISE, next.reach, c.dark);
        lean = 0; // as a new stage is looked at
        const live = q.moving && nimble(), first = !was && live;
        set = next;
        on.scene.add(set.all);
        set.all.rotation.y = TURN;
        set.all.position.y = -set.mid;
        const [from, each] = set.drop ?? [0.15, 0.05];
        let late = 0;
        // What was there keeps moving, and glides to where it stands now; what is new comes down.
        const same = live && size === `${w} ${h}`;
        moves = new Map(set.parts.map((p, i) => {
          const m = old.get(p.key), base = p.body.position.y;
          if (m) return [p.key, { ...m, y: same ? m.base + m.y - base : m.y, base }];
          const drops = live && !p.fills && (first || !p.base);
          return [p.key, drops ? { y: p.base ? LOW : HIGH, v: 0, wait: first ? (p.at ?? from + i * each) : late++ * each, base } : { y: 0, v: 0, wait: 0, base }];
        }));
        size = `${w} ${h}`;
        made = q.key;
        moved = "parts";
        level = first || (live && set.play !== was?.play) ? 0 : was ? level : 1;
        fresh = boxes(set);
        set.fill?.(level === 1 ? 1 : 1 - (1 - level) ** 3);
        await on.ready();
      }
      const { parts, mid } = set!, live = q.moving && nimble(), turned = live ? q.lean : 0;
      if (Math.abs(turned - lean) > 1e-5) {
        on!.look((lean = turned));
        moved ||= "view";
      }
      if (level < 1) {
        level = live ? Math.min(1, level + dt * (set!.pace ?? 0.9)) : 1;
        set!.fill?.(1 - (1 - level) ** 3);
        moved = "parts";
      }
      const cy = h / 2 + mid * Math.cos(RISE), at: Seen["at"] = [];
      let waits = false;
      for (const p of parts) {
        const m = moves.get(p.key)!, b = p.body.position, lies = () => lying(TURN + lean, b.x, b.y + p.up!, b.z, w / 2, cy);
        if (p.fills) {
          at.push([p.key, lies(), level]);
          continue;
        }
        const to = !p.base && q.hot && (q.hot === p.key || p.also?.includes(q.hot)) ? up : 0;
        m.wait -= dt;
        if (!live) [m.y, m.v, m.wait] = [to, 0, 0];
        else if (m.wait > 0) waits = true;
        else if (Math.abs(m.y - to) > 0.02 || Math.abs(m.v) > 0.02) {
          for (let left = dt; left > 1e-6; left -= STEP) {
            const t = Math.min(STEP, left);
            m.v += ((to - m.y) * 190 - m.v * 21) * t;
            m.y += m.v * t;
          }
          moved = "parts";
        } else m.y = to;
        // It lands and springs back a hair, it never sinks in; what rises from below may.
        if (m.y < -1 && m.v < 0) [m.y, m.v] = [-1, -m.v * 0.2];
        b.y = m.base + m.y + (p.over?.() ?? 0);
        const there = m.wait <= 0;
        if (p.body.visible !== there) moved = "parts";
        p.body.visible = there;
        if (p.up !== undefined) at.push([p.key, lies(), there ? Math.min(1, Math.max(0, 1.4 - m.y / HIGH)) : 0]);
      }
      // Where nothing runs, what one looks at still jumps to its place.
      const stands = `${live} ${up ? q.hot : ""}`, still = !moved && !waits;
      const image = on!.draw(w, h, q.dpr, moved || (stands !== stood ? "parts" : ""), still || !live);
      stood = stands;
      return { image, at, boxes: fresh, mid, still };
    },
    stop: () => on?.dispose(),
  };
}
