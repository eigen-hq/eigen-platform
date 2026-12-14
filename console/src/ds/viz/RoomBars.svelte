<script lang="ts">
  // Things side by side by size (E-552): a lead, a name, a bar against the
  // largest, the value; each one opens where it lives.
  import type { Snippet } from "svelte";

  type Item = { key: string; name: string; value: number; text: string; href?: string };
  let { items, caption = "", max, lead }: { items: Item[]; caption?: string; /** The full bar; by default the largest item. */ max?: number; lead: Snippet<[Item]> } = $props();
  const top = $derived(max ?? Math.max(1, ...items.map((i) => i.value)));
</script>

<div class="ptop">
  {#if caption}<span class="cap2">{caption}</span>{/if}
  {#each items as i, n (i.key)}
    <svelte:element this={i.href ? "a" : "div"} class="r" href={i.href}>
      {@render lead(i)}
      <span class="nm">{i.name}</span>
      <span class="bar"><i style:width="{Math.max(i.value > 0 ? 2 : 0, (100 * i.value) / top).toFixed(0)}%" style:--p={(n / Math.max(1, items.length - 1)).toFixed(3)}></i></span>
      <span class="num">{i.text}</span>
    </svelte:element>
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
    color: inherit;
    text-decoration: none;
    border-radius: var(--r-sm);
  }
  a.r:hover .nm {
    color: var(--link);
  }
  .nm {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .bar {
    height: 8px;
    border-radius: var(--r-xs);
    background: var(--tint2);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    border-radius: var(--r-xs);
    background: var(--viz);
    transform-origin: 0 50%;
    animation: growx 0.7s calc(0.15s + var(--p, 0) * 0.25s) var(--ease) both;
  }
  .num {
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    color: var(--t2);
  }
</style>
