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
  } = $props();

  const W = 320, H = 132;
  const g = $derived.by(() => {
    const n = sofar.length, now = sofar.at(-1) ?? 0;
    const top = Math.max(budget ?? 0, end ?? 0, now, last.at(-1) ?? 0, 1) * 1.12;
    const X = (d: number) => 4 + (d / length) * (W - 8), Y = (v: number) => H - 18 - (v / top) * (H - 30);
    const line = (xs: number[], scale: number) => [`${X(0)},${Y(0)}`, ...xs.map((v, i) => `${X((i + 1) * scale).toFixed(1)},${Y(v).toFixed(1)}`)].join(" ");
    return {
      X, Y, n, now,
      cur: line(sofar, 1),
      prev: last.length ? line(last, length / last.length) : "",
      by: budget ? Y(budget) : null,
    };
  });
</script>

<svg class="trend" viewBox="0 0 {W} {H}" role="img" aria-label={label}>
  <line class="gl" x1="4" x2={W - 4} y1={g.Y(0)} y2={g.Y(0)} />
  {#if g.by !== null}
    <!-- Over the budget, the pace line crosses it on the right: the label moves left. -->
    {@const over = (end ?? 0) > (budget ?? 0)}
    <line class="bud" x1="4" x2={W - 4} y1={g.by} y2={g.by} />
    <text x={over ? 4 : W - 4} y={g.by - 5} text-anchor={over ? "start" : "end"}>Budget {money(budget ?? 0)}</text>
  {/if}
  {#if g.prev}<polyline class="prev" points={g.prev} />{/if}
  <polygon class="area" points="{g.cur} {g.X(g.n)},{g.Y(0)}" />
  <polyline class="cur" points={g.cur} />
  {#if end !== undefined}
    <line class="proj" x1={g.X(g.n)} y1={g.Y(g.now)} x2={g.X(length)} y2={g.Y(end)} />
    <circle class="pend" cx={g.X(length)} cy={g.Y(end)} r="3.5" />
    <text class="em" x={g.X(length) - 8} y={g.Y(end) + (g.by !== null && g.Y(end) >= g.by && g.Y(end) - g.by < 14 ? 26 : -8)} text-anchor="end">≈ {money(end)}</text>
  {/if}
  <line class="tick" x1={g.X(g.n)} y1={g.Y(g.now)} x2={g.X(g.n)} y2={g.Y(0)} />
  <circle class="now" cx={g.X(g.n)} cy={g.Y(g.now)} r="4" />
  <text x="4" y={H - 3}>{first}</text>
  {#if g.n > 2 && g.n < length - 2}<text class="em" x={g.X(g.n)} y={H - 3} text-anchor="middle">today</text>{/if}
  <text x={W - 4} y={H - 3} text-anchor="end">{final}</text>
</svg>
<div class="lgl" aria-hidden="true">
  <span><i></i>This month</span>
  {#if end !== undefined}<span><i class="l3"></i>At this pace</span>{/if}
  {#if last.length}<span><i class="l2"></i>Last month</span>{/if}
</div>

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
