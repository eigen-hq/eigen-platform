<script lang="ts">
  // One figure over the span a step read (E-126), as the design draws a
  // load: a line over a soft area, the last point as a dot, the limit as a
  // dashed line, and a mark at each action of the span. A pause in the
  // figures is a gap in the line. What each mark was, the block says below.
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
  }: {
    label: string;
    points: { at: string; v: number }[];
    /** Seconds between points. */
    step: number;
    /** The right edge and the length, in ms. */
    end: number;
    span: number;
    max: number;
    limit?: number;
    format: (v: number) => string;
    marks?: { at: number; label: string; tone?: "agent" | "warn" | "plain" }[];
  } = $props();

  const H = 112;
  const TOP = 14;
  const BASE = H - 20;
  let w = $state(0);
  const roof = $derived(Math.max(max, limit ?? 0) || 1);
  const X = (t: number) => ((t - (end - span)) / span) * w;
  const Y = (v: number) => BASE - ((BASE - TOP) * Math.min(v, roof)) / roof;
  const geo = $derived.by(() => {
    const runs: { x: number; y: number }[][] = [];
    let last = -Infinity;
    for (const p of points) {
      const t = Date.parse(p.at);
      if (t - last > 1500 * step) runs.push([]);
      runs.at(-1)!.push({ x: X(t), y: Y(p.v) });
      last = t;
    }
    const line = (r: { x: number; y: number }[]) => r.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ");
    return {
      lines: runs.map(line),
      areas: runs.map((r) => `${r[0]!.x.toFixed(1)},${BASE} ${line(r)} ${r.at(-1)!.x.toFixed(1)},${BASE}`),
      now: runs.at(-1)?.at(-1),
    };
  });
  const peak = $derived(points.reduce((m, p) => Math.max(m, p.v), 0));
  // Times under the line: hours within a day, days over a week.
  const when = (t: number) => (span > 864e5 ? new Date(t).toLocaleDateString("en-GB", { weekday: "short" }) : new Date(t).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", hourCycle: "h23" }));
  const shown = $derived(marks.filter((m) => m.at >= end - span && m.at <= end));
</script>

<figure class="tr">
  <figcaption><span>{label}</span><b>{points.length ? `peak ${format(peak)}` : "nothing measured"}</b>{#if limit}<span>of {format(limit)}</span>{/if}</figcaption>
  <div class="plot" bind:clientWidth={w}>
    {#if w}
      <svg width={w} height={H} role="img" aria-label="{label} over the span, peak {format(peak)}{limit ? `, limit ${format(limit)}` : ''}">
        <line x1="0" x2={w} y1={BASE} y2={BASE} class="gl" />
        {#if limit}
          <line x1="0" x2={w} y1={Y(limit)} y2={Y(limit)} class="lim" />
          <text x={w} y={Y(limit) - 4} text-anchor="end">limit</text>
        {/if}
        {#each geo.areas as a, i (i)}<polygon points={a} class="ar" />{/each}
        {#each geo.lines as l, i (i)}<polyline points={l} class="cur" />{/each}
        {#each shown as m, i (i)}<rect x={X(m.at) - 3} y={BASE - 3} width="6" height="6" rx="1.5" transform="rotate(45 {X(m.at)} {BASE})" class="mk {m.tone ?? 'agent'}"><title>{m.label}</title></rect>{/each}
        {#if geo.now}<circle cx={geo.now.x} cy={geo.now.y} r="4" class="now" />{/if}
        <text x="0" y={H - 4}>{when(end - span)}</text>
        <text x={w / 2} y={H - 4} text-anchor="middle">{when(end - span / 2)}</text>
        <text x={w} y={H - 4} text-anchor="end" class="em">{when(end)}</text>
      </svg>
    {/if}
  </div>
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
  figcaption b {
    font-weight: 600;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  figcaption span:first-child {
    margin-right: auto;
  }
  .plot {
    height: 112px;
    margin-top: 4px;
  }
  svg {
    display: block;
    overflow: visible;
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
    fill: var(--ink);
    opacity: 0.06;
  }
  .cur {
    fill: none;
    stroke: var(--accent);
    stroke-width: 1.75;
    stroke-linejoin: round;
    stroke-linecap: round;
  }
  .now {
    fill: var(--accent);
    stroke: var(--surface);
    stroke-width: 2;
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
