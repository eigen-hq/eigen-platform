<script lang="ts">
  // What an action did to the figures of an app or a machine (E-311): the
  // means over 1 hour, 1 day and 1 week before it started and after it
  // ended, as the API computed them, and the other actions in those
  // windows, each of which opens its own. No verdict: a figure that moved
  // after an action is not proof the action moved it.
  import { failed, said, Who } from "../../../lib/audit";
  import { Impact, lasting, moved, SPAN } from "../../../lib/impact.svelte";
  import { clock24, dayIn } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";

  let { id, target, onpick, onclose }: { id: string; target: string; onpick: (id: string) => void; onclose: () => void } = $props();

  const impact = new Impact(() => id, () => target);
  const action = $derived(impact.action);
</script>

<section class="ax-card im" aria-label="Impact of the action">
  <div class="im-h">
    <span class="ap-s">
      {#if action}
        <b>{said(action.action)}</b>
        <span class="ap-z">
          <span class="zs {failed(action) ? 'bad' : action.endedAt ? 'none' : 'wait'}"><i></i>{action.outcome === "failed" ? "Failed" : action.outcome === "rolledBack" ? "Rolled back" : action.endedAt ? "Ended" : "Runs"}</span>
          <span>{Who(action)}, {dayIn(action.startedAt)} {clock24(action.startedAt)}</span>
        </span>
        {#if action.detail}<span class="ap-n">{action.detail}</span>{/if}
      {:else}
        <span class="ap-n">Reading the impact …</span>
      {/if}
    </span>
    <button class="lk" onclick={onclose}>Close</button>
  </div>

  {#if impact.failed}
    <Failure error={impact.failed} doing="reading what the action did" onretry={impact.again} />
  {:else if impact.read && !impact.windows}
    <p class="ax-note">This action touched nothing these charts show.</p>
  {:else if impact.windows}
    <p class="ax-note">Before it started, then after it ended, as means over each window. A figure that moved is no proof the action moved it.</p>
    <div class="im-t" role="table" aria-label="Key figures before and after">
      <div class="im-r im-hd" role="row">
        <span role="columnheader"></span>
        {#each impact.windows as w (w.span)}
          <span role="columnheader">{SPAN[w.span].name}{#if !action?.endedAt}<small>runs</small>{:else if w.measured < SPAN[w.span].length}<small>{lasting(w.measured)} so far</small>{/if}</span>
        {/each}
      </div>
      {#each impact.rows as r (r.key)}
        <div class="im-r" role="row">
          <span class="im-f" role="rowheader">{r.label}</span>
          {#each impact.windows as w (w.span)}
            {@const b = w.before[r.key]}
            {@const a = w.after[r.key]}
            <span class="im-c" role="cell">
              <span>{b === undefined ? "-" : r.format(b)} <span class="im-to" aria-label="then">→</span> {a === undefined ? "not yet" : r.format(a)}</span>
              {#if a !== undefined && b !== undefined}<small>{moved(r.key, b, a) || "same"}</small>{/if}
            </span>
          {/each}
        </div>
      {/each}
    </div>
    {#if impact.others.length}
      <p class="ax-note">Around it, in the week before and after:</p>
      <span class="ax-chips im-o">
        {#each impact.others as o (o.id)}
          <button type="button" onclick={() => onpick(o.id)}><b>{said(o.action)}</b>{Who(o)}<small>{impact.offset(o.startedAt)}</small></button>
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
