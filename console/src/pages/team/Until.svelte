<script lang="ts">
  // Until when someone from outside gets in (E-939): the ends of the next
  // months as people say them, a day of their own, or no end. 0 is no end.
  import { endOfDay, dayField, monthEnds } from "../../lib/time";

  let { at, busy = false, onpick }: { at: number; busy?: boolean; onpick: (at: number) => void } = $props();

  const now = Date.now();
  const ends = monthEnds(now);
  let own = $state(false);
  const other = $derived(own || (!!at && !ends.includes(at)));
  const month = (t: number) => `End of ${new Date(t).toLocaleDateString("en", { month: "long" })}`;
  function typed(v: string) {
    const t = endOfDay(v);
    if (t > now) onpick(t);
  }
</script>

<div class="pk" role="group" aria-label="Until when">
  <button type="button" class:on={!at && !own} aria-pressed={!at && !own} disabled={busy} onclick={() => ((own = false), onpick(0))}>No end</button>
  {#each ends as t (t)}<button type="button" class:on={at === t && !own} aria-pressed={at === t && !own} disabled={busy} onclick={() => ((own = false), onpick(t))}>{month(t)}</button>{/each}
  {#if other}<input type="date" value={at ? dayField(at) : ""} min={dayField(now)} disabled={busy} aria-label="Last day" onchange={(e) => typed(e.currentTarget.value)} />
  {:else}<button type="button" disabled={busy} onclick={() => (own = true)}>Another day</button>{/if}
</div>

<style>
  .pk {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  button,
  input {
    height: 34px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
  }
  button {
    cursor: pointer;
  }
  input {
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  input {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
</style>
