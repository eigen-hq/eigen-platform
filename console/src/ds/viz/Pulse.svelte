<script lang="ts">
  // Seven small bars, one a day, today on the right: how much an app was
  // used. A day without any shows as a stub.
  let { days, label, unit = "requests" }: { days: number[]; label: string; unit?: string } = $props();
  const top = $derived(Math.max(1, ...days));
</script>

<span class="pu" role="img" aria-label={label}>
  {#each days as v, i (i)}
    <i class:z={!v} style:height="{v ? Math.max(20, Math.round((v / top) * 100)) : 10}%" style:--j={i} title="{i === days.length - 1 ? 'Today' : i === days.length - 2 ? 'Yesterday' : `${days.length - 1 - i} days ago`}: {v.toLocaleString()} {unit}"></i>
  {/each}
</span>

<style>
  .pu {
    display: flex;
    align-items: flex-end;
    gap: 4px;
    height: 20px;
    flex: none;
  }
  i {
    width: 4px;
    border-radius: var(--r-2, 2px);
    background: var(--viz);
    transform-origin: 50% 100%;
    animation: growy 0.5s calc(0.2s + var(--j) * 30ms) var(--ease) both;
  }
  i.z {
    background: color-mix(in oklch, var(--ink) 16%, transparent);
  }
</style>
