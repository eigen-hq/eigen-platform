<script lang="ts">
  // Seven days as little heaps of light, today on the right (E-587): how
  // much an app was used. They stand still, as rows do; a day without any
  // is one light that is not lit.
  let { days, label, unit = "requests" }: { days: number[]; label: string; unit?: string } = $props();
  const top = $derived(Math.max(1, ...days));
</script>

<span class="pu" role="img" aria-label={label}>
  {#each days as v, i (i)}
    <i class:z={!v} style:height="{v ? Math.max(1, Math.round((v / top) * 5)) * 5 : 5}px" style:--j={i} title="{i === days.length - 1 ? 'Today' : i === days.length - 2 ? 'Yesterday' : `${days.length - 1 - i} days ago`}: {v.toLocaleString("en")} {unit}"></i>
  {/each}
</span>

<style>
  .pu {
    --c: var(--ink);
    display: flex;
    align-items: flex-end;
    gap: 2px;
    height: 25px;
    flex: none;
  }
  i {
    width: 5px;
    background: radial-gradient(circle, var(--c) 1.6px, transparent 2.1px) 50% 100% / 5px 5px;
    animation: fadein 0.5s calc(0.1s + var(--j) * 40ms) var(--ease) both;
  }
  :global(:root[data-lv]) i {
    --c: color-mix(in oklch, var(--g2) calc(var(--j) * 15%), var(--g1));
  }
  i.z,
  :global(:root[data-lv]) i.z {
    --c: color-mix(in oklch, var(--ink) 22%, transparent);
  }
</style>
