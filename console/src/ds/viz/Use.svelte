<script lang="ts">
  // A few days of use as small bars, today last.
  let { days, label }: { days: number[]; label: string } = $props();
  const top = $derived(Math.max(1, ...days));
</script>

<span class="use" role="img" aria-label={label}>
  {#each days as d, i (i)}<i style:height="{Math.max(2, (d / top) * 18)}px" class:z={!d}></i>{/each}
</span>

<style>
  .use {
    display: inline-flex;
    align-items: flex-end;
    gap: 2px;
    height: 18px;
  }
  i {
    width: 4px;
    border-radius: 1px;
    background: var(--viz);
    opacity: 0.75;
  }
  i.z {
    background: var(--hl3);
    opacity: 1;
  }
</style>
