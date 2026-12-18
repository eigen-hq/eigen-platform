<script lang="ts">
  // Where the month's money goes, as one picture: how far the month is on
  // its way to where it ends at this pace, and under it who asked which
  // model, each band as wide as its money.
  import { mark } from "../../lib/logos";
  import { modelLogo } from "../../lib/aimodels";
  import { who, whoKey, type Month } from "../../lib/spend";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Num from "../../ds/Num.svelte";
  import Flow, { type FlowBand, type FlowNode } from "../../ds/viz/Flow.svelte";
  import { bare, host, type AIData, type Asker } from "./askers";
  import Face from "./Face.svelte";
  import { pretty } from "./words";

  let { d, all, total, month, money, onasker, onmodel }: { d: AIData; all: Asker[]; /** All of the spend, not only the agents'. */ total: Month; month: string; money: (n: number) => string; onasker: (a?: Asker) => void; onmodel: () => void } = $props();

  // Where a model answers: in the cell, or at the provider that has it.
  function place(model: string): string {
    if (model.startsWith("cell-")) return "in your cell";
    const out = d.models.providers.filter((p) => p.provider !== "cell");
    const p = out.find((x) => [x.model, x.fast].some((n) => n && (n === model || model.startsWith(`${n}-`) || n.endsWith(`/${model}`)))) ?? (out.length === 1 ? out[0] : undefined);
    return p ? `at ${host(p)}` : "at a provider";
  }

  // The four of each side that cost most, and the rest together. A model in
  // the cell or without a price stays as a node with nothing on it; while
  // nothing cost money the bands are the tokens.
  const byMoney = $derived(d.spend.models.some((x) => x.spent > 0));
  const flow = $derived.by(() => {
    const lines = d.spend.models.filter((x) => x.tokens > 0 || x.spent > 0).map((x) => ({ from: whoKey(who(x.account)), to: x.model, w: byMoney ? x.spent : x.tokens, spent: x.spent }));
    if (!lines.length) return null;
    const rank = (side: "from" | "to") => {
      const sums = new Map<string, number>();
      for (const l of lines) sums.set(l[side], (sums.get(l[side]) ?? 0) + l.w);
      const order = [...sums.entries()].sort((x, y) => y[1] - x[1]).map(([k]) => k);
      return order.length > 5 ? [...order.slice(0, 4), "rest"] : order;
    };
    const from = rank("from"), to = rank("to");
    const fold = (ids: string[], id: string) => (ids.includes(id) ? id : "rest");
    const bands = new Map<string, FlowBand>();
    for (const l of lines) {
      const a = fold(from, l.from), b = fold(to, l.to), k = `${a}>${b}`;
      const x = bands.get(k) ?? { from: a, to: b, w: 0 };
      x.w += l.w;
      bands.set(k, x);
    }
    const num = (ids: string[], side: "from" | "to", id: string) => (byMoney ? money(lines.filter((l) => fold(ids, l[side]) === id).reduce((t, l) => t + l.spent, 0)) : undefined);
    const left: FlowNode[] = from.map((id) => {
      const u = all.find((x) => x.key === id);
      return { id, title: id === "rest" ? "Others" : (u?.title ?? id), note: id === "rest" ? undefined : u?.note, num: num(from, "from", id) };
    });
    const right: FlowNode[] = to.map((id) => {
      if (id === "rest") return { id, title: "Other models", num: num(to, "to", id) };
      const unpriced = d.spend.unpriced.includes(id);
      return { id, title: pretty(id), note: unpriced ? `${place(id)}, no price yet` : place(id), num: unpriced ? undefined : num(to, "to", id) };
    });
    return { left, right, bands: [...bands.values()] };
  });
  // How far the money is on its way; before three full days, how far the month is.
  const share = $derived(total.end ? Math.min(1, total.now / total.end) : total.sofar.length / total.length);
</script>

{#snippet lead(n: FlowNode, side: "from" | "to")}
  {#if side === "from"}
    {@const u = all.find((x) => x.key === n.id)}
    {#if u}<Face who={u.who} title={u.title} apps={d.apps} />{/if}
  {:else if n.id !== "rest"}
    {#if n.id.startsWith("cell-")}<span class="home"><Icon name="home" size={16} /></span>{:else}<AppIcon title={n.title} mark={mark(modelLogo(bare(n.id)))} size={32} />{/if}
  {/if}
{/snippet}

<div class="way">
  <div><b><Num text={money(total.now)} /></b><span>so far in {month}</span></div>
  <div class="bar" role="img" aria-label={total.end ? `${money(total.now)} spent so far, about ${money(total.end)} by the end of ${month} at this pace` : `${money(total.now)} spent so far; too early to say where ${month} ends`}><i style:width="{(share * 100).toFixed(1)}%"></i></div>
  <div class="end"><b>{total.end !== undefined ? `≈ ${money(total.end)}` : "?"}</b><span>{total.end !== undefined ? `at the end, at this pace` : "too early to say"}</span></div>
</div>
{#if flow}
  <Flow left={flow.left} right={flow.right} bands={flow.bands} {lead} label="Who asks which model" onopen={(id, side) => (side === "to" ? onmodel() : onasker(all.find((x) => x.key === id)))} />
  {#if !byMoney}<p class="small">Nothing cost money in {month} yet, so a band's width is how much was asked.</p>{/if}
{:else}
  <p class="small">Nobody has asked a model in {month} yet. Once someone does, you see here where it goes.</p>
{/if}

<style>
  .way {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s5);
    margin: var(--s4) 0 var(--s6);
  }
  .way div:not(.bar) {
    display: grid;
    gap: 2px;
  }
  .way b {
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-d);
    line-height: 1.05;
    font-variant-numeric: tabular-nums;
  }
  .way span {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .end {
    text-align: right;
  }
  .end b {
    color: var(--mute);
  }
  /* The month as a way: gone solid, ahead dotted. */
  .bar {
    position: relative;
    height: 12px;
  }
  .bar::before {
    content: "";
    position: absolute;
    inset: 5px 0 auto;
    border-top: 2px dotted var(--hl3);
  }
  .bar i {
    position: absolute;
    inset: 0 auto 0 0;
    border-radius: var(--r-pill);
    background: var(--viz);
    transform-origin: left;
  }
  .bar i::after {
    content: "";
    position: absolute;
    right: 0;
    top: -4px;
    width: 20px;
    height: 20px;
    box-sizing: border-box;
    border-radius: 50%;
    background: var(--surface);
    border: 5px solid var(--viz);
  }
  .home {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: var(--r-sm);
    background: var(--bg-page);
  }
  @container sec (max-width: 560px) {
    .way {
      grid-template-columns: 1fr auto;
      gap: var(--s4);
    }
    .bar {
      grid-column: 1 / -1;
      grid-row: 2;
    }
    .way b {
      font-size: var(--t-title);
    }
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .bar i {
      animation: growx 0.9s var(--ease) 0.1s backwards;
    }
  }
</style>
