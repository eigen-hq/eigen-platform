<script lang="ts">
  // AI one click deeper (E-552): this month's spend, who spent it, and where
  // the month ends at this pace against the budget and last month.
  import { month, who } from "../../../lib/spend";
  import MonthChart from "../../../ds/viz/Month.svelte";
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
  const total = $derived(by.reduce((q, [, v]) => q + v, 0));
  const R = 38, C = 2 * Math.PI * R;
  const arcs = $derived.by(() => {
    let off = 0;
    return by.map(([n, v], i) => {
      const len = total ? (C * v) / total : 0;
      const a = { n, v, i, dash: `${Math.max(len - 3, 1).toFixed(1)} ${C.toFixed(1)}`, off: (-off).toFixed(1) };
      off += len;
      return a;
    });
  });
</script>

<div class="kiw">
  <div class="kl">
    <div class="hero"><b>{money(m.now)}</b><span>{budget ? `of ${money(budget)} for the agents in ${name}` : `in ${name}, no budget set`}</span></div>
    {#if by.length}
      <div class="spr">
        <svg viewBox="0 0 100 100" role="img" aria-label="Who spent it: {by.map(([n, v]) => `${n} ${money(v)}`).join(', ')}">
          <circle cx="50" cy="50" r={R} class="base" />
          {#each arcs as a (a.n)}<circle cx="50" cy="50" r={R} class="seg c{a.i}" stroke-dasharray={a.dash} stroke-dashoffset={a.off} transform="rotate(-90 50 50)" />{/each}
        </svg>
        <div class="leg">{#each by as [n, v], i (n)}<span><i class="c{i}"></i>{n}<em>{money(v)}</em></span>{/each}</div>
      </div>
    {/if}
  </div>
  <div class="kr">
    <MonthChart
      sofar={m.sofar}
      last={m.last}
      length={m.length}
      end={m.end}
      {budget}
      first={`1 ${short}`}
      final={`${m.length} ${short}`}
      {money}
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
  .spr {
    display: flex;
    gap: var(--s3);
    align-items: center;
  }
  .spr svg {
    width: 72px;
    height: 72px;
    flex: none;
  }
  .base {
    fill: none;
    stroke: var(--raised);
    stroke-width: 12;
  }
  .seg {
    fill: none;
    stroke-width: 12;
    stroke-linecap: round;
  }
  .seg.c0,
  i.c0 {
    stroke: var(--ink);
    background: var(--ink);
  }
  .seg.c1,
  i.c1 {
    stroke: var(--mute);
    background: var(--mute);
  }
  .seg.c2,
  i.c2 {
    stroke: color-mix(in oklch, var(--ink) 55%, var(--surface));
    background: color-mix(in oklch, var(--ink) 55%, var(--surface));
  }
  .seg.c3,
  i.c3 {
    stroke: var(--hl3);
    background: var(--hl3);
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
    width: 9px;
    height: 9px;
    border-radius: 50%;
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
