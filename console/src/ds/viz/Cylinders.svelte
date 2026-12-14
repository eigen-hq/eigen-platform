<script lang="ts">
  // Databases by size, each a little cylinder.
  let { items, label }: { items: { name: string; size: number; note: string }[]; label: string } = $props();
  const top = $derived(Math.max(1, ...items.map((x) => x.size)));
</script>

<div class="vc" role="img" aria-label={label}>
  {#each items as x, i (x.name)}<i style:height="{(12 + (x.size / top) * 36).toFixed(0)}px" style:--p={(i / Math.max(1, items.length - 1)).toFixed(3)} title="{x.name}: {x.note}"></i>{/each}
</div>

<style>
  .vc {
    display: flex;
    align-items: flex-end;
    gap: 4px;
    height: 48px;
    width: 100%;
  }
  i {
    flex: 1 1 0;
    max-width: 18px;
    border-radius: 50% / 4px;
    background: color-mix(in oklch, var(--viz) 22%, var(--surface));
    position: relative;
    transform-origin: 50% 100%;
    animation: growy 0.6s calc(0.2s + var(--p, 0) * 0.3s) var(--ease) both;
  }
  i::before {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: 0;
    height: 8px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--viz) 46%, var(--surface));
  }
  :global(:root[data-lv]) i {
    background: linear-gradient(color-mix(in oklch, var(--surface) 78%, transparent), color-mix(in oklch, var(--surface) 78%, transparent)), var(--vizg);
    background-size: auto, 900% 100%;
    background-position: 0 0, calc(var(--p, 0) * 100%) 0;
  }
  :global(:root[data-lv]) i::before {
    background: linear-gradient(color-mix(in oklch, var(--surface) 54%, transparent), color-mix(in oklch, var(--surface) 54%, transparent)), var(--vizg);
    background-size: auto, 900% 100%;
    background-position: 0 0, calc(var(--p, 0) * 100%) 0;
  }
</style>
