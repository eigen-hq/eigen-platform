<script lang="ts">
  import { theme } from "@cell/ui/theme";
  import { CALM } from "../motion";

  // A figure over a span of time (E-126, E-577): a line over a soft area,
  // the last point as a dot, the limit as a dashed line, and a mark at each
  // thing that happened. A pause in the figures is a gap in the line. The
  // pointer or the arrow keys read any moment of it. A second figure (also)
  // runs as a thin line on the same axis.
  type Point = { at: string; v: number };
  let {
    label,
    points,
    step,
    end,
    span,
    max,
    limit,
    format,
    marks = [],
    also,
    lowest = false,
  }: {
    label: string;
    points: Point[];
    /** Seconds between points. */
    step: number;
    /** The right edge and the length, in ms. */
    end: number;
    span: number;
    max: number;
    limit?: number;
    format: (v: number) => string;
    marks?: { at: number; label: string; tone?: "agent" | "warn" | "plain" }[];
    also?: { label: string; points: Point[]; warn?: boolean };
    /** The head names the lowest point instead of the peak, such as how often an app was reached. */
    lowest?: boolean;
  } = $props();

  const H = 112;
  const TOP = 14;
  const BASE = H - 20;
  const id = `tr${Math.random().toString(36).slice(2, 8)}`;
  let w = $state(0);
  let pick = $state<number | null>(null);
  const roof = $derived(Math.max(max, limit ?? 0) || 1);
  const X = (t: number) => ((t - (end - span)) / span) * w;
  const Y = (v: number) => BASE - ((BASE - TOP) * Math.min(v, roof)) / roof;

  // The points as runs: a pause of more than one and a half steps breaks the line.
  type Spot = Point & { x: number; y: number };
  function runsOf(list: Point[]): Spot[][] {
    const out: Spot[][] = [];
    let last = -Infinity;
    for (const p of list) {
      const t = Date.parse(p.at);
      if (t - last > 1500 * step) out.push([]);
      out.at(-1)!.push({ ...p, x: X(t), y: Y(p.v) });
      last = t;
    }
    return out;
  }
  const line = (r: Spot[]) => r.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ");
  const runs = $derived(runsOf(points));
  const second = $derived(runsOf(also?.points ?? []));
  const now = $derived(runs.at(-1)?.at(-1));

  // Without a figure of its own (the public probe failing all along), the head reads the second.
  const base = $derived(points.length ? points : (also?.points ?? []));
  const top = $derived(lowest ? Math.min(...base.map((p) => p.v)) : Math.max(0, ...base.map((p) => p.v)));
  const said = $derived(base.length ? `${points.length ? "" : `${also?.label} `}${lowest ? "lowest" : "peak"} ${format(top)}` : "nothing measured yet");

  // What can be read: every moment either figure was measured.
  type Tick = { at: string; x: number; main?: Spot; second?: Spot };
  const ticks = $derived.by(() => {
    const by = new Map<string, Tick>();
    for (const p of runs.flat()) by.set(p.at, { at: p.at, x: p.x, main: p });
    for (const p of second.flat()) by.set(p.at, { ...(by.get(p.at) ?? { at: p.at, x: p.x }), second: p });
    return [...by.values()].sort((a, b) => a.x - b.x);
  });
  const sel = $derived(pick === null ? undefined : ticks[pick]);
  const dot = $derived(sel?.main ?? sel?.second);
  const read = (t: Tick) => [t.main && format(t.main.v), t.second && `${also?.label} ${format(t.second.v)}`].filter(Boolean).join(", ");
  const moment = (iso: string) => new Date(iso).toLocaleString("en-GB", { ...(span > 864e5 && { weekday: "short" }), hour: "2-digit", minute: "2-digit" });

  function near(e: PointerEvent) {
    const x = e.clientX - (e.currentTarget as HTMLElement).getBoundingClientRect().left;
    let best: number | null = null;
    ticks.forEach((t, i) => (best === null || Math.abs(t.x - x) < Math.abs(ticks[best]!.x - x)) && (best = i));
    pick = best;
  }
  function keys(e: KeyboardEvent) {
    const n = ticks.length - 1;
    const to = { ArrowLeft: (pick ?? n + 1) - 1, ArrowRight: (pick ?? -1) + 1, Home: 0, End: n }[e.key];
    if (to === undefined || n < 0) return;
    e.preventDefault();
    pick = Math.max(0, Math.min(n, to));
  }
  // Times under the line: hours within a day, days over a week.
  const when = (t: number) => (span > 864e5 ? new Date(t).toLocaleDateString("en-GB", { weekday: "short" }) : new Date(t).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", hourCycle: "h23" }));
  const shown = $derived(marks.filter((m) => m.at >= end - span && m.at <= end));
  // The mark at the moment that is read.
  const hit = $derived(sel && shown.find((m) => Math.abs(X(m.at) - sel.x) < 8));
</script>

<figure class="tr">
  <figcaption>
    <span>{label}{#if also}<i class="key" class:warn={also.warn}></i>{also.label}{/if}</span>
    {#if sel}<b>{read(sel)}</b><span>{moment(sel.at)}</span>{:else}<b>{said}</b>{#if limit}<span>of {format(limit)}</span>{/if}{/if}
  </figcaption>
  <div
    class="plot"
    bind:clientWidth={w}
    role="slider"
    tabindex="0"
    aria-label="{label}, {said}{limit ? `, limit ${format(limit)}` : ''}"
    aria-valuemin={0}
    aria-valuemax={Math.max(0, ticks.length - 1)}
    aria-valuenow={pick ?? Math.max(0, ticks.length - 1)}
    aria-valuetext={sel ? `${read(sel)} at ${moment(sel.at)}` : said}
    onpointermove={near}
    onpointerleave={() => (pick = null)}
    onkeydown={keys}
    onblur={() => (pick = null)}
  >
    {#if w}
      <svg width={w} height={H} aria-hidden="true">
        <defs><linearGradient {id} gradientUnits="userSpaceOnUse" x1="0" y1="0" x2={w} y2="0">{#each [0, 0.25, 0.5, 0.75, 1] as o (o)}<stop offset={o} style:stop-color={theme.ramp(o * CALM)} />{/each}</linearGradient></defs>
        <line x1="0" x2={w} y1={BASE} y2={BASE} class="gl" />
        {#if limit}
          <line x1="0" x2={w} y1={Y(limit)} y2={Y(limit)} class="lim" />
          <text x={w} y={Y(limit) - 4} text-anchor="end">limit</text>
        {/if}
        <g class="in">
          {#each runs as r, i (i)}<polygon points="{r[0]!.x.toFixed(1)},{BASE} {line(r)} {r.at(-1)!.x.toFixed(1)},{BASE}" class="ar" fill="url(#{id})" />{/each}
          {#each second as r, i (i)}<polyline points={line(r)} class="also" class:warn={also?.warn} />{/each}
          {#each runs as r, i (i)}<polyline points={line(r)} class="cur" /><polyline points={line(r)} class="hue" stroke="url(#{id})" />{/each}
        </g>
        {#each shown as m, i (i)}<rect x={X(m.at) - 3} y={BASE - 3} width="6" height="6" rx="1.5" transform="rotate(45 {X(m.at)} {BASE})" class="mk {m.tone ?? 'agent'}"><title>{m.label}</title></rect>{/each}
        {#if sel && dot}
          <line x1={sel.x} x2={sel.x} y1={TOP - 6} y2={BASE} class="cross" />
          <circle cx={sel.x} cy={dot.y} r="4.5" class="now" />
        {:else if now}<circle cx={now.x} cy={now.y} r="4" class="now" />{/if}
        {#if hit}
          <text x={Math.min(w, Math.max(0, sel!.x))} y={H - 4} text-anchor={sel!.x < w * 0.2 ? "start" : sel!.x > w * 0.8 ? "end" : "middle"} class="em">{hit.label}</text>
        {:else}
          <text x="0" y={H - 4}>{when(end - span)}</text>
          <text x={w / 2} y={H - 4} text-anchor="middle">{when(end - span / 2)}</text>
          <text x={w} y={H - 4} text-anchor="end" class="em">{when(end)}</text>
        {/if}
      </svg>
    {/if}
  </div>
  {#if shown.length}<ul>{#each shown.slice(-3).reverse() as m, i (i)}<li><i class={m.tone ?? "agent"}></i><time>{when(m.at)}</time><span>{m.label}</span></li>{/each}</ul>{/if}
</figure>

<style>
  .tr {
    margin: 0;
    min-width: 0;
  }
  figcaption {
    display: flex;
    align-items: baseline;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* What the marks on the line were, the newest first. */
  ul {
    display: grid;
    gap: 4px;
    margin: var(--s3) 0 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-cap);
    line-height: 1.4;
  }
  li {
    display: grid;
    grid-template-columns: 8px auto minmax(0, 1fr);
    align-items: baseline;
    gap: 8px;
  }
  li i {
    width: 7px;
    height: 7px;
    rotate: 45deg;
    border-radius: 1.5px;
    background: var(--link);
  }
  li .warn {
    background: var(--warn);
  }
  li .plain {
    background: var(--ink);
  }
  li time {
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  figcaption b {
    font-weight: 600;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  figcaption span:first-child {
    margin-right: auto;
  }
  .key {
    display: inline-block;
    width: 12px;
    margin: 0 5px 0 12px;
    vertical-align: middle;
    border-top: 1.5px dashed var(--mute);
  }
  .key.warn {
    border-top: 1.5px solid var(--warn);
  }
  .plot {
    height: 112px;
    margin-top: 4px;
    border-radius: var(--r-sm);
    outline-offset: 3px;
    touch-action: pan-y;
    cursor: crosshair;
  }
  svg {
    display: block;
    overflow: visible;
  }
  .in {
    animation: wipe 1.1s 0.15s var(--ease) both;
  }
  text {
    font-family: var(--font);
    font-size: 10px;
    fill: var(--mute);
  }
  text.em {
    fill: var(--ink);
    font-weight: 600;
  }
  .gl {
    stroke: var(--hl);
  }
  .lim {
    stroke: var(--hl3);
    stroke-dasharray: 3 4;
  }
  .ar {
    opacity: 0.08;
  }
  :global(:root:not([data-lv])) .ar {
    fill: var(--ink);
  }
  /* A trail of light (E-587); in plain ink where the look is calm. */
  .cur,
  .hue,
  .also {
    fill: none;
    stroke-width: 1.75;
    stroke-linejoin: round;
    stroke-linecap: round;
  }
  .cur {
    stroke: var(--ink);
  }
  .hue {
    opacity: 0;
  }
  :global(:root[data-lv]) .hue {
    opacity: 1;
    stroke-width: 2.25;
    filter: drop-shadow(0 0 5px color-mix(in oklch, var(--g2) 70%, transparent));
  }
  :global(:root[data-lv]) .cur {
    opacity: 0;
  }
  :global(:root[data-lv]) .ar {
    opacity: 0.16;
  }
  .also {
    stroke: var(--mute);
    stroke-width: 1.25;
    stroke-dasharray: 3 3;
  }
  .also.warn {
    stroke: var(--warn);
    stroke-dasharray: none;
  }
  .cross {
    stroke: var(--hl3);
  }
  .now {
    fill: var(--ink);
    stroke: var(--surface);
    stroke-width: 2;
    filter: drop-shadow(0 0 6px color-mix(in oklch, var(--g4) 80%, transparent));
  }
  .mk {
    fill: var(--accent);
  }
  .mk.plain {
    fill: var(--ink);
  }
  .mk.warn {
    fill: var(--warn);
  }
</style>
