<script lang="ts">
  // Databases by size, each a stack of lit discs (E-587): the more it holds,
  // the more discs lie on it.
  let { items, label }: { items: { name: string; size: number; note: string }[]; label: string } = $props();
  const top = $derived(Math.max(1, ...items.map((x) => x.size)));
  const TALL = 9, stack = (size: number) => Math.max(1, Math.round((size / top) * TALL));
</script>

<div class="vc" role="img" aria-label={label}>
  {#each items as x, i (i)}
    <span style:--p={(i / Math.max(1, items.length - 1)).toFixed(3)} title="{x.name}: {x.note}">{#each { length: stack(x.size) } as _, j (j)}<i style:--j={j}></i>{/each}</span>
  {/each}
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
    --c: var(--ink);
    position: relative;
    flex: 1 1 0;
    max-width: 21px;
    height: 100%;
  }
  i {
    position: absolute;
    left: 0;
    right: 0;
    bottom: calc(var(--j) * 5.2px);
    height: 9px;
    border-radius: 50%;
    background: radial-gradient(60% 60% at 50% 30%, color-mix(in oklab, var(--c) 70%, var(--ink)), color-mix(in oklab, var(--c) 62%, var(--surface)) 70%);
    box-shadow: 0 1.8px 0 color-mix(in oklab, var(--c) 34%, var(--surface)), 0 3px 4px -1px rgb(0 0 0 / 0.35);
    animation: drop 0.5s calc(0.15s + var(--p) * 0.3s + var(--j) * 0.045s) var(--ease) both;
    transition: translate var(--d2) var(--ease);
  }
  /* The stack opens under the pointer. */
  span:hover i {
    translate: 0 calc(var(--j) * -0.9px);
  }
  :global(:root[data-lv]) span {
    --c: color-mix(in oklch, var(--g1) calc((1 - var(--p)) * 100%), var(--g2));
  }
  @keyframes drop {
    from {
      opacity: 0;
      transform: translateY(-26px);
    }
  }
</style>
