<script lang="ts">
  // The knowledge as a space (E-468, the design's kgPage): plain canvas 2D
  // with a small 3D projection, no library. Drag turns, the wheel or two
  // fingers fly in, a tap brings a point forward. It stands still until the
  // person moves it (E-93) and draws only while something moves; with
  // reduced motion it jumps instead of flying.
  import { untrack } from "svelte";
  import { around, project, type Cam, type KEdge, type KNode, type P3 } from "../../lib/kg3";

  let {
    nodes,
    edges,
    pos,
    selected = "",
    lit = null,
    colorOf,
    pathOf,
    imageOf,
    onpick,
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
    onpick: (id: string) => void;
  } = $props();

  let cv = $state<HTMLCanvasElement>();
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
  // How far the whole space reaches, for the limits of the zoom.
  const reach = $derived(Math.max(260, ...[...pos.values()].map((p) => Math.hypot(p.x, p.y, p.z))));
  const cam: Cam = { yaw: 0.6, pitch: -0.25, dist: 820, tx: 0, ty: 0, tz: 0 };
  type Goal = { tx: number; ty: number; tz: number; dist: number; yaw?: number };
  let goal: Goal | null = null;
  let spin = $state(false);
  let hover = "";
  let w = 0, h = 0, dpr = 1, raf = 0, last = 0;
  let drag: { x: number; y: number; moved: number } | null = null;
  const ptrs = new Map<number, { x: number; y: number }>();
  let pinch = 0;

  const kick = () => {
    if (!raf) raf = requestAnimationFrame(frame);
  };
  /** Where the camera sees these points whole, turned as it is or by yaw. */
  function fit(ps: P3[], yaw = cam.yaw): Goal {
    if (!ps.length) return { tx: 0, ty: 0, tz: 0, dist: 820 };
    const mid = (k: "x" | "y" | "z") => (Math.min(...ps.map((p) => p[k])) + Math.max(...ps.map((p) => p[k]))) / 2;
    const [tx, ty, tz] = [mid("x"), mid("y"), mid("z")];
    const [W, H] = [w || 900, h || 560], F = Math.min(W, 900) * 0.62;
    // As project() turns a point: how far back the camera stands so that it stays inside.
    const [cy, sy, cp, sp] = [Math.cos(yaw), Math.sin(yaw), Math.cos(cam.pitch), Math.sin(cam.pitch)];
    const back = ps.map((p) => {
      const x = (p.x - tx) * cy - (p.z - tz) * sy, z = (p.x - tx) * sy + (p.z - tz) * cy, y = (p.y - ty) * cp - z * sp;
      return Math.max((Math.abs(x) * F) / (W / 2 - 40), (Math.abs(y) * F) / (H / 2 - 48)) - ((p.y - ty) * sp + z * cp);
    });
    return { tx, ty, tz, dist: Math.max(300, ...back) };
  }
  /** Everything, from the side it looks largest. */
  function home(): Goal {
    const ps = [...pos.values()];
    return Array.from({ length: 16 }, (_, i) => 0.6 + (i * Math.PI) / 8)
      .map((yaw) => ({ ...fit(ps, yaw), yaw }))
      .reduce((best, g) => (g.dist < best.dist ? g : best));
  }
  // What to look at while nothing is picked: what a search found, else everything.
  const rest = () => {
    const ps = [...(lit ?? [])].flatMap((id) => pos.get(id) ?? []);
    return ps.length ? fit(ps) : home();
  };
  function fly(to: Goal) {
    if (reduce) Object.assign(cam, to);
    else goal = to;
    kick();
  }

  // A point picked here or by the page: the camera goes there, else to what a search found, else back to everything.
  $effect(() => {
    const id = selected;
    const p = id ? pos.get(id) : undefined;
    void lit;
    untrack(() => {
      if (p) spin = false;
      fly(!p ? rest() : { tx: p.x, ty: p.y, tz: p.z, dist: nodes.find((n) => n.id === id)?.kind === "hub" ? 420 : 300 });
    });
  });
  $effect(() => {
    void nodes, edges, lit;
    kick();
  });

  // Colors come from the look's tokens, read each frame, so a change of tone shows at once.
  function colors(el: HTMLElement) {
    const s = getComputedStyle(el), v = (n: string) => s.getPropertyValue(`--${n}`).trim();
    return { ink: v("ink"), mute: v("mute"), acc: v("accent"), lo: v("accent-lo"), soft: v("accent-soft"), surf: v("surface"), font: v("font") || "sans-serif", white: v("white") || v("surface"), mono: v("app-mono") || v("mute") };
  }
  const paths = new Map<string, Path2D>();
  const pics = new Map<string, HTMLImageElement>();
  function picFor(url: string) {
    let p = pics.get(url);
    if (!p) {
      p = new Image();
      p.onload = kick;
      p.src = url;
      pics.set(url, p);
    }
    return p.complete && p.naturalWidth ? p : undefined;
  }
  const pathFor = (d: string) => paths.get(d) ?? paths.set(d, new Path2D(d)).get(d)!;

  function frame(now: number) {
    raf = 0;
    if (!cv) return;
    const dt = Math.min(50, now - (last || now));
    last = now;
    if (spin && !drag) cam.yaw += dt * 0.00012;
    if (goal) {
      const k = 1 - Math.pow(0.004, dt / 1000);
      for (const key of ["tx", "ty", "tz", "dist"] as const) cam[key] += (goal[key] - cam[key]) * k;
      if (goal.yaw !== undefined) cam.yaw += (goal.yaw - cam.yaw) * k;
      if (Math.abs(goal.dist - cam.dist) < 1 && Math.abs(goal.tx - cam.tx) < 0.5) goal = null;
    }
    draw(cv);
    if (spin || goal || drag) kick();
    else last = 0;
  }

  function draw(el: HTMLCanvasElement) {
    const ctx = el.getContext("2d");
    if (!ctx || !w) return;
    const C = colors(el);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    const near = selected ? around(edges, selected) : null;
    const Q = new Map(nodes.map((n) => [n.id, pos.has(n.id) ? project(pos.get(n.id)!, cam, w, h) : null]));
    const fog = (z: number) => Math.max(0.12, Math.min(1, 1.5 - z / (cam.dist * 1.35)));
    const off = (id: string) => (near ? !near.has(id) : !!lit && !lit.has(id) && !id.startsWith("hub:"));
    // The threads, far ones first.
    const E = edges.map((e) => ({ e, p: Q.get(e.a), q: Q.get(e.b) })).filter((x) => x.p && x.q).sort((a, b) => b.p!.z + b.q!.z - a.p!.z - a.q!.z);
    ctx.lineCap = "round";
    for (const { e, p, q } of E) {
      const on = !!selected && (e.a === selected || e.b === selected);
      let al = fog((p!.z + q!.z) / 2) * 0.5;
      if (off(e.a) || off(e.b)) al *= 0.12;
      if (on) al = 1;
      ctx.globalAlpha = al;
      ctx.strokeStyle = e.kind === "cross" ? C.acc : C.mute;
      ctx.lineWidth = (on ? 2.2 : e.kind === "cross" ? 1.6 : 1.1) * Math.min(1.6, Math.max(0.6, ((p!.f + q!.f) / 2) * 1.3));
      ctx.setLineDash(e.kind === "app" ? [1.5, 5] : []);
      ctx.beginPath();
      ctx.moveTo(p!.x, p!.y);
      ctx.lineTo(q!.x, q!.y);
      ctx.stroke();
    }
    ctx.setLineDash([]);
    // The points, far ones first.
    const names: { rank: number; x: number; y: number; half: number; high: number; write: () => void }[] = [];
    // Of what a search found, the best few by name: more would cover each other.
    const first = new Set([...(lit ?? [])].slice(0, 5));
    const order = nodes.filter((n) => Q.get(n.id)).sort((a, b) => Q.get(b.id)!.z - Q.get(a.id)!.z);
    for (const n of order) {
      const q = Q.get(n.id)!;
      const dim = off(n.id);
      let al = fog(q.z);
      if (dim) al *= 0.18;
      if (n.id === selected || n.id === hover) al = 1;
      ctx.globalAlpha = al;
      const col = colorOf(n.group) ?? (n.group === "/people" || n.group === "/guide" ? C.acc : C.mono);
      const s = Math.max(0.35, Math.min(3, q.f * 1.15));
      if (n.kind === "hub") {
        const side = 46 * s;
        ctx.fillStyle = col;
        ctx.beginPath();
        ctx.roundRect(q.x - side / 2, q.y - side / 2, side, side, side * 0.26);
        ctx.fill();
        const d = pathOf(n.group), url = d ? undefined : imageOf(n.group), pic = url && picFor(url);
        ctx.fillStyle = C.white;
        if (pic) {
          // A picture logo sits on a white tile, as everywhere.
          ctx.fill();
          const k = (side * 0.64) / Math.max(pic.naturalWidth, pic.naturalHeight), [pw, ph] = [pic.naturalWidth * k, pic.naturalHeight * k];
          ctx.drawImage(pic, q.x - pw / 2, q.y - ph / 2, pw, ph);
        } else if (d) {
          ctx.save();
          ctx.translate(q.x - side * 0.26, q.y - side * 0.26);
          ctx.scale((side * 0.52) / 24, (side * 0.52) / 24);
          ctx.fill(pathFor(d));
          ctx.restore();
        } else {
          ctx.font = `700 ${14 * s}px ${C.font}`;
          ctx.textAlign = "center";
          ctx.textBaseline = "middle";
          ctx.fillText(n.label.slice(0, 2).toUpperCase(), q.x, q.y + 0.5);
        }
      } else if (n.kind === "note") {
        ctx.fillStyle = C.soft;
        ctx.strokeStyle = C.acc;
        ctx.lineWidth = 2 * s;
        ctx.beginPath();
        ctx.arc(q.x, q.y, 11 * s, 0, 7);
        ctx.fill();
        ctx.stroke();
      } else if (n.kind === "person" || n.kind === "company" || n.kind === "ticket") {
        const r = 10 * s;
        ctx.fillStyle = col;
        ctx.beginPath();
        ctx.arc(q.x, q.y, r, 0, 7);
        ctx.fill();
        if (n.kind !== "ticket") {
          // A person or a company wears a ring (E-468).
          ctx.strokeStyle = col;
          ctx.lineWidth = 1.5 * s;
          ctx.beginPath();
          ctx.arc(q.x, q.y, r + 3.5 * s, 0, 7);
          ctx.stroke();
        }
      } else {
        const side = 20 * s;
        ctx.fillStyle = col;
        ctx.beginPath();
        ctx.roundRect(q.x - side / 2, q.y - side / 2, side, side, side * 0.3);
        ctx.fill();
        ctx.fillStyle = C.white;
        ctx.fillRect(q.x - side * 0.25, q.y - side * 0.15, side * 0.5, side * 0.08);
        ctx.fillRect(q.x - side * 0.25, q.y + side * 0.05, side * 0.35, side * 0.08);
      }
      if (n.id === selected) {
        ctx.strokeStyle = C.ink;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.arc(q.x, q.y, (n.kind === "hub" ? 36 : 20) * s, 0, 7);
        ctx.stroke();
      }
      // Names: the groups always, else when near, picked, a neighbor, found or under the pointer.
      const named = n.kind === "hub" || n.id === selected || n.id === hover || (near?.has(n.id) ?? false) || first.has(n.id) || (!selected && !lit && q.f > 1.05);
      if (named && !(dim && n.id !== hover)) {
        const fs = Math.max(10, Math.min(15, 11 * Math.sqrt(s)));
        const ty = q.y + (n.kind === "hub" ? 27 : 15) * s + 3;
        const text = n.label.length > 42 ? `${n.label.slice(0, 41)}…` : n.label;
        const bold = n.kind === "hub" || n.id === selected;
        ctx.font = `${bold ? 600 : 500} ${fs}px ${C.font}`;
        const write = () => {
          ctx.globalAlpha = al;
          ctx.font = `${bold ? 600 : 500} ${fs}px ${C.font}`;
          ctx.textAlign = "center";
          ctx.textBaseline = "top";
          ctx.lineWidth = 4;
          ctx.lineJoin = "round";
          ctx.strokeStyle = C.surf;
          ctx.strokeText(text, q.x, ty);
          ctx.fillStyle = C.ink;
          ctx.fillText(text, q.x, ty);
        };
        const rank = n.id === selected || n.id === hover ? 0 : first.has(n.id) ? 1 : n.kind === "hub" ? 2 : 3;
        names.push({ rank: rank * 1e5 + q.z, x: q.x, y: ty, half: ctx.measureText(text).width / 2, high: fs, write });
      }
    }
    // Names come last, so no point covers one, and one that would cover another stays away.
    const set: typeof names = [];
    for (const a of names.sort((a, b) => a.rank - b.rank)) {
      if (set.some((b) => Math.abs(a.x - b.x) < a.half + b.half + 4 && Math.abs(a.y - b.y) < Math.max(a.high, b.high) + 2)) continue;
      set.push(a);
      a.write();
    }
    ctx.globalAlpha = 1;
  }

  // The front-most point under the pointer.
  function pick(mx: number, my: number): string {
    let best = "", bz = Infinity;
    for (const n of nodes) {
      const p = pos.get(n.id), q = p && project(p, cam, w, h);
      if (!q) continue;
      const r = Math.max(8, (n.kind === "hub" ? 30 : 12) * q.f);
      if (Math.hypot(q.x - mx, q.y - my) < r + 6 && q.z < bz) [best, bz] = [n.id, q.z];
    }
    return best;
  }

  $effect(() => {
    const el = cv;
    if (!el) return;
    const size = () => {
      const r = el.getBoundingClientRect(), was = w;
      dpr = Math.min(2, devicePixelRatio || 1);
      el.width = Math.round(r.width * dpr);
      el.height = Math.round(r.height * dpr);
      [w, h] = [r.width, r.height];
      // Another shape, such as beside an open entry: what was whole stays whole.
      if (was && Math.abs(was - w) > 40 && !untrack(() => selected)) untrack(() => fly(rest()));
      kick();
    };
    size();
    // A deep link already flew (or jumped) to its entry.
    if (!untrack(() => selected)) {
      // It opens with one turn towards the person, then stands still.
      const to = home();
      Object.assign(cam, to, reduce ? {} : { dist: to.dist * 1.9, yaw: to.yaw! - 1.1 });
      if (!reduce) fly(to);
    }
    const ro = new ResizeObserver(size);
    ro.observe(el);
    // A new tone or look repaints the space.
    const mo = new MutationObserver(kick);
    mo.observe(document.documentElement, { attributes: true });
    const at = (e: PointerEvent) => {
      const r = el.getBoundingClientRect();
      return [e.clientX - r.left, e.clientY - r.top] as const;
    };
    const down = (e: PointerEvent) => {
      el.setPointerCapture(e.pointerId);
      ptrs.set(e.pointerId, { x: e.clientX, y: e.clientY });
      drag = { x: e.clientX, y: e.clientY, moved: 0 };
      pinch = 0;
    };
    const move = (e: PointerEvent) => {
      if (!ptrs.has(e.pointerId)) {
        const now = pick(...at(e));
        el.style.cursor = now ? "pointer" : "grab";
        if (now !== hover) {
          hover = now;
          kick();
        }
        return;
      }
      ptrs.set(e.pointerId, { x: e.clientX, y: e.clientY });
      if (ptrs.size === 2) {
        const [a, b] = [...ptrs.values()];
        const d = Math.hypot(a!.x - b!.x, a!.y - b!.y);
        if (pinch) cam.dist = Math.max(140, Math.min(reach * 5, (cam.dist * pinch) / d));
        pinch = d;
        goal = null;
        return kick();
      }
      if (!drag) return;
      const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
      drag = { x: e.clientX, y: e.clientY, moved: drag.moved + Math.abs(dx) + Math.abs(dy) };
      cam.yaw += dx * 0.006;
      cam.pitch = Math.max(-1.4, Math.min(1.4, cam.pitch + dy * 0.006));
      spin = false;
      if (goal?.yaw !== undefined) goal = null;
      el.style.cursor = "grabbing";
      kick();
    };
    const up = (e: PointerEvent) => {
      if (drag && drag.moved < 6 && ptrs.size === 1) {
        const id = pick(...at(e));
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
    const wheel = (e: WheelEvent) => {
      e.preventDefault();
      cam.dist = Math.max(140, Math.min(reach * 5, cam.dist * Math.exp(e.deltaY * 0.0012)));
      goal = null;
      kick();
    };
    el.addEventListener("pointerdown", down);
    el.addEventListener("pointermove", move);
    el.addEventListener("pointerup", up);
    el.addEventListener("pointercancel", cancel);
    el.addEventListener("wheel", wheel, { passive: false });
    return () => {
      ro.disconnect();
      mo.disconnect();
      cancelAnimationFrame(raf);
      raf = 0;
      el.removeEventListener("pointerdown", down);
      el.removeEventListener("pointermove", move);
      el.removeEventListener("pointerup", up);
      el.removeEventListener("pointercancel", cancel);
      el.removeEventListener("wheel", wheel);
    };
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
    spin = false;
    kick();
  }
  function zoom(by: number) {
    goal = null;
    const d = Math.max(140, Math.min(reach * 5, cam.dist * by));
    if (reduce) cam.dist = d;
    else goal = { tx: cam.tx, ty: cam.ty, tz: cam.tz, dist: d };
    kick();
  }
</script>

<div class="kg">
  <canvas bind:this={cv} tabindex="0" aria-label="Your knowledge as a space. Arrow keys turn it, plus and minus go closer and away. The list below holds the same entries." onkeydown={key}></canvas>
  <div class="kgctl">
    <button type="button" aria-label="Closer" onclick={() => zoom(0.7)}>+</button>
    <button type="button" aria-label="Further away" onclick={() => zoom(1 / 0.7)}>−</button>
    <button type="button" onclick={() => (onpick(""), fly(home()))}>Everything</button>
    {#if !reduce}<button type="button" aria-pressed={spin} onclick={() => ((spin = !spin), kick())}>Turn</button>{/if}
  </div>
</div>

<style>
  .kg {
    position: relative;
  }
  canvas {
    display: block;
    width: 100%;
    height: 560px;
    touch-action: none;
    cursor: grab;
    outline: none;
    background: radial-gradient(ellipse at 50% 45%, color-mix(in oklch, var(--accent-soft) 60%, transparent), transparent 70%);
  }
  canvas:focus-visible {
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
    canvas {
      height: 440px;
    }
  }
</style>
