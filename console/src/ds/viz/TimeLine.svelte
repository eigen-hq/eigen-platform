<script lang="ts">
  // A moment on a line of time (E-577): drag it, or move it with the arrow
  // keys. With points it snaps from one to the next (backups); without, it
  // takes any minute inside the spans (a database's record of changes).
  // Where there is nothing to go back to, the line is broken. The line is
  // a trail of light (E-587): bright up to the moment, and what came after,
  // which goes back, pales.
  import { onMount } from "svelte";
  import { dice, fit, lights, lit, loop, palette, spread } from "../motion";
  import { stamps } from "./stamps";

  let {
    value = $bindable(),
    from,
    to,
    points,
    spans,
    format,
    label,
  }: {
    value: number;
    from: number;
    to: number;
    points?: { at: number; label?: string; tone?: "plain" | "dim" }[];
    spans?: { from: number; to: number }[];
    /** The moment in words, in the bubble and for screen readers. */
    format: (t: number) => string;
    label: string;
  } = $props();

  const MIN = 6e4;
  const DAY = 864e5;
  const X = (t: number) => Math.max(0, Math.min(100, ((t - from) / Math.max(1, to - from)) * 100));
  const sorted = $derived([...(points ?? [])].sort((a, b) => a.at - b.at));
  const near = <T,>(list: T[], d: (x: T) => number) => list.reduce((m, x) => (d(x) < d(m) ? x : m), list[0]!);
  /** The closest moment there is something to go back to. */
  function snap(t: number): number {
    if (points) return sorted.length ? near(sorted, (p) => Math.abs(p.at - t)).at : value;
    const inside = (spans ?? [{ from, to }]).map((s) => Math.max(s.from, Math.min(s.to, t)));
    return inside.length ? Math.floor(near(inside, (x) => Math.abs(x - t)) / MIN) * MIN : value;
  }
  function keys(e: KeyboardEvent) {
    const dir = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1, PageDown: -60, PageUp: 60 }[e.key];
    if (!dir) return;
    e.preventDefault();
    if (!points) return void (value = snap(value + dir * MIN));
    const i = sorted.findIndex((p) => p.at === value);
    value = sorted[Math.max(0, Math.min(sorted.length - 1, (i < 0 ? sorted.length - 1 : i) + Math.sign(dir)))]?.at ?? value;
  }

  // A line under the axis per day, per three hours on a line of a day or
  // two; named as far as there is room.
  let w = $state(0);
  const hourly = $derived(to - from <= 2 * DAY);
  const days = $derived.by(() => {
    const d = new Date(from);
    const on = () => void (hourly ? d.setHours(d.getHours() - (d.getHours() % 3) + 3, 0, 0, 0) : d.setHours(24, 0, 0, 0));
    const all: number[] = [];
    for (on(); d.getTime() < to; on()) all.push(d.getTime());
    return all;
  });
  // Every nth day has a name, so two names keep 46 px between them.
  const each = $derived(Math.max(1, Math.ceil((46 * days.length) / Math.max(1, w))));
  const name = (t: number) => hourly && new Date(t).getHours() ? new Date(t).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" }) : new Date(t).toLocaleDateString("en-GB", (to - from) / DAY > 8 ? { day: "numeric", month: "short" } : { weekday: "short" });
  const runs = $derived(points ? [{ from, to }] : (spans ?? [{ from, to }]));

  let cv = $state<HTMLCanvasElement>(), drawn: ReturnType<typeof loop> | undefined;
  onMount(() => {
    const el = cv!, ctx = el.getContext("2d")!, look = palette(), glow = lights(), dots = stamps(ctx), R = dice(17);
    const bits = Array.from({ length: 900 }, () => ({ u: R(), v: spread(R), s: 2.2 + R() * R() * 5, seed: R() * 40 }));
    let mark = -1;
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look(), all = glow(c), y = h / 2, ink = c.ink.map(Math.round).join();
      if (!w) return;
      const to = (X(value) / 100) * w;
      mark = mark < 0 || !live ? to : mark + (to - mark) * (1 - Math.exp(-dt * 12));
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      for (const r of runs) {
        const a = (X(r.from) / 100) * w, b = (X(r.to) / 100) * w, m = Math.max(a, Math.min(b, mark));
        ctx.fillStyle = `rgba(${ink},.16)`;
        ctx.fillRect(m, y - 0.75, b - m, 1.5);
        ctx.fillStyle = `rgba(${ink},.4)`;
        ctx.fillRect(a, y - 0.75, m - a, 1.5);
        ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
        const many = Math.min(bits.length, (b - a) * 0.8);
        for (let i = 0; i < many; i++) {
          const p = bits[i]!, x = a + p.u * (b - a), past = x > mark, close = Math.exp(-Math.abs(x - mark) / 60), z = p.s * (past ? 1.1 : 1.5 + close * 0.8);
          const alpha = (past ? 0.16 : c.dark ? 0.5 + close * 0.4 : 0.75) * (0.8 + 0.2 * Math.sin(t * 1.1 + p.seed * 6));
          dots.put(lit(all, (x / w) * 0.98), x, y + p.v * (past ? 10 : 5) * (0.7 + 0.5 * Math.sin(x * 0.021 + 1)) + Math.sin(t * 0.6 + p.seed) * 0.8, z, alpha);
        }
        dots.flush(dpr);
        ctx.globalCompositeOperation = "source-over";
        ctx.globalAlpha = 1;
      }
    }, 20);
    return () => drawn?.stop();
  });
  $effect(() => (void value, void runs, drawn?.kick()));
</script>

<div class="tl" bind:clientWidth={w}>
  <div class="bub" style:left="{X(value)}%" style:--x={X(value) / 100}><b>{format(value)}</b></div>
  <div class="track">
    <canvas bind:this={cv} aria-hidden="true"></canvas>
    {#each days as t, i (t)}<i class="day" class:big={(days.length - 1 - i) % each === 0} style:left="{X(t)}%"></i>{/each}
    {#each sorted as p, i}<i class="pt {p.tone ?? 'plain'}" class:on={p.at === value} style:left="{X(p.at)}%" style:--p={i / Math.max(1, sorted.length - 1)} title={p.label}></i>{/each}
    <i class="head" style:left="{X(value)}%"></i>
    <input type="range" min={from} max={to} step={MIN} {value} aria-label={label} aria-valuetext={format(value)} oninput={(e) => (value = snap(Number(e.currentTarget.value)))} onkeydown={keys} />
  </div>
  <div class="names" aria-hidden="true">
    {#each days as t, i (t)}{#if (days.length - 1 - i) % each === 0 && (1 - X(t) / 100) * w > 46}<span style:left="{X(t)}%">{name(t)}</span>{/if}{/each}
    <span class="now">now</span>
  </div>
</div>

<style>
  .tl {
    position: relative;
    padding: 34px 0 22px;
    user-select: none;
  }
  .bub {
    position: absolute;
    top: 0;
    padding: 4px 10px;
    border-radius: var(--r-pill);
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    line-height: 1.35;
    white-space: nowrap;
    /* Stays inside the line at both ends. */
    transform: translateX(calc(var(--x) * -100%));
    font-variant-numeric: tabular-nums;
  }
  .track {
    position: relative;
    height: 36px;
  }
  .track i {
    position: absolute;
    pointer-events: none;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  .day {
    top: 26px;
    width: 1px;
    height: 4px;
    background: var(--hl3);
  }
  .day.big {
    height: 8px;
  }
  .pt {
    top: 13px;
    width: 10px;
    height: 10px;
    margin-left: -5px;
    border-radius: 50%;
    background: var(--ink);
    box-shadow: 0 0 0 3px var(--surface);
    transition: scale var(--d2) var(--ease);
  }
  .pt.dim {
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--ink), 0 0 0 3px var(--surface);
  }
  .pt.on {
    scale: 1.4;
  }
  .head {
    top: 0;
    width: 2px;
    height: 36px;
    margin-left: -1px;
    border-radius: 1px;
    background: var(--ink);
    box-shadow: 0 0 10px color-mix(in oklch, var(--ink) 55%, transparent);
  }
  input {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    margin: 0;
    opacity: 0;
    cursor: grab;
    touch-action: pan-y;
  }
  input:active {
    cursor: grabbing;
  }
  input::-webkit-slider-thumb {
    appearance: none;
    width: 2px;
    height: 36px;
  }
  .track:has(input:focus-visible) {
    outline: 2px solid var(--focus);
    outline-offset: 4px;
    border-radius: var(--r-sm);
  }
  .names span {
    position: absolute;
    bottom: 0;
    transform: translateX(-50%);
    font-size: var(--t-micro);
    color: var(--mute);
    white-space: nowrap;
  }
  .names .now {
    right: 0;
    transform: none;
    font-weight: 600;
    color: var(--ink);
  }
  @media (prefers-reduced-motion: no-preference) {
    .pt {
      animation: pop 0.35s calc(0.2s + var(--p) * 0.4s) var(--ease) backwards;
    }
  }
</style>
