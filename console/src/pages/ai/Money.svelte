<script lang="ts">
  // Where the month's money goes, as one picture: who asked which
  // model, as streams of light as dense and as wide as their money (E-587).
  import { mark } from "../../lib/logos";
  import { modelLogo } from "../../lib/aimodels";
  import { who, whoKey, type Month } from "../../lib/spend";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Flow, { type FlowBand, type FlowNode } from "../../ds/viz/Flow.svelte";
  import { bare, type AIData, type Asker } from "./askers";
  import Face from "./Face.svelte";
  import { pretty } from "./words";

  let { d, all, total, month, money, onasker, onmodel }: { d: AIData; all: Asker[]; /** All of the spend, not only the agents'. */ total: Month; month: string; money: (n: number) => string; onasker: (a?: Asker) => void; onmodel: () => void } = $props();

  // The four of each side that cost most, and the rest together. A model in
  // the cell stays as a node with nothing on it; while
  // nothing cost money the bands are the tokens.
  const byMoney = $derived(d.spend.models.some((x) => x.spent > 0));
  const flow = $derived.by(() => {
    const lines = d.spend.models.filter((x) => x.tokens > 0 || x.spent > 0).map((x) => ({ from: whoKey(who(x.account)), to: x.model, w: byMoney ? x.spent : x.tokens, spent: x.spent }));
    if (!lines.length) return null;
    // What the providers billed without saying for whom belongs to the sum as well.
    const open = byMoney ? total.now - lines.reduce((t, l) => t + l.spent, 0) : 0;
    if (open > total.now / 100) lines.push({ from: "rest", to: "rest", w: open, spent: open });
    const rank = (side: "from" | "to") => {
      const sums = new Map<string, number>();
      for (const l of lines) sums.set(l[side], (sums.get(l[side]) ?? 0) + l.w);
      const order = [...sums.entries()].sort((x, y) => y[1] - x[1]).map(([k]) => k).filter((k) => k !== "rest");
      return order.length > 5 || (sums.has("rest") && order.length) ? [...order.slice(0, 4), ...(order.length > 4 || sums.has("rest") ? ["rest"] : [])] : order;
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
      return { id, title: id === "rest" ? "Others" : (u?.title ?? id), num: num(from, "from", id) };
    });
    const right: FlowNode[] = to.map((id) => {
      if (id === "rest") return { id, title: "Other models", num: num(to, "to", id) };
      const unpriced = d.spend.unpriced.includes(id);
      return { id, title: pretty(id), note: unpriced ? "a guess" : undefined, num: num(to, "to", id) };
    });
    return { left, right, bands: [...bands.values()] };
  });
</script>

{#snippet lead(n: FlowNode, side: "from" | "to")}
  {#if side === "from"}
    {@const u = all.find((x) => x.key === n.id)}
    {#if u}<Face who={u.who} title={u.title} name={u.name} apps={d.apps} />{/if}
  {:else if n.id !== "rest"}
    {#if n.id.startsWith("cell-")}<span class="home"><Icon name="home" size={16} /></span>{:else}<AppIcon title={n.title} mark={mark(modelLogo(bare(n.id)))} size={32} />{/if}
  {/if}
{/snippet}

{#if flow}
  <Flow left={flow.left} right={flow.right} bands={flow.bands} {lead} label="Who asks which model" onopen={(id, side) => (side === "to" ? onmodel() : onasker(all.find((x) => x.key === id)))} />
  {#if !byMoney}<p class="small">Free so far. The bands show how much was asked.</p>{/if}
{:else}
  <p class="small">Nobody asked a model in {month} yet.</p>
{/if}

<style>
  .home {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: var(--r-sm);
    background: var(--bg-page);
  }
</style>
