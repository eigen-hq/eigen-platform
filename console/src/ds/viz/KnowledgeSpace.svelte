<script lang="ts">
  // The knowledge as a living memory (E-468, E-584): a cloud that breathes
  // and turns slowly, each app its own region in it. Thoughts run along the
  // threads from entry to entry, also from where the pointer is. Drag turns
  // it, the wheel or two fingers fly in, a tap brings an entry forward.
  // cloud.ts draws the matter on the graphics card; the canvas over it the
  // logos, the entries up close and the names. With a look that stands
  // still, or reduced motion, it stands still and jumps instead of flying.
  import { untrack } from "svelte";
  import { around, BODY, drifting, project, type Cam, type KEdge, type KNode, type P3 } from "../../lib/kg3";
  import { theme } from "@cell/ui/theme";
  import { moves } from "../alive";
  import { icons } from "@cell/ui/icons";
  import { along, fit as size, hand, loop, palette, rgb, shown, type RGB } from "../motion";
  import { matter, type Matter } from "./cloud";

  let {
    nodes,
    edges,
    pos,
    selected = "",
    lit = null,
    colorOf,
    pathOf,
    imageOf,
    onpick = () => {},
    mini = false,
    area,
  }: {
    nodes: KNode[];
    edges: KEdge[];
    pos: Map<string, P3>;
    selected?: string;
    /** What a search found: the rest steps back. */
    lit?: Set<string> | null;
    /** A group's brand color and logo path (24 x 24), when it has them. */
    colorOf: (group: string) => string | undefined;
    pathOf: (group: string) => string | undefined;
    /** Its logo as a picture, when it has no path. */
    imageOf: (group: string) => string | undefined;
    onpick?: (id: string) => void;
    /** A small one to look at, such as on Start: no names, no controls. */
    mini?: boolean;
    /** Where the pointer counts, for a small one. */
    area?: HTMLElement;
  } = $props();

  let cv = $state<HTMLCanvasElement>(), gl = $state<HTMLCanvasElement>();
  const cam: Cam = { yaw: 0.5, pitch: -0.2, dist: 1500, tx: 0, ty: 0, tz: 0 };
  /** The camera with the lean towards the pointer: what is drawn and picked. */
  let view: Cam = { ...cam };
  type Goal = { tx: number; ty: number; tz: number; dist: number; yaw?: number };
  let goal: Goal | null = null;
  let spin = $state(true);
  let hover = "", w = 0, h = 0, now = 0, much = 1;
  let kick = () => {};
  let cloud: Matter | undefined;

  /** Where the camera sees the whole body. */
  function home(): Goal {
    const [W, H, edge] = [w || 900, h || 620, mini ? 6 : 34], F = Math.min(W, 900) * 0.62;
    // Its crown reaches further than its base, so the middle lies a little up.
    return { tx: 0, ty: -24, tz: 0, dist: Math.max(260, (BODY.x * 1.14 * F) / (W / 2 - edge), (BODY.y * 1.08 * F) / (H / 2 - edge)) + BODY.z * (mini ? 0.2 : 0.34) };
  }
  /** Where it sees these entries whole, turned as it is. */
  function around3(ps: P3[]): Goal {
    const mid = (k: "x" | "y" | "z") => (Math.min(...ps.map((p) => p[k])) + Math.max(...ps.map((p) => p[k]))) / 2;
    const [tx, ty, tz] = [mid("x"), mid("y"), mid("z")], far = Math.max(60, ...ps.map((p) => Math.hypot(p.x - tx, p.y - ty, p.z - tz)));
    return { tx, ty, tz, dist: Math.max(300, (far * Math.min(w || 900, 900) * 0.62) / (Math.min(w || 900, h || 560) / 2 - 50) + far * 0.5) };
  }
  // What to look at while nothing is picked: what a search found, else everything.
  const rest = () => {
    const ps = [...(lit ?? [])].flatMap((id) => pos.get(id) ?? []);
    return ps.length ? around3(ps) : home();
  };
  /** Where an entry is seen up close, and an app with everything it knows. */
  const toward = (id: string, p: P3): Goal => ({ ...(id.startsWith("hub:") ? around3([...around(edges, id)].flatMap((n) => pos.get(n) ?? [])) : { dist: 320 }), tx: p.x, ty: p.y, tz: p.z });
  function fly(to: Goal) {
    if (!moves()) Object.assign(cam, to);
    else goal = to;
    kick();
  }
  // An entry picked here or by the page: the camera goes there, else to what a search found, else back to everything.
  $effect(() => {
    const id = selected, found = lit;
    untrack(() => {
      const p = id ? pos.get(id) : undefined;
      cloud?.lit(bright());
      if (!w) return;
      fly(p ? toward(id, p) : rest());
      if (p) think(id, 1);
      else for (const f of [...(found ?? [])].slice(0, 12)) think(f, 0.9);
    });
  });
  // A logo's drawing may come after the picture was drawn (lib/logos.ts).
  $effect(() => {
    for (const n of nodes) pathOf(n.group);
    untrack(kick);
  });
  /** What stays bright: the picked one with its neighbors, or what a search found. */
  const bright = () => (selected ? around(edges, selected) : lit);

  // Thoughts: an entry lights up, and it runs on along its threads, weaker each time.
  let running: { to: string; at: number; power: number }[] = [];
  const told = new Map<string, number>();
  const threads = $derived.by(() => {
    const m = new Map<string, number[]>();
    edges.forEach((e, i) => {
      for (const x of [e.a, e.b]) (m.get(x) ?? m.set(x, []).get(x)!).push(i);
    });
    return m;
  });
  function think(id: string, power: number) {
    if (!moves() || now - (told.get(id) ?? -9) < 0.5) return;
    told.set(id, now);
    cloud?.flash(id, now, power);
    if (power < 0.3 || running.length > 60) return;
    const all = threads.get(id) ?? [], some = all.length > 4 ? Array.from({ length: 4 }, () => all[Math.floor(Math.random() * all.length)]!) : all;
    for (const i of new Set(some)) {
      cloud?.pass(i, id, now);
      const e = edges[i]!;
      running.push({ to: e.a === id ? e.b : e.a, at: now + 0.75, power: power * 0.62 });
    }
  }

  const paths = new Map<string, Path2D>(), pics = new Map<string, HTMLImageElement>();
  const pathFor = (d: string) => paths.get(d) ?? paths.set(d, new Path2D(d)).get(d)!;
  function picFor(url: string) {
    let p = pics.get(url);
    if (!p) {
      p = new Image();
      p.onload = () => kick();
      p.src = url;
      pics.set(url, p);
    }
    return p.complete && p.naturalWidth ? p : undefined;
  }
  // A grey or black brand says nothing in light: its region takes the look's gradient.
  const brand = (g: string): RGB | undefined => {
    const c = colorOf(g), v = c && rgb(c);
    return v && Math.max(...v) - Math.min(...v) > 38 ? v : undefined;
  };
  const css = (c: RGB, a = 1) => `rgba(${c[0] | 0},${c[1] | 0},${c[2] | 0},${a})`;

  // Built anew only when what is known changed, not each time the page reads it.
  const built = $derived(`${nodes.map((n) => n.id).join()}|${edges.length}`);
  $effect(() => {
    void built;
    const el = cv, under = gl;
    if (!el || !under) return;
    return untrack(() => start(el, under));
  });
  let form = 0;
  function start(el: HTMLCanvasElement, under: HTMLCanvasElement) {
    const ctx = el.getContext("2d")!, look = palette(true), at = hand(el, area), seen = new Map<string, number>();
    let of: unknown, pace = 0, next = 0, vyaw = 0, drag: { x: number; y: number; moved: number } | null = null, pinch = 0, opened = form > 0;
    const ptrs = new Map<number, { x: number; y: number }>();
    running = [];

    const run = loop(el, (dt, t, live) => {
      const box = size(el), c = look();
      if (!box.w) return;
      const was = w;
      [w, h, now] = [box.w, box.h, t];
      much = live ? [0, 1, 1.35][theme.level]! : 0;
      if (of !== c) {
        of = c;
        cloud?.free();
        cloud = matter(under, nodes, edges, pos, brand, c, mini ? 0.42 : w < 600 ? 0.55 : 1);
        cloud?.lit(bright());
      }
      const { dpr } = size(under, cloud?.most);
      if (!opened) {
        opened = true;
        const p = selected ? pos.get(selected) : undefined, to = p ? toward(selected, p) : rest();
        Object.assign(cam, to, live ? { dist: to.dist * 1.7, yaw: cam.yaw - 0.9 } : {});
        if (live) goal = { ...to, yaw: cam.yaw + 0.9 };
      } else if (was && Math.abs(was - w) > 40 && !selected) fly(rest()); // another shape, such as beside an open entry: what was whole stays whole
      form = live ? Math.min(1, form + dt / 2.1) : 1;

      // The camera: to its goal, on with the turn, and a lean towards the pointer.
      if (live) at.ease(dt);
      else at.on = 0;
      if (goal) {
        const k = 1 - Math.pow(0.012, dt);
        for (const key of ["tx", "ty", "tz", "dist"] as const) cam[key] += (goal[key] - cam[key]) * k;
        if (goal.yaw !== undefined) cam.yaw += (goal.yaw - cam.yaw) * k;
        if (Math.abs(goal.dist - cam.dist) < 1 && Math.abs(goal.tx - cam.tx) < 0.5) goal = null;
      }
      pace += ((spin && live && !selected && !drag ? (at.on > 0.3 && !mini ? 0.02 : 0.085) : 0) - pace) * (1 - Math.exp(-dt * 2.5));
      if (!drag) cam.yaw += (pace + vyaw) * dt;
      vyaw *= Math.exp(-dt * 2.2);
      const lean = live && !drag ? at.on * (mini ? 0.5 : 0.16) : 0;
      view = { ...cam, yaw: cam.yaw - (at.x / w - 0.5) * lean, pitch: cam.pitch + (at.y / h - 0.5) * lean * 0.7 };

      // Thoughts that arrive, one now and then from nowhere, and those the pointer wakes.
      const here = running.filter((r) => r.at <= t);
      if (here.length) {
        running = running.filter((r) => r.at > t);
        for (const r of here) think(r.to, r.power);
      }
      if (live && form > 0.8 && t > next) {
        next = t + 0.3 + Math.random() * (selected ? 1.6 : 0.8);
        const from = selected ? [...around(edges, selected)] : nodes.map((n) => n.id);
        if (from.length) think(from[Math.floor(Math.random() * from.length)]!, 0.85);
      }
      const Q = new Map<string, NonNullable<ReturnType<typeof project>>>();
      let close = "", cd = mini ? 70 : 60;
      for (const n of nodes) {
        const p = pos.get(n.id), q = p && project(drifting(p, t, much), view, w, h);
        if (!q) continue;
        Q.set(n.id, q);
        const d = Math.hypot(q.x - at.x, q.y - at.y);
        if (at.on > 0.3 && d < cd) [close, cd] = [n.id, d];
      }
      if (close && Math.hypot(at.vx, at.vy) > 30) think(close, 1);
      if (!mini && !selected) apart(Q, dt, live);

      cloud?.draw({ w, h, dpr, t, cam: view, hand: [at.x, at.y, at.on], form, calm: bright() ? 1 : 0, much, dark: c.dark });
      ctx.setTransform(box.dpr, 0, 0, box.dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      over(ctx, Q, c, dt, t, live);
    });

    // Logos and their names push each other aside, so none lies on another; each drifts to its place.
    const aside = new Map<string, { x: number; y: number }>();
    function apart(Q: Map<string, { x: number; y: number; f: number; z: number }>, dt: number, live: boolean) {
      const all = nodes.flatMap((n) => {
        const q = n.kind === "hub" ? Q.get(n.id) : undefined;
        if (!q) return [];
        const side = 34 * Math.max(0.4, Math.min(3, q.f * 1.15));
        return [{ id: n.id, q, x: q.x, y: q.y, half: Math.max(side, n.label.length * 7.4) / 2 + 4, high: side / 2 + 13 }];
      });
      for (let turn = 0; turn < 24; turn++)
        for (const [i, a] of all.entries())
          for (const b of all.slice(i + 1)) {
            const dx = b.x - a.x, dy = b.y - a.y, ox = a.half + b.half - Math.abs(dx), oy = a.high + b.high - Math.abs(dy);
            if (ox <= 0 || oy <= 0) continue;
            // The shorter way out, half of it each.
            if (ox < oy) (a.x -= (Math.sign(dx) || 1) * ox * 0.5), (b.x += (Math.sign(dx) || 1) * ox * 0.5);
            else (a.y -= (Math.sign(dy) || 1) * oy * 0.5), (b.y += (Math.sign(dy) || 1) * oy * 0.5);
          }
      const k = live ? 1 - Math.exp(-dt * 4) : 1;
      for (const a of all) {
        const was = aside.get(a.id) ?? { x: a.x - a.q.x, y: a.y - a.q.y }, x = was.x + (a.x - a.q.x - was.x) * k, y = was.y + (a.y - a.q.y - was.y) * k;
        aside.set(a.id, { x, y });
        Q.set(a.id, { ...a.q, x: a.q.x + x, y: a.q.y + y });
      }
    }

    // Read and measured once: in every frame it would have the browser work out the page's styles and each name's letters anew.
    let family = "", styled: unknown;
    const widths = new Map<string, number>();
    function fontOf(c: unknown): string {
      if (styled !== c) (styled = c), (family = getComputedStyle(el).fontFamily), widths.clear();
      return family;
    }
    function widthOf(ctx: CanvasRenderingContext2D, text: string, weight: number, size: number): number {
      const key = weight + text;
      let wide = widths.get(key);
      if (wide === undefined) {
        ctx.font = `${weight} 100px ${family}`;
        wide = ctx.measureText(text).width / 100;
        // Not while the letters are still on their way.
        if (document.fonts.status === "loaded") widths.set(key, wide);
      }
      return wide * size;
    }

    /** What lies over the cloud: logos, entries up close, names. */
    function over(ctx: CanvasRenderingContext2D, Q: Map<string, { x: number; y: number; f: number; z: number }>, c: ReturnType<typeof look>, dt: number, t: number, live: boolean) {
      const near = selected ? around(edges, selected) : null, font = fontOf(c);
      const fog = (z: number) => Math.max(0.2, Math.min(1, 1.5 - z / (view.dist * 1.35)));
      const off = (id: string) => (near ? !near.has(id) : !!lit && !lit.has(id) && !id.startsWith("hub:"));
      const show = Math.max(0, form * 1.6 - 0.6);
      // How big a point is while the whole body is in view: closer than that, entries show what they are.
      const far = (Math.min(w, 900) * 0.62) / home().dist;
      // Without graphics the threads are plain lines.
      if (!cloud)
        for (const e of edges) {
          const [p, q] = [Q.get(e.a), Q.get(e.b)];
          if (!p || !q) continue;
          ctx.strokeStyle = css(e.kind === "cross" ? c.accent : c.ink, off(e.a) || off(e.b) ? 0.04 : 0.22);
          ctx.beginPath();
          ctx.moveTo(p.x, p.y);
          ctx.lineTo(q.x, q.y);
          ctx.stroke();
        }
      // An entry's name never lies over a logo.
      const tiles: { x: number; y: number; r: number }[] = [];
      const names: { id: string; rank: number; x: number; y: number; half: number; high: number; bold: boolean; text: string; al: number }[] = [];
      const first = new Set([...(lit ?? [])].slice(0, 5));
      const order = nodes.filter((n) => Q.has(n.id)).sort((a, b) => +(a.id === selected) - +(b.id === selected) || Q.get(b.id)!.z - Q.get(a.id)!.z);
      for (const n of order) {
        const q = Q.get(n.id)!, hub = n.kind === "hub", on = n.id === selected || n.id === hover, dim = off(n.id);
        const al = (on || (lit && !dim && !hub) ? 1 : (hub ? Math.max(0.62, fog(q.z)) : fog(q.z)) * (dim ? 0.2 : 1)) * show, s = Math.max(mini ? Math.min(0.3, w / 800) : 0.4, Math.min(3, q.f * 1.15));
        const own = brand(n.group), col = own ? shown(own, c.dark) : along(c.ramp, 0.5 + (pos.get(n.id)!.x / BODY.x) * 0.46);
        const flash = live ? Math.exp(-(t - (told.get(n.id) ?? -9)) * 2.6) : 0;
        if (hub) {
          const side = (mini ? 40 : 34) * s * (1 + flash * 0.12), d = pathOf(n.group), sign = n.group.startsWith("/") ? icons[n.group === "/guide" ? "book" : "team"] : undefined, url = d ? undefined : imageOf(n.group), pic = url && picFor(url);
          ctx.globalAlpha = al;
          if (!dim) tiles.push({ x: q.x, y: q.y, r: side / 2 });
          if (flash > 0.05) {
            // The logo of a region that thinks shines.
            const g = ctx.createRadialGradient(q.x, q.y, side * 0.4, q.x, q.y, side * 1.25);
            g.addColorStop(0, css(col, 0.5 * flash));
            g.addColorStop(1, css(col, 0));
            ctx.fillStyle = g;
            ctx.fillRect(q.x - side * 1.3, q.y - side * 1.3, side * 2.6, side * 2.6);
          }
          ctx.fillStyle = pic ? "#fff" : (colorOf(n.group) ?? css(col.map((v) => v * 0.8) as RGB));
          ctx.beginPath();
          ctx.roundRect(q.x - side / 2, q.y - side / 2, side, side, side * 0.26);
          ctx.fill();
          ctx.strokeStyle = css(c.ink, 0.16);
          ctx.lineWidth = 1;
          ctx.stroke();
          ctx.fillStyle = "#fff";
          if (pic) {
            const k = (side * 0.64) / Math.max(pic.naturalWidth, pic.naturalHeight), [pw, ph] = [pic.naturalWidth * k, pic.naturalHeight * k];
            ctx.drawImage(pic, q.x - pw / 2, q.y - ph / 2, pw, ph);
          } else if (d || sign) {
            const box = d ? 24 : 256, k = d ? 0.52 : 0.6;
            ctx.save();
            ctx.translate(q.x - (side * k) / 2, q.y - (side * k) / 2);
            ctx.scale((side * k) / box, (side * k) / box);
            ctx.fill(pathFor(d ?? sign!));
            ctx.restore();
          } else {
            ctx.font = `700 ${side * 0.32}px ${font}`;
            ctx.textAlign = "center";
            ctx.textBaseline = "middle";
            ctx.fillText(n.label.slice(0, 2).toUpperCase(), q.x, q.y + 0.5);
          }
        } else if (!mini) {
          // From afar an entry is a grain of light; up close, or found, it shows what it is. What steps back stays a grain.
          const shape = cloud ? (on || (lit && !dim) ? 1 : dim ? 0 : Math.min(1, (q.f / far - 1.7) / 0.5)) : 1;
          if (shape > 0.01) {
            ctx.globalAlpha = al * shape;
            const r = 9.5 * s * (1 + flash * 0.18);
            ctx.fillStyle = css(col);
            ctx.strokeStyle = css(col);
            ctx.beginPath();
            if (n.kind === "note" || n.kind === "person" || n.kind === "company" || n.kind === "ticket") {
              ctx.arc(q.x, q.y, n.kind === "note" ? r : r * 0.85, 0, 7);
              if (n.kind === "note") {
                ctx.fillStyle = css(c.surface);
                ctx.lineWidth = 2.2 * s;
                ctx.fill();
                ctx.stroke();
              } else ctx.fill();
              if (n.kind === "person" || n.kind === "company") {
                // A person or a company wears a ring (E-468).
                ctx.lineWidth = 1.5 * s;
                ctx.beginPath();
                ctx.arc(q.x, q.y, r * 0.85 + 3.5 * s, 0, 7);
                ctx.stroke();
              }
            } else {
              ctx.roundRect(q.x - r, q.y - r, r * 2, r * 2, r * 0.6);
              ctx.fill();
              ctx.fillStyle = css(c.dark ? [16, 16, 20] : [255, 255, 255], 0.85);
              ctx.fillRect(q.x - r * 0.5, q.y - r * 0.32, r, r * 0.17);
              ctx.fillRect(q.x - r * 0.5, q.y + r * 0.1, r * 0.7, r * 0.17);
            }
          }
        }
        if (on && !mini) {
          ctx.globalAlpha = 1;
          ctx.strokeStyle = css(c.ink);
          ctx.lineWidth = 2;
          ctx.beginPath();
          ctx.arc(q.x, q.y, (hub ? 27 : 18) * s, 0, 7);
          ctx.stroke();
        }
        // Names: the groups always, else when near, picked, a neighbor, found or under the pointer.
        if (mini || !(hub || on || near?.has(n.id) || first.has(n.id) || (!selected && !lit && q.f / far > 1.9)) || (dim && n.id !== hover)) continue;
        const fs = Math.max(11, Math.min(15, 11.5 * Math.sqrt(s))), bold = hub || n.id === selected, text = n.label.length > 42 ? `${n.label.slice(0, 41)}…` : n.label;
        const rank = (on ? 0 : first.has(n.id) ? 1 : hub ? 2 : 3) - ((seen.get(n.id) ?? 0) > 0.5 ? 0.9 : 0);
        names.push({ id: n.id, rank: rank * 1e5 + q.z, x: q.x, y: q.y + (hub ? 20 : 14) * s + 4, half: widthOf(ctx, text, bold ? 600 : 500, fs) / 2, high: fs, bold, text, al });
      }
      // One that would cover another stays away; one that stands keeps its place, so nothing flickers as they drift.
      const set: typeof names = [];
      for (const a of names.sort((a, b) => a.rank - b.rank)) {
        const free = !set.some((b) => Math.abs(a.x - b.x) < a.half + b.half + 4 && Math.abs(a.y - b.y) < Math.max(a.high, b.high) + 2) && (a.id.startsWith("hub:") || !tiles.some((b) => Math.abs(a.x - b.x) < a.half + b.r && a.y < b.y + b.r && a.y + a.high > b.y - b.r));
        if (free) set.push(a);
        const was = seen.get(a.id) ?? 0, v = live ? was + ((free ? 1 : 0) - was) * (1 - Math.exp(-dt * 9)) : free ? 1 : 0;
        seen.set(a.id, v);
        if (v < 0.02) continue;
        ctx.globalAlpha = a.al * v;
        ctx.font = `${a.bold ? 600 : 500} ${a.high}px ${font}`;
        ctx.textAlign = "center";
        ctx.textBaseline = "top";
        ctx.lineWidth = 4;
        ctx.lineJoin = "round";
        ctx.strokeStyle = css(c.surface, 0.85);
        ctx.strokeText(a.text, a.x, a.y);
        ctx.fillStyle = css(c.ink);
        ctx.fillText(a.text, a.x, a.y);
      }
      ctx.globalAlpha = 1;
    }
    kick = run.kick;

    // The front-most entry under the pointer, where it is drawn right now.
    function pick(mx: number, my: number): string {
      let best = "", bz = Infinity;
      for (const n of nodes) {
        const p = pos.get(n.id), q = p && project(drifting(p, now, much), view, w, h);
        if (!q) continue;
        const r = Math.max(8, (n.kind === "hub" ? 26 : 12) * q.f);
        if (Math.hypot(q.x - mx, q.y - my) < r + 6 && q.z < bz) [best, bz] = [n.id, q.z];
      }
      return best;
    }
    const spot = (e: PointerEvent) => {
      const r = el.getBoundingClientRect();
      return [e.clientX - r.left, e.clientY - r.top] as const;
    };
    const nearest = 130;
    const down = (e: PointerEvent) => {
      el.setPointerCapture(e.pointerId);
      ptrs.set(e.pointerId, { x: e.clientX, y: e.clientY });
      // What is seen is what is held: the lean becomes the camera's own.
      [cam.yaw, cam.pitch] = [view.yaw, view.pitch];
      drag = { x: e.clientX, y: e.clientY, moved: 0 };
      pinch = vyaw = 0;
    };
    const move = (e: PointerEvent) => {
      if (!ptrs.has(e.pointerId)) {
        const it = pick(...spot(e));
        el.style.cursor = it ? "pointer" : "grab";
        if (it !== hover) (hover = it), kick();
        return;
      }
      ptrs.set(e.pointerId, { x: e.clientX, y: e.clientY });
      if (ptrs.size === 2) {
        const [a, b] = [...ptrs.values()], d = Math.hypot(a!.x - b!.x, a!.y - b!.y);
        if (pinch) cam.dist = Math.max(nearest, Math.min(3000, (cam.dist * pinch) / d));
        pinch = d;
        goal = null;
        return kick();
      }
      if (!drag) return;
      const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
      drag = { x: e.clientX, y: e.clientY, moved: drag.moved + Math.abs(dx) + Math.abs(dy) };
      cam.yaw += dx * 0.006;
      cam.pitch = Math.max(-1.4, Math.min(1.4, cam.pitch + dy * 0.006));
      // Let go while it moves, and it turns on.
      vyaw = vyaw * 0.6 + dx * 0.006 * 60 * 0.4 * 0.5;
      if (goal?.yaw !== undefined) goal = null;
      el.style.cursor = "grabbing";
      kick();
    };
    const up = (e: PointerEvent) => {
      if (drag && drag.moved < 6 && ptrs.size === 1) {
        const id = pick(...spot(e));
        onpick(id === selected ? "" : id);
      }
      ptrs.delete(e.pointerId);
      if (!ptrs.size) drag = null;
      pinch = 0;
      el.style.cursor = "grab";
    };
    const cancel = (e: PointerEvent) => {
      ptrs.delete(e.pointerId);
      drag = null;
    };
    const leave = () => hover && ((hover = ""), kick());
    const wheel = (e: WheelEvent) => {
      e.preventDefault();
      cam.dist = Math.max(nearest, Math.min(3000, cam.dist * Math.exp(e.deltaY * 0.0012)));
      goal = null;
      kick();
    };
    if (!mini) {
      el.addEventListener("pointerdown", down);
      el.addEventListener("pointermove", move);
      el.addEventListener("pointerup", up);
      el.addEventListener("pointercancel", cancel);
      el.addEventListener("pointerleave", leave);
      el.addEventListener("wheel", wheel, { passive: false });
    }
    const ro = new ResizeObserver(run.kick);
    ro.observe(el);
    return () => {
      ro.disconnect();
      run.stop();
      at.stop();
      cloud?.free();
      cloud = undefined;
      el.removeEventListener("pointerdown", down);
      el.removeEventListener("pointermove", move);
      el.removeEventListener("pointerup", up);
      el.removeEventListener("pointercancel", cancel);
      el.removeEventListener("pointerleave", leave);
      el.removeEventListener("wheel", wheel);
    };
  }
  $effect(() => {
    const under = gl;
    return () => under?.getContext("webgl")?.getExtension("WEBGL_lose_context")?.loseContext();
  });

  function key(e: KeyboardEvent) {
    const k = e.key;
    if (k === "ArrowLeft") cam.yaw -= 0.12;
    else if (k === "ArrowRight") cam.yaw += 0.12;
    else if (k === "ArrowUp") cam.pitch = Math.max(-1.4, cam.pitch - 0.12);
    else if (k === "ArrowDown") cam.pitch = Math.min(1.4, cam.pitch + 0.12);
    else if (k === "+" || k === "=") zoom(0.85);
    else if (k === "-") zoom(1 / 0.85);
    else if (k === "Escape") onpick("");
    else return;
    e.preventDefault();
    kick();
  }
  function zoom(by: number) {
    goal = null;
    const dist = Math.max(130, Math.min(3000, cam.dist * by));
    if (!moves()) cam.dist = dist;
    else goal = { tx: cam.tx, ty: cam.ty, tz: cam.tz, dist };
    kick();
  }
</script>

<div class="kg" class:mini>
  <canvas bind:this={gl} aria-hidden="true"></canvas>
  {#if mini}<canvas bind:this={cv} aria-hidden="true"></canvas>
  {:else}
    <canvas class="top" bind:this={cv} tabindex="0" aria-label="Your knowledge as a space. Arrow keys turn it, plus and minus go closer and away. The list below holds the same entries." onkeydown={key}></canvas>
    <div class="kgctl">
      <button type="button" aria-label="Closer" onclick={() => zoom(0.7)}>+</button>
      <button type="button" aria-label="Further away" onclick={() => zoom(1 / 0.7)}>−</button>
      <button type="button" onclick={() => (onpick(""), fly(home()))}>Everything</button>
      {#if theme.level && moves()}<button type="button" aria-pressed={spin} onclick={() => ((spin = !spin), kick())}>Turn</button>{/if}
    </div>
  {/if}
</div>

<style>
  .kg {
    position: relative;
    height: 620px;
  }
  .kg.mini {
    position: absolute;
    inset: 0;
    height: auto;
    pointer-events: none;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  .top {
    touch-action: none;
    cursor: grab;
    outline: none;
  }
  .top:focus-visible {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .kgctl {
    position: absolute;
    right: var(--s3);
    top: var(--s3);
    display: flex;
    gap: 4px;
    flex-wrap: wrap;
    justify-content: flex-end;
  }
  .kgctl button {
    font: inherit;
    font-size: var(--t-cap);
    min-width: 32px;
    height: 32px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: color-mix(in oklch, var(--surface) 80%, transparent);
    color: var(--ink);
    box-shadow: var(--shadow-sm);
    cursor: pointer;
    backdrop-filter: blur(var(--blur, 12px));
  }
  .kgctl button[aria-pressed="true"] {
    background: var(--primary);
    color: var(--on-primary);
  }
  @media (max-width: 720px) {
    .kg:not(.mini) {
      height: 440px;
    }
  }
</style>
