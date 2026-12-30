// A solid picture that lives (E-1770): it leans to the pointer, its parts
// drop into place, the one looked at rises, and what is written on them lies
// on them. Whoever shows one builds its parts; this keeps them moving.
import { fit, hand, loop, palette } from "../motion";
import { nimble, ready, stage, T, type Stage } from "./stage";
import { lying, RISE, TURN } from "./view";

export type Look = ReturnType<ReturnType<typeof palette>>;
/** One thing that stands there and rises by itself. */
export type Part = { key: string; body: T.Object3D; /** What is written on it: where its top is, seen from the body. */ up?: number };
export type Set = { all: T.Group; parts: Part[]; /** How far to each side the light has to reach. */ reach: number; /** The height the picture is centered on. */ mid: number; /** Called while it comes up, from 0 to 1: what fills. */ fill?: (k: number) => void };
export type Shown<D> = { data: D; /** Says when it has to be built anew. */ key: string; hot: string; /** How far the one looked at rises. */ lift?: number };

export function diorama<D>(el: HTMLCanvasElement, get: () => Shown<D>, build: (d: D, c: Look) => Set, place: (key: string, matrix: string, shown: number) => void) {
  ready();
  const look = palette(), at = hand(el, el.parentElement!);
  let on: Stage | undefined, set: Set | undefined, made = "", turn = TURN, level = 0;
  let moves: { y: number; v: number; wait: number; base: number }[] = [];
  let stood = "";
  const run = loop(el, (dt, _t, moving) => {
    const live = moving && nimble();
    const { w, h, dpr } = fit(el), c = look(), d = get();
    if (!w || !h) return;
    const key = `${d.key} ${c.dark} ${c.ramp.join()}`;
    let moved = false;
    if (key !== made) {
      const first = !made && live;
      on?.dispose();
      set = build(d.data, c);
      on = stage(RISE, set.reach, c.dark);
      on.scene.add(set.all);
      moves = set.parts.map((p, i) => ({ y: first ? 60 : 0, v: 0, wait: first ? 0.15 + i * 0.05 : 0, base: p.body.position.y }));
      made = key;
      moved = true;
      if (first) level = 0;
      else level = 1;
      set.fill?.(level);
    }
    at.ease(dt);
    const lean = live ? (at.x / w - 0.5) * at.on * 0.12 : 0;
    if (Math.abs(TURN + lean - turn) > 1e-5) moved = true;
    set!.all.rotation.y = turn = TURN + lean;
    set!.all.position.y = -set!.mid;
    if (!live && level < 1) {
      level = 1;
      set!.fill?.(1);
      moved = true;
    }
    if (level < 1) {
      level = Math.min(1, level + dt * 0.9);
      set!.fill?.(1 - (1 - level) ** 3);
      moved = true;
    }
    const cy = h / 2 + set!.mid * Math.cos(RISE);
    set!.parts.forEach((p, i) => {
      const m = moves[i]!, to = d.hot === p.key ? (d.lift ?? 12) : 0;
      m.wait -= dt;
      if (!live) m.y = to;
      else if (m.wait <= 0 && (Math.abs(m.y - to) > 0.02 || Math.abs(m.v) > 0.02)) {
        m.v += ((to - m.y) * 190 - m.v * 21) * dt;
        m.y += m.v * dt;
        moved = true;
      }
      p.body.position.y = m.base + Math.max(-1, m.y);
      p.body.visible = m.wait <= 0 || !live;
      if (p.up !== undefined) place(p.key, lying(turn, p.body.position.x, p.body.position.y + p.up, p.body.position.z, w / 2, cy), p.body.visible ? Math.min(1, Math.max(0, 1.4 - m.y / 60)) : 0);
    });
    // Where nothing runs, what one looks at still jumps to its place.
    const stands = `${live} ${d.hot}`;
    on!.draw(el, w, h, dpr, moved || stands !== stood);
    stood = stands;
  }, 24);
  return {
    kick: run.kick,
    stop() {
      run.stop();
      at.stop();
      on?.dispose();
    },
  };
}
