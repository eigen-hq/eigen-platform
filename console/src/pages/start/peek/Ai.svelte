<script lang="ts">
  // AI one click deeper (E-552): this month's spend, who spent it, and where
  // the month ends at this pace against the budget and last month.
  import { month, who } from "../../../lib/spend";
  import Spark from "../../../ds/viz/Spark.svelte";
  import { theme } from "../../../lib/theme/theme.svelte";
  import type { Data } from "../../start";

  let { d, title }: { d: Data; title: (app: string) => string } = $props();

  const s = $derived(d.spend!);
  const money = (v: number) => new Intl.NumberFormat([], { style: "currency", currency: s.currency || "EUR", maximumFractionDigits: v < 10 ? 2 : 0 }).format(v);
  // The budget bounds the agents alone, so beside it stands what they spent.
  const budget = $derived(d.budget?.monthly || s.monthly || undefined);
  const m = $derived(month(s, budget ? "agents" : "all"));
  const first = $derived(s.thisMonth[0] ? new Date(s.thisMonth[0].day) : new Date());
  const name = $derived(first.toLocaleDateString("en", { month: "long" }));
  const short = $derived(first.toLocaleDateString("en", { month: "short" }));
  const last = $derived(m.last.at(-1) ?? 0);

  // Who spent it: each app and agent, the three largest and the rest.
  const by = $derived.by(() => {
    const sum = new Map<string, number>();
    for (const x of s.models) {
      const w = who(x.account);
      const key = w.kind === "agent" ? "Agents" : w.kind === "app" ? title(w.name) : w.kind === "search" ? "Search" : w.kind === "assistant" ? "Assistants" : "Other";
      sum.set(key, (sum.get(key) ?? 0) + x.spent);
    }
    const all = [...sum].filter(([, v]) => v > 0).sort((a, b) => b[1] - a[1]);
    const top = all.slice(0, 3);
    const rest = all.slice(3).reduce((q, [, v]) => q + v, 0);
    return rest > 0 ? [...top, ["Others", rest] as [string, number]] : top;
  });
  const most = $derived(by[0]?.[1] ?? 1);
</script>

<div class="kiw">
  <div class="kl">
    <div class="hero"><b>{money(m.now)}</b><span>{budget ? `of ${money(budget)} for the agents in ${name}` : `in ${name}, no budget set`}</span></div>
    {#if by.length}
      <div class="leg">{#each by as [n, v], i (n)}<span><i><u style:--s={Math.sqrt(v / most)} style:--c={theme.ramp(i * 0.1)}></u></i>{n}<em>{money(v)}</em></span>{/each}</div>
    {/if}
  </div>
  <div class="kr">
    <Spark
      sofar={m.sofar}
      days={m.length}
      {budget}
      end={m.end ?? null}
      last={m.last}
      height={190}
      says={{ budget: budget ? money(budget) : "", end: m.end !== undefined ? `≈ ${money(m.end)}` : "", last: "", first: `1 ${short}`, final: `${m.length} ${short}` }}
      label={`Spend in ${name}: ${money(m.now)} so far${m.end !== undefined ? `, about ${money(m.end)} at this pace` : ""}${budget ? `, budget ${money(budget)}` : ""}`}
    />
  </div>
</div>
<div class="wf">
  {#if m.end !== undefined}<div class="st" class:bad={!!budget && m.end > budget}><span>At this pace</span><b>≈ {money(m.end)}</b></div>{/if}
  <div class="st"><span>Last month</span><b>{money(last)}</b></div>
  <div class="st"><span>Models</span><b>{new Set(s.models.map((x) => x.model)).size}</b></div>
  {#if s.unpriced.length}<div class="st warn"><span>Without a price</span><b>{s.unpriced.length}</b></div>{/if}
</div>

<style>
  .kiw {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--s4);
    align-items: center;
  }
  .kl {
    display: grid;
    gap: var(--s3);
  }
  .leg {
    display: grid;
    gap: 4px;
    font-size: var(--t-cap);
  }
  .leg span {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .leg i {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
  }
  /* As large as what it spent. */
  .leg u {
    --p: var(--ink);
    width: max(4px, calc(var(--s) * 100%));
    aspect-ratio: 1;
    border-radius: 50%;
    background: radial-gradient(circle, var(--p) 25%, color-mix(in oklch, var(--p) 45%, transparent) 70%);
  }
  :global(:root[data-lv]) .leg u {
    --p: var(--c);
    box-shadow: 0 0 12px color-mix(in oklch, var(--p) 45%, transparent);
  }
  .leg em {
    font-style: normal;
    color: var(--mute);
    margin-left: auto;
    padding-left: 12px;
    font-variant-numeric: tabular-nums;
  }
  @container sheet (max-width: 600px) {
    .kiw {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 720px) {
    .kiw {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
