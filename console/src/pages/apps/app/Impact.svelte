<script lang="ts">
  // What an action did to the figures of an app or a machine (E-311): the
  // means over 1 hour, 1 day and 1 week before it started and after it
  // ended, as the API computed them, and the other actions in those
  // windows, each of which opens its own. No verdict: a figure that moved
  // after an action is not proof the action moved it.
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { failed, said, Who } from "../../../lib/audit";
  import { cores, mb } from "../../../lib/container";
  import { clock24, day } from "../../../lib/time";
  import { percent, rate, seconds } from "../../../lib/usage";
  import Failure from "../../../lib/ui/Failure.svelte";

  type Impact = components["schemas"]["ActionImpact"];
  type Figures = components["schemas"]["ImpactFigures"];

  let { id, target, onpick, onclose }: { id: string; target: string; onpick: (id: string) => void; onclose: () => void } = $props();

  let got = $state<{ id: string; impact?: Impact; failed?: unknown } | null>(null);
  let tries = $state(0);
  // Read again every minute while its windows after still fill: an action
  // that runs, or one that ended less than a week ago.
  const filling = (i: Impact) => !i.action.endedAt || i.targets.some((t) => t.windows.some((w) => w.measured < 604800));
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
          (e: unknown) => !gone && (got = { id: want, failed: e }),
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
  const spanName = { "1h": "1 hour", "1d": "1 day", "1w": "1 week" } as const;
  const spanLength = { "1h": 3600, "1d": 86400, "1w": 604800 } as const;
  const action = $derived(got?.impact?.action);
  const mine = $derived(got?.impact?.targets.find((t) => t.target === target));
  const shown = $derived(rows.filter((r) => mine?.windows.some((w) => w.before[r.key] !== undefined || w.after[r.key] !== undefined)));
  const week = $derived(mine?.windows[mine.windows.length - 1]);

  // The change from before to after, as people compare: availability in
  // points, the rest relative.
  function moved(key: keyof Figures, before?: number, after?: number): string {
    if (before === undefined || after === undefined) return "";
    if (key === "available") {
      const d = (after - before) * 100;
      return Math.abs(d) < 0.05 ? "same" : `${d > 0 ? "+" : "-"}${Math.abs(d).toFixed(1)} pt`;
    }
    if (before === 0) return after === 0 ? "same" : "new";
    const p = ((after - before) / before) * 100;
    return Math.abs(p) < 0.5 ? "same" : `${p > 0 ? "+" : "-"}${Math.abs(p).toFixed(0)}%`;
  }
  const lasting = (s: number) => (s >= 86400 ? `${Math.round(s / 86400)} d` : s >= 3600 ? `${Math.round(s / 3600)} h` : `${Math.round(s / 60)} min`);
  // Where another action falls against this one.
  function offset(iso: string): string {
    if (!action) return "";
    const d = (Date.parse(iso) - Date.parse(action.startedAt)) / 1000;
    return `${lasting(Math.abs(d))} ${d < 0 ? "before" : "after"}`;
  }
</script>

<section class="ax-card im" aria-label="Impact of the action">
  <div class="im-h">
    <span class="ap-s">
      {#if action}
        <b>{said(action.action)}</b>
        <span class="ap-z">
          <span class="zs {failed(action) ? 'bad' : action.endedAt ? 'none' : 'wait'}"><i></i>{action.outcome === "failed" ? "Failed" : action.outcome === "rolledBack" ? "Rolled back" : action.endedAt ? "Ended" : "Runs"}</span>
          <span>{Who(action)}, {day(action.startedAt)} {clock24(action.startedAt)}</span>
        </span>
        {#if action.detail}<span class="ap-n">{action.detail}</span>{/if}
      {:else}
        <span class="ap-n">Reading the impact …</span>
      {/if}
    </span>
    <button class="lk" onclick={onclose}>Close</button>
  </div>

  {#if got?.failed}
    <Failure error={got.failed} doing="reading what the action did" onretry={() => tries++} />
  {:else if got?.impact && !mine}
    <p class="ax-note">This action touched nothing these charts show.</p>
  {:else if mine}
    <p class="ax-note">Before it started, then after it ended, as means over each window. A figure that moved is no proof the action moved it.</p>
    <div class="im-t" role="table" aria-label="Key figures before and after">
      <div class="im-r im-hd" role="row">
        <span role="columnheader"></span>
        {#each mine.windows as w (w.span)}
          <span role="columnheader">{spanName[w.span]}{#if !action?.endedAt}<small>runs</small>{:else if w.measured < spanLength[w.span]}<small>{lasting(w.measured)} so far</small>{/if}</span>
        {/each}
      </div>
      {#each shown as r (r.key)}
        <div class="im-r" role="row">
          <span class="im-f" role="rowheader">{r.label}</span>
          {#each mine.windows as w (w.span)}
            {@const b = w.before[r.key]}
            {@const a = w.after[r.key]}
            <span class="im-c" role="cell">
              <span>{b === undefined ? "-" : r.format(b)} <span class="im-to" aria-label="then">→</span> {a === undefined ? "not yet" : r.format(a)}</span>
              {#if moved(r.key, b, a)}<small>{moved(r.key, b, a)}</small>{/if}
            </span>
          {/each}
        </div>
      {/each}
    </div>
    {#if week?.others.length}
      <p class="ax-note">Around it, in the week before and after:</p>
      <span class="ax-chips im-o">
        {#each week.others as o (o.id)}
          <button type="button" onclick={() => onpick(o.id)}><b>{said(o.action)}</b>{Who(o)}<small>{offset(o.startedAt)}</small></button>
        {/each}
      </span>
    {:else}
      <p class="ax-note">Nothing else happened to it in the week before and after.</p>
    {/if}
  {/if}
</section>

<style>
  .im {
    display: grid;
    gap: 8px;
    padding: 14px 16px;
    margin-top: 8px;
  }
  .im-h {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
  }
  .im-h b {
    font-weight: 600;
  }
  .im .ax-note {
    margin: 0;
  }
  .im-t {
    display: grid;
    font-size: var(--t-sm);
  }
  .im-r {
    display: grid;
    grid-template-columns: minmax(96px, 0.7fr) repeat(3, minmax(0, 1fr));
    gap: 12px;
    padding: 8px 0;
    align-items: baseline;
  }
  .im-r + .im-r {
    border-top: 1px solid var(--hl);
  }
  .im-hd {
    font-size: var(--t-micro);
    color: var(--mute);
    padding: 4px 0;
  }
  .im-hd small {
    margin-left: 6px;
  }
  .im-f {
    color: var(--t2);
  }
  .im-c {
    display: grid;
    gap: 2px;
    min-width: 0;
    font-variant-numeric: tabular-nums;
  }
  .im-c small {
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .im-to {
    color: var(--mute);
  }
  .im-o button {
    background: var(--surface);
  }
  .im-o b {
    font-weight: 600;
  }
  @container sheet (max-width: 560px) {
    .im-r {
      grid-template-columns: 1fr 1fr;
    }
    .im-hd span:first-child,
    .im-f {
      grid-column: 1 / -1;
    }
  }
</style>
