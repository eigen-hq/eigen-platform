<script lang="ts">
  // Who outside lends your agents a hand: the agents on the left, a line to
  // each outside agent or system. A line that failed is red.
  import type { IconName } from "../../ds/icons";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";

  let { items, icon, label, eg }: { /** An example while there is none. */ eg: string; items: { title: string; note?: string; bad?: boolean }[]; icon: IconName; label: string } = $props();
</script>

<div class="ln" role="img" aria-label={label}>
  <Mascot mood="neutral" size={36} />
  <div>
    {#each items.slice(0, 3) as x (x.title)}
      <span class="r" class:bad={x.bad}><i></i><span class="c"><Icon name={icon} size={15} /><b>{x.title}</b>{#if x.note}<small>{x.note}</small>{/if}</span></span>
    {:else}
      <span class="r none"><i></i><span class="c"><Icon name={icon} size={15} /><small>{eg}</small></span></span>
    {/each}
    {#if items.length > 3}<small class="more">and {items.length - 3} more</small>{/if}
  </div>
</div>

<style>
  .ln {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    margin-top: var(--s4);
  }
  .ln > div {
    display: grid;
    gap: 8px;
    padding-left: 2px;
    border-left: 1.5px solid var(--hl3);
  }
  .r {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr);
    align-items: center;
  }
  .r i {
    border-top: 1.5px solid var(--ink);
    transform-origin: left;
  }
  .r.none i {
    border-top: 1.5px dashed var(--hl3);
  }
  .r.bad i {
    border-color: var(--bad);
  }
  .c {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 36px;
    padding: 6px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    min-width: 0;
  }
  .c b {
    white-space: nowrap;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .bad small {
    color: var(--bad);
  }
  .more {
    padding-left: 24px;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .r i {
      animation: growx 0.5s var(--ease) 0.2s backwards;
    }
  }
</style>
