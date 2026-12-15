<script lang="ts">
  // How full the disks were and where they head (E-552): the measured line
  // up to now, and, when the platform measures growth, a dotted line to the
  // day they would be full. Nothing is drawn that was not measured.
  let { points, days, size, label }: { points: { at: number; used: number; size: number }[]; days: number; size: string; label: string } = $props();

  const W = 320, H = 124, L = 8, R = W - 8;
  const Y = (p: number) => H - 22 - (Math.min(p, 108) / 108) * (H - 36);
  const geo = $derived.by(() => {
    if (points.length < 2) return null;
    const t0 = points[0]!.at, t1 = points.at(-1)!.at, span = Math.max(1, t1 - t0);
    // The measured part takes the left three fifths and the way to full the
    // rest, however far ahead; the label under its end names the day.
    const ahead = Number.isFinite(days) && days > 0 ? days * 864e5 : 0;
    const X = (t: number) => (t <= t1 ? L + ((t - t0) / span) * (ahead ? 0.6 : 1) * (R - L) : L + (0.6 + (0.34 * (t - t1)) / ahead) * (R - L));
    const pct = (p: { used: number; size: number }) => (100 * p.used) / p.size;
    const line = points.map((p) => `${X(p.at).toFixed(1)},${Y(pct(p)).toFixed(1)}`).join(" ");
    const now = { x: X(t1), y: Y(pct(points.at(-1)!)) };
    return { line, area: `${L},${Y(0)} ${line} ${now.x.toFixed(1)},${Y(0)}`, now, end: ahead ? { x: X(t1 + ahead), y: Y(100) } : null, first: new Date(t0) };
  });
  const short = (d: Date) => d.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
  // When it would be full: in a few days, else the month.
  const fullOn = $derived(
    days < 45 ? `in ${Math.max(1, Math.round(days))} days` : new Date(Date.now() + days * 864e5).toLocaleDateString("en-GB", { month: "short", ...(days > 300 ? { year: "numeric" } : {}) }),
  );
</script>

{#if geo}
  <svg class="trend" viewBox="0 0 {W} {H}" role="img" aria-label={label}>
    <line x1={L} x2={R} y1={Y(0)} y2={Y(0)} class="gl" />
    <line x1={L} x2={R} y1={Y(100)} y2={Y(100)} class="bud" />
    <text x={L} y={Y(100) - 6}>full, {size}</text>
    <polygon points={geo.area} class="ar" />
    <polyline points={geo.line} class="cur" />
    {#if geo.end}
      <line x1={geo.now.x} y1={geo.now.y} x2={geo.end.x} y2={geo.end.y} class="proj" />
      <circle cx={geo.end.x} cy={geo.end.y} r="3.5" class="pend" />
    {/if}
    <circle cx={geo.now.x} cy={geo.now.y} r="4" class="now" />
    <text x={L} y={H - 4}>{short(geo.first)}</text>
    {#if geo.end}<line x1={geo.now.x} y1={geo.now.y} x2={geo.now.x} y2={Y(0)} class="tick" />{/if}
    <text x={geo.now.x} y={H - 4} text-anchor={geo.end ? "middle" : "end"} class="em">today</text>
    {#if geo.end}<text x={geo.end.x} y={H - 4} text-anchor="middle">{fullOn}</text>{/if}
  </svg>
{/if}

<style>
  .trend {
    width: 100%;
    height: auto;
    display: block;
    overflow: visible;
  }
  text {
    font-family: var(--font);
    font-size: 9px;
    fill: var(--mute);
  }
  text.em {
    fill: var(--ink);
    font-weight: 600;
  }
  .gl {
    stroke: var(--hl);
    stroke-width: 1;
  }
  .bud {
    stroke: var(--hl3);
    stroke-dasharray: 3 4;
    stroke-width: 1;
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
  .tick {
    stroke: color-mix(in oklch, var(--accent) 40%, transparent);
    stroke-dasharray: 2 3;
    stroke-width: 1;
  }
  .proj {
    stroke: var(--accent);
    stroke-width: 1.75;
    stroke-dasharray: 1 4.5;
    stroke-linecap: round;
  }
  .now {
    fill: var(--accent);
    stroke: var(--surface);
    stroke-width: 2;
  }
  .pend {
    fill: var(--surface);
    stroke: var(--accent);
    stroke-width: 2;
  }
  @media (max-width: 720px) {
    text {
      font-size: 10.5px;
    }
  }
</style>
