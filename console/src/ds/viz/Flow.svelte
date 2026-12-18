<script lang="ts" module>
  export type FlowNode = { id: string; title: string; note?: string; num?: string };
  export type FlowBand = { from: string; to: string; w: number };
</script>

<script lang="ts">
  // Who asks on the left, who answers on the right, and a band between
  // them as wide as what went that way. Black and white at rest; pointing
  // at one lights what goes through it.
  import type { Snippet } from "svelte";

  type Side = "from" | "to";
  let {
    left,
    right,
    bands,
    lead,
    onopen,
    label,
  }: {
    left: FlowNode[];
    right: FlowNode[];
    bands: FlowBand[];
    /** The face or logo of a node, on both sides. */
    lead?: Snippet<[FlowNode, Side]>;
    onopen?: (id: string, side: Side) => void;
    label: string;
  } = $props();

  const id = `fl${Math.random().toString(36).slice(2, 8)}`;
  // What the pointer or the focus is on.
  let hot = $state<{ side: Side; id: string } | null>(null);
  const lit = (b: FlowBand) => !!hot && b[hot.side] === hot.id;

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
    return {
      L, R, ly: labels(left, L), ry: labels(right, R),
      paths: bands.filter((x) => fromL.has(x) && toR.has(x)).map((x) => {
        const p = fromL.get(x)!, q = toR.get(x)!;
        return { d: `M0 ${p.a}C50 ${p.a} 50 ${q.a} 100 ${q.a}L100 ${q.b}C50 ${q.b} 50 ${p.b} 0 ${p.b}Z`, band: x };
      }),
    };
  });
</script>

{#snippet body(n: FlowNode, side: Side)}
  {#if side === "to" && n.num}<b class="num">{n.num}</b>{/if}
  {#if lead}<span class="ld">{@render lead(n, side)}</span>{/if}
  <span class="nm"><b>{n.title}</b>{#if n.note}<small>{n.note}</small>{/if}</span>
  {#if side === "from" && n.num}<b class="num">{n.num}</b>{/if}
{/snippet}

{#snippet column(nodes: FlowNode[], side: Side)}
  {@const spans = side === "from" ? geo.L : geo.R}
  {@const at = side === "from" ? geo.ly : geo.ry}
  <div class="sk-c {side === 'from' ? 'l' : 'r'}">
    {#each nodes as n (n.id)}
      {@const s = spans.get(n.id)!}
      {@const on = () => (hot = { side, id: n.id })}
      {@const off = () => (hot = null)}
      {#if onopen}
        <button type="button" class="sk-n" style:top="{at.get(n.id)}%" onclick={() => onopen(n.id, side)} onpointerenter={on} onpointerleave={off} onfocus={on} onblur={off}>{@render body(n, side)}</button>
      {:else}
        <div class="sk-n" style:top="{at.get(n.id)}%">{@render body(n, side)}</div>
      {/if}
      <i class="sk-b" style:top="{s.a}%" style:height="{s.b - s.a}%"></i>
    {/each}
  </div>
{/snippet}

<div class="sk" class:hot={!!hot} role="group" aria-label={label}>
  {@render column(left, "from")}
  <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
    <defs><linearGradient {id} gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="100" y2="0">{#each [0, 0.34, 0.67, 1] as o, i (i)}<stop offset={o} style:stop-color="var(--g{i + 1})" />{/each}</linearGradient></defs>
    {#each geo.paths as p, i (i)}<path d={p.d} class:lit={lit(p.band)} fill={lit(p.band) ? `url(#${id})` : "var(--ink)"} />{/each}
  </svg>
  {@render column(right, "to")}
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
    opacity: 0.14;
    transition: opacity var(--d2) var(--ease);
  }
  .hot path {
    opacity: 0.06;
  }
  .hot path.lit {
    opacity: 0.9;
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
    left: -8px;
    right: 14px;
    padding: 6px 8px;
    border-radius: var(--r-md);
  }
  button.sk-n {
    cursor: pointer;
  }
  button.sk-n:hover,
  button.sk-n:focus-visible {
    outline: 0;
    background: var(--tint-ink);
  }
  .r .sk-n {
    left: 10px;
    right: -8px;
    padding: 6px 8px;
    border-radius: var(--r-md);
  }
  .r .num {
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
    .l .ld,
    .r .num {
      display: none;
    }
    .l .sk-n {
      right: 8px;
      padding: 4px;
    }
    .r .sk-n {
      left: 8px;
      padding: 4px;
    }
    .sk-n {
      gap: 6px;
    }
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) svg {
      animation: wipe 0.9s var(--ease) 0.15s backwards;
    }
    :global(:root[data-lv]) .r .sk-b {
      animation: growy 0.4s var(--ease) 0.8s backwards;
    }
  }
</style>
