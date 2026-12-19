<script lang="ts">
  // A month of spend: the running sum so far, where it ends at this pace,
  // last month faint behind it and the budget as a dashed line.
  let {
    sofar,
    last,
    length,
    end,
    budget,
    first,
    final,
    money,
    label,
    stop = "Budget",
    lastName = "",
  }: {
    sofar: number[];
    last: number[];
    length: number;
    end?: number;
    budget?: number;
    /** The labels of the month's first and last day. */
    first: string;
    final: string;
    money: (n: number) => string;
    label: string;
    /** What the budget's line says before its amount. */
    stop?: string;
    /** Last month's name: written at its line, and the key below goes. */
    lastName?: string;
  } = $props();

  // Drawn as wide as its place, so the words stay the same size everywhere.
  let width = $state(0);
  const W = $derived(width ? Math.max(240, width / 1.3) : 320), H = 132;
  const g = $derived.by(() => {
    const n = sofar.length, now = sofar.at(-1) ?? 0;
    const top = Math.max(budget ?? 0, end ?? 0, now, last.at(-1) ?? 0, 1) * 1.12;
    const X = (d: number) => 4 + (d / length) * (W - 8), Y = (v: number) => H - 18 - (v / top) * (H - 30);
    const line = (xs: number[], scale: number) => [`${X(0)},${Y(0)}`, ...xs.map((v, i) => `${X((i + 1) * scale).toFixed(1)},${Y(v).toFixed(1)}`)].join(" ");
    const by = budget ? Y(budget) : null;
    // Last month's name stands on the side of its line away from this month's
    // end; where the two ends meet, this month's amount goes under its own.
    const a = Y(last.at(-1) ?? 0), e = Y(end ?? now), under = a >= e, close = !!lastName && last.length > 0 && !under && e - a < 18;
    const endY = e + (close ? 15 : by !== null && e >= by && e - by < 14 ? 26 : -8);
    // Under its line, the name clears the line where the name begins.
    const begins = Y(last[Math.max(0, Math.floor(last.length * (1 - 84 / W)))] ?? 0);
    return {
      X, Y, n, now, endY,
      lastY: under ? Math.min(begins + 12, Y(0) - 3) : a - 6,
      cur: line(sofar, 1),
      prev: last.length ? line(last, length / last.length) : "",
      by,
    };
  });
</script>

<div bind:clientWidth={width}>
<svg class="trend" viewBox="0 0 {W} {H}" role="img" aria-label={label}>
  <line class="gl" x1="4" x2={W - 4} y1={g.Y(0)} y2={g.Y(0)} />
  {#if g.by !== null}
    <!-- Over the budget, the pace line crosses it on the right: the label moves left. -->
    {@const over = (end ?? 0) > (budget ?? 0)}
    <line class="bud" x1="4" x2={W - 4} y1={g.by} y2={g.by} />
    <text x={over ? 4 : W - 4} y={g.by - 5} text-anchor={over ? "start" : "end"}>{stop} {money(budget ?? 0)}</text>
  {/if}
  {#if g.prev}<polyline class="prev" points={g.prev} />{/if}
  <polygon class="area" points="{g.cur} {g.X(g.n)},{g.Y(0)}" />
  <polyline class="cur" points={g.cur} />
  {#if end !== undefined}
    <line class="proj" x1={g.X(g.n)} y1={g.Y(g.now)} x2={g.X(length)} y2={g.Y(end)} />
    <circle class="pend" cx={g.X(length)} cy={g.Y(end)} r="3.5" />
    <text class="em" x={g.X(length) - 8} y={g.endY} text-anchor="end">≈ {money(end)}</text>
  {/if}
  {#if lastName && last.length}<text x={g.X(length) - 8} y={g.lastY} text-anchor="end">{lastName} {money(last.at(-1) ?? 0)}</text>{/if}
  <line class="tick" x1={g.X(g.n)} y1={g.Y(g.now)} x2={g.X(g.n)} y2={g.Y(0)} />
  <circle class="now" cx={g.X(g.n)} cy={g.Y(g.now)} r="4" />
  <text x="4" y={H - 3}>{first}</text>
  {#if g.n > 2 && g.n < length - 2}<text class="em" x={g.X(g.n)} y={H - 3} text-anchor="middle">today</text>{/if}
  <text x={W - 4} y={H - 3} text-anchor="end">{final}</text>
</svg>
</div>
{#if !lastName}
  <div class="lgl" aria-hidden="true">
    <span><i></i>This month</span>
    {#if end !== undefined}<span><i class="l3"></i>At this pace</span>{/if}
    {#if last.length}<span><i class="l2"></i>Last month</span>{/if}
  </div>
{/if}

<style>
  .trend {
    width: 100%;
    height: auto;
    display: block;
    overflow: visible;
    animation: wipe 1.1s 0.2s var(--ease) both;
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
  .prev {
    fill: none;
    stroke: var(--mute);
    stroke-width: 1.5;
    opacity: 0.4;
  }
  .area {
    fill: color-mix(in oklch, var(--viz) 12%, transparent);
  }
  .cur {
    fill: none;
    stroke: var(--viz);
    stroke-width: 2.5;
    stroke-linejoin: round;
    stroke-linecap: round;
  }
  .proj {
    stroke: var(--viz);
    stroke-width: 2.5;
    stroke-dasharray: 1 5;
    stroke-linecap: round;
  }
  .tick {
    stroke: color-mix(in oklch, var(--viz) 40%, transparent);
    stroke-width: 1;
    stroke-dasharray: 2 3;
  }
  .now {
    fill: var(--viz);
    stroke: var(--surface);
    stroke-width: 2;
  }
  .pend {
    fill: var(--surface);
    stroke: var(--viz);
    stroke-width: 2;
  }
  .lgl {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    margin-top: 6px;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .lgl span {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .lgl i {
    display: inline-block;
    width: 14px;
    border-top: 2.5px solid var(--viz);
  }
  .lgl i.l2 {
    border-top: 1.5px solid var(--mute);
    opacity: 0.6;
  }
  .lgl i.l3 {
    border-top-style: dotted;
  }
</style>
