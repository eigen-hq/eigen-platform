<script lang="ts" module>
  export type FlowNode = { id: string; title: string; note?: string; num?: string; color: string };
  export type FlowBand = { from: string; to: string; w: number };
</script>

<script lang="ts">
  // Who asks on the left, who answers on the right, and a band between
  // them as wide as what went that way.
  import type { Snippet } from "svelte";

  let { left, right, bands, lead, onopen, label }: { left: FlowNode[]; right: FlowNode[]; bands: FlowBand[]; lead?: Snippet<[FlowNode]>; onopen?: (id: string) => void; label: string } = $props();

  const GAP = 5;
  type Span = { a: number; b: number };
  function stack(nodes: FlowNode[], side: "from" | "to"): Map<string, Span> {
    const w = nodes.map((n) => bands.filter((x) => x[side] === n.id).reduce((s, x) => s + x.w, 0));
    const total = w.reduce((s, x) => s + x, 0) || 1;
    const room = 100 - GAP * Math.max(0, nodes.length - 1);
    let y = 0;
    return new Map(nodes.map((n, i) => {
      const h = Math.max(2, (w[i]! / total) * room);
      const s = { a: y, b: y + h };
      y += h + GAP;
      return [n.id, s];
    }));
  }
  // Labels keep apart, though their bars may be thin: each at least LABEL
  // below the one above, then pulled back up from the bottom.
  const LABEL = 18;
  function labels(nodes: FlowNode[], spans: Map<string, Span>): Map<string, number> {
    const y = nodes.map((n) => (spans.get(n.id)!.a + spans.get(n.id)!.b) / 2);
    for (let i = 0; i < y.length; i++) y[i] = Math.max(y[i]!, LABEL / 2, i ? y[i - 1]! + LABEL : 0);
    for (let i = y.length - 1; i >= 0; i--) y[i] = Math.min(y[i]!, 100 - LABEL / 2, i < y.length - 1 ? y[i + 1]! - LABEL : 100);
    return new Map(nodes.map((n, i) => [n.id, y[i]!]));
  }
  const geo = $derived.by(() => {
    const L = stack(left, "from"), R = stack(right, "to");
    const order = (ids: FlowNode[]) => new Map(ids.map((n, i) => [n.id, i]));
    const lo = order(left), ro = order(right);
    // Each node's bands one under the other, in the order of the other side.
    const slices = (spans: Map<string, Span>, side: "from" | "to", by: Map<string, number>, other: "from" | "to") => {
      const out = new Map<FlowBand, Span>();
      for (const [id, s] of spans) {
        const mine = bands.filter((x) => x[side] === id).sort((x, y) => by.get(x[other])! - by.get(y[other])!);
        const total = mine.reduce((t, x) => t + x.w, 0) || 1;
        let y = s.a;
        for (const x of mine) {
          const h = ((s.b - s.a) * x.w) / total;
          out.set(x, { a: y, b: y + h });
          y += h;
        }
      }
      return out;
    };
    const fromL = slices(L, "from", ro, "to"), toR = slices(R, "to", lo, "from");
    const color = new Map(left.map((n) => [n.id, n.color]));
    return {
      L, R, ly: labels(left, L), ry: labels(right, R),
      paths: bands.filter((x) => fromL.has(x) && toR.has(x)).map((x) => {
        const p = fromL.get(x)!, q = toR.get(x)!;
        return { d: `M0 ${p.a}C50 ${p.a} 50 ${q.a} 100 ${q.a}L100 ${q.b}C50 ${q.b} 50 ${p.b} 0 ${p.b}Z`, color: color.get(x.from)! };
      }),
    };
  });
</script>

{#snippet body(n: FlowNode, num: boolean, left: boolean)}
  {#if lead && left}<span class="ld">{@render lead(n)}</span>{/if}
  <span class="nm"><b>{n.title}</b>{#if n.note}<small>{n.note}</small>{/if}</span>
  {#if num && n.num}<b class="num">{n.num}</b>{/if}
{/snippet}

<div class="sk" role="group" aria-label={label}>
  <div class="sk-c l">
    {#each left as n (n.id)}
      {@const s = geo.L.get(n.id)!}
      {#if onopen}
        <button type="button" class="sk-n" style:top="{geo.ly.get(n.id)}%" onclick={() => onopen(n.id)}>{@render body(n, true, true)}</button>
      {:else}
        <div class="sk-n" style:top="{geo.ly.get(n.id)}%">{@render body(n, true, true)}</div>
      {/if}
      <i class="sk-b" style:top="{s.a}%" style:height="{s.b - s.a}%" style:background={n.color}></i>
    {/each}
  </div>
  <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
    {#each geo.paths as p, i (i)}<path d={p.d} style:fill={p.color} />{/each}
  </svg>
  <div class="sk-c r">
    {#each right as n (n.id)}
      {@const s = geo.R.get(n.id)!}
      <i class="sk-b" style:top="{s.a}%" style:height="{s.b - s.a}%"></i>
      <div class="sk-n" style:top="{geo.ry.get(n.id)}%">{@render body(n, true, false)}</div>
    {/each}
  </div>
</div>

<style>
  .sk {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(56px, 0.62fr) minmax(0, 1fr);
    height: 264px;
    margin: var(--s5) 0 calc(var(--s5) + 4px);
  }
  .sk-c {
    position: relative;
    min-width: 0;
  }
  svg {
    width: 100%;
    height: 100%;
    display: block;
    overflow: visible;
  }
  path {
    opacity: 0.3;
    transition: opacity var(--d1) var(--ease);
  }
  path:hover {
    opacity: 0.55;
  }
  .sk-b {
    position: absolute;
    width: 6px;
    border-radius: var(--r-xs, 2px);
    background: var(--ink);
    min-height: 3px;
  }
  .l .sk-b {
    right: 0;
  }
  .r .sk-b {
    left: 0;
  }
  .sk-n {
    position: absolute;
    transform: translateY(-50%);
    display: flex;
    align-items: center;
    gap: 12px;
    font: inherit;
    font-size: var(--t-sm);
    color: inherit;
    min-width: 0;
    text-align: left;
    background: transparent;
    border: 0;
  }
  .l .sk-n {
    left: 0;
    right: 14px;
    padding: 6px 8px 6px 6px;
    border-radius: var(--r-md);
  }
  button.sk-n {
    cursor: pointer;
  }
  button.sk-n:hover,
  button.sk-n:focus-visible {
    background: var(--tint);
  }
  .r .sk-n {
    left: 18px;
    right: 0;
  }
  .r .num {
    order: -1;
    min-width: 2.7em;
  }
  .ld {
    display: flex;
    flex: none;
  }
  .nm {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 1px;
  }
  .nm b {
    font-weight: 600;
    overflow-wrap: anywhere;
    line-height: 1.3;
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    text-wrap: balance;
  }
  .num {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  @container sec (max-width: 560px) {
    .sk {
      grid-template-columns: minmax(0, 1fr) 40px minmax(0, 1fr);
      height: 260px;
    }
    .nm small,
    .l .ld {
      display: none;
    }
    .l .sk-n {
      right: 10px;
      padding: 4px;
    }
    .r .sk-n {
      left: 12px;
    }
    .sk-n {
      gap: 6px;
    }
  }
</style>
