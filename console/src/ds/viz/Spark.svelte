<script lang="ts">
  // A month's spend so far, its projection to the month's end and the budget line.
  let { sofar, days, budget, label }: { sofar: number[]; days: number; budget?: number; label: string } = $props();
  const id = `vs${Math.random().toString(36).slice(2, 8)}`;
  const W = 200, H = 48;
  const geo = $derived.by(() => {
    const n = Math.max(1, sofar.length - 1), now = sofar.at(-1) ?? 0;
    const end = n ? (now / n) * (days - 1) : now;
    const top = Math.max(budget ?? 0, end, now, 1) * 1.04;
    const X = (d: number) => 3 + (d / Math.max(1, days - 1)) * (W - 8), Y = (v: number) => H - 4 - (v / top) * (H - 9);
    return { pts: sofar.map((v, d) => `${X(d).toFixed(1)},${Y(v).toFixed(1)}`).join(" "), nx: X(n), ny: Y(now), ex: X(days - 1), ey: Y(end), by: budget ? Y(budget) : null, x0: X(0), y0: Y(0) };
  });
</script>

<svg class="vs" viewBox="0 0 {W} {H}" preserveAspectRatio="none" role="img" aria-label={label}>
  <defs><linearGradient {id} gradientUnits="userSpaceOnUse" x1="3" y1="0" x2={geo.nx} y2="0">{#each [0, 0.34, 0.67, 1] as o, i (i)}<stop offset={o} style="stop-color:var(--vz{i + 1},var(--viz))" />{/each}</linearGradient></defs>
  {#if geo.by !== null}<line class="bud" x1="3" x2={W - 3} y1={geo.by} y2={geo.by} />{/if}
  <polygon class="ar" points="{geo.x0},{geo.y0} {geo.pts} {geo.nx},{geo.y0}" />
  <line class="pr" x1={geo.nx} y1={geo.ny} x2={geo.ex} y2={geo.ey} />
  <polyline class="cu" points={geo.pts} style="stroke:url(#{id}) var(--viz)" />
  <line class="pg" x1={geo.nx} y1={geo.ny} x2={geo.nx} y2={geo.ny} />
  <line class="halo" x1={geo.nx} y1={geo.ny} x2={geo.nx} y2={geo.ny} />
  <line class="dot" x1={geo.nx} y1={geo.ny} x2={geo.nx} y2={geo.ny} />
  <line class="end" x1={geo.ex} y1={geo.ey} x2={geo.ex} y2={geo.ey} />
</svg>

<style>
  .vs {
    width: 100%;
    height: 48px;
    display: block;
    overflow: visible;
    animation: wipe 1.1s 0.25s var(--ease) both;
  }
  .vs * {
    vector-effect: non-scaling-stroke;
    fill: none;
  }
  .bud {
    stroke: var(--hl3);
    stroke-width: 1;
    stroke-dasharray: 3 4;
  }
  .ar {
    fill: color-mix(in oklch, var(--viz) 8%, transparent);
  }
  .cu {
    stroke: var(--viz);
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .pr {
    stroke: var(--viz);
    stroke-width: 1.5;
    stroke-dasharray: 0.1 5;
    stroke-linecap: round;
  }
  .halo {
    stroke: var(--surface);
    stroke-width: 12;
    stroke-linecap: round;
  }
  .dot {
    stroke: var(--viz);
    stroke-width: 7;
    stroke-linecap: round;
  }
  .end {
    stroke: color-mix(in oklch, var(--viz) 45%, var(--surface));
    stroke-width: 5;
    stroke-linecap: round;
  }
  .pg {
    display: none;
  }
  :global(:root[data-lv]) .pg {
    display: inline;
    stroke: var(--viz);
    stroke-linecap: round;
    stroke-width: 7;
    animation: ping2 4s var(--ease) infinite;
  }
</style>
