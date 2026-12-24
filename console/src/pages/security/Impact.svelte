<script lang="ts">
  // What an action did to an app or a machine (E-311): its key figures over
  // 1 hour, 1 day and 1 week before it started and after it ended, as the
  // API computed them, and the other actions in those windows, each of
  // which opens its own impact. No verdict: a figure that moved after an
  // action is not proof the action moved it.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { said, Who, who } from "../../lib/audit";
  import { cores, mb } from "../../lib/container";
  import { percent, rate, seconds } from "../../lib/usage";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  type Impact = components["schemas"]["ActionImpact"];
  type Figures = components["schemas"]["ImpactFigures"];

  let { id, target, onpick }: { id: string; target: string; onpick: (id: string) => void } = $props();
  // The action the sheet is about; another one picked below names itself.
  const first = untrack(() => id);

  let got = $state<{ id: string; impact?: Impact; failed?: unknown } | null>(null);
  // Read again every minute while its windows after still fill.
  const filling = (i: Impact) => !i.action.endedAt || i.targets.some((t) => t.windows.some((w) => w.measured < 604800));
  let tries = $state(0);
  $effect(() => {
    const want = id;
    void tries;
    let gone = false;
    got = null;
    const read = () =>
      api
        .GET("/v0/actions/{id}/impact", { params: { path: { id: want } } })
        .then((r) => must(r))
        .then(
          (impact) => !gone && (got = { id: want, impact }),
          (e) => !gone && (got = { id: want, failed: e }),
        );
    read();
    const t = setInterval(() => got?.impact && filling(got.impact) && read(), 60000);
    return () => {
      gone = true;
      clearInterval(t);
    };
  });

  const rows: { key: keyof Figures; label: string; format: (v: number) => string }[] = [
    { key: "cpu", label: "Processor", format: (v) => `${cores(v)} cores` },
    { key: "memory", label: "Memory", format: mb },
    { key: "available", label: "Reached", format: percent },
    { key: "responseTime", label: "Response time", format: seconds },
    { key: "errors", label: "Errors", format: (v) => `${rate(v * 60)}/min` },
  ];
  const SPAN = { "1h": "1 hour", "1d": "1 day", "1w": "1 week" } as const;
  const FULL = { "1h": 3600, "1d": 86400, "1w": 604800 } as const;
  const action = $derived(got?.impact?.action);
  const mine = $derived(got?.impact?.targets.find((t) => t.target === target));
  const shown = $derived(rows.filter((r) => mine?.windows.some((w) => w.before[r.key] !== undefined || w.after[r.key] !== undefined)));
  const week = $derived(mine?.windows[mine.windows.length - 1]);

  // Before to after as people compare: availability in points, the rest relative.
  function moved(key: keyof Figures, before?: number, after?: number): string {
    if (before === undefined || after === undefined) return "";
    if (key === "available") {
      const d = (after - before) * 100;
      return Math.abs(d) < 0.05 ? "" : `${d > 0 ? "+" : "−"}${Math.abs(d).toFixed(1)} pt`;
    }
    if (before === 0) return after === 0 ? "" : "new";
    const p = ((after - before) / before) * 100;
    return Math.abs(p) < 0.5 ? "" : `${p > 0 ? "+" : "−"}${Math.abs(p).toFixed(0)} %`;
  }
  const lasting = (s: number) => (s >= 86400 ? `${Math.round(s / 86400)} d` : s >= 3600 ? `${Math.round(s / 3600)} h` : `${Math.round(s / 60)} min`);
  function offset(iso: string): string {
    if (!action) return "";
    const d = (Date.parse(iso) - Date.parse(action.startedAt)) / 1000;
    return `${lasting(Math.abs(d))} ${d < 0 ? "before" : "after"}`;
  }
</script>

<span class="cap2 apc">{action && action.id !== first ? `${said(action.action)} by ${who(action)}: before and after` : "Before and after"}</span>
{#if got?.failed}
  <Failure error={got.failed} doing="reading what the action did" onretry={() => tries++} />
{:else if got?.impact && !mine}
  <p class="quiet">This action touched no app or machine with figures.</p>
{:else if mine}
  <div class="led" role="table" aria-label="Key figures before and after">
    <div class="r h" role="row">
      <span role="columnheader"></span>
      {#each mine.windows as w (w.span)}<span role="columnheader">{SPAN[w.span]}{#if !action?.endedAt}<small>runs</small>{:else if w.measured < FULL[w.span]}<small>{lasting(w.measured)} so far</small>{/if}</span>{/each}
    </div>
    {#each shown as r (r.key)}
      <div class="r" role="row">
        <span class="f" role="rowheader">{r.label}</span>
        {#each mine.windows as w (w.span)}
          {@const b = w.before[r.key]}
          {@const a = w.after[r.key]}
          {@const m = moved(r.key, b, a)}
          <span role="cell"><b>{a === undefined ? "not yet" : r.format(a)}</b><small>from {b === undefined ? "–" : r.format(b)}{#if m}<em>{m}</em>{/if}</small></span>
        {/each}
      </div>
    {/each}
  </div>
  <span class="cap2 apc">Around it, a week before and after</span>
  {#each week?.others ?? [] as o (o.id)}
    <button type="button" class="prow sr" onclick={() => onpick(o.id)}>
      <span class="mt neu"><Icon name={o.actorKind === "agent" ? "robot" : o.actorKind === "person" ? "user" : "set"} /></span>
      <span class="nm">{said(o.action)}<small>{Who(o)} · {offset(o.startedAt)}</small></span>
      <span class="tr"><Icon name="go" size={14} /></span>
    </button>
  {:else}
    <p class="quiet">Nothing else happened to it in the week before and after.</p>
  {/each}
{:else}
  <p class="quiet">Reading the figures …</p>
{/if}

<style>
  .apc {
    display: block;
    margin: var(--s4) 0 8px;
  }
  .quiet {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .led {
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: 4px 16px;
  }
  .r {
    display: grid;
    grid-template-columns: minmax(90px, 1fr) repeat(3, minmax(0, 1fr));
    gap: 12px;
    padding: 10px 0;
    font-size: var(--t-sm);
  }
  .r + .r {
    border-top: 1px solid var(--hl);
  }
  .r.h {
    font-size: var(--t-cap);
    color: var(--mute);
    padding-bottom: 6px;
  }
  .r.h small {
    display: block;
  }
  .f {
    font-weight: 600;
  }
  [role="cell"] {
    display: grid;
    gap: 1px;
    min-width: 0;
  }
  [role="cell"] b {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  [role="cell"] small {
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  em {
    margin-left: 6px;
    font-style: normal;
    font-weight: 600;
    color: var(--ink);
  }
  button.prow {
    width: 100%;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-cap);
    color: inherit;
    text-align: left;
  }
  @media (max-width: 520px) {
    .r {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
    .f {
      grid-column: 1 / -1;
    }
    .r.h > :first-child {
      display: none;
    }
  }
</style>
