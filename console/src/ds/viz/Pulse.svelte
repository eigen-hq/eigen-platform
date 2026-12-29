<script lang="ts">
  // Seven days as small bars, today on the right (E-1690): how much an app
  // was used. They stand still, as rows do; a day without any is a stub.
  let { days, label, unit = "requests" }: { days: number[]; label: string; unit?: string } = $props();
  const top = $derived(Math.max(1, ...days));
</script>

<span class="pu" role="img" aria-label={label}>
  {#each days as v, i (i)}
    <i class:z={!v} style:height="{v ? Math.max(5, Math.round((v / top) * 24)) : 3}px" style:--j={i} title="{i === days.length - 1 ? 'Today' : i === days.length - 2 ? 'Yesterday' : `${days.length - 1 - i} days ago`}: {v.toLocaleString("en")} {unit}"></i>
  {/each}
</span>

<style>
  .pu {
    --c: var(--ink);
    display: flex;
    align-items: flex-end;
    gap: 3px;
    height: 24px;
    flex: none;
  }
  i {
    width: 5px;
    border-radius: 2px;
    background: var(--c);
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
