<script lang="ts">
  // What the agents may spend on models a month (E-560, the design's
  // Budget): the month's spend against it, and a stepper to change it with
  // Apply as on the AI page, and where the month's money went, by model
  // (E-566).
  import { api, must } from "../../../lib/api/client";
  import { month, step } from "../../../lib/spend";
  import Spark from "../../viz/Spark.svelte";
  import Stepper from "../../page/Stepper.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, Reading, type Props } from "./read.svelte";

  let { onhide }: Props = $props();
  const admin = isAdmin();

  const r = new Reading(async () => {
    const [budget, spend] = await Promise.all([api.GET("/v0/models/budget").then(must), api.GET("/v0/models/spend").then(must)]);
    return { budget, spend };
  }, () => onhide());
  const act = new Act(r.run);
  let draft = $state<number | null>(null);

  type Got = NonNullable<typeof r.data>;
  const money = (g: Got, v: number) => new Intl.NumberFormat("en", { style: "currency", currency: g.budget.currency || g.spend.currency || "USD", maximumFractionDigits: v !== 0 && Math.abs(v) < 10 ? 2 : 0 }).format(v);
  // The month's money by model, the most first: the three biggest.
  function byModel(g: Got): { model: string; spent: number }[] {
    const sum = new Map<string, number>();
    for (const m of g.spend.models ?? []) sum.set(m.model, (sum.get(m.model) ?? 0) + m.spent);
    return [...sum].map(([model, spent]) => ({ model, spent })).filter((x) => x.spent > 0).sort((x, y) => y.spent - x.spent).slice(0, 3);
  }
  const apply = (g: Got, to: number) =>
    act.run("budget", async () => {
      const b = g.budget;
      // The API replaces the budget: everything else goes back as it was.
      must(await api.PUT("/v0/models/budget", { body: { currency: b.currency, monthly: to, agents: b.agents, keys: b.keys, apps: b.apps, ownApps: b.ownApps, departments: b.departments, knowledge: b.knowledge, prices: b.prices } }));
      draft = null;
      return to ? `The agents may spend ${money(g, to)} a month from now on.` : "The agents' spend has no bound now.";
    });
</script>

<Frame {r} {act} reading="reading the AI budget" doing="the AI budget" gone="The AI budget is gone.">
  {#snippet children(g)}
    {@const now = g.budget.monthly ?? 0}
    {@const m = month(g.spend, now > 0 ? "agents" : "all")}
    {@const v = draft ?? now}
    <div class="pline0">
      <span class="cap2">Budget a month</span>
      {#if admin}
        <Stepper value={v ? money(g, v) : "none"} label="Budget a month" down={() => (draft = step(v, false))} up={() => (draft = step(v, true))} min={v <= 0} />
      {:else}
        <b class="val">{now ? money(g, now) : "none"}</b>
      {/if}
    </div>
    <div class="bsp"><Spark sofar={m.sofar} days={m.length} budget={v || undefined} end={m.end ?? null} height={72} label="Spend this month against the budget" /></div>
    {@const by = byModel(g)}
    {#if by.length}
      <div class="who">
        {#each by as x, i (i)}<span><b>{x.model}</b>{money(g, x.spent)}</span>{/each}
      </div>
    {/if}
    <p class="small">
      So far {money(g, m.now)}{#if m.end !== undefined}, at this pace about {money(g, m.end)} by the month's end{/if}.
      {#if v && m.end !== undefined}{m.end > v ? "That would go past the budget." : `About ${money(g, v - m.end)} would be left.`}{/if}
    </p>
    {#if draft !== null && draft !== now}
      <div class="pact">
        <button type="button" class="b sm p" disabled={!!act.busy} onclick={() => apply(g, draft ?? 0)}>Apply</button>
        <button type="button" class="b sm" onclick={() => (draft = null)}>Discard</button>
      </div>
    {/if}
  {/snippet}
</Frame>

<style>
  .val {
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
  }
  .bsp {
    margin: 0 0 8px;
  }
  .who {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    margin: 0 0 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .who b {
    margin-right: 6px;
    font-weight: 600;
    color: var(--ink);
  }
  .small {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
</style>
