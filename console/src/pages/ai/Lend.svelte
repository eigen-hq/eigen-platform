<script lang="ts">
  // Who outside lends your agents a hand: the agents on the left, a thread to
  // each outside agent or system. One that does not answer is cut.
  import type { IconName } from "../../ds/icons";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Wires from "../../ds/viz/Wires.svelte";

  let { items, icon, label, eg }: { /** An example while there is none. */ eg: string; items: { title: string; note?: string; bad?: boolean }[]; icon: IconName; label: string } = $props();
</script>

<div class="ln" role="img" aria-label={label}>
  <Wires wires={items.length ? items.slice(0, 3).map((x, i) => ({ from: "us", to: `${i}`, state: x.bad ? "cut" : "works", both: true, dashed: true })) : [{ from: "us", to: "0", state: "rest", dashed: true }]} />
  <span data-at="us"><Mascot mood="neutral" size={36} /></span>
  <div>
    {#each items.slice(0, 3) as x, i (x.title)}
      <span class="c" class:bad={x.bad} data-at={i}><Icon name={icon} size={15} /><b>{x.title}</b>{#if x.note}<small>{x.note}</small>{/if}</span>
    {:else}
      <span class="c" data-at="0"><Icon name={icon} size={15} /><small>{eg}</small></span>
    {/each}
  </div>
  {#if items.length > 3}<small class="more">and {items.length - 3} more</small>{/if}
</div>

<style>
  .ln {
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 8px 60px;
    align-items: center;
    margin-top: var(--s4);
  }
  .ln > div {
    display: grid;
    gap: 8px;
  }
  .c {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 36px;
    padding: 0 14px;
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
    grid-column: 2;
  }
</style>
