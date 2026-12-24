<script lang="ts">
  // What an action did to an app or a machine (E-311): its key figures over
  // 1 hour, 1 day and 1 week before it started and after it ended, as the
  // API computed them, and the other actions in those windows, each of
  // which opens its own impact. No verdict: a figure that moved after an
  // action is not proof the action moved it.
  import { untrack } from "svelte";
  import { said, Who, who } from "../../lib/audit";
  import { Impact, lasting, moved, SPAN } from "../../lib/impact.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { id, target, onpick }: { id: string; target: string; onpick: (id: string) => void } = $props();
  // The action the sheet is about; another one picked below names itself.
  const first = untrack(() => id);

  const impact = new Impact(() => id, () => target);
  const action = $derived(impact.action);
</script>

<span class="cap2 apc">{action && action.id !== first ? `${said(action.action)} by ${who(action)}: before and after` : "Before and after"}</span>
{#if impact.failed}
  <Failure error={impact.failed} doing="reading what the action did" onretry={impact.again} />
{:else if impact.read && !impact.windows}
  <p class="quiet">This action touched no app or machine with figures.</p>
{:else if impact.windows}
  <div class="led" role="table" aria-label="Key figures before and after">
    <div class="r h" role="row">
      <span role="columnheader"></span>
      {#each impact.windows as w (w.span)}<span role="columnheader">{SPAN[w.span].name}{#if !action?.endedAt}<small>runs</small>{:else if w.measured < SPAN[w.span].length}<small>{lasting(w.measured)} so far</small>{/if}</span>{/each}
    </div>
    {#each impact.rows as r (r.key)}
      <div class="r" role="row">
        <span class="f" role="rowheader">{r.label}</span>
        {#each impact.windows as w (w.span)}
          {@const b = w.before[r.key]}
          {@const a = w.after[r.key]}
          {@const m = moved(r.key, b, a)}
          <span role="cell"><b>{a === undefined ? "not yet" : r.format(a)}</b><small>from {b === undefined ? "–" : r.format(b)}{#if m}<em>{m}</em>{/if}</small></span>
        {/each}
      </div>
    {/each}
  </div>
  <span class="cap2 apc">Around it, a week before and after</span>
  {#each impact.others as o (o.id)}
    <button type="button" class="prow sr" onclick={() => onpick(o.id)}>
      <span class="mt neu"><Icon name={o.actorKind === "agent" ? "robot" : o.actorKind === "person" ? "user" : "set"} /></span>
      <span class="nm">{said(o.action)}<small>{Who(o)} · {impact.offset(o.startedAt)}</small></span>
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
