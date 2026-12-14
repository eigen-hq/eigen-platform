<script lang="ts">
  // The knowledge of the cell as a cloud one moves through (E-468): every
  // entry a point, near what it belongs to, the apps as groups with their
  // names. It stands still until the person moves it: drag turns, scroll or
  // pinch goes closer, a press flies to a point and lights what is linked
  // with it. The list beside it says the same in words; this is hidden from
  // screen readers.
  import type { Snippet } from "svelte";
  import type { components } from "../lib/api/schema";
  import { layout, type Layout } from "../lib/cloud/layout";
  import { NEAR, project, rgb, scene, view, type Ball, type Eye, type Paint, type Scene, type Thread, type View } from "../lib/cloud/scene";
  import { theme } from "../lib/theme/theme.svelte";

  type Graph = components["schemas"]["ContextGraph"];
  let {
    graph,
    groupOf,
    nameOf,
    mark,
    behind,
    selected,
    matches,
    inset,
    onpick,
    ongroup,
    onleave,
    onfail,
  }: {
    graph: Graph;
    groupOf: (e: Graph["entries"][number]) => string;
    nameOf: (group: string) => string;
    mark: Snippet<[string, number]>;
    // The group that stays in the background.
    behind: string;
    selected: string | null;
    matches: ReadonlySet<string> | null;
    // What lies over the picture: the middle is the middle of the rest.
    inset: { left: number; right: number; top: number; bottom: number };
    onpick: (id: string) => void;
    ongroup: (group: string) => void;
    onleave: () => void;
    onfail: () => void;
  } = $props();

  let canvas: HTMLCanvasElement;
  let stage: HTMLDivElement;
  let names = $state<HTMLElement[]>([]);
  let titles = $state<HTMLElement[]>([]);
  const TITLES = 44;

  const still = matchMedia("(prefers-reduced-motion: reduce)");
  let gl: Scene | null = null;
  let size = { width: 0, height: 0 };

  // The picture's data, made anew when the entries change.
  // Connecting two entries leaves every point where it is: only new or gone
  // entries make the places anew.
  let kept: { of: string; at: Layout } | null = null;
  const placed = $derived.by(() => {
    const of = graph.entries.map((e) => `${e.id} ${groupOf(e)}`).join();
    // The guide is the same in every cell: it takes less room than the company's own.
    if (kept?.of !== of) kept = { of, at: layout(graph.entries.map((e) => ({ id: e.id, group: groupOf(e), scale: groupOf(e) === behind ? 0.62 : 1 })), graph.links) };
    const at = kept.at;
    const index = new Map(graph.entries.map((e, i) => [e.id, i]));
    const near: number[][] = graph.entries.map(() => []);
    const links = graph.links.flatMap((l) => {
      const [a, b] = [index.get(l.from), index.get(l.to)];
      if (a === undefined || b === undefined) return [];
      near[a]!.push(b);
      near[b]!.push(a);
      return [[a, b] as const];
    });
    const group = new Map(at.groups.map((g, i) => [g.key, i]));
    const balls: Ball[] = graph.entries.map((_, i) => ({ x: at.at[i * 3]!, y: at.at[i * 3 + 1]!, z: at.at[i * 3 + 2]!, r: at.size[i]! }));
    const groupIndex = graph.entries.map((e) => group.get(groupOf(e))!);
    // Threads between the same two groups run together, like a cable.
    const thread = (a: number, b: number, sa: number, sb: number, width: number): Thread => {
      const [p, q, g, h] = [balls[a]!, balls[b]!, at.groups[groupIndex[a]!]!, at.groups[groupIndex[b]!]!];
      const half = [(p.x + q.x) / 2, (p.y + q.y) / 2, (p.z + q.z) / 2] as const;
      const toward = g === h ? [g.x, g.y, g.z] : [(g.x + h.x) * 0.36, (g.y + h.y) * 0.36, (g.z + h.z) * 0.36];
      const k = g === h ? 0.22 : 0.72;
      return { from: p, to: q, mid: [half[0] + (toward[0]! - half[0]) * k, half[1] + (toward[1]! - half[1]) * k, half[2] + (toward[2]! - half[2]) * k], a: sa, b: sb, width };
    };
    // The landmarks one reads from afar: all of a few, else those with the most links.
    const own = balls.map((_, i) => i).filter((i) => groupOf(graph.entries[i]!) !== behind);
    const hubs = own.length <= 14 ? own : own.filter((i) => near[i]!.length > 4).sort((a, b) => near[b]!.length - near[a]!.length).slice(0, 7);
    return { ...at, index, near, links, balls, thread, hubs, in: groupIndex };
  });

  // The eye, and the flight it is on.
  let eye: Eye = { x: 0, y: 0, z: 0, yaw: 0.5, pitch: 0.22, dist: 20 };
  let flight: { from: Eye; to: Eye; start: number; ms: number; arc: number } | null = null;
  let hover: number | null = null;
  // How bright each point is, 0 stepped back to 2 lit, and where it goes.
  let light = new Float32Array();
  let goal = new Float32Array();
  let asked = 0;

  const free = () => ({ width: Math.max(160, size.width - inset.left - inset.right), height: Math.max(160, size.height - inset.top - inset.bottom) });
  const look = (e: Eye): View => {
    const f = free();
    return view(e, size.width, size.height, inset.left + f.width / 2, inset.top + f.height / 2);
  };
  /** How far away from its middle the eye must be for these balls, but for a stray one in many, to be in the free part of the picture. */
  function fit(e: Omit<Eye, "dist">, list: Ball[], least: number, air = 34) {
    const f = free();
    const [l, t, r, b] = [inset.left + air, inset.top + air, inset.left + f.width - air, inset.top + f.height - air];
    const most = clampDist(Infinity);
    for (let dist = least; dist < most; dist *= 1.06) {
      const v = look({ ...e, dist });
      const out = list.filter((p) => {
        const s = project(v, p.x, p.y, p.z);
        return s.far < NEAR || s.x < l || s.x > r || s.y < t || s.y > b;
      }).length;
      if (out <= list.length * 0.005) return dist;
    }
    return most;
  }
  const whole = (yaw = eye.yaw): Eye => {
    const on = { x: 0, y: 0, z: 0, yaw, pitch: eye.pitch };
    return { ...on, dist: fit(on, placed.balls, 6) };
  };
  /** The first look: a little from the side, the group behind at the back. */
  const first = () => {
    const g = placed.groups.length > 1 ? placed.groups.find((x) => x.key === behind) : undefined;
    return whole(g ? Math.atan2(-g.x, -g.z) + 0.5 : 0.5);
  };

  function fly(to: Eye) {
    if (still.matches || !size.width) {
      eye = to;
      flight = null;
      light.set(goal);
    } else {
      const hop = Math.hypot(to.x - eye.x, to.y - eye.y, to.z - eye.z);
      // A long way rises a little above the cloud, so one sees where to.
      flight = { from: { ...eye }, to, start: 0, ms: Math.min(1100, 480 + hop * 45), arc: Math.max(0, hop - Math.max(eye.dist, to.dist)) * 0.45 };
    }
    ask();
  }
  export const showAll = () => fly(whole());
  export function closer(factor: number) {
    fly({ ...eye, dist: clampDist(eye.dist * factor) });
  }
  const clampDist = (d: number) => Math.min(Math.max(d, 2.4), Math.max(30, placed.radius * 5));

  /** Looks at some points so that all of them are in the picture, from the side that shows them largest. */
  function frame(points: number[], on?: number) {
    const b = points.map((i) => placed.balls[i]!);
    const c = { x: 0, y: 0, z: 0 };
    for (const p of b) (c.x += p.x / b.length), (c.y += p.y / b.length), (c.z += p.z / b.length);
    if (on !== undefined) for (const k of ["x", "y", "z"] as const) c[k] = (c[k] + placed.balls[on]![k]) / 2;
    let best: Eye | null = null;
    let score = Infinity;
    for (const turn of [0, 0.35, -0.35, 0.7, -0.7, 1.05, -1.05]) {
      const to = { ...eye, ...c, yaw: eye.yaw + turn };
      const dist = fit(to, b, 5, 58);
      // Not for a little: a turn costs the person their bearings.
      if (dist * (1 + Math.abs(turn) * 0.22) < score) [best, score] = [{ ...to, dist }, dist * (1 + Math.abs(turn) * 0.22)];
    }
    fly(best!);
  }

  // What is lit: the entry picked and what is linked with it, or what the
  // search found, or all alike. Hovering lights a point and its threads.
  function relight() {
    const { near, index, links, thread, balls } = placed;
    if (light.length !== balls.length) [light, goal] = [new Float32Array(balls.length).fill(1), new Float32Array(balls.length).fill(1)];
    const on = selected === null ? undefined : index.get(selected);
    goal.fill(1);
    if (on !== undefined) {
      goal.fill(0);
      // One step further stays in sight: where one can go from there.
      for (const i of near[on]!) for (const j of near[i]!) goal[j] = 0.55;
      for (const i of near[on]!) goal[i] = 1.75;
      goal[on] = 2;
    } else if (matches) {
      goal.fill(0);
      for (const id of matches) if (index.has(id)) goal[index.get(id)!] = 1.8;
    }
    if (hover !== null && hover < goal.length) goal[hover] = 2;
    const lit: Thread[] = [];
    const from = (i: number, strong: number) => {
      for (const j of near[i]!) lit.push(thread(i, j, strong, strong * 0.55, 1.5));
    };
    if (on !== undefined) from(on, 0.95);
    if (hover !== null && hover !== on && hover < balls.length) from(hover, 0.6);
    gl?.threads(links.map(([a, b]) => thread(a, b, 1, 1, 1)), lit);
    if (still.matches) light.set(goal);
    ask();
  }

  const css = (name: string) => rgb(getComputedStyle(document.documentElement).getPropertyValue(`--color-${name}`));
  let paint: Paint;
  function repaint() {
    const bg = css("bg");
    paint =
      theme.dark
        ? { bg, shade: [0.17, 0.18, 0.25], lit: [0.72, 0.72, 0.82], deep: [0.56, 0.56, 0.6], bright: [1, 0.99, 0.96], thread: [0.56, 0.57, 0.7], line: [1, 0.99, 0.96], haze: [0.36, 0.38, 0.54], hazeAlpha: 0.26, glow: 0.5, dim: 0.34 }
        : { bg, shade: [0.36, 0.36, 0.45], lit: [0.93, 0.91, 0.89], deep: css("ink"), bright: [0.5, 0.51, 0.6], thread: [0.5, 0.48, 0.53], line: css("ink"), haze: [1, 1, 1], hazeAlpha: 0.75, glow: 0.9, dim: 0.3 };
    ask();
  }

  function ask() {
    if (!asked) asked = requestAnimationFrame(tick);
  }
  let last = 0;
  function tick(now: number) {
    asked = 0;
    let more = false;
    if (flight) {
      flight.start ||= now;
      const t = Math.min(1, (now - flight.start) / flight.ms);
      const s = t < 0.5 ? 4 * t ** 3 : 1 - (-2 * t + 2) ** 3 / 2;
      const { from, to, arc } = flight;
      const mix = (a: number, b: number) => a + (b - a) * s;
      eye = { x: mix(from.x, to.x), y: mix(from.y, to.y), z: mix(from.z, to.z), yaw: mix(from.yaw, to.yaw), pitch: mix(from.pitch, to.pitch), dist: mix(from.dist, to.dist) + arc * Math.sin(Math.PI * s) };
      if (t >= 1) flight = null;
      else more = true;
    }
    // Points light up and step back within a moment, then rest.
    const k = last ? 1 - Math.exp(-(now - last) / 90) : 0.2;
    for (let i = 0; i < light.length; i++) {
      const d = goal[i]! - light[i]!;
      if (Math.abs(d) < 0.01) light[i] = goal[i]!;
      else {
        light[i]! += d * Math.min(1, k);
        more = true;
      }
    }
    last = more ? now : 0;
    draw();
    if (more) ask();
  }

  let seen: View;
  let at4 = new Float32Array();
  let looks = new Float32Array();
  function draw() {
    if (!gl || !size.width || !paint) return;
    seen = look(eye);
    const { balls, groups, radius, index } = placed;
    const n = balls.length;
    const spot = balls.map((b) => project(seen, b.x, b.y, b.z));
    const order = Array.from({ length: n }, (_, i) => i).sort((a, b) => spot[b]!.far - spot[a]!.far);
    if (at4.length !== n * 4) [at4, looks] = [new Float32Array(n * 4), new Float32Array(n * 4)];
    const focused = selected !== null || matches !== null;
    // Many lit at once make room for their titles between them.
    const grow = selected !== null ? 0.28 : matches && matches.size > 12 ? -0.25 : 0.04;
    for (let k = 0; k < n; k++) {
      const i = order[k]!;
      const [b, l, kind, o] = [balls[i]!, light[i]!, graph.entries[i]!.kind, k * 4];
      at4[o] = b.x;
      at4[o + 1] = b.y;
      at4[o + 2] = b.z;
      at4[o + 3] = b.r * (1 + Math.max(0, l - 1) * grow);
      looks[o] = l > 1 ? l : 0.25 + 0.75 * placed.open[i]!;
      looks[o + 1] = l >= 1 ? 1 : paint.dim + (1 - paint.dim) * l;
      looks[o + 2] = kind === "person" || kind === "company" ? 1 : 0;
    }
    const on = selected === null ? undefined : index.get(selected);
    // A haze around each group, and the glow of the lamp.
    const [haze, hazeLooks] = [new Float32Array((groups.length + 1) * 4), new Float32Array((groups.length + 1) * 4)];
    groups.forEach((g, i) => {
      haze.set([g.x, g.y, g.z, g.r * 0.9 + 0.5], i * 4);
      hazeLooks.set([1, paint.hazeAlpha * (focused ? 0.4 : 1), 0, 1], i * 4);
    });
    if (on !== undefined) {
      const b = balls[on]!;
      haze.set([b.x, b.y, b.z, Math.max(1.1, eye.dist * 0.17)], groups.length * 4);
      hazeLooks.set([1, paint.glow * Math.max(0, light[on]! - 1), 0, 1], groups.length * 4);
    }
    gl.draw({
      view: seen, balls: at4, looks, count: n, haze, hazeLooks, hazes: groups.length + 1, paint,
      focus: eye.dist, lens: on !== undefined ? 22 : 9, lamp: on !== undefined ? [balls[on]!.x, balls[on]!.y, balls[on]!.z] : null, reach: Math.max(4, eye.dist * 0.5),
      strength: Math.min(0.75, 13 / Math.sqrt(placed.links.length + 1)) * (focused ? 0.28 : 1), fog: [eye.dist + radius * 0.1, eye.dist + radius * 2.1], dpr: Math.min(2, devicePixelRatio || 1),
    });
    write(spot);
  }

  // The words: the groups' names from afar, single titles as one comes
  // closer, the lit ones first, and none over another.
  const ruler = document.createElement("canvas").getContext("2d");
  const widths = new Map<string, number>();
  // The labels' width in the console's font, whichever the look picked.
  const face = () => getComputedStyle(document.documentElement).getPropertyValue("--font");
  function wide(text: string, font: string) {
    const key = font + text;
    if (!widths.has(key) && ruler) {
      ruler.font = font;
      widths.set(key, ruler.measureText(text).width);
    }
    return widths.get(key) ?? text.length * 7;
  }
  // Which of its places a word had last, so words do not hop as the cloud turns.
  const stood = new Map<string, number>();
  const short = (t: string) => (t.length > 34 ? `${t.slice(0, 32).trimEnd()}...` : t);
  function write(spot: ReturnType<typeof project>[]) {
    const { groups, balls, near, index } = placed;
    const taken: [number, number, number, number][] = [];
    // The points one looks at, which words cover only where nothing else is free.
    const calm = selected !== null || matches !== null;
    const seenNow = spot.flatMap((s, i) => {
      const r = balls[i]!.r * s.unit;
      const on = s.far > NEAR && (calm ? goal[i]! >= 1 : r > 3 && s.far < eye.dist * 1.25);
      return on && s.x > inset.left && s.x < size.width - inset.right && s.y > 0 && s.y < size.height ? [{ x: s.x, y: s.y, r }] : [];
    });
    const covers = (x: number, y: number, w: number, h: number) => {
      let n = 0;
      for (const c of seenNow) {
        const dx = c.x < x ? x - c.x : c.x > x + w ? c.x - x - w : 0;
        const dy = c.y < y ? y - c.y : c.y > y + h ? c.y - y - h : 0;
        if (dx * dx + dy * dy < c.r * c.r) n++;
      }
      return n;
    };
    /** The places in the order to try them: the fewest points covered, and where the word was before rather than a new one. */
    const order = (key: string, places: (readonly [number, number])[], w: number, h: number) =>
      places
        .map(([x, y], k) => ({ x, y, k, over: covers(x, y, w, h) }))
        .map((p) => ({ ...p, cost: p.over - (stood.get(key) === p.k ? 1.4 : 0) + p.k * 0.1 }))
        .sort((a, b) => a.cost - b.cost);
    const settleAt = (key: string, places: (readonly [number, number])[], w: number, h: number, free = false) => {
      const p = order(key, places, w, h).find((p) => !(free && p.over) && room(p.x, p.y, w, h));
      if (p) stood.set(key, p.k);
      return p;
    };
    const room = (x: number, y: number, w: number, h: number) => {
      // Not under what lies over the picture.
      if (x < inset.left - 6 || y < 8 || x + w > size.width - inset.right + 12 || y + h > size.height - 8) return false;
      if (y < inset.top && x + w > size.width - 480) return false;
      if (taken.some(([a, b, c, d]) => x < c && x + w > a && y < d && y + h > b)) return false;
      taken.push([x - 5, y - 3, x + w + 5, y + h + 3]);
      return true;
    };
    const on = selected === null ? undefined : index.get(selected);
    const title = (i: number, strong: boolean) => {
      const [s, text] = [spot[i]!, short(graph.entries[i]!.title.replace(/^Guide: /, ""))];
      const w = wide(text, strong ? `600 14px ${face()}` : `500 12.5px ${face()}`) + 4;
      const ring = graph.entries[i]!.kind === "person" || graph.entries[i]!.kind === "company";
      const r = balls[i]!.r * s.unit * (ring ? 1.75 : 1.2);
      const h = strong ? 20 : 17;
      const p = settleAt(graph.entries[i]!.id, [[s.x + r + 7, s.y - h / 2], [s.x - r - 7 - w, s.y - h / 2], [s.x - w / 2, s.y + r + 5], [s.x - w / 2, s.y - r - 5 - h], [s.x + r * 0.75 + 4, s.y + r * 0.6], [s.x + r * 0.75 + 4, s.y - r * 0.6 - h], [s.x - r * 0.75 - 4 - w, s.y + r * 0.6], [s.x - r * 0.75 - 4 - w, s.y - r * 0.6 - h]], w, h);
      if (p) return { text, x: p.x, y: p.y, w, h };
      return null;
    };
    const put: { i: number; text: string; x: number; y: number; w: number; h: number; strong: boolean; fade: number }[] = [];
    const add = (i: number, strong = false, fade = 1) => {
      if (put.length >= TITLES || spot[i]!.far < NEAR * 2 || put.some((p) => p.i === i)) return;
      const p = title(i, strong);
      if (p) put.push({ i, ...p, strong, fade });
    };
    if (on !== undefined) add(on, true);
    if (hover !== null) add(hover, true);
    const focused = calm;
    if (on !== undefined) [...near[on]!].sort((a, b) => spot[a]!.far - spot[b]!.far).forEach((i) => add(i));
    else if (matches) [...matches].forEach((id) => index.has(id) && add(index.get(id)!));
    const bright = new Set(focused ? placed.in.filter((_, i) => goal[i]! >= 1) : []);
    groups
      .map((g, i) => ({ g, i, s: project(seen, g.x, g.y, g.z) }))
      .sort((a, b) => Number(bright.has(b.i)) - Number(bright.has(a.i)) || b.g.n - a.g.n)
      .forEach(({ g, i, s }) => {
        const el = names[i];
        if (!el) return;
        // Inside a group its name has done its work.
        const big = g.r * s.unit;
        const px = Math.round(Math.min(24, Math.max(13, 10 + big * 0.1)) * (focused ? 0.8 : 1));
        const w = wide(nameOf(g.key), `600 ${px}px ${face()}`) + px * 1.6 + 8;
        const h = px * 1.5;
        const shown = s.far > NEAR && big < size.height * 0.75;
        const place = shown ? settleAt(g.key, [[s.x - w / 2, s.y - big * 0.85 - h], [s.x - w / 2, s.y - big * 1.15 - h], [s.x - w / 2, s.y + big * 0.85], [s.x - big - w, s.y - h / 2], [s.x + big, s.y - h / 2], [s.x - w / 2, s.y - h / 2]], w, h, focused) : undefined;
        el.style.visibility = place ? "visible" : "hidden";
        if (!place) return;
        el.style.transform = `translate(${place.x.toFixed(1)}px, ${place.y.toFixed(1)}px)`;
        el.style.fontSize = `${px}px`;
        el.style.opacity = !focused ? "1" : bright.has(i) ? "0.85" : "0.3";
      });
    if (!focused) {
      placed.hubs.forEach((i) => add(i));
      const eager = spot.map((s, i) => ({ i, px: balls[i]!.r * s.unit, far: s.far })).filter((p) => p.far > NEAR * 2 && p.px > 19 && Math.abs(p.far - eye.dist) / p.far < 0.75);
      eager.sort((a, b) => b.px - a.px);
      for (const p of eager.slice(0, 90)) add(p.i, false, Math.min(1, (p.px - 19) / 4 + 0.5));
    }
    written = put;
    titles.forEach((el, k) => {
      const p = put[k];
      el.style.visibility = p ? "visible" : "hidden";
      if (!p) return;
      if (el.textContent !== p.text) el.textContent = p.text;
      el.classList.toggle("strong", p.strong);
      el.classList.toggle("lit", focused);
      el.style.opacity = p.fade.toFixed(2);
      el.style.transform = `translate(${p.x.toFixed(1)}px, ${p.y.toFixed(1)}px)`;
    });
  }

  // The titles as last written: a press on one opens its point.
  let written: { i: number; x: number; y: number; w: number; h: number }[] = [];
  const titled = (x: number, y: number) => written.find((t) => x >= t.x && x <= t.x + t.w && y >= t.y && y <= t.y + t.h)?.i ?? null;

  // Which point is at a place of the canvas: the nearest to the eye among
  // those under it, with room for a finger around small ones.
  function at(x: number, y: number, slack = 9): number | null {
    if (!seen) return null;
    let best: number | null = null;
    let score = Infinity;
    placed.balls.forEach((b, i) => {
      const s = project(seen, b.x, b.y, b.z);
      if (s.far < NEAR) return;
      const r = b.r * s.unit;
      const off = Math.hypot(s.x - x, s.y - y) - r;
      if (off > slack) return;
      const now = Math.max(0, off) * 3 + s.far / eye.dist + (goal[i]! < 1 ? 4 : 0);
      if (now < score) [best, score] = [i, now];
    });
    return best;
  }
  function over(i: number | null) {
    if (hover === i) return;
    hover = i;
    canvas.style.cursor = i === null ? "grab" : "pointer";
    relight();
  }

  // The hand: one pointer turns, two pinch and shift, a press picks.
  const down = new Map<number, { x: number; y: number }>();
  let moved = 0;
  const local = (e: PointerEvent | WheelEvent) => {
    const r = canvas.getBoundingClientRect();
    return { x: e.clientX - r.left, y: e.clientY - r.top };
  };
  function shift(dx: number, dy: number) {
    const unit = seen.scale / eye.dist;
    for (const [k, i] of [["x", 0], ["y", 1], ["z", 2]] as const) eye[k] += (-dx * seen.right[i] + dy * seen.up[i]) / unit;
  }
  /** Goes closer toward what is at x, y; past the closest it flies on ahead. */
  function zoom(factor: number, x: number, y: number) {
    flight = null;
    const next = clampDist(eye.dist * factor);
    const k = 1 - next / eye.dist;
    const unit = seen.scale / eye.dist;
    const [dx, dy] = [(x - seen.cx) / unit, -(y - seen.cy) / unit];
    const on = factor < 1 && next === 2.4 ? (1 - factor) * 6 : 0;
    for (const [c, i] of [["x", 0], ["y", 1], ["z", 2]] as const) eye[c] += (dx * seen.right[i] + dy * seen.up[i]) * k + seen.ahead[i] * on;
    eye.dist = next;
    ask();
  }
  function press(e: PointerEvent) {
    canvas.setPointerCapture(e.pointerId);
    if (!down.size) moved = 0;
    down.set(e.pointerId, local(e));
    flight = null;
  }
  function move(e: PointerEvent) {
    const now = local(e);
    const was = down.get(e.pointerId);
    if (!was) {
      if (e.pointerType === "mouse") {
        over(at(now.x, now.y));
        if (hover === null) canvas.style.cursor = titled(now.x, now.y) === null ? "grab" : "pointer";
      }
      return;
    }
    const [dx, dy] = [now.x - was.x, now.y - was.y];
    moved += Math.abs(dx) + Math.abs(dy);
    if (down.size === 2) {
      const other = [...down].find(([id]) => id !== e.pointerId)![1];
      const [a, b] = [Math.hypot(was.x - other.x, was.y - other.y), Math.hypot(now.x - other.x, now.y - other.y)];
      shift(dx / 2, dy / 2);
      if (a > 10 && b > 10) zoom(a / b, (now.x + other.x) / 2, (now.y + other.y) / 2);
    } else if (moved > 4) {
      if (e.shiftKey || e.buttons === 2) shift(dx, dy);
      else {
        eye.yaw -= dx * 0.0052;
        eye.pitch = Math.max(-1.4, Math.min(1.4, eye.pitch + dy * 0.0052));
      }
      canvas.style.cursor = "grabbing";
    }
    down.set(e.pointerId, now);
    ask();
  }
  function lift(e: PointerEvent) {
    const p = down.get(e.pointerId);
    down.delete(e.pointerId);
    canvas.style.cursor = "grab";
    if (!p || down.size || moved > 4 || e.type === "pointercancel" || e.button === 2) return;
    const i = titled(p.x, p.y) ?? at(p.x, p.y, e.pointerType === "mouse" ? 9 : 18);
    if (i !== null) onpick(graph.entries[i]!.id);
    else if (selected !== null) onleave();
  }
  function wheel(e: WheelEvent) {
    e.preventDefault();
    const p = local(e);
    const lines = e.deltaMode === 1 ? 16 : 1;
    zoom(Math.exp(Math.max(-120, Math.min(120, e.deltaY * lines)) * (e.ctrlKey ? 0.011 : 0.0026)), p.x, p.y);
  }
  // The keys do what the hand does.
  function key(e: KeyboardEvent) {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    const turn: Record<string, [number, number]> = { ArrowLeft: [0.16, 0], ArrowRight: [-0.16, 0], ArrowUp: [0, -0.12], ArrowDown: [0, 0.12] };
    const t = turn[e.key];
    if (t) {
      flight = null;
      eye.yaw += t[0];
      eye.pitch = Math.max(-1.4, Math.min(1.4, eye.pitch + t[1]));
      ask();
    } else if (e.key === "+" || e.key === "=") closer(0.7);
    else if (e.key === "-") closer(1.4);
    else if (e.key === "Home" || e.key === "0") showAll();
    else if (e.key === "Escape" && selected !== null) onleave();
    else if (e.key === "Enter") {
      const i = at(seen.cx, seen.cy, 400);
      if (i !== null) onpick(graph.entries[i]!.id);
    } else return;
    e.preventDefault();
  }

  $effect(() => {
    try {
      gl = scene(canvas);
    } catch {
      gl = null; // a driver that takes no shader of ours: the list does it
    }
    if (!gl) return onfail();
    const lost = (e: Event) => (e.preventDefault(), onfail());
    canvas.addEventListener("webglcontextlost", lost);
    const watch = new ResizeObserver(([r]) => {
      const begin = !size.width;
      size = { width: r!.contentRect.width, height: r!.contentRect.height };
      if (begin) {
        relight();
        light.set(goal);
        eye = first();
        settle();
        // The first picture is there, not flown to.
        if (flight) [eye, flight] = [flight.to, null];
      }
      draw();
    });
    watch.observe(stage);
    return () => {
      canvas.removeEventListener("webglcontextlost", lost);
      watch.disconnect();
      cancelAnimationFrame(asked);
      gl?.free();
    };
  });
  // Where the eye goes for what is picked or found.
  function settle() {
    const on = selected === null ? undefined : placed.index.get(selected);
    if (on !== undefined) return frame([on, ...placed.near[on]!], on);
    const found = matches ? [...matches].flatMap((id) => placed.index.get(id) ?? []) : [];
    if (found.length) frame(found);
  }
  let was: { selected: string | null; matches: ReadonlySet<string> | null } | null = null;
  $effect(() => {
    void [placed, selected, matches];
    relight();
    const before = was;
    was = { selected, matches };
    if (!size.width || !before || (selected === before.selected && matches === before.matches)) return;
    if (selected === null && !matches && before.matches) showAll();
    else settle();
  });
  $effect(() => {
    void theme.dark;
    repaint();
  });
  $effect(() => {
    void inset;
    ask();
  });
</script>

<div class="stage" bind:this={stage}>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_interactive_element_to_noninteractive_role -->
  <canvas
    bind:this={canvas}
    tabindex="0"
    role="application"
    aria-label="The knowledge as a cloud of {graph.entries.length} points. Arrow keys turn it, plus and minus go closer and back, Enter opens the point in the middle, Escape leaves it. The list shows the same in words."
    onpointerdown={press}
    onpointermove={move}
    onpointerup={lift}
    onpointercancel={lift}
    onpointerleave={() => !down.size && over(null)}
    oncontextmenu={(e) => e.preventDefault()}
    onwheel={wheel}
    onkeydown={key}
  ></canvas>
  <div class="words" aria-hidden="true">
    {#each placed.groups as g, i (g.key)}
      <button class="name" tabindex="-1" bind:this={names[i]} onclick={() => ongroup(g.key)}>{@render mark(g.key, 1)}{nameOf(g.key)}</button>
    {/each}
    {#each { length: TITLES } as _, i (i)}<span class="title" bind:this={titles[i]}></span>{/each}
  </div>
</div>

<style>
  .stage,
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  canvas {
    display: block;
    cursor: grab;
    touch-action: none;
  }
  canvas:focus-visible {
    outline-offset: -3px;
  }
  .words {
    position: absolute;
    inset: 0;
    overflow: hidden;
    pointer-events: none;
  }
  .name,
  .title {
    position: absolute;
    top: 0;
    left: 0;
    visibility: hidden;
    white-space: nowrap;
    will-change: transform;
    text-shadow: 0 0 3px var(--color-bg), 0 0 8px var(--color-bg), 0 0 2px var(--color-bg);
  }
  .name {
    display: flex;
    align-items: center;
    gap: 0.4em;
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-ink);
    font-weight: 600;
    line-height: 1.5;
    letter-spacing: -0.015em;
    pointer-events: auto;
  }
  .title {
    color: color-mix(in srgb, var(--color-ink) 80%, var(--color-text));
    font-size: 12.5px;
    font-weight: 500;
    line-height: 17px;
  }
  .title:global(.lit) {
    color: var(--color-ink);
  }
  .title:global(.strong) {
    color: var(--color-ink);
    font-size: 14px;
    font-weight: 600;
    line-height: 20px;
  }
</style>
