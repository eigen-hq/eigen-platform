<script lang="ts">
  // Things side by side by size (E-552): a lead, a name, a string of lights
  // against the largest, the value.
  import type { Snippet } from "svelte";
  import Bar from "./Bar.svelte";

  type Item = { key: string; name: string; value: number; text: string };
  let { items, lead }: { items: Item[]; lead: Snippet<[Item]> } = $props();
  const top = $derived(Math.max(1, ...items.map((i) => i.value)));
</script>

<div class="ptop">
  {#each items as i (i.key)}
    <div class="r">
      {@render lead(i)}
      <span class="nm">{i.name}</span>
      <Bar pct={(100 * i.value) / top} label="{i.name}: {i.text}" />
      <span class="num" aria-hidden="true">{i.text}</span>
    </div>
  {/each}
</div>

<style>
  .ptop {
    display: grid;
    gap: 8px;
  }
  .r {
    display: grid;
    grid-template-columns: 24px minmax(60px, 120px) minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
    font-size: var(--t-cap);
  }
  .nm {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .num {
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    color: var(--t2);
  }
</style>
