<script lang="ts">
  // How busy the processors were over the last day (E-552): one line, the
  // share of all cores in use, now at the right end, and a mark at each
  // action on the machines (for those who read the action record).
  let { points, marks = [], label }: { points: { at: number; share: number }[]; marks?: { at: number; text: string }[]; label: string } = $props();

  const W = 320, H = 124, L = 8, R = W - 8;
  const Y = (p: number) => H - 22 - (Math.min(1, p) * (H - 40));
  const geo = $derived.by(() => {
    if (points.length < 2) return null;
    const t0 = points[0]!.at, t1 = points.at(-1)!.at;
    const X = (t: number) => L + ((t - t0) / Math.max(1, t1 - t0)) * (R - L);
    const line = points.map((p) => `${X(p.at).toFixed(1)},${Y(p.share).toFixed(1)}`).join(" ");
    const mid = t0 + (t1 - t0) / 2;
    return {
      line,
      area: `${L},${Y(0)} ${line} ${R},${Y(0)}`,
      now: { x: X(t1), y: Y(points.at(-1)!.share) },
      marks: marks.filter((m) => m.at >= t0 && m.at <= t1).map((m) => ({ x: X(m.at), text: m.text })),
      t0,
      mid: { x: X(mid), at: mid },
    };
  });
  const hour = (t: number) => new Date(t).toLocaleTimeString("en-GB", { hour: "numeric" });
</script>

{#if geo}
  <svg class="trend" viewBox="0 0 {W} {H}" role="img" aria-label={label}>
    <line x1={L} x2={R} y1={Y(0)} y2={Y(0)} class="gl" />
    <line x1={L} x2={R} y1={Y(1)} y2={Y(1)} class="bud" />
    <text x={L} y={Y(1) - 6}>all cores busy</text>
    <polygon points={geo.area} class="ar" />
    <polyline points={geo.line} class="cur" />
    {#each geo.marks as m, i (i)}<circle cx={m.x} cy={Y(0)} r="3" class="mk"><title>{m.text}</title></circle>{/each}
    <circle cx={geo.now.x} cy={geo.now.y} r="4" class="now" />
    <text x={L} y={H - 4}>{hour(geo.t0)}</text>
    <text x={geo.mid.x} y={H - 4} text-anchor="middle">{hour(geo.mid.at)}</text>
    <text x={R} y={H - 4} text-anchor="end" class="em">now</text>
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
  .now {
    fill: var(--accent);
    stroke: var(--surface);
    stroke-width: 2;
  }
  .mk {
    fill: var(--ink);
    opacity: 0.55;
  }
  @media (max-width: 720px) {
    text {
      font-size: 10.5px;
    }
  }
</style>
