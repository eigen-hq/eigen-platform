<script lang="ts">
  // Databases by size, each a stack of lit discs (E-587): the more it holds,
  // the more discs lie on it.
  import Discs from "./Discs.svelte";

  let { items, label }: { items: { name: string; size: number; note: string }[]; label: string } = $props();
  const top = $derived(Math.max(1, ...items.map((x) => x.size)));
  const TALL = 9, stack = (size: number) => Math.max(1, Math.round((size / top) * TALL));
</script>

<div class="vc" role="img" aria-label={label}>
  {#each items as x, i (i)}<span title="{x.name}: {x.note}"><Discs n={stack(x.size)} p={i / Math.max(1, items.length - 1)} /></span>{/each}
</div>

<style>
  .vc {
    display: flex;
    align-items: flex-end;
    gap: 5px;
    height: 56px;
    width: 100%;
  }
  span {
    flex: 1 1 0;
    max-width: 21px;
  }
</style>
